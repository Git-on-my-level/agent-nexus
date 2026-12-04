package series

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/testutil/privateaccessfixture"
)

// Use the real principal policy from HTTP in server tests; this focused test
// exercises scoped prepared/bulk queries and compaction with a deterministic
// denied-reference policy, independent of canonical fixture construction.
func TestSeriesScopedQueriesRetainPrivateContributors(t *testing.T) {
	s, human, _, writer := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	str := func(s string) *string { return &s }
	for _, point := range []Point{
		{Labels: map[string]string{"ref": "card:private"}, State: str("SECRET"), TS: now.Add(-time.Minute).Format(time.RFC3339Nano)},
		{Labels: map[string]string{"stream": "private-state"}, State: str("card:private"), TS: now.Add(-2 * time.Minute).Format(time.RFC3339Nano)},
		{Labels: map[string]string{"stream": "private-state"}, State: str("ok"), TS: now.Add(-time.Minute).Format(time.RFC3339Nano)},
		{Labels: map[string]string{"stream": "public"}, State: str("ok"), TS: now.Add(-time.Minute).Format(time.RFC3339Nano)},
	} {
		if err := s.Push(ctx, "health", point, writer, now); err != nil {
			t.Fatal(err)
		}
	}
	policy := resourceaccess.Policy{Read: func(q string) string {
		prefix := `WITH denied AS (SELECT series,labels FROM main.resource_access_series_refs WHERE target_ref='card:private'), series_labels AS (SELECT * FROM main.series_labels WHERE NOT EXISTS (SELECT 1 FROM denied d WHERE d.series=series_labels.series AND d.labels=series_labels.labels)), series_points AS (SELECT * FROM main.series_points WHERE NOT EXISTS (SELECT 1 FROM denied d WHERE d.series=series_points.series AND d.labels=series_points.labels)), series_daily AS (SELECT * FROM main.series_daily WHERE NOT EXISTS (SELECT 1 FROM denied d WHERE d.series=series_daily.series AND d.labels=series_daily.labels)), series_live_daily AS (SELECT * FROM main.series_live_daily WHERE NOT EXISTS (SELECT 1 FROM denied d WHERE d.series=series_live_daily.series AND d.labels=series_live_daily.labels)) `
		if len(q) > 4 && q[:4] == "WITH" {
			return prefix + "," + q[4:]
		}
		return prefix + q
	}}
	scoped := resourceaccess.WithPolicy(ctx, policy)
	timeline, _, err := s.Timeline(scoped, "health", nil, 2*time.Hour, now)
	if err != nil || len(timeline.Streams) != 1 || timeline.Streams[0].Labels["stream"] != "public" {
		t.Fatalf("timeline leaked private contributors: %#v %v", timeline.Streams, err)
	}
	ownerTimeline, _, err := s.Timeline(ctx, "health", nil, 2*time.Hour, now)
	if err != nil || len(ownerTimeline.Streams) != 3 {
		t.Fatalf("authorized timeline streams=%d: %v", len(ownerTimeline.Streams), err)
	}
	raw, err := s.Query(scoped, "health", nil, 2*time.Hour, time.Minute, "last", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw.Streams) != 1 || raw.Streams[0].Labels["stream"] != "public" {
		t.Fatalf("prepared raw buckets leaked: %#v", raw.Streams)
	}
	for _, future := range []time.Time{now, now.Add(Retention + time.Hour)} {
		if future.After(now) {
			tx, err := s.DB.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err = compact(ctx, tx, future); err != nil {
				t.Fatal(err)
			}
			if err = tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
		result, err := s.Query(scoped, "health", nil, 200*24*time.Hour, 24*time.Hour, "last", future)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Streams) != 1 || result.Streams[0].Labels["stream"] != "public" {
			t.Fatalf("private aggregate escaped: %#v", result.Streams)
		}
		owner, err := s.Query(ctx, "health", nil, 200*24*time.Hour, 24*time.Hour, "last", future)
		if err != nil {
			t.Fatal(err)
		}
		if len(owner.Streams) != 3 {
			t.Fatalf("authorized streams=%d", len(owner.Streams))
		}
	}
	if _, err := s.DB.Exec(`INSERT INTO resource_access_series_unknown VALUES('health','{}')`); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(ctx, "collector", true, human); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM resource_access_series_refs`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("deleted adapter retained refs: %d %v", remaining, err)
	}
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM resource_access_series_unknown`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("deleted adapter retained uncertainty: %d %v", remaining, err)
	}
	if _, err := s.Declare(ctx, Declaration{Name: "collector-new", Description: "replacement", AgentID: "owner", ExpectedInterval: "1m", Series: []Definition{{Name: "health", Kind: "state", Unit: "state"}}}, human); err != nil {
		t.Fatal(err)
	}
	tokens, err := s.Auth.IssueSeriesToken(ctx, "collector-new", auth.Principal{AgentID: "owner", ActorID: "owner", PrincipalKind: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := s.Auth.AuthenticateAccessToken(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Push(ctx, "health", Point{Labels: map[string]string{"stream": "private-state"}, State: str("public now"), TS: now.Format(time.RFC3339Nano)}, replacement, now); err != nil {
		t.Fatal(err)
	}
	result, err := s.Query(scoped, "health", nil, 2*time.Hour, time.Minute, "last", now)
	if err != nil || len(result.Streams) != 1 {
		t.Fatalf("series name reuse retained old privacy: %#v %v", result, err)
	}

}

func TestRemoveAdapterRetiresOrphanedIndependentSeriesHistory(t *testing.T) {
	ctx := context.Background()
	store, human, _, writer := fixtureAt(t, privateaccessfixture.NewPinnedRoot(ctx, t))
	ws := store.workspace
	db := ws.DB()
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	drain := func(step func(context.Context) (bool, error)) {
		t.Helper()
		for range 1000 {
			done, err := step(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if done {
				return
			}
		}
		t.Fatal("series fixture did not settle")
	}
	drain(ws.MaintainPrivateAccessProvenanceBatch)
	drain(ws.MaintainPrivateAccessBatch)
	privateaccessfixture.Prepare(t, ws)
	drain(ws.MaintainPrivateAccessBatch)
	exec := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private','now','human','{"pm_actor_id":"human"}');
INSERT INTO ra_private_provenance_atoms VALUES
 ('series',json_array('health','{"orphan":true}'),'thread:private',CAST('thread:private' AS BLOB)),
 ('series',json_array('health-other','{"orphan":true}'),'thread:private',CAST('thread:private' AS BLOB));
INSERT INTO ra_private_matches
SELECT source_kind,source_id,'thread','private' FROM ra_private_provenance_atoms WHERE source_kind='series';
INSERT INTO ra_private_refresh_closure
SELECT source_kind,source_id FROM ra_private_provenance_atoms WHERE source_kind='series';
`)
	now := time.Now().UTC().Truncate(time.Second)
	push := func(label, value string, at time.Time) {
		t.Helper()
		point := Point{Labels: map[string]string{"stream": label}, State: &value, TS: at.Format(time.RFC3339Nano)}
		if err := store.Push(ctx, "health", point, writer, now); err != nil {
			t.Fatal(err)
		}
	}
	push("private", "thread:private", now.Add(-time.Minute))
	push("public", "ok", now.Add(-time.Minute))
	drain(ws.MaintainPrivateAccessBatch)
	read := func(base context.Context, actor string) Result {
		t.Helper()
		scope := primitives.WithRequestAccessScope(base, primitives.AccessScope{ActorID: actor})
		result, err := store.Query(scope, "health", nil, 2*time.Hour, time.Minute, "last", now)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	released := map[string]Result{"human": read(ctx, "human"), "stranger": read(ctx, "stranger")}
	if len(released["human"].Streams) != 2 || len(released["stranger"].Streams) != 1 {
		t.Fatalf("invalid released series fixture: %+v", released)
	}
	exec(`UPDATE ra_private_control SET mode='on'`)
	privateaccessfixture.DropLegacy(ctx, t, ws)
	independent := primitives.WithPrivateAccessIndex(ctx)
	for actor, want := range released {
		if got := read(independent, actor); !reflect.DeepEqual(got, want) {
			t.Fatalf("series %s after catalog removal: got %+v, released %+v", actor, got, want)
		}
	}
	push("after-drop", "thread:private", now)
	drain(ws.MaintainPrivateAccessBatch)
	if got := read(independent, "stranger"); len(got.Streams) != 1 {
		t.Fatalf("series writer admitted a protected point after catalog removal: %+v", got)
	}
	exec(`INSERT INTO resource_access_series_unknown VALUES('health','{}')`)
	owner := primitives.WithAccessScope(independent, primitives.AccessScope{ActorID: human.ActorID})
	if err := store.Remove(owner, "collector", true, human); err == nil || !strings.Contains(err.Error(), "resource_access_compact_control") {
		t.Fatalf("scoped deletion must fail closed when its pending proof loses the legacy ledger: %v", err)
	}
	var stillActive bool
	if err := db.QueryRowContext(ctx, `SELECT revoked_at IS NULL AND deleted_at IS NULL FROM series_adapters WHERE name='collector'`).Scan(&stillActive); err != nil || !stillActive {
		t.Fatalf("failed scoped deletion changed adapter state: active=%t err=%v", stillActive, err)
	}
	if err := store.Remove(ctx, "collector", true, human); err != nil {
		t.Fatal(err)
	}
	var atoms, matches, closure, unknown int
	if err := db.QueryRowContext(ctx, `SELECT
(SELECT count(*) FROM ra_private_provenance_atoms WHERE source_kind='series' AND json_extract(source_id,'$[0]')='health-other'),
(SELECT count(*) FROM ra_private_matches WHERE source_kind='series' AND json_extract(source_id,'$[0]')='health-other'),
(SELECT count(*) FROM ra_private_closure WHERE kind='series' AND json_extract(id,'$[0]')='health-other'),
(SELECT count(*) FROM resource_access_series_unknown WHERE series='health')`).
		Scan(&atoms, &matches, &closure, &unknown); err != nil {
		t.Fatal(err)
	}
	if atoms != 1 || matches != 1 || closure != 1 || unknown != 0 {
		t.Fatalf("unrelated prefix or unknown marker changed incorrectly: %d %d %d %d", atoms, matches, closure, unknown)
	}
	var remaining int
	if err := db.QueryRowContext(ctx, `SELECT
(SELECT count(*) FROM ra_private_provenance_atoms WHERE source_kind='series') +
(SELECT count(*) FROM ra_private_matches WHERE source_kind='series') +
(SELECT count(*) FROM ra_private_closure WHERE kind='series')`).Scan(&remaining); err != nil || remaining != 3 {
		t.Fatalf("deleted adapter retained independent access history: %d, %v", remaining, err)
	}
}
