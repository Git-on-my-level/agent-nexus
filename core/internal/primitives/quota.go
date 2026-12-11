package primitives

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type Option func(*Store)

type WorkspaceQuota struct {
	// MaxBlobBytes is the historical env/JSON name. Enforcement now applies it
	// to blob bytes plus canonical content bytes when a database path is configured.
	MaxBlobBytes   int64 `json:"max_blob_bytes"`
	MaxArtifacts   int64 `json:"max_artifacts"`
	MaxDocuments   int64 `json:"max_documents"`
	MaxRevisions   int64 `json:"max_revisions"`
	MaxUploadBytes int64 `json:"max_upload_bytes"`
}

type QuotaViolation struct {
	Code      string
	Metric    string
	Limit     int64
	Current   int64
	Projected int64
}

func (q *QuotaViolation) Error() string {
	if q == nil {
		return "workspace quota violation"
	}
	switch q.Code {
	case "request_too_large":
		return fmt.Sprintf("request exceeds max upload size for %s", q.Metric)
	case "workspace_quota_exceeded":
		return fmt.Sprintf("workspace quota exceeded for %s", q.Metric)
	default:
		return "workspace quota violation"
	}
}

func WithWorkspaceQuota(quota WorkspaceQuota) Option {
	return func(store *Store) {
		store.quota = quota
	}
}

func WithDatabasePath(path string) Option {
	return func(store *Store) {
		store.dbPath = strings.TrimSpace(path)
	}
}

func (q WorkspaceQuota) enabled() bool {
	return q.MaxBlobBytes > 0 || q.MaxArtifacts > 0 || q.MaxDocuments > 0 || q.MaxRevisions > 0 || q.MaxUploadBytes > 0
}

type quotaWriteDelta struct {
	artifacts int64
	documents int64
	revisions int64
	dbBytes   int64
}

type workspaceUsage struct {
	blobBytes     int64
	blobObjects   int64
	dbBytes       int64
	contentBytes  int64
	artifacts     int64
	documents     int64
	revisions     int64
	docRevisions  int64
	cardRevisions int64
	events        int64
}

type WorkspaceUsageSummary struct {
	Usage       WorkspaceUsage `json:"usage"`
	Quota       WorkspaceQuota `json:"quota"`
	GeneratedAt string         `json:"generated_at"`
}

type WorkspaceUsageV1Summary struct {
	Usage       WorkspaceUsageV1 `json:"usage"`
	GeneratedAt string           `json:"generated_at"`
}

type WorkspaceUsage struct {
	BlobBytes         int64 `json:"blob_bytes"`
	BlobObjects       int64 `json:"blob_objects"`
	DatabaseBytes     int64 `json:"db_bytes"`
	StorageBytes      int64 `json:"storage_bytes"`
	Artifacts         int64 `json:"artifact_count"`
	Documents         int64 `json:"document_count"`
	Revisions         int64 `json:"revision_count"`
	DocumentRevisions int64 `json:"document_revision_count"`
	CardRevisions     int64 `json:"card_revision_count"`
	EventCount        int64 `json:"event_count"`
}

type WorkspaceUsageV1 struct {
	ArtifactCount int64   `json:"artifact_count"`
	ArtifactBytes int64   `json:"artifact_bytes"`
	DocumentCount int64   `json:"document_count"`
	BlobCount     int64   `json:"blob_count"`
	BlobBytes     int64   `json:"blob_bytes"`
	DatabaseBytes int64   `json:"db_bytes"`
	StorageBytes  int64   `json:"storage_bytes"`
	EventCount    int64   `json:"event_count"`
	AgentCount    int64   `json:"agent_count"`
	LastActiveAt  *string `json:"last_active_at,omitempty"`
}

var errNoWriteTransaction = errors.New("blob ledger bootstrap needs the write transaction")

