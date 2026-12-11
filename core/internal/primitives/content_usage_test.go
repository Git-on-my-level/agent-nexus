package primitives

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/contentusage"
	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storage"
	"agent-nexus-core/internal/testsql"
)

func usageTestStore(t *testing.T, quota WorkspaceQuota) (*storage.Workspace, *Store) {
	t.Helper()
	ws, err := initializeTestWorkspace(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	return ws, NewStore(ws.DB(), blob.NewFilesystemBackend(ws.Layout().ArtifactContentDir), ws.Layout().ArtifactContentDir,
		WithDatabasePath(ws.Layout().DatabasePath), WithWorkspaceQuota(quota))
}

// requireCountersExact proves every accounted table's base + delta matches a scan.
func requireCountersExact(t *testing.T, s *Store) {
	t.Helper()
	ctx := context.Background()
	counters, err := loadUsageCounters(ctx, s.db)
	if err != nil {
		t.Fatal(err)
	}
	if len(counters.unseeded) != 0 {
		t.Fatalf("unseeded counters: %v", counters.unseeded)
	}
	var total int64
	for _, table := range contentusage.Tables() {
		bytes, rows, ok, err := contentusage.Measure(ctx, s.streamDB, table)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			continue
		}
		total += bytes
		if got, _ := counters.count(table); got != rows {
			t.Fatalf("%s rows: counter=%d scan=%d", table, got, rows)
		}
	}
	scanned, err := s.measureDatabaseContentUsageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if counters.contentBytes != total || total != scanned {
		t.Fatalf("content bytes: counters=%d per-table=%d scan=%d", counters.contentBytes, total, scanned)
	}
}

