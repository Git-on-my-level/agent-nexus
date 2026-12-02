package primitives

import (
	"context"
	"database/sql"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storage"
)

func TestPrivateAccessUnknownSeriesStaysHiddenDuringSeed(t *testing.T) {
	ctx := context.Background()
	ws, err := storage.InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	privateAccessExec(t, ws, `
INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private','now','owner','{"pm_actor_id":"owner"}');
INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) VALUES('agent','agent','owner','now','now','{}');
INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES('host','host','Test','test','test','[]','now');
INSERT INTO series_adapters(name,description,agent_id,host_id,expected_interval,created_at,last_push)
VALUES('adapter','Test','agent','host',60,'now','now');
INSERT INTO series_definitions(name,adapter,unit,kind) VALUES('unknown','adapter','count','gauge'),('public','adapter','count','gauge');
INSERT INTO series_labels(series,labels) VALUES('unknown','{}'),('public','{}');
INSERT INTO series_points(series,labels,ts,state,received_day) VALUES('unknown','{}',1,'public',0),('public','{}',1,'public',0);
INSERT INTO resource_access_series_unknown(series,labels) VALUES('unknown','{}')`)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	db := resourceaccess.NewDB(ws.DB())
	check := func(actor string, want int) {
		t.Helper()
		request := WithRequestAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: actor})
		var count int
		if err := db.QueryRowContext(request, `SELECT count(*) FROM series_points`).Scan(&count); err != nil || count != want {
			t.Fatalf("actor=%s points=%d want=%d: %v", actor, count, want, err)
		}
		var lastPush sql.NullString
		if err := db.QueryRowContext(request, `SELECT last_push FROM series_adapters WHERE name='adapter'`).Scan(&lastPush); err != nil || lastPush.Valid != (want == 2) {
			t.Fatalf("actor=%s last_push=%+v: %v", actor, lastPush, err)
		}
	}
	check("reader", 1) // Released decisions with an active denial root.
	// Simulate an early Release A workspace that was already switched on.
	privateAccessExec(t, ws, `UPDATE ra_private_control SET mode='on'`)
	check("reader", 1)
	for i := 0; ; i++ {
		var phase int
		if err := ws.DB().QueryRow(`SELECT phase FROM ra_private_pending_scan`).Scan(&phase); err != nil {
			t.Fatal(err)
		}
		if phase == 1 {
			break
		}
		if done, err := ws.MaintainPrivateAccessBatch(ctx); done || err != nil || i >= 10 {
			t.Fatalf("root seed did not finish: %t, %v", done, err)
		}
	}
	check("reader", 1)
	privateAccessDrain(t, ws)
	check("reader", 1)
	check("owner", 2)
}
