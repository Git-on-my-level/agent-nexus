package primitives

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-nexus-core/internal/storage"
	"agent-nexus-core/internal/testutil/legacyaccessguard"
)

// privateAccessSmokeCase is one row of the S1-S5 post-drop consumer matrix.
// Each read runs first with the released reader (the golden, pre-drop
// result) and then settled on the independent projection under an
// authorizer that rejects every read of the legacy resource_access_* ledger.
type privateAccessSmokeCase struct {
	group, name string
	read        func(context.Context, *privateAccessSmokeFixture) (any, error)
}

type privateAccessSmokeFixture struct {
	t                     *testing.T
	ws                    *storage.Workspace
	store                 *Store
	privateBoard          map[string]any
	privateThread         string
	publicThread          string
	privateDoc, publicDoc string
	privateCard           string
	pass                  string
	clones                map[string]*privateAccessSmokeClone
	// dropped runs the settled pass on copies whose legacy ledger has been
	// retired by the journal-177 drop, not merely guarded.
	dropped bool
}

var privateAccessSmokeActors = []string{"owner", "stranger"}

func newPrivateAccessSmokeFixture(t *testing.T) *privateAccessSmokeFixture {
	t.Helper()
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	f := &privateAccessSmokeFixture{t: t, ws: ws, store: NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)}
	s := f.store
	board, err := s.CreateBoard(ctx, "owner", map[string]any{"title": "Private plans"})
	f.must(err)
	f.privateBoard = board
	f.privateThread = board["thread_id"].(string)
	_, err = s.PatchThread(ctx, "owner", f.privateThread, map[string]any{"pm_actor_id": "owner"}, nil)
	f.must(err)
	public, err := s.CreateBoard(ctx, "owner", map[string]any{"title": "Public plans"})
	f.must(err)
	f.publicThread = public["thread_id"].(string)
	card, err := s.CreateWork(ctx, "owner", board["id"].(string), map[string]any{"title": "Private work item"})
	f.must(err)
	f.privateCard = card["id"].(string)
	_, err = s.CreateWork(ctx, "owner", public["id"].(string), map[string]any{
		"title": "Public work mentioning thread:" + f.privateThread,
	})
	f.must(err)
	_, err = s.CreateWork(ctx, "owner", public["id"].(string), map[string]any{"title": "Ordinary public work"})
	f.must(err)
	doc, _, err := s.CreateDocument(ctx, "owner", map[string]any{"title": "Private findings"}, "secret smoke body", "text", nil)
	f.must(err)
	f.privateDoc = doc["id"].(string)
	_, err = s.PatchThread(ctx, "owner", doc["thread_id"].(string), map[string]any{"pm_actor_id": "owner"}, nil)
	f.must(err)
	doc, _, err = s.CreateDocument(ctx, "owner", map[string]any{"title": "Public findings"}, "public smoke body", "text", nil)
	f.must(err)
	f.publicDoc = doc["id"].(string)
	f.exec(`INSERT INTO events(id,handle,type,ts,actor_id,thread_id,refs_json,payload_json) VALUES
('smoke-private','smoke-private','custom','2026-01-01T00:00:00Z','owner',?,'[]','{}'),
('smoke-typed','smoke-typed','custom','2026-01-01T00:00:01Z','owner',?,'[]',json_object('note','see thread:'||?)),
('smoke-public','smoke-public','custom','2026-01-01T00:00:02Z','owner',?,'[]',json_object('note','nothing private'))`,
		f.privateThread, f.publicThread, f.privateThread, f.publicThread)
	f.exec(`INSERT INTO resource_handle_aliases(id,resource_type,resource_id,alias_handle,canonical_handle,created_at)
VALUES('smoke-alias','event','smoke-private','smoke-private-alias','smoke-private','2026-01-01T00:00:00Z')`)
	f.exec(`INSERT INTO agent_wakeups(wakeup_id,status,notification_status,target_handle,target_actor_id,thread_id,trigger_event_id,refs_json,created_at,updated_at)
VALUES('smoke-private-wakeup','requested','unread','agent','owner',?,'smoke-private','[]','now','now'),
('smoke-public-wakeup','requested','unread','agent','owner',?,'smoke-public','[]','now','now')`, f.privateThread, f.publicThread)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessDrain(t, ws)
	f.exec(`UPDATE ra_private_control SET mode='compare'`)
	f.must(ws.PreparePrivateAccessIndependent(ctx))
	privateAccessDrain(t, ws)
	return f
}

