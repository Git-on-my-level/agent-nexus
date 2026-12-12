package primitives

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storage"
)

var retiredLegacyRelation = regexp.MustCompile(`(?i)\bresource_access_[a-z0-9_]+\b`)

func assertNoRetiredRelation(t *testing.T, query string) {
	t.Helper()
	for _, name := range retiredLegacyRelation.FindAllString(query, -1) {
		if name != "resource_access_epoch" && name != "resource_access_atom_bodies" {
			t.Fatalf("transaction read names retired relation %s", name)
		}
	}
}

// Write transactions on a retired workspace prove the private reader in
// their own snapshot: settled reads use the projection alone (no retired
// relation), the transaction's own re-match pass keeps it settled, mutation
// values are checked against the projection, and a rebuild fails closed.
func TestRetiredWriteTransactionReadsSettledProjection(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := ws.DB().Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	private, err := s.CreateWork(ctx, "owner", "", map[string]any{"title": "Private"})
	if err != nil {
		t.Fatal(err)
	}
	privateThread := workString(private["thread_id"])
	exec(`UPDATE threads SET body_json='{"pm_actor_id":"owner"}' WHERE id=?`, privateThread)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessDrain(t, ws)
	exec(`UPDATE ra_private_control SET mode='compare'`)
	if err := ws.PreparePrivateAccessIndependent(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessDrain(t, ws)
	exec(`UPDATE ra_private_control SET mode='on'`)
	if _, err := storage.RetirePrivateAccessLegacyForTest(ctx, ws); err != nil {
		t.Fatal(err)
	}

	db := resourceaccess.NewDB(ws.DB())
	const read = `SELECT count(*) FROM threads WHERE id=?`
	visible := func(c context.Context, tx *resourceaccess.Tx) int {
		t.Helper()
		var n int
		if err := tx.QueryRowContext(c, read, privateThread).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	insert := `INSERT INTO events(id,handle,type,ts,actor_id,thread_id,refs_json,payload_json) VALUES(?,?,'custom','2026-01-01T00:00:00Z',?,?,'[]','{}')`
	raw, err := ws.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	scopedCtx := WithAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: "stranger"})
	scoped, _, ok := privateTransactionRead(scopedCtx, raw, read, nil)
	if !ok {
		t.Fatal("settled transaction kept the dynamic reader")
	}
	assertNoRetiredRelation(t, scoped)
	var unused sql.NullInt64
	if err := raw.QueryRowContext(ctx, scoped, privateThread).Scan(&unused); err != nil {
		t.Fatalf("settled transaction read: %v", err)
	}
	raw.Rollback()
	for _, actor := range []string{"owner", "stranger"} {
		c := WithAccessScope(WithPrivateAccessIndex(resourceaccess.WithPrivateOwnWrites(ctx)), AccessScope{ActorID: actor})
		err := db.WriteTransaction(c, func(c context.Context, tx *resourceaccess.Tx) error {
			want := map[string]int{"owner": 1, "stranger": 0}[actor]
			if got := visible(c, tx); got != want {
				t.Fatalf("%s sees %d private threads, want %d", actor, got, want)
			}
			_, err := tx.ExecContext(c, insert, "tx-"+actor, "tx-"+actor, actor, privateThread)
			if actor == "stranger" {
				if !errors.Is(err, ErrNotFound) {
					t.Fatalf("stranger wrote into a private thread: %v", err)
				}
				return nil
			}
			if err != nil {
				return err
			}
			// The insert queued this transaction's own re-match pass.
			var pending bool
			if err := tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM ra_private_pending_scan)`).Scan(&pending); err != nil || !pending {
				t.Fatalf("private write queued no re-match pass: %v", err)
			}
			if got := visible(c, tx); got != 1 {
				t.Fatalf("owner lost its private thread inside its own write: %d", got)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s write transaction: %v", actor, err)
		}
		if actor == "owner" {
			// The same request reads its committed write back while its own
			// pass drains, including after the drain worker advances change-log
			// stages; another request fails closed until the pass finishes.
			if _, err := s.GetThread(c, privateThread); err != nil {
				t.Fatalf("own readback after commit: %v", err)
			}
			done, err := ws.MaintainPrivateAccessBatch(ctx)
			if err != nil {
				t.Fatalf("advance private access drain slice: %v", err)
			}
			if done {
				t.Fatalf("expected multi-stage drain to stay pending after first slice")
			}
			if _, err := s.GetThread(c, privateThread); err != nil {
				t.Fatalf("own readback after worker advanced change-log stage: %v", err)
			}
			other := WithAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: "owner"})
			if _, err := s.GetThread(other, privateThread); !resourceaccess.IsPrivateAccessSettling(err) {
				t.Fatalf("another request read during a pending pass: %v", err)
			}
			privateAccessDrain(t, ws)
		}
	}

	// A stage-0 rebuild clears the closure: transaction reads fail closed.
	exec(`INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,0)`)
	c := WithAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: "stranger"})
	err = db.WriteTransaction(c, func(c context.Context, tx *resourceaccess.Tx) error {
		var n int
		return tx.QueryRowContext(c, read, privateThread).Scan(&n)
	})
	if !resourceaccess.IsPrivateAccessSettling(err) {
		t.Fatalf("rebuilding retired workspace answered a transaction read: %v", err)
	}
}
