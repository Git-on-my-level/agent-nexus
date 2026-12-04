package primitives

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"agent-nexus-core/internal/testutil/privateaccessfixture"
)

func TestDocumentSearchAndRevisionResolutionWithoutLegacyCatalog(t *testing.T) {
	ctx := context.Background()
	ws := privateaccessfixture.Open(ctx, t)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	create := func(title string) map[string]any {
		t.Helper()
		doc, _, err := s.CreateDocument(ctx, "owner", map[string]any{"title": title}, "sharedneedle", "text", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateDocumentComment(ctx, "owner", anyStringValue(doc["id"]), "commentneedle", ""); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	create("Public one")
	create("Public two")
	protected := create("Protected")
	if _, err := s.PatchThread(ctx, "owner", anyStringValue(protected["thread_id"]), map[string]any{"pm_actor_id": "owner"}, nil); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		done, err := s.repairAggregateSearchOne(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
	}
	privateAccessDrain(t, ws)
	privateaccessfixture.Prepare(t, ws)
	privateAccessDrain(t, ws)
	type query struct{ actor, term, engine string }
	type results struct {
		rows    []map[string]any
		mode    string
		more    bool
		resolve bool
	}
	run := func(base context.Context) map[query]results {
		t.Helper()
		got := map[query]results{}
		for _, mode := range []string{"true", "false"} {
			t.Setenv("ANX_INDEPENDENT_DOCUMENT_SEARCH", mode)
			for _, actor := range []string{"owner", "stranger"} {
				scope := WithRequestAccessScope(base, AccessScope{ActorID: actor})
				revision := ResourceRefInput{Type: "document_revision", Ref: revisionHandle(anyStringValue(protected["handle"]), 1)}
				resolved, err := s.ResolveResourceRef(scope, revision)
				if err != nil && !errors.Is(err, ErrNotFound) {
					t.Fatal(err)
				}
				resolves := resolved.ID != ""
				for _, term := range []string{"commentneedle", "sharedneedle"} {
					limit := 1
					coverage := DocumentSearchCoverage{}
					filter := DocumentSearchFilter{Query: term, Limit: &limit, Coverage: &coverage}
					var rows []map[string]any
					more := false
					for i := 0; i < 4; i++ {
						page, next, err := s.SearchDocuments(scope, filter)
						if err != nil {
							t.Fatalf("search actor=%s term=%s engine=%s: %v", actor, term, mode, err)
						}
						rows = append(rows, page...)
						if next == "" {
							break
						}
						if i == 3 {
							t.Fatal("search continuation did not terminate")
						}
						more = true
						filter.Cursor = next
					}
					got[query{actor, term, mode}] = results{rows, coverage.Mode, more, resolves}
				}
			}
		}
		return got
	}
	want := run(ctx)
	for q, got := range want {
		if (got.mode == "independent") != (q.engine == "true") || !got.more ||
			q.actor == "stranger" && (got.resolve || len(got.rows) != 2) ||
			q.actor == "owner" && (!got.resolve || len(got.rows) != 3) {
			t.Fatalf("invalid released search result for %+v: %+v", q, got)
		}
	}
	privateAccessExec(t, ws, `UPDATE ra_private_control SET mode='on'`)
	privateaccessfixture.DropLegacy(ctx, t, ws)
	for q, got := range run(WithPrivateAccessIndex(ctx)) {
		if !reflect.DeepEqual(got, want[q]) {
			t.Errorf("search %+v differs after removing the legacy catalog: got %+v, released %+v", q, got, want[q])
		}
	}
}