func (f *privateAccessSmokeFixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *privateAccessSmokeFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.ws.DB().Exec(query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *privateAccessSmokeFixture) epoch() int64 {
	f.t.Helper()
	var epoch int64
	f.must(f.ws.DB().QueryRow(`SELECT version FROM resource_access_epoch WHERE singleton=1`).Scan(&epoch))
	return epoch
}

func (f *privateAccessSmokeFixture) reader(actor string) context.Context {
	return WithRequestAccessScope(WithPrivateAccessIndex(context.Background()), AccessScope{ActorID: actor})
}

func (f *privateAccessSmokeFixture) rows(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := f.store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, rows.Err()
}

// pinned runs read inside one pinned overview snapshot, the path that proves
// candidate admission once per request.
func (f *privateAccessSmokeFixture) pinned(ctx context.Context, read func(context.Context) (any, error)) (any, error) {
	ctx, done, err := f.store.BeginOverviewRead(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	return read(ctx)
}

func smokeJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("unmarshalable %T: %v", value, err)
	}
	return string(data)
}

func TestPrivateAccessPostDropConsumerSmokeMatrix(t *testing.T) {
	runPrivateAccessSmokeMatrix(t, false)
}

// The same matrix against workspaces whose legacy ledger was actually
// dropped: every resource_access_* table except the epoch and atom bodies is
// gone, so any remaining dependency fails rather than being merely denied.
func TestPrivateAccessPostDropConsumerSmokeMatrixOnDroppedWorkspace(t *testing.T) {
	runPrivateAccessSmokeMatrix(t, true)
}

// droppedCopy restores the fixture into a new workspace, retires its legacy
// ledger and returns it for the settled pass.
func (f *privateAccessSmokeFixture) droppedCopy(name string) *storage.Workspace {
	f.t.Helper()
	ctx := context.Background()
	root := f.ws.Layout().DatabasePath + "-dropped-" + name
	f.must(os.MkdirAll(root, 0o755))
	f.exec(`VACUUM INTO ?`, filepath.Join(root, "state.sqlite"))
	content := storage.NewLayout(root).ArtifactContentDir
	f.must(os.MkdirAll(filepath.Dir(content), 0o755))
	f.must(os.CopyFS(content, os.DirFS(f.ws.Layout().ArtifactContentDir)))
	ws, err := storage.InitializeWorkspace(ctx, root)
	f.must(err)
	f.t.Cleanup(func() { ws.Close() })
	privateAccessDrain(f.t, ws)
	_, err = ws.DB().Exec(`UPDATE ra_private_control SET mode='on'`)
	f.must(err)
	f.retire(ws)
	return ws
}

