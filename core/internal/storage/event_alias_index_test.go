package storage

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

const aliasFixtureTime = "2026-10-05T10:00:00Z"

func TestAdmissionRebuildPreservesEventAliasAccess(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db := mainHistoryDatabase(t, root, eventAliasIndexVersion)
	defer db.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, q, args...)
		scopeMust(t, err)
	}
	exec(`INSERT INTO resource_access_tombstones(kind,id,ref,owner) VALUES('document','private-ticket','private-ticket','owner')`)
	exec(`INSERT INTO events(id,type,ts,actor_id) VALUES
		('grouped-first','message_posted',?,'owner'),('grouped-second','message_posted',?,'owner'),('public-event','message_posted',?,'owner')`,
		aliasFixtureTime, aliasFixtureTime, aliasFixtureTime)
	// The two members reach the denied root only through the shared alias.
	exec(`INSERT INTO ` + eventAliasAttach + ` VALUES
		('grouped-first','shared-group','{"aliases":["private-ticket","public-ticket"]}'),
		('grouped-second','shared-group','{"aliases":["private-ticket","public-ticket"]}')`)

	check := func() {
		t.Helper()
		var aliases string
		scopeMust(t, db.QueryRowContext(ctx, `SELECT COALESCE(group_concat(target_ref ORDER BY target_ref),'')
			FROM resource_access_edges WHERE source_kind=? AND source_id='shared-group'`, eventAliasKind).Scan(&aliases))
		if aliases != "private-ticket,public-ticket" {
			t.Fatalf("shared group edges = %q, want private-ticket,public-ticket", aliases)
		}
		var links string
		scopeMust(t, db.QueryRowContext(ctx, `SELECT COALESCE(group_concat(json_array(origin_id,via_id,parent_kind,parent_id,child_kind,child_id,ledger) ORDER BY child_id),'')
			FROM resource_access_admission_links WHERE origin='event_alias'`).Scan(&links))
		want := `["grouped-first",0,"` + eventAliasKind + `","shared-group","event","grouped-first",0],` +
			`["grouped-second",0,"` + eventAliasKind + `","shared-group","event","grouped-second",0]`
		if links != want {
			t.Fatalf("event_alias links = %s, want %s", links, want)
		}
		store := primitives.NewTestStore(db, root)
		refs := []string{"event:grouped-first", "event:grouped-second", "event:public-event"}
		for _, actor := range []string{"owner", "stranger"} {
			scope := primitives.AccessScope{ActorID: actor}
			page, err := store.GetEventsByRefs(primitives.WithAccessScope(ctx, scope), refs)
			scopeMust(t, err)
			point, closeRead, err := store.BeginOverviewRead(primitives.WithInventoryAdmission(primitives.WithRequestAccessScope(ctx, scope)))
			scopeMust(t, err)
			for _, id := range []string{"grouped-first", "grouped-second", "public-event"} {
				want := actor == "owner" || id == "public-event"
				if got := store.CanAccessResource(point, "event", id); got != want {
					t.Errorf("%s point access to %s = %t, want %t", actor, id, got, want)
				}
				if got := page["event:"+id] != nil; got != want {
					t.Errorf("%s batch access to %s = %t, want %t", actor, id, got, want)
				}
			}
			closeRead()
		}
	}
	check()
	exec(`DELETE FROM schema_migrations WHERE version=116`)
	scopeMust(t, applyMigrations(ctx, db))
	scopeMust(t, applyMigrations(ctx, db)) // Verify the rebuilt schema on the next open.
	check()

	exec(`DELETE FROM resource_access_edges WHERE source_kind=? AND target_ref='private-ticket'`, eventAliasKind)
	if err := applyMigrations(ctx, db); err == nil || !strings.Contains(err.Error(), "recorded migration 164: event alias group edges missing") {
		t.Fatalf("migration verification with one missing group edge: %v", err)
	}
	exec(`DELETE FROM resource_access_edges WHERE source_kind=?`, eventAliasKind)
	exec(`DELETE FROM schema_migrations WHERE version=?`, eventAliasIndexVersion)
	scopeMust(t, applyMigrations(ctx, db))
	check()

	exec(`DELETE FROM schema_migrations WHERE version=57`)
	scopeMust(t, applyMigrations(ctx, db)) // The earlier repair clears all raw edges.
	scopeMust(t, applyMigrations(ctx, db))
	check()
}

