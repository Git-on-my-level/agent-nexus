package server

import (
	"agent-nexus-core/internal/primitives"
	"context"
	"reflect"
	"testing"
	"time"
)

// Reference reader replays every public event body using the pre-specialization API.
type fullProjectionReader struct{ *primitives.Store }

func (s fullProjectionReader) ListProjectionEvents(ctx context.Context, id string, _ []string) ([]map[string]any, error) {
	return s.ListEventsByThread(ctx, id)
}

func TestProjectionEventsMatchFullReplayWithLateEvents(t *testing.T) {
	h := newPrimitivesTestServer(t)
	ctx := context.Background()
	s := h.primitiveStore.(*primitives.Store)
	thread, err := s.CreateThread(ctx, "author", map[string]any{"title": "Projection parity"})
	if err != nil {
		t.Fatal(err)
	}
	id := thread.Thread["id"].(string)
	now := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	event := func(eid, kind, ts, body string) {
		t.Helper()
		_, err := h.workspace.DB().Exec("INSERT INTO events(id,type,ts,actor_id,thread_id,refs_json,payload_json) VALUES(?,?,?,'author',?,'[]',?)", eid, kind, ts, id, body)
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(wantInbox int) {
		t.Helper()
		snapshot := func(store PrimitiveStore) (primitives.DerivedTopicProjection, []primitives.DerivedInboxItem) {
			t.Helper()
			if err := refreshDerivedTopicProjection(ctx, handlerOptions{primitiveStore: store}, id, now, "author"); err != nil {
				t.Fatal(err)
			}
			projection, err := s.GetDerivedTopicProjection(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			items, err := s.ListDerivedInboxItems(ctx, primitives.DerivedInboxListFilter{ThreadID: id, Limit: 50})
			if err != nil {
				t.Fatal(err)
			}
			return projection, items
		}
		want, items := snapshot(fullProjectionReader{s})
		got, actual := snapshot(s)
		if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(actual, items) || got.InboxCount != wantInbox {
			t.Fatalf("inbox=%d want %d; projection equal=%v, items equal=%v", got.InboxCount, wantInbox, reflect.DeepEqual(got, want), reflect.DeepEqual(actual, items))
		}
		if got.LastActivityAt != "2026-01-04T00:00:00Z" || got.LatestStaleExceptionAt != "2026-01-03T00:00:00Z" {
			t.Fatalf("incorrect projection clocks: %s %s", got.LastActivityAt, got.LatestStaleExceptionAt)
		}
	}
	event("activity", "card_updated", "2026-01-04T00:00:00Z", `{"payload":{"patch":{"source_refs":[{"title":"legacy"}]}}}`)
	event("stale", "exception_raised", "2026-01-03T00:00:00Z", `{"subtype":"stale_topic"}`)
	event("request", "human_attention_requested", "2026-01-01T00:00:00Z", `{"payload":{"kind":"ask","title":"Confirm?","requester_actor_id":"author","recipient_actor_id":"reader","response_proposals":["Yes","No"]}}`)
	check(1)
	event("late-withdrawal", "human_attention_withdrawn", "2026-01-02T00:00:00Z", `{"payload":{"request_event_id":"request"}}`)
	check(0)
}
