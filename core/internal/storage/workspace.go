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
	"sync"
	"time"

	"agent-nexus-core/internal/requesttiming"
	"agent-nexus-core/internal/storagecodec"
	_ "modernc.org/sqlite"
)

type Layout struct {
	RootDir            string
	DatabasePath       string
	ArtifactsDir       string
	ArtifactContentDir string
	LogsDir            string
	TmpDir             string
}

type Workspace struct {
	layout                    Layout
	db                        *sql.DB
	processLock               *scopeProcessLease
	closeOnce                 sync.Once
	askSubjectsBatch          adaptiveMaintenanceBatch
	inboxLifecycleBatch       adaptiveMaintenanceBatch
	compactAccessBatch        adaptiveMaintenanceBatch
	privateAccessScanBatch    adaptiveMaintenanceBatch
	privateAccessHistoryBatch adaptiveMaintenanceBatch
	privateAccessHistoryKeys  privateAccessProvenanceCache
	walWatchdog               *walWatchdog
	closeErr                  error
}

func NewLayout(root string) Layout {
	cleanRoot := filepath.Clean(root)
	artifactsDir := filepath.Join(cleanRoot, "artifacts")

	return Layout{
		RootDir:            cleanRoot,
		DatabasePath:       filepath.Join(cleanRoot, "state.sqlite"),
		ArtifactsDir:       artifactsDir,
		ArtifactContentDir: filepath.Join(artifactsDir, "content"),
		LogsDir:            filepath.Join(cleanRoot, "logs"),
		TmpDir:             filepath.Join(cleanRoot, "tmp"),
	}
}

// InitializeServingWorkspace is the core startup entry point. When Phase 2
// storage compression is enabled, an established workspace must carry a
// verified pre-phase2 recovery pin before any pending migration applies.
func InitializeServingWorkspace(ctx context.Context, workspaceRoot string) (*Workspace, error) {
	return initializeWorkspace(ctx, workspaceRoot, true)
}

// InitializeWorkspace opens a workspace for tools, fixtures and tests without
// the serving recovery-pin gate.
func InitializeWorkspace(ctx context.Context, workspaceRoot string) (*Workspace, error) {
	return initializeWorkspace(ctx, workspaceRoot, false)
}

func initializeWorkspace(ctx context.Context, workspaceRoot string, requireRecoveryPin bool) (*Workspace, error) {
	if _, err := storagecodec.Environment(); err != nil {
		return nil, err
	}
	maintenanceConfig, err := loadSQLiteMaintenanceConfig()
	if err != nil {
		return nil, err
	}
	layout := NewLayout(workspaceRoot)
	if err := requesttiming.StartupStep(ctx, "prepare_layout", func() error { return ensureLayout(layout) }); err != nil {
		return nil, err
	}
	processLock := &scopeProcessLease{refs: 1}
	if requireRecoveryPin {
		processLock.health = newWALPublisher(layout.LogsDir, maintenanceConfig.interval)
	}
	succeeded := false
	defer func() {
		if !succeeded {
			_ = processLock.release(true)
		}
	}()

	databasePath, err := filepath.Abs(layout.DatabasePath)
	if err != nil {
		return nil, fmt.Errorf("resolve sqlite database path: %w", err)
	}

	endTemplate := requesttiming.StartupPhase(ctx, "database_template")
	fresh, err := initializeWorkspaceDatabase(ctx, databasePath)
	endTemplate()
	if err != nil {
		return nil, err
	}
	if fresh {
		if err := requesttiming.StartupStep(ctx, "publish_template", func() error { return publishFreshWorkspaceTemplate(databasePath) }); err != nil {
			return nil, err
		}
	}
	endOpen := requesttiming.StartupPhase(ctx, "open_database")
	db, err := openScopeDatabase(sqliteDSNWithJournalLimit(databasePath, maintenanceConfig.journalSizeLimit), processLock)
	endOpen()
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	applyWorkspacePoolLimits(db, maintenanceConfig)

	if err := requesttiming.StartupStep(ctx, "ping_recovery", func() error { return db.PingContext(ctx) }); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite database: %w", err)
	}
	if err := requesttiming.StartupStep(ctx, "scope_lease", func() error { return enableExpandedScopeLease(ctx, db, processLock, layout.RootDir) }); err != nil {
		_ = db.Close()
		return nil, err
	}

	if err := requesttiming.StartupStep(ctx, "compact_lease", func() error { return enableCompactAccessLease(ctx, db, processLock, layout.RootDir) }); err != nil {
		_ = db.Close()
		return nil, err
	}
	if requireRecoveryPin {
		if err := requesttiming.StartupStep(ctx, "recovery_pin", func() error { return enforcePrePhase2RecoveryPin(ctx, db, storageCompressionPhase2Gate()) }); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if err := requesttiming.StartupStep(ctx, "access_retirement", func() error { return requireServablePrivateAccessRetirement(ctx, db) }); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := requesttiming.StartupStep(ctx, "migrations", func() error { return applyWorkspaceMigrations(ctx, db) }); err != nil {
		_ = db.Close()
		return nil, err
	}
	// A's expand-only migration may have added the scope state table during
	// this open. Require exclusive serving ownership before returning it.
	if err := requesttiming.StartupStep(ctx, "scope_lease_after_migration", func() error { return enableExpandedScopeLease(ctx, db, processLock, layout.RootDir) }); err != nil {
		_ = db.Close()
		return nil, err
	}

	if err := requesttiming.StartupStep(ctx, "inbox_lifecycle", func() error { return reconcileInboxLifecyclePreview(ctx, db) }); err != nil {
		_ = db.Close()
		return nil, err
	}

	w := &Workspace{layout: layout, db: db, processLock: processLock}
	// Boot-time DDL, not a numbered migration: no-op when every billed column
	// set already matches its counter, and it never scans a large table.
	if err := requesttiming.StartupStep(ctx, "usage_counters", func() error { return w.InitializeUsageTracking(ctx) }); err != nil {
		_ = db.Close()
		return nil, err
	}
	if fresh {
		if err := requesttiming.StartupStep(ctx, "usage_seed_fresh", func() error { return w.seedFreshUsageCounters(ctx) }); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if err := requesttiming.StartupStep(ctx, "watcher_indexes", func() error { return ensureWatcherHealthIndexes(ctx, db) }); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := requesttiming.StartupStep(ctx, "compact_metadata", func() error { return w.initializeCompactAccessMetadata(ctx) }); err != nil {
		_ = db.Close()
		return nil, err
	}
	if processLock.health != nil {
		processLock.health.publish(-1, unknownCheckpoint(), 0)
	}
	w.startWALWatchdog(maintenanceConfig, databasePath)
	succeeded = true
	return w, nil
}

func ensureLayout(layout Layout) error {
	dirs := []string{
		layout.RootDir,
		layout.ArtifactsDir,
		layout.ArtifactContentDir,
		layout.LogsDir,
		layout.TmpDir,
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create workspace directory %q: %w", dir, err)
		}
	}

	return nil
}

