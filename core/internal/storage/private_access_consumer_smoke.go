package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const privateAccessConsumerSmokeVersion = "1"

type privateAccessConsumerSmoke struct {
	Version      string
	BinarySHA256 string
}

type privateAccessSmokeCase struct {
	name  string
	check func(context.Context, string) error
}

// Coverage follows the post-retirement rows in the consumer audit. A case
// without a runnable check cannot certify the binary. Pre-drop parity and
// historical migrations are verified separately before retirement.
var privateAccessSmokeCases = [...]privateAccessSmokeCase{
	{name: "Scoped row reads, mutations, inbox and event streams"},
	{name: "Request and Overview snapshots"},
	{name: "Receipt snapshots and replay"},
	{name: "Reference and revision routing"},
	{name: "Ad hoc selectors and pending read proofs"},
	{name: "Board summaries, reference projections and delivery"},
	{name: "Document search and consumer tools"},
	// Keep this case missing until a post-drop proof covers protected
	// dependents of public targets that the sparse graph never reached.
	{name: "Purge and handle reservation"},
	{name: "Live series and full adapter deletion"},
	{name: "Historical wakeups, revision content and pruned artifact manifests"},
	{name: "Optional PM"},
	{name: "Backup verification and restore"},
	{name: "Offline compaction and online storage jobs", check: checkRetiredStorageMaintenance},
	{name: "Startup schema and ledger checks", check: openPrivateAccessSmokeWorkspace},
	{name: "Event alias index"},
}

func checkRetiredStorageMaintenance(ctx context.Context, root string) error {
	scratch, err := os.MkdirTemp(filepath.Dir(root), "compacted-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	target := NewLayout(scratch).DatabasePath
	if _, err := CompactSQLiteOffline(ctx, NewLayout(root).DatabasePath, target, CompactOptions{
		RequireStableAccess: true,
	}); err != nil {
		return fmt.Errorf("compact retired workspace: %w", err)
	}
	db, err := sql.Open("sqlite", sqliteDSN(target)+"&mode=rw")
	if err != nil {
		return err
	}
	defer db.Close()
	ws := &Workspace{db: db}
	if err := ws.InitializeCompactAccessShadow(ctx); err != nil {
		return err
	}
	for _, job := range []struct {
		name string
		run  func(context.Context) (bool, error)
	}{
		{"compact shadow", ws.MaintainCompactAccessBatch},
		{"document history", ws.MaintainDocumentAccessHistoryBatch},
		{"card manifest", ws.MaintainCardManifestBatch},
	} {
		done, err := job.run(ctx)
		if err != nil {
			return fmt.Errorf("maintain retired %s: %w", job.name, err)
		}
		if !done {
			return fmt.Errorf("retired %s still reports pending work", job.name)
		}
	}
	return requireEmptyPrivateAccessLegacyCatalog(ctx, db)
}

func privateAccessConsumerSmokeCoverage() []string {
	var missing []string
	for _, test := range privateAccessSmokeCases {
		if test.check == nil {
			missing = append(missing, test.name)
		}
	}
	return missing
}

func requirePrivateAccessConsumers(ctx context.Context) (privateAccessConsumerSmoke, error) {
	proof := privateAccessConsumerSmoke{Version: privateAccessConsumerSmokeVersion}
	var err error
	proof.BinarySHA256, err = privateAccessSmokeBinarySHA256(ctx)
	if err != nil {
		return proof, err
	}
	dir, err := os.MkdirTemp("", "anx-retirement-smoke-")
	if err != nil {
		return proof, err
	}
	defer os.RemoveAll(dir)
	root := filepath.Join(dir, "workspace")
	if err := retirePrivateAccessSmokeWorkspace(ctx, root, dir); err != nil {
		return proof, fmt.Errorf("prepare post-drop consumer smoke fixture: %w", err)
	}
	var blocked []string
	for _, test := range privateAccessSmokeCases {
		if test.check == nil {
			blocked = append(blocked, test.name+": smoke case missing")
		} else if err := test.check(ctx, root); err != nil {
			blocked = append(blocked, test.name+": "+err.Error())
		}
	}
	if len(blocked) != 0 {
		return proof, fmt.Errorf("legacy serving and startup dependencies remain (consumer smoke %s): %s",
			proof.Version, strings.Join(blocked, "; "))
	}
	return proof, nil
}

func privateAccessSmokeBinarySHA256(ctx context.Context) (string, error) {
	if runtime.GOOS == "linux" {
		// The kernel link follows the running binary's inode even if a
		// replacement has been installed at the original path.
		file, err := os.Open("/proc/self/exe")
		if err != nil {
			return "", err
		}
		defer file.Close()
		digest := sha256.New()
		if _, err := io.Copy(digest, privateAccessBackupReader{ctx, file}); err != nil {
			return "", err
		}
		return hex.EncodeToString(digest.Sum(nil)), nil
	}
	binary, err := os.Executable()
	if err != nil {
		return "", err
	}
	return privateAccessFileDigest(ctx, binary)
}

func retirePrivateAccessSmokeWorkspace(ctx context.Context, root, dir string) error {
	ws, err := initializeWorkspace(ctx, root, workspaceInitOptions{offline: true})
	if err != nil {
		return err
	}
	defer ws.Close()
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		return err
	}
	if err := drainPrivateAccessSmokeProjection(ctx, ws.MaintainPrivateAccessProvenanceBatch, ws.MaintainPrivateAccessBatch); err != nil {
		return err
	}
	if err := ws.preparePrivateAccessScratch(ctx); err != nil {
		return err
	}
	if err := drainPrivateAccessSmokeProjection(ctx, ws.MaintainPrivateAccessBatch); err != nil {
		return err
	}
	if _, err := ws.db.ExecContext(ctx, `UPDATE ra_private_control SET mode='on' WHERE singleton=1`); err != nil {
		return err
	}
	if err := journalPrivateAccessSmokeFixture(ctx, ws.db, filepath.Join(dir, "pre-drop.sqlite")); err != nil {
		return err
	}
	for {
		result, err := continuePrivateAccessDrop(ctx, ws.db)
		if err != nil || result.Complete {
			return err
		}
	}
}

