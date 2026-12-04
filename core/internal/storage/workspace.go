package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"

	"agent-nexus-core/internal/resourceaccess"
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
	offline                   bool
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

type workspaceInitOptions struct {
	offline            bool
	requireRecoveryPin bool
}

// InitializeServingWorkspace is the core startup entry point. Existing
// workspaces must have a verified rollback point before installing Phase 2.
func InitializeServingWorkspace(ctx context.Context, workspaceRoot string) (*Workspace, error) {
	return initializeWorkspace(ctx, workspaceRoot, workspaceInitOptions{requireRecoveryPin: true})
}

// InitializeWorkspace initializes disposable fixtures and migration tests.
func InitializeWorkspace(ctx context.Context, workspaceRoot string) (*Workspace, error) {
	return initializeWorkspace(ctx, workspaceRoot, workspaceInitOptions{})
}

func initializeWorkspace(ctx context.Context, workspaceRoot string, options workspaceInitOptions) (*Workspace, error) {
	if _, err := storagecodec.Environment(); err != nil {
		return nil, err
	}
	maintenanceConfig, err := loadSQLiteMaintenanceConfig()
	if err != nil {
		return nil, err
	}
	if options.offline {
		maintenanceConfig.enabled = false
		maintenanceConfig.maxOpenConns = 1
		maintenanceConfig.maxIdleConns = 1
		maintenanceConfig.connMaxLifetime = 0
		maintenanceConfig.connMaxIdleTime = 0
	}
	layout := NewLayout(workspaceRoot)
	if err := ensureLayout(layout); err != nil {
		return nil, err
	}
	processLock := &scopeProcessLease{refs: 1}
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

	if err := initializeWorkspaceDatabase(ctx, databasePath); err != nil {
		return nil, err
	}
	if resourceaccess.PrivateAccessReleaseAEnabled() {
		if err := processLock.activate(filepath.Join(filepath.Dir(databasePath), ".scope-serving.lock")); err != nil {
			return nil, err
		}
	}
	db, err := openScopeDatabase(sqliteDSNWithJournalLimit(databasePath, maintenanceConfig.journalSizeLimit), processLock)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	applyWorkspacePoolLimits(db, maintenanceConfig)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite database: %w", err)
	}
	if err := enableExpandedScopeLease(ctx, db, processLock, layout.RootDir); err != nil {
		_ = db.Close()
		return nil, err
	}

	if err := enableCompactAccessLease(ctx, db, processLock, layout.RootDir); err != nil {
		_ = db.Close()
		return nil, err
	}
	if options.requireRecoveryPin && storagecodec.StorageCompressionPhase2 {
		if err := requirePre168RecoveryPin(ctx, db, true); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if err := applyWorkspaceMigrations(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	// A's expand-only migration may have added the scope state table during
	// this open. Require exclusive serving ownership before returning it.
	if err := enableExpandedScopeLease(ctx, db, processLock, layout.RootDir); err != nil {
		_ = db.Close()
		return nil, err
	}

	if err := reconcileInboxLifecyclePreview(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := ensureCanonicalRevisionRouting(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}

	w := &Workspace{layout: layout, db: db, processLock: processLock, offline: options.offline}
	if err := w.initializeCompactAccessMetadata(ctx); err != nil {
		_ = db.Close()
		return nil, err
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

func (w *Workspace) Close() error {
	if w == nil || w.db == nil {
		return nil
	}
	w.closeOnce.Do(func() {
		if w.walWatchdog != nil {
			w.walWatchdog.cancel()
			<-w.walWatchdog.done
		}
		w.closeErr = w.db.Close()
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
