package storage_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storage"
)

var pmLeftoverObjects = []string{
	"pm_records", "resource_access_pm_refs", "pm_archive_receipts",
	"pm_workspace_card_positions", "pm_workspace_ask_positions", "pm_workspace_event_positions",
	"pm_card_event_positions", "pm_card_ask_positions", "pm_card_alias_positions",
	"pm_card_decision_positions", "pm_reader_decision_positions",
	"access_pm_records_insert", "access_pm_ref_insert", "idx_cards_pm_attention",
}

func assertNoPMLeftovers(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, name := range pmLeftoverObjects {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_schema WHERE name=?`, name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("PM leftover %s still present", name)
		}
	}
	var edges int
	if err := db.QueryRow(`SELECT COUNT(*) FROM resource_access_edges WHERE source_kind='pm'`).Scan(&edges); err != nil || edges != 0 {
		t.Fatalf("PM access edges=%d err=%v", edges, err)
	}
	// The private-owner index on canonical threads is not PM product state.
	var index int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_schema WHERE type='index' AND name='idx_access_private_threads'`).Scan(&index); err != nil || index != 1 {
		t.Fatalf("idx_access_private_threads=%d err=%v", index, err)
	}
}

func TestDropPMLeftoversFreshWorkspace(t *testing.T) {
	t.Parallel()
	ws, err := storage.InitializeWorkspace(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	assertMigrationApplied(t, ws.DB(), 168)
	assertNoPMLeftovers(t, ws.DB())
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(ws.Layout().DatabasePath), "pm-archive", "pm-records-v168-*"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("fresh workspace must not create pm_records archive, got %v err=%v", matches, err)
	}
}

func TestDropPMLeftoversUpgradeKeepsPrivateOwnerDenial(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	ws, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	s := primitives.NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	private, err := s.CreateWork(ctx, "owner", "", map[string]any{"title": "private"})
	if err != nil {
		t.Fatal(err)
	}
	thread := private["thread_id"].(string)
	if _, err = s.PatchThread(ctx, "owner", thread, map[string]any{"pm_actor_id": "owner"}, nil); err != nil {
		t.Fatal(err)
	}
	// Reconstruct an upgraded workspace that still carries the PM leftovers.
	for _, q := range []string{
		`CREATE TABLE pm_records(kind TEXT NOT NULL,id TEXT NOT NULL,workspace_id TEXT NOT NULL,actor_id TEXT NOT NULL,parent_id TEXT NOT NULL DEFAULT '',revision INTEGER NOT NULL,body BLOB NOT NULL,PRIMARY KEY(kind,id))`,
		`CREATE TABLE resource_access_pm_refs(kind TEXT NOT NULL,id TEXT NOT NULL,target_ref TEXT NOT NULL COLLATE NOCASE,PRIMARY KEY(kind,id,target_ref))`,
		`CREATE TABLE IF NOT EXISTS pm_archive_receipts(workspace_id TEXT PRIMARY KEY,archive_path TEXT NOT NULL,sha256 TEXT NOT NULL,size_bytes INTEGER NOT NULL,recipients_fingerprint TEXT NOT NULL,schema_version INTEGER NOT NULL,created_at TEXT NOT NULL)`,
		`CREATE TRIGGER access_pm_ref_insert AFTER INSERT ON resource_access_pm_refs BEGIN INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('pm',NEW.id,NEW.target_ref) ON CONFLICT DO NOTHING; END`,
		`CREATE VIEW IF NOT EXISTS pm_card_event_positions AS SELECT id,thread_id,ts FROM events`,
		`CREATE VIEW IF NOT EXISTS pm_card_ask_positions AS SELECT ask_id,card_id,open FROM ask_subjects`,
		`CREATE VIEW IF NOT EXISTS pm_card_alias_positions AS SELECT resource_type,alias_handle,resource_id FROM resource_handle_aliases`,
		`CREATE VIEW pm_workspace_card_positions AS SELECT id,updated_at FROM cards`,
		`CREATE VIEW pm_workspace_ask_positions AS SELECT id,trigger_at FROM derived_inbox_items`,
		`CREATE VIEW pm_workspace_event_positions AS SELECT id,ts FROM events`,
		`CREATE VIEW pm_card_decision_positions AS SELECT kind,id FROM pm_records`,
		`CREATE VIEW pm_reader_decision_positions AS SELECT kind,actor_id,id FROM pm_records`,
		`INSERT INTO pm_records VALUES('decision','decision-1','ws_main','owner','',1,'{"work_ref":"card:x"}')`,
		`INSERT INTO resource_access_pm_refs VALUES('decision','decision-1','thread:` + thread + `')`,
		`DELETE FROM schema_migrations WHERE version=168`,
	} {
		if _, err = ws.DB().Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var edges int
	if err = ws.DB().QueryRow(`SELECT COUNT(*) FROM resource_access_edges WHERE source_kind='pm'`).Scan(&edges); err != nil || edges != 1 {
		t.Fatalf("fixture PM edges=%d err=%v", edges, err)
	}
	if err = ws.Close(); err != nil {
		t.Fatal(err)
	}
	ws, err = storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	assertMigrationApplied(t, ws.DB(), 168)
	assertNoPMLeftovers(t, ws.DB())
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(ws.Layout().DatabasePath), "pm-archive", "pm-records-v168-*.jsonl"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected archived pm_records file, got matches=%v err=%v", matches, err)
	}
	rawArchive, err := os.ReadFile(matches[0])
	if err != nil || !strings.Contains(string(rawArchive), "decision-1") {
		t.Fatalf("archived pm_records missing decision-1: %q err=%v", string(rawArchive), err)
	}
	for actor, want := range map[string]int{"owner": 1, "stranger": 0} {
		var count int
		scope := primitives.WithRequestAccessScope(ctx, primitives.AccessScope{ActorID: actor})
		if err = resourceaccess.NewDB(ws.DB()).QueryRowContext(scope, `SELECT COUNT(*) FROM threads WHERE id=?`, thread).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != want {
			t.Fatalf("private thread visible to %s: count=%d want=%d", actor, count, want)
		}
	}
}