func TestEventAliasMigrationVerifySchema(t *testing.T) {
	ctx := context.Background()
	db := mainHistoryDatabase(t, t.TempDir(), eventAliasIndexVersion)
	defer db.Close()
	for _, object := range []struct{ kind, name string }{
		{"TABLE", eventAliasGroup},
		{"TABLE", eventAliasMember},
		{"VIEW", eventAliasAttach},
		{"TRIGGER", "access_event_alias_attach_insert"},
		{"TRIGGER", "access_events_insert"},
	} {
		t.Run(object.name, func(t *testing.T) {
			tx, err := db.BeginTx(ctx, nil)
			scopeMust(t, err)
			defer tx.Rollback()
			_, err = tx.ExecContext(ctx, "DROP "+object.kind+" "+object.name)
			scopeMust(t, err)
			if err := verifyEventAliasIndex(ctx, tx); err == nil || !strings.Contains(err.Error(), object.name) {
				t.Fatalf("migration verification after dropping %s: %v", object.name, err)
			}
		})
	}
}

func TestEventAliasMigrationReplay(t *testing.T) {
	ctx := context.Background()
	db := mainHistoryDatabase(t, t.TempDir(), eventAliasIndexVersion-1)
	defer db.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, q, args...)
		scopeMust(t, err)
	}
	exec(`INSERT INTO events(id,type,ts,actor_id) VALUES('historical-event','message_posted',?,'owner')`, aliasFixtureTime)
	scopeMust(t, applyMigrations(ctx, db))
	definition := `{"aliases":["historical-ticket"]}`
	exec(`INSERT INTO `+eventAliasAttach+` VALUES('historical-event','group',?)`, definition)
	exec(`UPDATE ` + eventAliasState + ` SET after_id='historical-event' WHERE singleton=1`)
	exec(`INSERT INTO events(id,type,ts,actor_id) VALUES('later-event','message_posted',?,'owner')`, aliasFixtureTime)

	replay := func() {
		t.Helper()
		exec(`DELETE FROM schema_migrations WHERE version=?`, eventAliasIndexVersion)
		scopeMust(t, applyMigrations(ctx, db))
		var got string
		scopeMust(t, db.QueryRowContext(ctx, `SELECT definition FROM `+eventAliasAttach+
			` WHERE event_id='historical-event' AND group_id='group'`).Scan(&got))
		if got != definition {
			t.Fatalf("replay changed group definition to %q", got)
		}
	}
	replay()
	var after sql.NullString
	var upper string
	scopeMust(t, db.QueryRowContext(ctx, `SELECT after_id,upper_id FROM `+eventAliasState+` WHERE singleton=1`).Scan(&after, &upper))
	if !after.Valid || after.String != "historical-event" || upper != "historical-event" {
		t.Fatalf("active backfill after=%v upper=%q, want both historical-event", after, upper)
	}

	done, visited, err := RebuildEventAliasBatch(ctx, db)
	scopeMust(t, err)
	if !done || visited != 0 {
		t.Fatalf("backfill done=%t visited=%d, want true and 0", done, visited)
	}
	replay()
	scopeMust(t, db.QueryRowContext(ctx, `SELECT after_id,upper_id FROM `+eventAliasState+` WHERE singleton=1`).Scan(&after, &upper))
	if after.Valid || upper != "later-event" {
		t.Fatalf("recreated backfill after=%v upper=%q, want NULL and later-event", after, upper)
	}
}

