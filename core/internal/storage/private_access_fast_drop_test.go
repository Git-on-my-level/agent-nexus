package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrivateAccessFastDropResumeAndServe(t *testing.T) {
	ctx := context.Background()
	root := readyRetirementWorkspace(t, 10000)
	path := NewLayout(root).DatabasePath
	opts := PrivateAccessDropOptions{DirectDrop: true, DeferReclaim: true, FastColdBundle: true}
	stop := errors.New("interrupt between tables")
	privateAccessDrainHook = func(step int) error {
		if walBytes(path) != 0 {
			return errors.New("WAL not truncated after direct drop")
		}
		if step == 3 {
			return stop
		}
		return nil
	}
	defer func() { privateAccessDrainHook = nil }()
	first, err := RunPrivateAccessDropWithOptions(ctx, root, PrivateAccessDropBundlePath(root), opts)
	privateAccessDrainHook = nil
	if !errors.Is(err, stop) || first.Checkpoints != 3 {
		t.Fatalf("first = %+v, %v", first, err)
	}
	db, err := OpenMaintenanceDatabase(root, false)
	scopeMust(t, err)
	var done, total int
	scopeMust(t, db.QueryRow(`SELECT count(finished_at),count(*) FROM ra_private_retirement_steps`).Scan(&done, &total))
	var proof, digest string
	scopeMust(t, db.QueryRow(`SELECT snapshot_sha256,backup_sha256 FROM ra_private_retirement`).Scan(&proof, &digest))
	status, err := ReadPrivateAccessRetirementStatus(ctx, db, root)
	scopeMust(t, err)
	scopeMust(t, db.Close())
	if done != 3 || total <= done || status.Phase != "draining" || proof != "cold-byte-identical:"+digest || len(digest) != 64 {
		t.Fatalf("journal %d/%d phase=%s proof=%s", done, total, status.Phase, proof)
	}
	if _, err := InitializeServingWorkspace(ctx, root); err == nil {
		t.Fatal("served partial retirement")
	}
	result, err := RunPrivateAccessDropWithOptions(ctx, root, "", opts)
	scopeMust(t, err)
	if !result.Complete || !result.DeferredReclaim || result.Phase != "complete" || result.FreelistBytes <= 0 || result.VacuumedPages != 0 || result.RowsDeleted != 0 || result.Checkpoints < total-done {
		t.Fatalf("resume = %+v", result)
	}
	requireRetiredSchema(t, root)
	ws, err := InitializeServingWorkspace(ctx, root)
	scopeMust(t, err)
	defer ws.Close()
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	status, err = ReadPrivateAccessRetirementStatus(ctx, ws.DB(), root)
	scopeMust(t, err)
	if !status.Retired || !status.LegacyRetired || !independentSettled(t, ws) {
		t.Fatalf("status = %+v", status)
	}
	config, err := loadSQLiteMaintenanceConfig()
	scopeMust(t, err)
	config.incrementalVacuum = incrementalVacuumConfig{enabled: true, minFreelistBytes: 1, pages: 128, busyTimeout: time.Second}
	free := func() int64 {
		var n int64
		scopeMust(t, ws.DB().QueryRow("PRAGMA freelist_count").Scan(&n))
		return n
	}
	before := free()
	newWALWatchdog(ws.DB(), path+"-wal", config).tick(ctx)
	if after := free(); after >= before {
		t.Fatalf("watchdog freelist %d -> %d", before, after)
	}
}

func TestPrivateAccessDeferReclaimBatched(t *testing.T) {
	root := readyRetirementWorkspace(t, 3000)
	config := defaultPrivateAccessDrain
	config.DeferReclaim = true
	config.walCap = 1
	result, err := runPrivateAccessDrop(context.Background(), root, PrivateAccessDropBundlePath(root), config)
	scopeMust(t, err)
	if !result.Complete || result.Checkpoints == 0 || result.VacuumedPages != 0 || result.FreelistBytes <= 0 || result.RowsDeleted < 3000 {
		t.Fatalf("batched = %+v", result)
	}
}