func (f *privateAccessSmokeFixture) retire(ws *storage.Workspace) {
	f.t.Helper()
	result, err := storage.RetirePrivateAccessLegacyForTest(context.Background(), ws)
	f.must(err)
	if !result.Complete {
		f.t.Fatalf("retirement incomplete: %+v", result)
	}
	var legacy int
	f.must(ws.DB().QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type='table' AND name GLOB 'resource_access_*'
AND name NOT IN ('resource_access_epoch','resource_access_atom_bodies')`).Scan(&legacy))
	if legacy != 0 {
		f.t.Fatalf("%d legacy tables survived the drop", legacy)
	}
	requireSmokeSettled(f, ws)
}

func runPrivateAccessSmokeMatrix(t *testing.T, dropped bool) {
	legacyaccessguard.Install()
	f := newPrivateAccessSmokeFixture(t)
	f.dropped = dropped
	f.prepareSmokeClones()
	cases := append(privateAccessSmokeCases(), privateAccessSmokeWriteCases()...)
	if len(cases) != 14 {
		t.Fatalf("smoke matrix has %d cases, want 14", len(cases))
	}
	run := func() map[string]string {
		results := map[string]string{}
		for _, c := range cases {
			for _, actor := range privateAccessSmokeActors {
				value, err := c.read(f.reader(actor), f)
				key := c.group + " " + c.name + " as " + actor
				if err != nil {
					results[key] = "error: " + err.Error()
					continue
				}
				results[key] = smokeJSON(value)
			}
		}
		return results
	}

	f.exec(`UPDATE ra_private_control SET mode='off'`)
	goldenEpoch := f.epoch()
	f.pass = smokeGoldenPass
	golden := run()
	if f.epoch() != goldenEpoch {
		t.Fatalf("golden reads changed the access epoch: %d -> %d", goldenEpoch, f.epoch())
	}
	for actor, want := range map[string]string{
		"owner":    `["thread allowed","card allowed","thread allowed"]`,
		"stranger": `["thread denied","card denied","thread allowed"]`,
	} {
		if got := golden["S1 unpinned selector values as "+actor]; got != want {
			t.Fatalf("selector golden for %s = %s, want %s", actor, got, want)
		}
	}
	f.exec(`UPDATE ra_private_control SET mode='on'`)
	// The reader switch is the only change between the two passes.
	if f.epoch() != goldenEpoch+1 {
		t.Fatalf("data changed between golden and settled passes: epoch %d -> %d", goldenEpoch, f.epoch())
	}
	if dropped {
		ws := f.droppedCopy("matrix")
		f.ws, f.store = ws, NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
		goldenEpoch = f.epoch() - 1
	}
	var settled bool
	f.must(f.ws.DB().QueryRow(`SELECT mode='on' AND (SELECT enabled FROM ra_private_independent) AND NOT EXISTS(SELECT 1 FROM ra_private_pending_scan) FROM ra_private_control`).Scan(&settled))
	if !settled {
		t.Fatal("independent projection is not settled")
	}
	guard := legacyaccessguard.Enable(f.ws.Layout().DatabasePath)
	f.pass = smokeSettledPass
	independent := run()
	denied := guard.Stop()
	if len(denied) != 0 {
		t.Errorf("settled consumers read the legacy ledger: %s", strings.Join(denied, "; "))
	}
	for _, c := range cases {
		for _, actor := range privateAccessSmokeActors {
			key := c.group + " " + c.name + " as " + actor
			if strings.HasPrefix(golden[key], "error:") {
				t.Errorf("%s: golden read failed: %s", key, golden[key])
				continue
			}
			if golden[key] != independent[key] {
				t.Errorf("%s differs from the pre-drop result\ngolden:  %s\nsettled: %s", key, golden[key], independent[key])
			}
		}
	}
	if f.epoch() != goldenEpoch+1 {
		t.Fatalf("settled reads changed the access epoch")
	}
}

func privateAccessSmokeCases() []privateAccessSmokeCase {
	return []privateAccessSmokeCase{
		// S1: scoped rows, inbox, streams, ad hoc selectors, pending proofs and admission.
		{"S1", "scoped rows, inbox and event streams", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			events, err := f.rows(ctx, `SELECT id FROM events WHERE id LIKE 'smoke-%' ORDER BY id`)
			if err != nil {
				return nil, err
			}
			page, err := f.store.ListEventStreamPage(ctx, EventListFilter{}, EventCursor{})
			if err != nil {
				return nil, err
			}
			var streamed []string
			for _, event := range page.Events {
				if id, _ := event["id"].(string); strings.HasPrefix(id, "smoke-") {
					streamed = append(streamed, id)
				}
			}
			inbox, err := f.store.ListDerivedInboxItems(ctx, DerivedInboxListFilter{RecipientActorID: "owner", Limit: 50})
			if err != nil {
				return nil, err
			}
			return []any{events, streamed, len(inbox)}, nil
		}},
		{"S1", "ad hoc selectors and pending read proofs", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			return f.pinned(ctx, func(ctx context.Context) (any, error) {
				var decisions []bool
				for _, ref := range [][2]string{{"thread", f.privateThread}, {"thread", f.publicThread}, {"event", "smoke-typed"}} {
					decisions = append(decisions, f.store.CanAccessResource(ctx, ref[0], ref[1]))
				}
				rows, err := f.rows(ctx, `SELECT id FROM events WHERE id LIKE 'smoke-%' ORDER BY id`)
				return []any{decisions, rows}, err
			})
		}},
		{"S1", "unpinned selector values", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			// HTTP selectors are checked before any read snapshot is pinned;
			// the check proves the reader inside its own read transaction.
			if _, pinned := ctx.Value(pinnedDenialKey{}).(pinnedDenial); pinned {
				return nil, fmt.Errorf("selector context is pinned")
			}
			var out []any
			for _, value := range []string{"thread:" + f.privateThread, "card:" + f.privateCard, "thread:" + f.publicThread} {
				err := f.store.CheckResourceValues(ctx, map[string]any{"thread_id": value})
				if err != nil && !errors.Is(err, ErrNotFound) {
					return nil, err
				}
				out = append(out, value[:strings.Index(value, ":")]+" "+map[bool]string{true: "allowed", false: "denied"}[err == nil])
			}
			return out, nil
		}},
		{"S1", "admission", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			var decisions []bool
			for _, ref := range [][2]string{{"thread", f.privateThread}, {"thread", f.publicThread}, {"card", f.privateCard},
				{"document", f.privateDoc}, {"document", f.publicDoc}, {"event", "smoke-private"}, {"event", "smoke-typed"}, {"event", "smoke-public"}} {
				decisions = append(decisions, f.store.CanAccessResource(ctx, ref[0], ref[1]))
			}
			return decisions, nil
		}},
		// S2: request and overview snapshots, receipts and historical wakeups.
		{"S2", "request and overview snapshots", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			return f.pinned(ctx, func(ctx context.Context) (any, error) {
				boards, _, err := f.store.ListBoards(ctx, BoardListFilter{SkipSummaries: true})
				if err != nil {
					return nil, err
				}
				var titles []string
				for _, board := range boards {
					titles = append(titles, fmt.Sprint(board.Board["title"]))
				}
				return titles, nil
			})
		}},
		{"S2", "receipt snapshots and replay", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			var out []any
			for _, thread := range []string{f.privateThread, f.publicThread} {
				page, err := f.store.ListReceiptStreamPage(ctx, thread, ReceiptStreamCursor{})
				if err != nil {
					out = append(out, "denied")
					continue
				}
				var ids []string
				for _, wakeup := range page.Wakeups {
					ids = append(ids, wakeup.WakeupID)
				}
				out = append(out, ids, page.ThreadDenied)
			}
			return out, nil
		}},
		{"S2", "historical wakeups", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			wakeups, err := f.store.ListAgentWakeups(ctx, AgentWakeupListFilter{TargetActorID: "owner"})
			if err != nil {
				return nil, err
			}
			var ids []string
			for _, wakeup := range wakeups {
				ids = append(ids, wakeup.WakeupID)
			}
			return ids, nil
		}},
		// S3: reference and revision routing, boards and delivery, search and aliases.
		{"S3", "reference and revision routing", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			var out []string
			for _, ref := range []string{"thread:" + f.privateThread, "thread:" + f.publicThread, "card:" + f.privateCard, "document:" + f.publicDoc} {
				resolved, err := f.store.ResolveResourceRef(ctx, ResourceRefInput{Ref: ref})
				if err != nil {
					out = append(out, "unresolved")
					continue
				}
				out = append(out, resolved.Type+":"+resolved.ID)
			}
			revisions, err := f.store.ListCardRevisions(ctx, f.privateCard, 10, "")
			if err != nil {
				out = append(out, "revisions denied")
			} else {
				out = append(out, fmt.Sprint(len(revisions.Revisions)))
			}
			return out, nil
		}},
		{"S3", "boards and delivery", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			boards, _, err := f.store.ListBoards(ctx, BoardListFilter{})
			if err != nil {
				return nil, err
			}
			var out []string
			for _, board := range boards {
				out = append(out, fmt.Sprint(board.Board["title"]), smokeJSON(board.Summary))
			}
			if _, err := f.store.GetBoardSummary(ctx, f.privateBoard["id"].(string)); err != nil {
				out = append(out, "summary denied")
			}
			return out, nil
		}},
		{"S3", "document search and event alias", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			docs, _, err := f.store.SearchDocuments(ctx, DocumentSearchFilter{Query: "findings"})
			if err != nil {
				return nil, err
			}
			var out []string
			for _, doc := range docs {
				out = append(out, fmt.Sprint(doc["title"]))
			}
			resolved, err := f.store.ResolveResourceRef(ctx, ResourceRefInput{Ref: "event:smoke-private-alias"})
			if err != nil {
				out = append(out, "alias unresolved")
			} else {
				out = append(out, resolved.ID)
			}
			return out, nil
		}},
	}
}