func TestMigration164PreservesEventAliasAccess(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db := mainHistoryDatabase(t, root, eventAliasIndexVersion-1)
	defer func() { _ = db.Close() }()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, q, args...)
		scopeMust(t, err)
	}
	card := func(id, owner string, entries []map[string]any) {
		t.Helper()
		exec(`INSERT INTO threads(id,updated_at,updated_by,body_json) VALUES(?,?,?,json_object('pm_actor_id',?))`, id+"-thread", aliasFixtureTime, "owner", owner)
		exec(`INSERT INTO cards(id,title,summary,column_key,thread_id,created_at,created_by,updated_at,updated_by)
			VALUES(?,'Evidence','','ready',?,?,'owner',?,'owner')`, id, id+"-thread", aliasFixtureTime, aliasFixtureTime)
		exec(`INSERT INTO work_metadata(card_id,authority,metadata_json,updated_at,updated_by)
			VALUES(?,'nexus',json_object('source_refs',json(?)),?,'owner')`, id, aliasFixtureJSON(t, entries), aliasFixtureTime)
	}
	entry := func(id string, aliases ...string) map[string]any {
		return map[string]any{"authority": "tracker", "connection_id": "connection", "native_id": id,
			"identifier": "tracker:" + id, "url": "https://tracker.example/items/" + id, "aliases": aliases}
	}
	public := entry("public-item", "space/project#10", "PROJECT-10", "project-10-alt", "key-10", "tenth-ticket",
		"tracker:projects/10", "legacy-10", "unrelated-duplicate")
	public["identifier_aliases"] = []string{"org/project#10", "tracker:10", "item-10", "track-10", "project/tenth"}
	public["note"] = "UNRELATED-DUPLICATE"
	collision := entry("public-collision", "shared-ticket", "private-native", "collision-alt", "other-spelling")
	late := entry("public-late", "future-document", "future-label", "late-alt")
	tomb := entry("public-tomb", "purged-id", "purged-id-alt", "old-ticket")
	danger := entry("public-danger", "card:private-card", "thread:private-card-thread",
		"See doc:private note for more", "https://anx.example/cards/private-card", "anx://card/private-card")
	wrong := entry("wrong-tuple", "PROJECT-10", "project-10-alt")
	card("public-card", "", []map[string]any{public})
	card("collision-publisher", "", []map[string]any{collision})
	card("late-publisher", "", []map[string]any{late})
	card("tomb-publisher", "", []map[string]any{tomb})
	card("danger-publisher", "", []map[string]any{danger})
	card("another-public", "", []map[string]any{entry("public-publisher", "shared-ticket")})
	card("private-card", "owner", []map[string]any{entry("private-native", "shared-ticket")})
	card("second-private", "other-owner", []map[string]any{entry("second-item", "shared-ticket")})
	exec(`INSERT INTO resource_access_tombstones(kind,id,ref,owner) VALUES('document','purged-id','purged-id','owner')`)
	doc := func(id, thread, title string) {
		t.Helper()
		exec(`INSERT INTO documents(id,thread_id,title,head_revision_id,head_revision_number,created_at,created_by,updated_at,updated_by)
			VALUES(?,?,?,'head',1,?,'owner',?,'owner')`, id, thread, title, aliasFixtureTime, aliasFixtureTime)
	}
	doc("private note", "private-card-thread", "Private note")
	exec(`INSERT INTO threads(id,updated_at,updated_by,body_json) VALUES('dependent-thread',?,'owner','{}')`, aliasFixtureTime)
	doc("dependent-doc", "dependent-thread", "event:history-collision")
	doc("plain-doc", "public-card-thread", "Public document")

	insertEvent := func(id, publisher, key, kind string, item map[string]any) {
		t.Helper()
		body := map[string]any{"card_id": publisher}
		entries := []map[string]any{item}
		switch key {
		case "patch":
			body["patch"] = map[string]any{"source_refs": entries}
			body = map[string]any{"summary": "Work annotations updated", "payload": body}
		case "root":
			body["source_refs"] = entries
			body = map[string]any{"summary": "Work snapshot", "payload": body}
		case "flat":
			body["source_refs"] = entries
		}
		exec(`INSERT INTO events(id,type,ts,actor_id,thread_id,refs_json,payload_json)
			VALUES(?,?,?,'owner',?,json_array(?),?)`,
			id, kind, aliasFixtureTime, publisher+"-thread", "card:"+publisher, aliasFixtureJSON(t, body))
	}
	var eventIDs []string
	for i := 0; i < eventAliasBatchSize+2; i++ {
		id := fmt.Sprintf("history-%02d", i)
		insertEvent(id, "public-card", "patch", "card_updated", public)
		eventIDs = append(eventIDs, id)
	}
	for _, fixture := range []struct {
		id, publisher string
		item          map[string]any
	}{{"history-collision", "collision-publisher", collision}, {"history-future", "late-publisher", late},
		{"history-tomb", "tomb-publisher", tomb}, {"history-danger", "danger-publisher", danger},
		{"history-unproved", "public-card", wrong}} {
		insertEvent(fixture.id, fixture.publisher, "patch", "card_updated", fixture.item)
		eventIDs = append(eventIDs, fixture.id)
	}
	insertEvent("history-root", "public-card", "root", "work_snapshot", public)
	eventIDs = append(eventIDs, "history-root")
	exec(`INSERT INTO events(id,type,ts,actor_id) VALUES('zzzz-watermark','message_posted',?,'owner')`, aliasFixtureTime)

	matrix := func() []byte {
		t.Helper()
		s := primitives.NewTestStore(db, root)
		result := map[string]bool{}
		for _, actor := range []string{"owner", "other-owner", "stranger", "ordinary-agent"} {
			scope := primitives.AccessScope{ActorID: actor}
			point := primitives.WithRequestAccessScope(ctx, scope)
			canonical := primitives.WithAccessScope(ctx, scope)
			var eventRefs []string
			for _, id := range eventIDs {
				result[actor+"/event/"+id] = s.CanAccessResource(point, "event", id)
				eventRefs = append(eventRefs, "event:"+id)
			}
			page, err := s.GetEventsByRefs(canonical, eventRefs)
			scopeMust(t, err)
			for _, ref := range eventRefs {
				result[actor+"/batch/"+ref] = page[ref] != nil
			}
			for _, id := range []string{"public-card", "private-card", "second-private", "another-public"} {
				result[actor+"/card/"+id] = s.CanAccessResource(point, "card", id)
			}
			for _, id := range []string{"private note", "plain-doc", "dependent-doc", "future-document"} {
				result[actor+"/document/"+id] = s.CanAccessResource(point, "document", id)
			}
			refs := []string{"shared-ticket", "PROJECT-10", "private-native", "tracker:public-collision", "tracker:public-publisher"}
			evidence, err := s.ResolveRefs(point, refs, nil, time.Unix(0, 0))
			scopeMust(t, err)
			for i, ref := range refs {
				result[actor+"/evidence/"+ref] = evidence[i].Resolvable
			}
		}
		return []byte(aliasFixtureJSON(t, result))
	}
	baseline := matrix()
	var decisions map[string]bool
	scopeMust(t, json.Unmarshal(baseline, &decisions))
	for key, want := range map[string]bool{
		"stranger/event/history-00": true, "stranger/event/history-future": true,
		"stranger/event/history-collision": false, "stranger/event/history-tomb": false, "stranger/event/history-danger": false,
		"owner/event/history-tomb":               true,
		"stranger/batch/event:history-collision": false, "stranger/batch/event:history-future": true,
		"stranger/card/public-card": true, "stranger/card/another-public": true,
		"stranger/document/dependent-doc": false, "stranger/document/plain-doc": true,
		"stranger/evidence/tracker:public-publisher": true,
	} {
		if got, ok := decisions[key]; !ok || got != want {
			t.Errorf("baseline %s = %t, want %t", key, got, want)
		}
	}
	check := func(stage string, want []byte) {
		t.Helper()
		if got := matrix(); !bytes.Equal(got, want) {
			var a, b map[string]bool
			_ = json.Unmarshal(want, &a)
			_ = json.Unmarshal(got, &b)
			for key, expected := range a {
				if actual, ok := b[key]; !ok || actual != expected {
					t.Errorf("%s %s = %t, want %t", stage, key, actual, expected)
				}
			}
			t.Fatalf("%s: mismatched decision matrices", stage)
		}
	}
	// Capture the legacy response to this same future write, then remove it
	// without a tombstone so it can be introduced after the cutover.
	clearLatePublisher := func() {
		exec(`UPDATE work_metadata SET metadata_json='{}' WHERE card_id='late-publisher'`)
	}
	clearLatePublisher()
	doc("future-document", "private-card-thread", "Late private document")
	afterFuture := matrix()
	var lateDecisions map[string]bool
	scopeMust(t, json.Unmarshal(afterFuture, &lateDecisions))
	if lateDecisions["stranger/event/history-future"] || lateDecisions["stranger/batch/event:history-future"] {
		t.Fatal("legacy event did not inherit the late private identity")
	}
	exec(`DELETE FROM documents WHERE id='future-document'`)
	exec(`UPDATE work_metadata SET metadata_json=json_object('source_refs',json(?)) WHERE card_id='late-publisher'`,
		aliasFixtureJSON(t, []map[string]any{late}))
	check("future target absent", baseline)
	edgeCount := func(id string) int {
		t.Helper()
		var n int
		scopeMust(t, db.QueryRow(`SELECT count(*) FROM resource_access_edges WHERE source_kind='event' AND source_id=?`, id).Scan(&n))
		return n
	}
	oldCount := edgeCount("history-00")
	scopeMust(t, db.Close())
	ws, err := InitializeWorkspace(ctx, root)
	scopeMust(t, err)
	defer func() { _ = ws.Close() }()
	db = ws.DB()
	check("migration installed", baseline)
	if edgeCount("history-00") != oldCount {
		t.Fatal("startup rebuilt historical events")
	}

	exec(`CREATE TRIGGER fail_alias_page BEFORE DELETE ON resource_access_edges
		WHEN OLD.source_kind='event' AND OLD.source_id='history-01' AND OLD.target_ref='PROJECT-10'
		BEGIN SELECT RAISE(ABORT,'interrupted alias page'); END`)
	if _, _, err := RebuildEventAliasBatch(ctx, db); err == nil {
		t.Fatal("fault injection did not interrupt the page")
	}
	exec(`DROP TRIGGER fail_alias_page`)
	var members int
	scopeMust(t, db.QueryRow(`SELECT count(*) FROM `+eventAliasMember).Scan(&members))
	if members != 0 || edgeCount("history-00") != oldCount {
		t.Fatal("interrupted transaction published a partial page")
	}
	check("rolled-back page", baseline)

	done, n, err := RebuildEventAliasBatch(ctx, db)
	scopeMust(t, err)
	if done || n != eventAliasBatchSize || edgeCount("history-00") >= oldCount || edgeCount("history-09") != oldCount {
		t.Fatalf("first page done=%t visited=%d before=%d first=%d unvisited=%d",
			done, n, oldCount, edgeCount("history-00"), edgeCount("history-09"))
	}
	check("partial migration", baseline)
	scopeMust(t, ws.Close())

	ws, err = InitializeWorkspace(ctx, root)
	scopeMust(t, err)
	db = ws.DB()
	check("reopened partial migration", baseline)
	var after string
	scopeMust(t, db.QueryRow(`SELECT after_id FROM `+eventAliasState).Scan(&after))
	if after != "history-07" {
		t.Fatalf("persisted watermark = %q", after)
	}
	for visited, chunks := n, 0; !done; chunks++ {
		if chunks > 3 {
			t.Fatal("worker failed to advance")
		}
		done, n, err = RebuildEventAliasBatch(ctx, db)
		scopeMust(t, err)
		visited += n
		if done && visited != len(eventIDs)+1 {
			t.Fatalf("worker visited %d historical events, want %d", visited, len(eventIDs)+1)
		}
	}
	check("complete migration", baseline)

	clearLatePublisher()
	doc("future-document", "private-card-thread", "Late private document")
	check("future private identity", afterFuture)
	if bytes.Equal(afterFuture, baseline) {
		t.Fatal("late target did not change any legacy decision")
	}
	store := primitives.NewTestStore(db, root)
	live, err := store.AppendEvent(ctx, "owner", map[string]any{
		"type": "card_updated", "thread_id": "public-card-thread", "refs": []string{"card:public-card"},
		"summary": "Work annotations updated", "payload": map[string]any{
			"card_id": "public-card", "patch": map[string]any{"source_refs": []map[string]any{public}},
		},
	})
	scopeMust(t, err)
	if got := edgeCount(live["id"].(string)); got != edgeCount("history-00") {
		t.Fatalf("normal event writer stored %d edges, rebuilt event has %d", got, edgeCount("history-00"))
	}
	insertEvent("live-event", "public-card", "flat", "work_snapshot", public)
	if got := edgeCount("live-event"); got >= oldCount {
		t.Fatalf("flat writer stored %d edges, historical wrapped writer stored %d", got, edgeCount("history-root"))
	}
	exec(`UPDATE events SET payload_json=json_set(payload_json,'$.detail',?,'$.marker','obsolete-atom') WHERE id='live-event'`,
		strings.Repeat("long direct atom ", 20))
	edgeRows := func(sourceKind, sourceID string) string {
		t.Helper()
		var rows string
		scopeMust(t, db.QueryRow(`SELECT COALESCE(group_concat(json_array(rowid,target_ref) ORDER BY rowid),'')
			FROM resource_access_edges WHERE source_kind=? AND source_id=?`, sourceKind, sourceID).Scan(&rows))
		return rows
	}
	groupID := func() string {
		t.Helper()
		var id string
		scopeMust(t, db.QueryRow(`SELECT group_id FROM `+eventAliasMember+` WHERE event_id='live-event'`).Scan(&id))
		return id
	}
	epoch := func() int64 {
		t.Helper()
		var version int64
		scopeMust(t, db.QueryRow(`SELECT version FROM resource_access_epoch WHERE singleton=1`).Scan(&version))
		return version
	}
	group, version := groupID(), epoch()
	directRows, groupRows := edgeRows("event", "live-event"), edgeRows(eventAliasKind, group)
	exec(`UPDATE events SET payload_json=payload_json,refs_json=refs_json,trash_reason=trash_reason WHERE id='live-event'`)
	if epoch() != version || groupID() != group || edgeRows("event", "live-event") != directRows || edgeRows(eventAliasKind, group) != groupRows {
		t.Fatal("identical update changed the epoch, membership, or edge rowids")
	}

	stableRows := func() string {
		t.Helper()
		var rows string
		scopeMust(t, db.QueryRow(`SELECT group_concat(rowid ORDER BY rowid) FROM resource_access_edges
			WHERE source_kind='event' AND source_id='live-event' AND (target_ref='card:public-card' OR ref_external=1)`).Scan(&rows))
		return rows
	}
	retained := stableRows()
	exec(`UPDATE events SET payload_json=json_set(payload_json,'$.source_refs[0].identifier_aliases[1]','unpublished-alias','$.marker','replacement-atom') WHERE id='live-event'`)
	if groupID() == group || epoch() <= version {
		t.Fatal("changed payload did not replace the group membership and advance the epoch")
	}
	if got := stableRows(); got != retained {
		t.Fatalf("changed payload replaced unchanged inline or long edge rowids: %s -> %s", retained, got)
	}
	if got := edgeRows("event", "live-event"); strings.Contains(got, "obsolete-atom") ||
		!strings.Contains(got, "replacement-atom") || !strings.Contains(got, "unpublished-alias") {
		t.Fatalf("changed payload left incorrect direct edges: %s", got)
	}
	if got := edgeRows(eventAliasKind, groupID()); strings.Contains(got, "tracker:10") ||
		!strings.Contains(got, "item-10") || edgeRows(eventAliasKind, group) != groupRows {
		t.Fatalf("changed payload left incorrect group edges: %s", got)
	}
	exec(`UPDATE events SET trash_reason='item-10' WHERE id='live-event'`)
	var count int
	scopeMust(t, db.QueryRow(`SELECT count(*) FROM resource_access_edges WHERE source_kind='event' AND source_id='live-event' AND target_ref='item-10'`).Scan(&count))
	if count != 1 {
		t.Fatal("elsewhere-contributed alias was removed")
	}
	exec(`DELETE FROM events WHERE id='live-event'`)
	scopeMust(t, db.QueryRow(`SELECT count(*) FROM `+eventAliasGroup+` g WHERE NOT EXISTS(
		SELECT 1 FROM `+eventAliasMember+` m WHERE m.group_id=g.id)`).Scan(&count))
	if count != 0 {
		t.Fatal("group survived removal of its last membership")
	}
	for _, pair := range [][2]string{
		{"history-danger", "card:private-card"}, {"history-danger", "thread:private-card-thread"},
		{"history-danger", "https://anx.example/cards/private-card"}, {"history-danger", "anx://card/private-card"},
		{"history-danger", "$anx-ref-text$See doc:private note for more"},
		{"history-unproved", "PROJECT-10"}, {"history-00", "unrelated-duplicate"},
	} {
		scopeMust(t, db.QueryRow(`SELECT count(*) FROM resource_access_edges WHERE source_kind='event' AND source_id=? AND target_ref=?`, pair[0], pair[1]).Scan(&count))
		if count != 1 {
			t.Errorf("unproved or unsafe alias %q was removed from %s", pair[1], pair[0])
		}
	}
	t.Logf("access matrix compared %d decisions per state; alias-heavy event raw edges %d -> %d", len(decisions), oldCount, edgeCount("history-00"))
}

func aliasFixtureJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	scopeMust(t, err)
	return string(raw)
}