func (w *Workspace) Layout() Layout {
	return w.layout
}

func (w *Workspace) DB() *sql.DB {
	return w.db
}

func (w *Workspace) Ping(ctx context.Context) error {
	if w == nil || w.db == nil {
		return errors.New("workspace database is not initialized")
	}
	return w.db.PingContext(ctx)
}

func (w *Workspace) Close() error { return w.close(nil) }

// CloseServing truncates the WAL and then closes the database. The caller must
// already have stopped every in-process user so the truncate is the last use.
// A busy or failed checkpoint is returned. An external handle can still block it.
func (w *Workspace) CloseServing(ctx context.Context) error { return w.close(ctx) }

func (w *Workspace) close(ctx context.Context) error {
	if w == nil || w.db == nil {
		return nil
	}
	w.closeOnce.Do(func() {
		if w.walWatchdog != nil {
			w.walWatchdog.cancel()
			<-w.walWatchdog.done
		}
		if ctx != nil {
			checkpointCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			err := w.finalCheckpoint(checkpointCtx)
			cancel()
			if err != nil {
				log.Printf("shutdown checkpoint incomplete: %v", err)
				w.closeErr = err
			}
		}
		w.closeErr = errors.Join(w.closeErr, w.db.Close())
		if w.processLock != nil {
			w.closeErr = errors.Join(w.closeErr, w.processLock.release(true))
		}
	})
	return w.closeErr
}

func sqliteDSN(databasePath string) string {
	return sqliteDSNWithJournalLimit(databasePath, defaultJournalSizeLimit)
}

func sqliteDSNWithJournalLimit(databasePath string, journalSizeLimit int64) string {
	dsn := &url.URL{
		Scheme: "file",
		Path:   databasePath,
	}
	query := dsn.Query()
	// Dev and multi-writer paths (projection maintenance + API) can contend on SQLite;
	// a longer busy wait reduces spurious "database is locked" under bursty local traffic.
	query.Add("_pragma", "busy_timeout(20000)")
	query.Add("_pragma", "journal_mode(WAL)")
	query.Add("_pragma", fmt.Sprintf("journal_size_limit(%d)", journalSizeLimit))
	// Write transactions use immediate locking. Read-only callers explicitly set
	// sql.TxOptions.ReadOnly to use a deferred snapshot instead. A deferred write
	// transaction that reads first fails
	// SQLITE_BUSY outright when it upgrades to a write -- busy_timeout does not
	// cover a lock upgrade, because retrying it could deadlock. BEGIN IMMEDIATE
	// takes the write lock up front, where busy_timeout does apply, so
	// concurrent writers queue instead of erroring with "database is locked".
	query.Set("_txlock", "immediate")
	dsn.RawQuery = query.Encode()
	return dsn.String()
}

func (w *Workspace) finalCheckpoint(ctx context.Context) error {
	conn, err := w.db.Conn(ctx)
	if err != nil {
		return err
	}
	deadline, _ := ctx.Deadline()
	e := sqliteWALCheckpointExecutor{conn: conn, truncateBusyTimeout: max(0, min(time.Until(deadline), time.Second))}
	defer e.Close(ctx)
	result, err := e.TruncateCheckpoint(ctx)
	if err == nil && result.busy != 0 {
		return fmt.Errorf("checkpoint busy: %d of %d frames checkpointed", result.checkpointedFrames, result.logFrames)
	}
	return err
}
