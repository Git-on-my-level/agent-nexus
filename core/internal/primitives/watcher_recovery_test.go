package primitives

import (
	"strings"
	"testing"
	"time"
)

func TestWatcherRecoveryCoalescesSweepAndLaterAlarms(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	loop := func(title string, start time.Time) string {
		t.Helper()
		id := watcherLoopFixture(t, s, ctx, start)
		if _, err := s.db.ExecContext(ctx, `UPDATE cards SET title=?,assignee=? WHERE id=?`, title, "actor:human", id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := loop("First audit", now)
	second := loop("Second audit", now)
	third := loop("Later audit", now.Add(2*time.Minute))
	check := func(names ...string) {
		t.Helper()
		notices := watcherNotices(t, s, ctx, "human", true)
		if len(notices) != 1 {
			t.Fatalf("expected one open recovery question, got %#v", notices)
		}
		var situation string
		if err := s.db.QueryRowContext(ctx, `
			SELECT json_extract(payload_json,'$.payload.situation') FROM events
			WHERE type='human_attention_requested'
			AND NOT EXISTS(SELECT 1 FROM human_attention_request_resolutions WHERE request_event_id=events.id)`).Scan(&situation); err != nil {
			t.Fatal(err)
		}
		if notices[0].Title != "Check these loops and their run receipts?" || strings.Count(situation, "No run receipt arrived") != len(names) {
			t.Fatalf("unexpected receipt diagnosis: %q %q", notices[0].Title, situation)
		}
		for _, name := range []string{"First audit", "Second audit", "Later audit"} {
			joined := notices[0].Title + situation
			want := false
			for _, expected := range names {
				want = want || name == expected
			}
			if strings.Contains(joined, name) != want {
				t.Fatalf("unexpected membership for %q in %q", name, joined)
			}
		}
	}
	watcherStep(t, s, ctx, now.Add(6*time.Minute))
	check("First audit", "Second audit")
	if n := watcherCount(t, s, "human_attention_requested"); n != 1 {
		t.Fatalf("same-pass alarm count = %d", n)
	}
	watcherStep(t, s, ctx, now.Add(8*time.Minute))
	check("First audit", "Second audit", "Later audit")
	watcherStep(t, s, ctx, now.Add(8*time.Minute))
	if n := watcherCount(t, s, "human_attention_requested"); n != 2 {
		t.Fatalf("unchanged sweep created another ask: %d", n)
	}

	watcherReceipt(t, s, ctx, first, now.Add(9*time.Minute), "measured", false)
	watcherStep(t, s, ctx, now.Add(9*time.Minute))
	check("Second audit", "Later audit")
	for _, id := range []string{second, third} {
		watcherReceipt(t, s, ctx, id, now.Add(10*time.Minute), "measured", false)
	}
	watcherStep(t, s, ctx, now.Add(10*time.Minute))
	if got := watcherNotices(t, s, ctx, "human", true); len(got) != 0 {
		t.Fatalf("recovered loops left a Decide question: %#v", got)
	}
}

func TestWatcherRecoveryMixedGroupKeepsGeneralCopy(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	ids := []string{watcherLoopFixture(t, s, ctx, now), watcherLoopFixture(t, s, ctx, now)}
	for i, title := range []string{"Silent audit", "Broken audit"} {
		if _, err := s.db.ExecContext(ctx, `UPDATE cards SET title=?,assignee=? WHERE id=?`, title, "actor:human", ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	watcherReceipt(t, s, ctx, ids[1], now.Add(time.Minute), "infra_error", false)
	watcherReceipt(t, s, ctx, ids[1], now.Add(2*time.Minute), "infra_error", false)
	watcherStep(t, s, ctx, now.Add(2*time.Minute))
	watcherStep(t, s, ctx, now.Add(8*time.Minute))
	notices := watcherNotices(t, s, ctx, "human", true)
	if len(notices) != 1 || notices[0].Title != "Restore reliable runs for these loops?" {
		t.Fatalf("mixed group must keep the general question: %#v", notices)
	}
	var situation string
	if err := s.db.QueryRowContext(ctx, `
		SELECT json_extract(payload_json,'$.payload.situation') FROM events
		WHERE type='human_attention_requested'
		AND NOT EXISTS(SELECT 1 FROM human_attention_request_resolutions WHERE request_event_id=events.id)`).Scan(&situation); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(situation, "Silent audit: No run receipt arrived") || !strings.Contains(situation, "Broken audit: Loop is failing") {
		t.Fatalf("each loop must keep its own reason: %q", situation)
	}
}