func drainPrivateAccessSmokeProjection(ctx context.Context, phases ...func(context.Context) (bool, error)) error {
	for _, step := range phases {
		for {
			done, err := step(ctx)
			if err != nil {
				return err
			}
			if done {
				break
			}
		}
	}
	return nil
}

// The disposable fixture uses the production inventory and drop steps. Its
// SQLite backup is matched to the same snapshot. There is no operator bundle
// involved because the fixture is created and removed inside this run.
func journalPrivateAccessSmokeFixture(ctx context.Context, db *sql.DB, snapshot string) error {
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, snapshot); err != nil {
		return err
	}
	payload, err := privateAccessFileDigest(ctx, snapshot)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	digest, err := verifyPrivateAccessBackupSnapshot(ctx, tx, snapshot)
	if err != nil {
		return err
	}
	var plan PrivateAccessDropPlan
	if err := plan.collectBytes(ctx, tx); err != nil {
		return err
	}
	if len(plan.LegacyObjects) == 0 {
		return errors.New("consumer smoke fixture has no legacy objects to remove")
	}
	var epoch int64
	if err := tx.QueryRowContext(ctx, `SELECT version FROM resource_access_epoch WHERE singleton=1`).Scan(&epoch); err != nil {
		return err
	}
	proof := PrivateAccessBackup{ID: "consumer-smoke-fixture", SHA256: payload, SnapshotSHA256: digest, bundlePath: snapshot}
	if err := startPrivateAccessDropTx(ctx, tx, proof, epoch, plan); err != nil {
		return err
	}
	return tx.Commit()
}

func openPrivateAccessSmokeWorkspace(ctx context.Context, root string) error {
	db, err := openPrivateAccessDropPlanDB(root)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		db.Close()
		return err
	}
	retired, err := verifyCompactionRetirement(ctx, tx)
	tx.Rollback()
	db.Close()
	if err != nil {
		return err
	}
	if !retired {
		return errors.New("consumer smoke fixture has no verified retirement fence")
	}
	ws, err := InitializeServingWorkspace(ctx, root)
	if err != nil {
		return err
	}
	defer ws.Close()
	return ws.Ping(ctx)
}
