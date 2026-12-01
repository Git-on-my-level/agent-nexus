package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
)

func TestLongProseAccessAtomsStayCompact(t *testing.T) {
	ctx := context.Background()
	w, err := InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	db := w.DB()
	unit := "A long prose note with a reference to card:demo. "
	prose := strings.Repeat(unit, 1000)
	if len(prose) < 49000 {
		t.Fatalf("fixture prose is %d bytes", len(prose))
	}
	payload, err := json.Marshal(map[string]string{"text": prose})
	if err != nil {
		t.Fatal(err)
	}
	const messages = 400
	for i := 0; i < messages; i++ {
		if _, err = db.ExecContext(ctx, `INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES(?,'message_posted','2026-01-01T00:00:00Z','actor','[]',?)`, fmt.Sprintf("msg-%03d", i), string(payload)); err != nil {
			t.Fatalf("insert message %d: %v", i, err)
		}
	}
	legacy := prose + " See document:two words."
	legacyPayload, err := json.Marshal(map[string]string{"text": legacy})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES('msg-legacy','message_posted','2026-01-01T00:00:00Z','actor','[]',?)`, string(legacyPayload)); err != nil {
		t.Fatal(err)
	}

	var longInline, bodies, maxRef int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_edges WHERE length(CAST(target_ref AS BLOB))>? AND ref_external=0`, resourceaccess.LongAtomBytes).Scan(&longInline); err != nil || longInline != 0 {
		t.Fatalf("inline long atoms=%d err=%v", longInline, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT coalesce(max(length(CAST(target_ref AS BLOB))),0) FROM resource_access_edges`).Scan(&maxRef); err != nil {
		t.Fatal(err)
	}
	if maxRef > resourceaccess.LongAtomBytes {
		t.Fatalf("edge target is still long: %d bytes", maxRef)
	}
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_atom_bodies`).Scan(&bodies); err != nil {
		t.Fatal(err)
	}
	// Two atoms for the repeated note (raw text and prose candidate) plus two
	// for the one legacy variant. Identical messages share those bodies.
	if bodies < 2 || bodies > 6 {
		t.Fatalf("shared bodies=%d", bodies)
	}
	var edgeBytes, eventBytes int64
	if err = db.QueryRowContext(ctx, `SELECT coalesce(sum(pgsize),0) FROM dbstat WHERE name IN ('resource_access_edges','sqlite_autoindex_resource_access_edges_1','resource_access_atom_bodies','idx_access_edges_external_ref')`).Scan(&edgeBytes); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `SELECT coalesce(sum(pgsize),0) FROM dbstat WHERE name='events'`).Scan(&eventBytes); err != nil {
		t.Fatal(err)
	}
	if eventBytes < 8<<20 {
		t.Fatalf("events fixture is only %d bytes", eventBytes)
	}
	// The pre-fix ledger copied each long atom into the table and its unique
	// index (and, historically, the target index): about 6x the event bytes.
	// Shared bodies plus short sentinels stay well under the event text.
	if edgeBytes*4 > eventBytes {
		t.Fatalf("access atoms %d bytes for %d event bytes", edgeBytes, eventBytes)
	}
	// The scalar atom is trimmed; the prose candidate keeps the original bytes.
	trimmed := strings.TrimSpace(prose)
	var exact int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_compact_edges WHERE target_key=unhex(anx_resource_atom_key(CAST(? AS BLOB)))`, trimmed).Scan(&exact); err != nil || exact != messages {
		t.Fatalf("exact prose keys=%d err=%v", exact, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_compact_edges WHERE target_key=unhex(anx_resource_atom_key(CAST(? AS BLOB)))`, "$anx-ref-text$"+prose).Scan(&exact); err != nil || exact != messages {
		t.Fatalf("prose candidate keys=%d err=%v", exact, err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resource_access_identities(origin,origin_id,kind,resource_id,ref,bucket) VALUES('cards','demo','card','demo','demo','card:'||anx_resource_mention_bucket(CAST('demo' AS BLOB)))`); err != nil {
		t.Fatal(err)
	}
	var mentions int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_mentions m JOIN resource_access_identities i ON i.identity_id=m.identity_id WHERE i.ref='demo' AND m.source_kind='event'`).Scan(&mentions); err != nil || mentions < messages {
		t.Fatalf("late card:demo mentions=%d err=%v", mentions, err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resource_access_identities(origin,origin_id,kind,resource_id,ref,bucket) VALUES('documents','words','document','words','two words','document:'||anx_resource_mention_bucket(CAST('two words' AS BLOB))),('documents','wordsx','document','wordsx','two wordsX','document:'||anx_resource_mention_bucket(CAST('two wordsX' AS BLOB)))`); err != nil {
		t.Fatal(err)
	}
	var legacyMentions, extensionMentions int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_mentions m JOIN resource_access_identities i ON i.identity_id=m.identity_id WHERE i.ref='two words'`).Scan(&legacyMentions); err != nil || legacyMentions != 1 {
		t.Fatalf("legacy id mentions=%d err=%v", legacyMentions, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_mentions m JOIN resource_access_identities i ON i.identity_id=m.identity_id WHERE i.ref='two wordsX'`).Scan(&extensionMentions); err != nil || extensionMentions != 0 {
		t.Fatalf("identifier extension mentions=%d err=%v", extensionMentions, err)
	}

	if _, err = db.ExecContext(ctx, `DELETE FROM events WHERE id='msg-000'`); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_atom_bodies WHERE atom_key=unhex(?) AND `+resourceaccess.AtomBodySQL("body", "atom_key")+`=CAST(? AS BLOB)`, resourceaccess.AtomKey(trimmed), trimmed).Scan(&bodies); err != nil || bodies != 1 {
		t.Fatalf("shared body dropped with one event: %d %v", bodies, err)
	}
	if _, err = db.ExecContext(ctx, `DELETE FROM events`); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_atom_bodies`).Scan(&bodies); err != nil || bodies != 0 {
		t.Fatalf("unreferenced bodies=%d err=%v", bodies, err)
	}
}

func TestLongProseAtomsExternalizeOnUpgrade(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db := mainHistoryDatabase(t, root, 154)
	t.Cleanup(func() { db.Close() })
	prose := strings.Repeat("See document:legacy id. ", 40)
	if len(prose) <= resourceaccess.LongAtomBytes {
		t.Fatalf("upgrade fixture is short: %d", len(prose))
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('event','old',?)`, prose); err != nil {
		t.Fatal(err)
	}
	var before string
	if err := db.QueryRowContext(ctx, `SELECT lower(hex(c.target_key)) FROM resource_access_compact_edges c JOIN resource_access_edges e ON e.rowid=c.edge_id WHERE e.source_id='old'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations {
		if m.Version <= 154 {
			continue
		}
		if err := applyMigration(ctx, db, m); err != nil {
			t.Fatalf("upgrade %d: %v", m.Version, err)
		}
	}
	var external int
	var ref, body, after string
	if err := db.QueryRowContext(ctx, `SELECT ref_external, target_ref FROM resource_access_edges WHERE source_id='old'`).Scan(&external, &ref); err != nil {
		t.Fatal(err)
	}
	if external != 1 || !strings.HasPrefix(ref, resourceaccess.AtomBodyPrefix) || len(ref) != resourceaccess.AtomBodyRefLen() {
		t.Fatalf("stored ref external=%d ref=%q", external, ref)
	}
	if err := db.QueryRowContext(ctx, `SELECT CAST(body AS TEXT) FROM resource_access_atom_bodies WHERE atom_key=unhex(substr(?,?))`, ref, len(resourceaccess.AtomBodyPrefix)+1).Scan(&body); err != nil || body != prose {
		t.Fatalf("body %q err=%v", body, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT lower(hex(c.target_key)) FROM resource_access_compact_edges c JOIN resource_access_edges e ON e.rowid=c.edge_id WHERE e.source_id='old'`).Scan(&after); err != nil || after != before {
		t.Fatalf("compact key %s -> %s (%v)", before, after, err)
	}
}

func TestLongAtomSentinelCollisionFailsClosed(t *testing.T) {
	ctx := context.Background()
	w, err := InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	db := w.DB()
	prose := strings.Repeat("card:private-note ", 40)
	var sentinel string
	if err = db.QueryRowContext(ctx, `SELECT ?||anx_resource_atom_key(CAST(? AS BLOB))`, resourceaccess.AtomBodyPrefix, prose).Scan(&sentinel); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('event','same',?)`, sentinel); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('event','same',?)`, prose); err == nil || !strings.Contains(err.Error(), "access atom sentinel collided") {
		t.Fatalf("collision err=%v", err)
	}
	var external int
	var ref string
	if err = db.QueryRowContext(ctx, `SELECT ref_external, target_ref FROM resource_access_edges WHERE source_id='same'`).Scan(&external, &ref); err != nil {
		t.Fatal(err)
	}
	if external != 0 || ref != sentinel {
		t.Fatalf("lookalike changed: external=%d ref=%q", external, ref)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('event','other',?)`, prose); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('event','other',?)`, prose); err != nil {
		t.Fatal(err)
	}
	var copied int
	if _, err = db.ExecContext(ctx, `INSERT INTO resource_access_edges(source_kind,source_id,target_ref) SELECT 'event','copy',target_ref FROM resource_access_edges WHERE source_id='other'`); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `SELECT ref_external FROM resource_access_edges WHERE source_id='copy'`).Scan(&copied); err != nil || copied != 1 {
		t.Fatalf("copied sentinel external=%d err=%v", copied, err)
	}
	var n int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_edges WHERE source_id='other'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("duplicate long atom rows=%d err=%v", n, err)
	}
}
