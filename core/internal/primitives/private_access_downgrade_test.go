package primitives

import (
	"context"
	"os"
	"os/exec"
	"testing"

	"agent-nexus-core/internal/storage"
)

func TestPrivateAccessDowngradeDeletesAndPurges(t *testing.T) {
	binary := os.Getenv("ANX_PRIVATE_ACCESS_DOWNGRADE_BINARY")
	if binary == "" {
		t.Skip("set ANX_PRIVATE_ACCESS_DOWNGRADE_BINARY to the compiled pre-Release A test driver")
	}
	ctx := context.Background()
	root := t.TempDir()
	ws, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	tx, err := ws.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE scope_format_state(singleton INTEGER PRIMARY KEY CHECK(singleton=1),format INTEGER NOT NULL CHECK(format=1),ledger_digest TEXT NOT NULL,reader TEXT NOT NULL CHECK(reader='legacy'))`); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := ws.InstallScopeFormatFence(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessExec(t, ws, `
INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('rollback-private','rollback-private','now','owner','{"pm_actor_id":"owner"}');
INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) VALUES('agent','agent','owner','now','now','{}');
INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES('host','host','Test','test','test','[]','now');
INSERT INTO series_adapters(name,description,agent_id,host_id,expected_interval,created_at) VALUES('adapter','Test','agent','host',60,'now');
INSERT INTO series_definitions(name,adapter,unit,kind) VALUES('retention','adapter','count','state');
INSERT INTO series_labels(series,labels) VALUES('retention','{}');
INSERT INTO series_points(series,labels,ts,state,received_day) VALUES('retention','{}',1,'thread:rollback-private',0)`)
	store := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	doc, _, err := store.CreateDocument(ctx, "owner", map[string]any{"title": "Rollback document"},
		"thread:rollback-private", "text", []string{"thread:rollback-private"})
	if err != nil {
		t.Fatal(err)
	}
	docID := doc["id"].(string)
	if _, _, err := store.TrashDocument(ctx, "owner", docID, "rollback fixture"); err != nil {
		t.Fatal(err)
	}
	artifact, err := store.CreateArtifact(ctx, "owner", map[string]any{"kind": "note", "refs": []string{"thread:rollback-private"}},
		"rollback artifact", "text")
	if err != nil {
		t.Fatal(err)
	}
	artifactID := artifact["id"].(string)
	if _, err := store.TrashArtifact(ctx, "owner", artifactID, "rollback fixture"); err != nil {
		t.Fatal(err)
	}

	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessDrain(t, ws)
	privateAccessExec(t, ws, `UPDATE ra_private_control SET mode='on'`)
	var digest string
	if err := ws.DB().QueryRow(`SELECT ledger_digest FROM scope_format_state`).Scan(&digest); err != nil {
		t.Fatal(err)
	}
	if err := ws.Close(); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.CommandContext(ctx, binary, root, docID, artifactID).CombinedOutput(); err != nil {
		t.Fatalf("pre-release retention and purge failed: %v\n%s", err, output)
	}

	upgraded, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	if err := upgraded.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	var after string
	if err := upgraded.DB().QueryRow(`SELECT ledger_digest FROM scope_format_state`).Scan(&after); err != nil || after != digest {
		t.Fatalf("authority ledger changed: %q -> %q: %v", digest, after, err)
	}
	var mode string
	if err := upgraded.DB().QueryRow(`SELECT mode FROM ra_private_control`).Scan(&mode); err != nil || mode != "on" {
		t.Fatalf("downgrade changed the saved mode: %q: %v", mode, err)
	}
	for _, table := range []string{"series_points", "series_daily", "series_live_daily", "documents", "document_revisions", "artifacts"} {
		var count int
		if err := upgraded.DB().QueryRow(`SELECT count(*) FROM ` + table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("downgrade left %d rows in %s: %v", count, table, err)
		}
	}
	var retained bool
	if err := upgraded.DB().QueryRow(`SELECT EXISTS(SELECT 1 FROM ra_private_provenance_atoms
WHERE source_kind='series' AND stored_ref='thread:rollback-private')`).Scan(&retained); err != nil || !retained {
		t.Fatalf("downgrade lost the historical series atom: %t, %v", retained, err)
	}
	privateAccessDrain(t, upgraded)
	assertPrivateAccessLabels(t, upgraded)
}
