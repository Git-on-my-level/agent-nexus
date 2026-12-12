package storage

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

func TestLegacyEvidenceSlotUpgrade(t *testing.T) {
	root := t.TempDir()
	db := mainHistoryDatabase(t, root, 174)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func(want int, q string) {
		t.Helper()
		var got int
		if err := db.QueryRow(q).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: got %d want %d: %v", q, got, want, err)
		}
	}
	exec(`INSERT INTO threads(id,updated_at,updated_by,body_json) VALUES('t','now','owner','{}')`)
	exec(`INSERT INTO boards(id,title,summary,thread_id,column_schema_json,created_at,created_by,updated_at,updated_by) VALUES('b','Board','','t','{}','now','owner','now','owner')`)
	exec(`INSERT INTO cards(id,board_id,title,summary,column_key,thread_id,created_at,created_by,updated_at,updated_by) VALUES('c','b','Card','','todo','t','now','owner','now','owner')`)
	exec(`INSERT INTO work_metadata(card_id,authority,metadata_json,updated_at,updated_by) VALUES('c','nexus','{"source_refs":[{"authority":"a","connection_id":"b","native_id":"n"}]}','now','owner')`)
	const a = `{"url":"https://example.org/a","title":"A"}`
	const b = `{"url":"https://example.org/a","title":"B"}`
	const c = `{"identifier":"ticket"}`
	observe := func(id, entries string) {
		exec(`INSERT INTO work_observations(id,card_id,idempotency_key,digest,observed_at,received_at,status,body_json) VALUES(?,'c',?,'digest','now','now','reported',?)`, id, id, `{"observed_at":"2026-01-01T00:00:00Z","evidence":[`+entries+`]}`)
		exec(`UPDATE work_metadata SET latest_observation_id=? WHERE card_id='c'`, id)
	}
	observe("old", a+","+b+","+a+","+c)
	count(5, `SELECT count(*) FROM work_evidence_records WHERE slot LIKE 'refs:%' OR slot LIKE 'obs:%'`)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	ws, err := InitializeWorkspace(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	db = ws.DB()
	check := func() {
		count(1, `SELECT count(*) FROM work_evidence_index WHERE lookup_key='a:n'`)
		count(3, `SELECT count(*) FROM work_evidence_index WHERE lookup_key='https://example.org/a'`)
		count(1, `SELECT count(*) FROM work_evidence_index WHERE lookup_key='ticket'`)
	}
	check()
	exec(`UPDATE work_metadata SET updated_at='later' WHERE card_id='c'`)
	count(0, `SELECT count(*) FROM work_evidence_records WHERE slot LIKE 'refs:%' OR slot LIKE 'obs:%'`)
	check()
	exec(`CREATE TABLE prior AS SELECT id,slot,evidence_json FROM work_evidence_records`)
	observe("reversed", c+","+a+","+b+","+a)
	count(5, `SELECT count(*) FROM work_evidence_records`)
	count(5, `SELECT count(*) FROM prior JOIN work_evidence_records USING(id,slot,evidence_json)`)
	check()
	observe("removed", c)
	count(0, `SELECT count(*) FROM work_evidence_index WHERE lookup_key='https://example.org/a'`)
	checkEvidencePlan(t, db)
}

func checkEvidencePlan(t *testing.T, db *sql.DB) {
	rows, err := db.Query(`EXPLAIN QUERY PLAN SELECT * FROM work_evidence_entries WHERE card_id=?`, "c")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(detail+" ", "SCAN m ") || strings.HasPrefix(detail+" ", "SCAN o ") {
			t.Errorf("workspace scan: %s", detail)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