func TestPrivateAccessDirectDropForeignKeyFallback(t *testing.T) {
	// Exercise a dependency appearing after the fence. The fence itself
	// still refuses unclassified dependencies, as does final validation.
	ctx := context.Background()
	root := readyRetirementWorkspace(t, 0)
	db, err := OpenMaintenanceDatabase(root, true)
	scopeMust(t, err)
	defer db.Close()
	_, err = db.Exec(privateAccessRetirementJournal + `
		CREATE TABLE resource_access_sample(id INTEGER PRIMARY KEY);
		INSERT INTO resource_access_sample VALUES(1),(2),(3);
		CREATE TABLE child(parent INTEGER REFERENCES RESOURCE_ACCESS_SAMPLE(id));
		INSERT INTO ra_private_retirement_steps(object_name) VALUES('resource_access_sample');`)
	scopeMust(t, err)
	conn, err := db.Conn(ctx)
	scopeMust(t, err)
	defer conn.Close()
	config := defaultPrivateAccessDrain
	config.DirectDrop = true
	d := privateAccessDrainer{conn: conn, path: NewLayout(root).DatabasePath, config: config, batch: 1, result: &PrivateAccessDropResult{}}
	scopeMust(t, d.drainTables(ctx))
	var n int
	scopeMust(t, conn.QueryRowContext(ctx, `SELECT rows_deleted FROM ra_private_retirement_steps WHERE finished_at IS NOT NULL`).Scan(&n))
	if n != 3 || d.result.Transactions < 2 {
		t.Fatalf("fallback deleted %d rows, %+v", n, d.result)
	}
}

func TestPrivateAccessFastColdBundleRefusesNonCold(t *testing.T) {
	for _, kind := range []string{"-wal", "-shm", "different", "raw", "metadata", "source", "checksum"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			root := readyRetirementWorkspace(t, 0)
			path, bundle := NewLayout(root).DatabasePath, PrivateAccessDropBundlePath(root)
			want := "--fast-cold-bundle"
			switch kind {
			case "-wal", "-shm":
				scopeMust(t, os.WriteFile(path+kind, nil, 0600))
			case "different":
				db, err := OpenMaintenanceDatabase(root, true)
				scopeMust(t, err)
				_, err = db.Exec("CREATE TABLE extra(id INTEGER)")
				scopeMust(t, err)
				scopeMust(t, db.Close())
			case "raw":
				dir, err := filepath.EvalSymlinks(t.TempDir())
				scopeMust(t, err)
				bundle = filepath.Join(dir, "raw")
				writePinBundleFile(t, root, bundle, path, false)
			default:
				manifest := filepath.Join(bundle, "manifest.env")
				data, err := os.ReadFile(manifest)
				scopeMust(t, err)
				record := string(data)
				switch kind {
				case "source":
					record = strings.Replace(record, root, root+"-other", 1)
					want = "different workspace"
				case "metadata":
					record = strings.Replace(record, "AGENT_COUNT=", "AGENT_COUNT=987", 1)
					want = "AGENT_COUNT"
				case "checksum":
					record += "EXTRA=1\n"
					want = "checksum mismatch"
				}
				scopeMust(t, os.WriteFile(manifest, []byte(record), 0600))
				if kind != "checksum" {
					writePinBundleSums(t, bundle)
				}
			}
			_, err := RunPrivateAccessDropWithOptions(ctx, root, bundle, PrivateAccessDropOptions{FastColdBundle: true})
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want %q, got %v", want, err)
			}
			db, err := OpenMaintenanceDatabase(root, false)
			scopeMust(t, err)
			defer db.Close()
			phase, err := readPrivateAccessRetirementPhase(ctx, db)
			scopeMust(t, err)
			if phase != "" {
				t.Fatalf("fenced: %s", phase)
			}
		})
	}
}

// A deliberately invalid CHECK and a virtual column that errors on SELECT *
// make each expensive scan observable independently of the fast verifier.
func TestPrivateAccessFastColdBundleSkipsBothScans(t *testing.T) {
	ctx := context.Background()
	root := readyRetirementWorkspace(t, 0)
	path := NewLayout(root).DatabasePath
	db, err := OpenMaintenanceDatabase(root, true)
	scopeMust(t, err)
	_, err = db.Exec(`CREATE TABLE scan_probe(n INTEGER CHECK(n>0));
		PRAGMA ignore_check_constraints=ON;
		INSERT INTO scan_probe VALUES(-9223372036854775808);
		ALTER TABLE scan_probe ADD COLUMN computed INTEGER AS (abs(n)) VIRTUAL;`)
	scopeMust(t, err)
	scopeMust(t, db.Close())
	bundle := PrivateAccessDropBundlePath(root)
	writePinBundleFile(t, root, bundle, path, true)
	if _, err := verifyPrivateAccessBackupSnapshot(ctx, nil, path); err == nil || !strings.Contains(err.Error(), "scan_probe") {
		t.Fatalf("snapshot probe: %v", err)
	}
	if _, err := RunPrivateAccessDrop(ctx, root, bundle); err == nil || !strings.Contains(err.Error(), "integrity_check") {
		t.Fatalf("integrity probe: %v", err)
	}
	result, err := RunPrivateAccessDropWithOptions(ctx, root, bundle, PrivateAccessDropOptions{FastColdBundle: true})
	scopeMust(t, err)
	if !result.Complete {
		t.Fatalf("drop: %+v", result)
	}
}
