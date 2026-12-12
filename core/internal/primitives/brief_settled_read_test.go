package primitives

import (
	"agent-nexus-core/internal/resourceaccess"
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSettledBriefPolicyParity(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	board, err := s.CreateBoard(ctx, "owner", map[string]any{"title": "Board"})
	if err != nil {
		t.Fatal(err)
	}
	var threads []string
	for _, title := range []string{"Public initiative", "Hidden initiative"} {
		card, err := s.CreateWork(ctx, "owner", board["id"].(string), map[string]any{"title": title, "initiative": true})
		if err != nil {
			t.Fatal(err)
		}
		threads = append(threads, card["thread_id"].(string))
	}
	for {
		done, err := s.RefreshBriefInitiatives(ctx, 50)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
	}
	setOwner := func(owner string) {
		t.Helper()
		if _, err := s.PatchThread(ctx, "owner", threads[1], map[string]any{"pm_actor_id": owner}, nil); err != nil {
			t.Fatal(err)
		}
	}
	drain := func() {
		t.Helper()
		for {
			done, err := ws.MaintainPrivateAccessBatch(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if done {
				break
			}
		}
	}
	exec := func(q string) {
		t.Helper()
		if _, err := ws.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for {
		done, err := ws.MaintainPrivateAccessProvenanceBatch(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
	}
	drain()
	// Settled needs the independent writer: prepare it from compare mode.
	exec("UPDATE ra_private_control SET mode='compare'")
	if err := ws.PreparePrivateAccessIndependent(ctx); err != nil {
		t.Fatal(err)
	}
	drain()
	exec("UPDATE ra_private_control SET mode='on'")
	now := time.Now().UTC()
	check := func(actor, kind string, summary, settled, hidden bool) {
		t.Helper()
		scope := AccessScope{ActorID: actor}
		request := WithRequestAccessScope(WithPrivateAccessIndex(ctx), scope)
		read, close, err := s.BeginResourceRead(request)
		if err != nil {
			t.Fatal(err)
		}
		defer close()
		pin := read.Value(pinnedDenialKey{}).(pinnedDenial)
		policy, _ := resourceaccess.PolicyFrom(read)
		rewritten, _ := policy.ReadOnDB(read, pin.db, "SELECT id FROM cards", nil)
		if strings.Contains(rewritten, "anx_private_access_compare") == settled {
			t.Fatalf("wrong query shape: settled=%t", settled)
		}
		if proof := pinnedPrivateRead(read, ws.DB(), scope); proof.settled {
			t.Fatal("cross-connection proof")
		}
		if proof := pinnedPrivateRead(read, pin.db, AccessScope{ActorID: "another"}); proof.settled {
			t.Fatal("cross-principal proof")
		}
		reader := BriefReader{ActorID: actor, Kind: kind, RollupSummary: summary, Visible: func(_ string, owner string) bool { return owner == "" || owner == actor }}
		encode := func(read context.Context) []byte {
			t.Helper()
			body, err := s.Brief(read, reader, now)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			return raw
		}
		got := encode(read)
		// Same SQL transaction and reader, with no admission proof: use the full
		// mode/pending/legacy policy as the reference for the entire response.
		generic := context.WithValue(read, pinnedDenialKey{}, struct{}{})
		want := encode(generic)
		if !bytes.Equal(got, want) {
			t.Fatalf("brief differs for %s/%s summary=%v settled=%v", actor, kind, summary, settled)
		}
		if !bytes.Contains(got, []byte("Public initiative")) || bytes.Contains(got, []byte("Hidden initiative")) == hidden {
			t.Fatalf("unexpected visibility for %s/%s", actor, kind)
		}
		close()
		if pinnedPrivateRead(read, pin.db, scope).settled {
			t.Fatal("expired snapshot still proves settled mode")
		}
	}
	check("reader", "human", false, true, false)
	exec("UPDATE ra_private_independent SET enabled=0")
	check("reader", "human", false, false, false)
	exec("UPDATE ra_private_independent SET enabled=1")
	setOwner("owner")
	drain()
	for _, kind := range []string{"human", "agent"} {
		for _, summary := range []bool{true, false} {
			check("owner", kind, summary, true, false)
			check("reader", kind, summary, true, true)
		}
	}
	exec("UPDATE ra_private_control SET mode='compare'")
	check("reader", "human", false, false, true)
	exec("UPDATE ra_private_control SET mode='on'")
	exec("INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,2)")
	check("reader", "agent", true, false, true)
	drain()
	request := WithRequestAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: "reader"})
	err = s.db.WriteTransaction(request, func(ctx context.Context, _ *accessTx) error {
		read, finish, err := s.BeginResourceRead(ctx)
		if err != nil {
			return err
		}
		defer finish()
		pin := read.Value(pinnedDenialKey{}).(pinnedDenial)
		if pin.snapshot.privateRead.settled {
			t.Fatal("borrowed writer specialized membership")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
