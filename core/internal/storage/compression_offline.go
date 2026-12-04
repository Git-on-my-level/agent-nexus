package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"

	"agent-nexus-core/internal/storagecodec"
)

type CompressionBytes struct {
	Class                       string
	PayloadBefore, PayloadAfter int64
	PageBefore, PageAfter       int64
}

type OfflineCompressionResult struct {
	Mode                          storagecodec.Mode
	Classes                       []CompressionBytes
	DatabaseBefore, DatabaseAfter int64
	AutoVacuum                    int
	VacuumedPages                 int64
}

func ReadStorageCompressionStatus(ctx context.Context, workspaceRoot string) ([]CompressionProgress, error) {
	path, err := filepath.Abs(NewLayout(workspaceRoot).DatabasePath)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", sqliteReadOnlyDSN(path))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return StorageCompressionStatus(ctx, db)
}

// CompressStorageOffline shares the serving worker's rewrites and takes the
// serving lease and an exclusive SQLite connection. It installs and records
// only the compression migration, after verifying the required access requests migration.
func CompressStorageOffline(ctx context.Context, workspaceRoot, blobRoot string, vacuum bool) (OfflineCompressionResult, error) {
	mode, err := storagecodec.RequestedMode()
	result := OfflineCompressionResult{Mode: mode}
	if err != nil || mode != storagecodec.On {
		return result, err
	}
	if !storagecodec.StorageCompressionPhase2 {
		result.Mode = storagecodec.ReadOnly
		return result, errors.New("offline storage packing ships in phase 2 and is disabled in this release")
	}
	layout := NewLayout(workspaceRoot)
	path, err := filepath.Abs(layout.DatabasePath)
	if err != nil {
		return result, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return result, err
	}
	result.DatabaseBefore = info.Size()
	if blobRoot == "" {
		blobRoot = layout.ArtifactContentDir
		if _, err := os.Stat(blobRoot); errors.Is(err, os.ErrNotExist) {
			blobRoot = layout.ArtifactsDir
		}
	}
	lease, err := acquireScopeProcessLock(filepath.Join(filepath.Dir(path), ".scope-serving.lock"))
	if err != nil {
		return result, err
	}
	defer lease.Close()
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rw&_txlock=immediate"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return result, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, statement := range []string{`PRAGMA busy_timeout=0`, `PRAGMA locking_mode=EXCLUSIVE`, `BEGIN EXCLUSIVE`, `COMMIT`} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return result, fmt.Errorf("stop core before offline storage compression: %w", err)
		}
	}
	if err := configureOfflineCompression(ctx, db); err != nil {
		return result, err
	}
	tables, err := activeCompressionTables(ctx, db)
	if err != nil {
		return result, err
	}
	result.Classes, err = compressionSizes(ctx, db, blobRoot, tables)
	if err != nil {
		return result, err
	}
	job, err := newCompressionJob(ctx, db, blobRoot, log.Printf)
	if err != nil {
		return result, err
	}
	defer job.close()
	for {
		done, err := job.step(ctx)
		if err != nil {
			return result, err
		}
		if done {
			break
		}
	}
	if err := db.QueryRowContext(ctx, "PRAGMA auto_vacuum").Scan(&result.AutoVacuum); err != nil {
		return result, err
	}
	if vacuum && result.AutoVacuum == 2 {
		result.VacuumedPages, err = drainOfflineFreelist(ctx, db)
		if err != nil {
			return result, err
		}
	}
	if err := verifyQuickCheck(ctx, db); err != nil {
		return result, err
	}
	after, err := compressionSizes(ctx, db, blobRoot, tables)
	if err != nil {
		return result, err
	}
	for i := range result.Classes {
		result.Classes[i].PayloadAfter = after[i].PayloadBefore
		result.Classes[i].PageAfter = after[i].PageBefore
	}
	if err := db.Close(); err != nil {
		return result, err
	}
	info, err = os.Stat(path)
	if err != nil {
		return result, err
	}
	result.DatabaseAfter = info.Size()
	return result, nil
}

func configureOfflineCompression(ctx context.Context, db *sql.DB) error {
	ledger := "schema_migrations"
	fenced, err := sqliteTableExists(ctx, db, "scope_schema_migrations")
	if err != nil {
		return err
	}
	if fenced {
		ledger = "scope_schema_migrations"
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return err
		}
		defer tx.Rollback()
		retired, err := verifyCompactionRetirement(ctx, tx)
		if err != nil {
			return err
		}
		if retired {
			var applied bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM scope_schema_migrations WHERE version=?)`,
				compressionVersion).Scan(&applied); err != nil {
				return err
			}
			if !applied {
				return fmt.Errorf("retired workspace is missing compression migration %d", compressionVersion)
			}
			return verifyStorageCompression(ctx, tx)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	var applied bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+ledger+" WHERE version=?)", accessRequestsMigration.Version).Scan(&applied); err != nil {
		return err
	}
	if !applied {
		return fmt.Errorf("workspace must have completed migration %d", accessRequestsMigration.Version)
	}
	if err := requirePre168RecoveryPin(ctx, db, false); err != nil {
		return err
	}
	return applyMigrationToLedger(ctx, db, storageCompressionMigration, ledger)
}

func drainOfflineFreelist(ctx context.Context, db *sql.DB) (int64, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var reclaimed, before, after int64
	if err := conn.QueryRowContext(ctx, "PRAGMA freelist_count").Scan(&before); err != nil {
		return 0, err
	}
	for before > 0 {
		if err := vacuumPages(ctx, conn, defaultIncrementalVacuumPages); err != nil {
			return reclaimed, err
		}
		if err := conn.QueryRowContext(ctx, "PRAGMA freelist_count").Scan(&after); err != nil {
			return reclaimed, err
		}
		if after >= before {
			return reclaimed, fmt.Errorf("incremental vacuum stopped with %d free pages", after)
		}
		reclaimed += before - after
		before = after
	}
	return reclaimed, nil
}

func compressionSizes(ctx context.Context, db *sql.DB, root string, tables []compressionTable) ([]CompressionBytes, error) {
	var sizes []CompressionBytes
	for _, table := range tables {
		size := CompressionBytes{Class: table.table}
		q := "SELECT coalesce(sum(length(CAST(" + table.payload + " AS BLOB))),0) FROM " + table.table
		if err := db.QueryRowContext(ctx, q).Scan(&size.PayloadBefore); err != nil {
			return nil, err
		}
		if err := db.QueryRowContext(ctx, `SELECT coalesce(sum(pgsize),0) FROM dbstat WHERE name=?`, table.table).Scan(&size.PageBefore); err != nil {
			return nil, err
		}
		sizes = append(sizes, size)
	}
	size := CompressionBytes{Class: blobCompressionClass}
	scan := &blobScan{root: filepath.Clean(root)}
	defer scan.close()
	for {
		scan.examined = 0
		path, done, err := scan.next(ctx)
		if err != nil && !(done && errors.Is(err, os.ErrNotExist)) {
			return nil, err
		}
		if done {
			return append(sizes, size), nil
		}
		if path != "" {
			info, err := os.Stat(path)
			if err != nil {
				return nil, err
			}
			size.PayloadBefore += info.Size()
		}
	}
}