func TestStorageQuotaExcludesDerivedData(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws, base := usageTestStore(t, WorkspaceQuota{})
	initial, err := base.GetWorkspaceUsageSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	limit := initial.Usage.StorageBytes + 64*1024
	// Several MiB of rebuildable authorization data, plus a secondary index.
	tx, err := ws.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := 0; i < 256; i++ {
		_, err = tx.ExecContext(ctx, `INSERT INTO resource_access_external_edges(source_kind,source_id,target_key) VALUES('event',?,?)`, strings.Repeat("x", 8192)+fmt.Sprint(i), fmt.Sprintf("%064x", i))
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	s := NewStore(ws.DB(), blob.NewFilesystemBackend(ws.Layout().ArtifactContentDir), ws.Layout().ArtifactContentDir,
		WithDatabasePath(ws.Layout().DatabasePath), WithWorkspaceQuota(WorkspaceQuota{MaxBlobBytes: limit}))
	summary, err := s.GetWorkspaceUsageSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Usage.StorageBytes != initial.Usage.StorageBytes {
		t.Fatalf("derived data charged: before=%d after=%d", initial.Usage.StorageBytes, summary.Usage.StorageBytes)
	}
	if summary.Usage.DatabaseBytes <= limit {
		t.Fatalf("fixture must exceed physical cap: %#v", summary)
	}
	if _, err = s.AppendEvent(ctx, "actor", map[string]any{"type": "message_posted", "refs": []string{}, "payload": map[string]any{"text": "still writable"}}); err != nil {
		t.Fatalf("small write with large derived tables: %v", err)
	}
	_, err = s.AppendEvent(ctx, "actor", map[string]any{"type": "message_posted", "refs": []string{}, "payload": map[string]any{"text": strings.Repeat("user content", int(limit))}})
	var violation *QuotaViolation
	if !errors.As(err, &violation) || violation.Metric != "storage_bytes" {
		t.Fatalf("large canonical content must still hit quota: %v", err)
	}
	requireCountersExact(t, s)
}

func TestUsageCountersMatchScansAcrossMutations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	_, s := usageTestStore(t, WorkspaceQuota{})
	requireCountersExact(t, s)
	metadata := `{"topic_ref_field":"related_refs","note":"` + strings.Repeat("relation content", 1024) + `"}`
	if _, err := s.streamDB.ExecContext(ctx, `INSERT INTO ref_edges(id,source_type,source_id,target_type,target_id,edge_type,created_at,metadata_json) VALUES('quota-edge','topic','source','thread','target','related_to','2026-10-07',?)`, metadata); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertAgentWakeup(ctx, AgentWakeup{WakeupID: "quota-wake", TargetActorID: "agent", FailureReason: strings.Repeat("durable failure reason", 1024)}); err != nil {
		t.Fatal(err)
	}
	thread, err := s.CreateThread(ctx, "owner", map[string]any{"title": "counted", "summary": strings.Repeat("summary", 512)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.AppendEvent(ctx, "owner", map[string]any{"type": "message_posted", "thread_id": thread.Thread["id"], "refs": []string{"thread:" + anyStringValue(thread.Thread["id"])}, "payload": map[string]any{"text": "event"}}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateArtifact(ctx, "owner", map[string]any{"kind": "doc", "refs": []string{}}, "artifact body", "text/plain"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.streamDB.ExecContext(ctx, `DELETE FROM ref_edges WHERE id='quota-edge'`); err != nil {
		t.Fatal(err)
	}
	requireCountersExact(t, s)
}

func TestQuotaCheckReadsBoundedCountersAndKeepsReaderScope(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	counted, counter := testsql.Open("file:" + ws.Layout().DatabasePath)
	defer counted.Close()
	s := NewStore(counted, blob.NewFilesystemBackend(ws.Layout().ArtifactContentDir), ws.Layout().ArtifactContentDir, WithDatabasePath(ws.Layout().DatabasePath))
	before, err := s.counterContentBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateThread(ctx, "owner", map[string]any{"title": "private content", "pm_actor_id": "owner", "summary": strings.Repeat("secret", 1024)}); err != nil {
		t.Fatal(err)
	}
	after, err := s.counterContentBytes(ctx)
	if err != nil || after < before+6*1024 {
		t.Fatalf("counter missed canonical write: %d -> %d %v", before, after, err)
	}
	s.quota = WorkspaceQuota{MaxBlobBytes: 1 << 30, MaxArtifacts: 100, MaxDocuments: 100, MaxRevisions: 100}
	if err = s.ensureBlobUsageLedgerInitialized(ctx); err != nil {
		t.Fatal(err)
	}
	err = s.db.WriteTransaction(ctx, func(ctx context.Context, tx *resourceaccess.Tx) error {
		counter.Reset()
		if err := s.checkWorkspaceWriteQuota(ctx, tx, 0, quotaWriteDelta{dbBytes: 512, artifacts: 1}, blobLedgerWritePlan{}); err != nil {
			return err
		}
		if n := counter.Count(); n > 2 {
			t.Errorf("in-transaction quota check performed %d reads; want counters + blob totals", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	visible, err := s.visibleContentUsageBytes(WithAccessScope(ctx, AccessScope{ActorID: "stranger"}))
	if err != nil {
		t.Fatal(err)
	}
	if visible >= after {
		t.Fatalf("private content leaked to reader totals: visible=%d canonical=%d", visible, after)
	}
}

func (s *Store) counterContentBytes(ctx context.Context) (int64, error) {
	c, err := loadUsageCounters(ctx, s.db)
	if err == nil && !c.contentReady() {
		err = ErrUsageSeeding
	}
	return c.contentBytes, err
}

func TestMaintenanceUsageReadsCountersWithoutRescans(t *testing.T) {
	ctx := context.Background()
	w, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	db, counter := testsql.Open("file:" + w.Layout().DatabasePath)
	defer db.Close()
	s := NewStore(db, blob.NewFilesystemBackend(w.Layout().ArtifactContentDir), w.Layout().ArtifactContentDir, WithDatabasePath(w.Layout().DatabasePath))
	if _, err = s.GetMaintenanceWorkspaceUsageSummary(ctx); err != nil {
		t.Fatal(err)
	}
	counter.Reset()
	before, err := s.GetMaintenanceWorkspaceUsageSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Counters, the blob-totals presence probe and the totals row: constant.
	if n := counter.Count(); n > 3 {
		t.Fatalf("heartbeat usage performed %d reads; expected a fixed counter/blob-total read set", n)
	}
	if _, err = s.AppendEvent(ctx, "owner", map[string]any{"type": "message_posted", "refs": []string{}, "payload": map[string]any{"text": "new canonical content"}}); err != nil {
		t.Fatal(err)
	}
	after, err := s.GetMaintenanceWorkspaceUsageSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after.Usage.EventCount != before.Usage.EventCount+1 || after.Usage.StorageBytes <= before.Usage.StorageBytes {
		t.Fatalf("usage did not follow the write: before=%+v after=%+v", before.Usage, after.Usage)
	}
	if _, err = s.CreateThread(ctx, "owner", map[string]any{"title": "private", "pm_actor_id": "owner", "summary": strings.Repeat("private", 1024)}); err != nil {
		t.Fatal(err)
	}
	canonical, err := s.GetMaintenanceWorkspaceUsageSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	visible, err := s.GetMaintenanceWorkspaceUsageSummary(WithAccessScope(ctx, AccessScope{ActorID: "stranger"}))
	if err != nil {
		t.Fatal(err)
	}
	if visible.Usage.StorageBytes >= canonical.Usage.StorageBytes {
		t.Fatal("canonical counters escaped reader scope")
	}
}

// Unseeded counters degrade only counter-backed limits, and only until the
// online seed completes; the request-size limit never degrades.
func TestQuotaDegradesWhileSeedingAndEnforcesAfterSeed(t *testing.T) {
	ctx := context.Background()
	ws, s := usageTestStore(t, WorkspaceQuota{})
	if _, err := s.AppendEvent(ctx, "owner", map[string]any{"type": "message_posted", "refs": []string{}, "payload": map[string]any{"text": strings.Repeat("existing ", 2048)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.streamDB.ExecContext(ctx, `UPDATE workspace_usage_counters SET base_bytes=NULL,base_rows=NULL WHERE table_name='events'`); err != nil {
		t.Fatal(err)
	}
	s.quota = WorkspaceQuota{MaxBlobBytes: 1024, MaxUploadBytes: 64}
	if _, err := s.GetMaintenanceWorkspaceUsageSummary(ctx); !errors.Is(err, ErrUsageSeeding) {
		t.Fatalf("heartbeat during seeding: %v", err)
	}
	if _, err := s.AppendEvent(ctx, "owner", map[string]any{"type": "message_posted", "refs": []string{}, "payload": map[string]any{"text": "accepted while seeding"}}); err != nil {
		t.Fatalf("storage limit enforced from an unseeded counter: %v", err)
	}
	var violation *QuotaViolation
	if err := s.checkWorkspaceWriteQuota(ctx, nil, 65, quotaWriteDelta{}, blobLedgerWritePlan{}); !errors.As(err, &violation) || violation.Code != "request_too_large" {
		t.Fatalf("upload limit must stay enforced while seeding: %v", err)
	}
	seedCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ws.RunUsageSeeding(seedCtx)
	requireCountersExact(t, s)
	if _, err := s.AppendEvent(ctx, "owner", map[string]any{"type": "message_posted", "refs": []string{}, "payload": map[string]any{"text": "rejected after seeding"}}); !errors.As(err, &violation) || violation.Metric != "storage_bytes" {
		t.Fatalf("storage limit not enforced after seeding: %v", err)
	}
	if _, err := s.GetMaintenanceWorkspaceUsageSummary(ctx); err != nil {
		t.Fatal(err)
	}
}

// The SQLite writer is the only serializer: concurrent creates never overshoot
// an exact count limit, and the Store holds no quota mutex.
func TestQuotaEnforcedInsideWriteTransactionUnderConcurrency(t *testing.T) {
	ctx := context.Background()
	_, s := usageTestStore(t, WorkspaceQuota{})
	counters, err := loadUsageCounters(ctx, s.db)
	if err != nil {
		t.Fatal(err)
	}
	existing, _ := counters.count("artifacts")
	const limit = 5
	s.quota = WorkspaceQuota{MaxArtifacts: existing + limit}
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted, rejected := 0, 0
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := s.CreateArtifact(ctx, "owner", map[string]any{"kind": "doc", "refs": []string{}}, fmt.Sprintf("artifact %d", i), "text/plain")
			mu.Lock()
			defer mu.Unlock()
			var violation *QuotaViolation
			switch {
			case err == nil:
				accepted++
			case errors.As(err, &violation) && violation.Metric == "artifact_count":
				rejected++
			default:
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	var stored int64
	if err := s.streamDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM artifacts`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if accepted != limit || rejected != 24-limit || stored != existing+limit {
		t.Fatalf("accepted=%d rejected=%d stored=%d (existing %d, limit %d)", accepted, rejected, stored, existing, limit)
	}
	requireCountersExact(t, s)
	storeType := reflect.TypeOf(Store{})
	for i := 0; i < storeType.NumField(); i++ {
		f := storeType.Field(i)
		if f.Type == reflect.TypeOf(sync.Mutex{}) && (strings.Contains(strings.ToLower(f.Name), "quota") || strings.Contains(strings.ToLower(f.Name), "usage")) {
			t.Fatalf("Store reintroduced a usage/quota mutex: %s", f.Name)
		}
	}
}

// A replayed mutation keeps its exact delta: the in-transaction check sees the
// nested writes of the same request, not a stale pre-transaction sample.
func TestQuotaCheckSeesOwnTransactionWrites(t *testing.T) {
	ctx := context.Background()
	_, s := usageTestStore(t, WorkspaceQuota{})
	counters, err := loadUsageCounters(ctx, s.db)
	if err != nil {
		t.Fatal(err)
	}
	existing, _ := counters.count("artifacts")
	s.quota = WorkspaceQuota{MaxArtifacts: existing + 1}
	_, err = s.ExecuteWithReplay(ctx, "test.quota", "owner", "key-1", "hash", 201, func(ctx context.Context) (map[string]any, error) {
		if _, err := s.CreateArtifact(ctx, "owner", map[string]any{"kind": "doc", "refs": []string{}}, "first", "text/plain"); err != nil {
			return nil, err
		}
		return s.CreateArtifact(ctx, "owner", map[string]any{"kind": "doc", "refs": []string{}}, "second", "text/plain")
	})
	var violation *QuotaViolation
	if !errors.As(err, &violation) || violation.Metric != "artifact_count" {
		t.Fatalf("second nested create must see the first: %v", err)
	}
	var stored int64
	if err := s.streamDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM artifacts`).Scan(&stored); err != nil || stored != existing {
		t.Fatalf("rejected replay left %d artifacts (want %d): %v", stored, existing, err)
	}
}