// bootstrapBlobLedgerInTx rebuilds a missing blob ledger through the caller's
// write transaction: q itself, or the write transaction bound to ctx (where
// the nested call becomes a savepoint of it).
func (s *Store) bootstrapBlobLedgerInTx(ctx context.Context, q quotaReader) error {
	if tx, ok := q.(*accessTx); ok && !tx.ReadOnly() {
		_, err := s.rebuildBlobUsageLedgerTx(ctx, tx)
		return err
	}
	if s.db.InWriteTransaction(ctx) {
		return s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
			_, err := s.rebuildBlobUsageLedgerTx(ctx, tx)
			return err
		})
	}
	return errNoWriteTransaction
}

// checkWorkspaceWriteQuota is authoritative when q is the mutation's write
// transaction (or ctx is bound to one): BEGIN IMMEDIATE already excludes every
// other writer, so the ~40 counter rows it reads cannot change before commit.
// No process mutex is involved; SQLite's writer is the sole serializer.
func (s *Store) checkWorkspaceWriteQuota(ctx context.Context, q quotaReader, uploadBytes int64, delta quotaWriteDelta, blobPlan blobLedgerWritePlan) (result error) {
	// Enforce global limits, but report only the requesting reader's totals.
	// The rejection itself is an operational quota signal, not a record count.
	if _, scoped := accessScopeFrom(ctx); scoped {
		defer func() {
			violation, ok := result.(*QuotaViolation)
			if !ok || violation.Code != "workspace_quota_exceeded" {
				return
			}
			visible, err := s.currentWorkspaceUsage(ctx, violation.Metric == "storage_bytes")
			if err != nil {
				result = err
				return
			}
			growth := violation.Projected - violation.Current
			switch violation.Metric {
			case "artifact_count":
				violation.Current = visible.artifacts
			case "document_count":
				violation.Current = visible.documents
			case "revision_count":
				violation.Current = visible.revisions
			case "storage_bytes":
				violation.Current = visible.storageBytes()
				// Display deduplication only against visible artifacts. Canonical
				// dedup growth would reveal private-only content-hash existence.
				growth = delta.dbBytes
				if blobPlan.contentHash != "" {
					var known bool
					if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM artifacts WHERE content_hash=?)`, blobPlan.contentHash).Scan(&known); err != nil {
						result = err
						return
					}
					if !known {
						growth += uploadBytes
					}
				}
			}
			violation.Projected = violation.Current + growth
		}()
	}
	if s == nil || !s.quota.enabled() {
		return nil
	}

	if s.quota.MaxUploadBytes > 0 && uploadBytes > s.quota.MaxUploadBytes {
		return &QuotaViolation{
			Code:      "request_too_large",
			Metric:    "upload_bytes",
			Limit:     s.quota.MaxUploadBytes,
			Current:   0,
			Projected: uploadBytes,
		}
	}

	if q == nil {
		q = s.db
	}
	usage, ready, err := s.workspaceQuotaUsage(CanonicalMaintenanceContext(ctx), q)
	if err != nil {
		return err
	}

	if s.quota.MaxBlobBytes > 0 && ready.storage {
		growth, err := blobGrowthBytes(CanonicalMaintenanceContext(ctx), q, blobPlan)
		if err != nil {
			return err
		}
		projected := usage.storageBytes() + growth + delta.dbBytes
		if projected > s.quota.MaxBlobBytes {
			return &QuotaViolation{
				Code:      "workspace_quota_exceeded",
				Metric:    "storage_bytes",
				Limit:     s.quota.MaxBlobBytes,
				Current:   usage.storageBytes(),
				Projected: projected,
			}
		}
	}
	if s.quota.MaxArtifacts > 0 && ready.artifacts {
		projected := usage.artifacts + delta.artifacts
		if projected > s.quota.MaxArtifacts {
			return &QuotaViolation{
				Code:      "workspace_quota_exceeded",
				Metric:    "artifact_count",
				Limit:     s.quota.MaxArtifacts,
				Current:   usage.artifacts,
				Projected: projected,
			}
		}
	}
	if s.quota.MaxDocuments > 0 && ready.documents {
		projected := usage.documents + delta.documents
		if projected > s.quota.MaxDocuments {
			return &QuotaViolation{
				Code:      "workspace_quota_exceeded",
				Metric:    "document_count",
				Limit:     s.quota.MaxDocuments,
				Current:   usage.documents,
				Projected: projected,
			}
		}
	}
	if s.quota.MaxRevisions > 0 && ready.revisions {
		projected := usage.revisions + delta.revisions
		if projected > s.quota.MaxRevisions {
			return &QuotaViolation{
				Code:      "workspace_quota_exceeded",
				Metric:    "revision_count",
				Limit:     s.quota.MaxRevisions,
				Current:   usage.revisions,
				Projected: projected,
			}
		}
	}

	return nil
}

type quotaReadiness struct{ storage, artifacts, documents, revisions bool }

// The write path loads only enabled metrics, from transactional counters and
// the constant-size blob totals. A limit whose counters are still seeding is
// skipped (logged once per boot) rather than scanning the workspace.
func (s *Store) workspaceQuotaUsage(ctx context.Context, q quotaReader) (workspaceUsage, quotaReadiness, error) {
	var usage workspaceUsage
	ready := quotaReadiness{}
	if s.quota.MaxBlobBytes <= 0 && s.quota.MaxArtifacts <= 0 && s.quota.MaxDocuments <= 0 && s.quota.MaxRevisions <= 0 {
		return usage, ready, nil
	}
	counters, err := loadUsageCounters(ctx, q)
	if err != nil {
		return usage, ready, err
	}
	if s.quota.MaxBlobBytes > 0 {
		readTotals := func() error {
			return q.QueryRowContext(ctx, `SELECT blob_bytes FROM blob_usage_totals WHERE id=?`, blobUsageTotalsRowID).Scan(&usage.blobBytes)
		}
		err := readTotals()
		if errors.Is(err, sql.ErrNoRows) {
			// First quota-enforced write: bootstrap the ledger inside this
			// mutation's write transaction, so a rejected or failed mutation
			// leaves no partial state. Outside a write transaction (the early
			// pre-check) storage is left to the authoritative in-tx check.
			if err = s.bootstrapBlobLedgerInTx(ctx, q); err == nil {
				err = readTotals()
			}
		}
		if errors.Is(err, errNoWriteTransaction) {
			err = nil
		} else if err != nil {
			return usage, ready, fmt.Errorf("query blob usage totals: %w", err)
		} else {
			ready.storage = true
		}
		if ready.storage && strings.TrimSpace(s.dbPath) != "" {
			ready.storage = counters.contentReady()
			usage.contentBytes = counters.contentBytes
		}
	}
	var docRevisions, cardRevisions bool
	usage.artifacts, ready.artifacts = counters.count("artifacts")
	usage.documents, ready.documents = counters.count("documents")
	usage.docRevisions, docRevisions = counters.count("document_revisions")
	usage.cardRevisions, cardRevisions = counters.count("card_revisions")
	ready.revisions = docRevisions && cardRevisions
	usage.revisions = usage.docRevisions + usage.cardRevisions
	if (s.quota.MaxBlobBytes > 0 && !ready.storage) || (s.quota.MaxArtifacts > 0 && !ready.artifacts) ||
		(s.quota.MaxDocuments > 0 && !ready.documents) || (s.quota.MaxRevisions > 0 && !ready.revisions) {
		s.logQuotaDegraded()
	}
	return usage, ready, nil
}

func (s *Store) currentWorkspaceUsage(ctx context.Context, includeBlobBytes bool) (workspaceUsage, error) {
	if s == nil || s.db == nil {
		return workspaceUsage{}, fmt.Errorf("primitives store database is not initialized")
	}

	if !isAccessScoped(ctx) {
		// Canonical totals come from transactional counters once seeded.
		if usage, ok, err := s.counterWorkspaceUsage(ctx, includeBlobBytes); err != nil || ok {
			return usage, err
		}
	}
	usage := workspaceUsage{}
	if includeBlobBytes {
		blobUsage, err := s.loadBlobUsageTotals(ctx)
		if err != nil {
			return workspaceUsage{}, fmt.Errorf("measure blob usage: %w", err)
		}
		usage.blobBytes = blobUsage.Bytes
		usage.blobObjects = blobUsage.Objects
	}
	dbBytes, err := s.databaseUsageBytes()
	if err != nil {
		return workspaceUsage{}, fmt.Errorf("measure database usage: %w", err)
	}
	usage.dbBytes = dbBytes
	if includeBlobBytes {
		usage.contentBytes, err = s.visibleContentUsageBytes(ctx)
		if err != nil {
			return workspaceUsage{}, fmt.Errorf("measure content usage: %w", err)
		}
	}

	if usage.artifacts, err = countTableRows(ctx, s.db, "artifacts"); err != nil {
		return workspaceUsage{}, err
	}
	if usage.documents, err = countTableRows(ctx, s.db, "documents"); err != nil {
		return workspaceUsage{}, err
	}
	if usage.docRevisions, err = countTableRows(ctx, s.db, "document_revisions"); err != nil {
		return workspaceUsage{}, err
	}
	if usage.cardRevisions, err = countTableRows(ctx, s.db, "card_revisions"); err != nil {
		return workspaceUsage{}, err
	}
	if usage.events, err = countTableRows(ctx, s.db, "events"); err != nil {
		return workspaceUsage{}, err
	}
	usage.revisions = usage.docRevisions + usage.cardRevisions

	return usage, nil
}

func (u workspaceUsage) storageBytes() int64 {
	return u.blobBytes + u.contentBytes
}

func (s *Store) GetWorkspaceUsageSummary(ctx context.Context) (WorkspaceUsageSummary, error) {
	if s == nil || s.db == nil {
		return WorkspaceUsageSummary{}, fmt.Errorf("primitives store database is not initialized")
	}
	usage, err := s.currentWorkspaceUsage(ctx, true)
	if err != nil {
		return WorkspaceUsageSummary{}, err
	}
	return WorkspaceUsageSummary{
		Usage: WorkspaceUsage{
			BlobBytes:         usage.blobBytes,
			BlobObjects:       usage.blobObjects,
			DatabaseBytes:     usage.dbBytes,
			StorageBytes:      usage.storageBytes(),
			Artifacts:         usage.artifacts,
			Documents:         usage.documents,
			Revisions:         usage.revisions,
			DocumentRevisions: usage.docRevisions,
			CardRevisions:     usage.cardRevisions,
			EventCount:        usage.events,
		},
		Quota:       s.quota,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}, nil
}

// GetMaintenanceWorkspaceUsageSummary reads canonical metrics for the background
// heartbeat from transactional counters: a fixed number of reads, never a
// workspace scan. While counters are seeding it reports ErrUsageSeeding.
func (s *Store) GetMaintenanceWorkspaceUsageSummary(ctx context.Context) (WorkspaceUsageSummary, error) {
	if s == nil || s.db == nil {
		return WorkspaceUsageSummary{}, fmt.Errorf("primitives store database is not initialized")
	}
	var usage workspaceUsage
	var err error
	if isAccessScoped(ctx) {
		usage, err = s.currentWorkspaceUsage(ctx, true)
	} else {
		var ok bool
		usage, ok, err = s.counterWorkspaceUsage(ctx, true)
		if err == nil && !ok {
			err = ErrUsageSeeding
		}
	}
	if err != nil {
		return WorkspaceUsageSummary{}, err
	}
	return WorkspaceUsageSummary{
		Usage: WorkspaceUsage{
			BlobBytes:         usage.blobBytes,
			BlobObjects:       usage.blobObjects,
			DatabaseBytes:     usage.dbBytes,
			StorageBytes:      usage.storageBytes(),
			Artifacts:         usage.artifacts,
			Documents:         usage.documents,
			Revisions:         usage.revisions,
			DocumentRevisions: usage.docRevisions,
			CardRevisions:     usage.cardRevisions,
			EventCount:        usage.events,
		},
		Quota:       s.quota,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}, nil
}

func (s *Store) GetWorkspaceUsageV1Summary(ctx context.Context) (WorkspaceUsageV1Summary, error) {
	if s == nil || s.db == nil {
		return WorkspaceUsageV1Summary{}, fmt.Errorf("primitives store database is not initialized")
	}

	usage, err := s.currentWorkspaceUsage(ctx, true)
	if err != nil {
		return WorkspaceUsageV1Summary{}, err
	}

	artifactBytes, err := sumArtifactBytes(ctx, s.db)
	if err != nil {
		return WorkspaceUsageV1Summary{}, err
	}
	eventCount, err := countTableRows(ctx, s.db, "events")
	if err != nil {
		return WorkspaceUsageV1Summary{}, err
	}
	agentCount, err := countActiveAgents(ctx, s.db)
	if err != nil {
		return WorkspaceUsageV1Summary{}, err
	}
	lastActiveAt, err := loadLastWorkspaceActivityAt(ctx, s.db)
	if err != nil {
		return WorkspaceUsageV1Summary{}, err
	}

	return WorkspaceUsageV1Summary{
		Usage: WorkspaceUsageV1{
			ArtifactCount: usage.artifacts,
			ArtifactBytes: artifactBytes,
			DocumentCount: usage.documents,
			BlobCount:     usage.blobObjects,
			BlobBytes:     usage.blobBytes,
			DatabaseBytes: usage.dbBytes,
			StorageBytes:  usage.storageBytes(),
			EventCount:    eventCount,
			AgentCount:    agentCount,
			LastActiveAt:  lastActiveAt,
		},
		GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}, nil
}

func countTableRows(ctx context.Context, db *accessDB, table string) (int64, error) {
	var count int64
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil {
		return 0, fmt.Errorf("count %s rows: %w", table, err)
	}
	return count, nil
}

func countActiveAgents(ctx context.Context, db *accessDB) (int64, error) {
	var count int64
	if err := db.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		 FROM agents
		 WHERE revoked_at IS NULL`,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf("count active agents: %w", err)
	}
	return count, nil
}

func sumArtifactBytes(ctx context.Context, db *accessDB) (int64, error) {
	var bytes int64
	if err := db.QueryRowContext(
		ctx,
		`SELECT COALESCE(SUM(COALESCE(l.size_bytes, 0)), 0)
		 FROM artifacts a
		 LEFT JOIN blob_usage_ledger l ON l.content_hash = a.content_hash`,
	).Scan(&bytes); err != nil {
		return 0, fmt.Errorf("sum artifact bytes: %w", err)
	}
	return bytes, nil
}

func loadLastWorkspaceActivityAt(ctx context.Context, db *accessDB) (*string, error) {
	var lastActive sql.NullString
	if err := db.QueryRowContext(
		ctx,
		`SELECT MAX(ts)
		 FROM (
		   SELECT MAX(created_at) AS ts FROM events
		   UNION ALL SELECT MAX(created_at) AS ts FROM artifacts
		   UNION ALL SELECT MAX(updated_at) AS ts FROM documents
		 )`,
	).Scan(&lastActive); err != nil {
		return nil, fmt.Errorf("load last workspace activity: %w", err)
	}
	if !lastActive.Valid {
		return nil, nil
	}
	value := strings.TrimSpace(lastActive.String)
	if value == "" {
		return nil, nil
	}
	return &value, nil
}

func (s *Store) databaseUsageBytes() (int64, error) {
	dbPath := strings.TrimSpace(s.dbPath)
	if dbPath == "" {
		return 0, nil
	}
	var total int64
	for _, path := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		info, err := os.Stat(path)
		if err == nil {
			if !info.IsDir() {
				total += info.Size()
			}
			continue
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		return 0, err
	}
	return total, nil
}
