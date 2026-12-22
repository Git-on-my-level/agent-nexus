package primitives

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func watcherID(key string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("watcher-health:"+key)).String()
}

func watcherLoopFixture(t *testing.T, s *Store, ctx context.Context, now time.Time) string {
	t.Helper()
	if _, err := s.db.ExecContext(ctx, `UPDATE agents SET metadata_json=json_set(metadata_json,'$.wake_registration',json_object('actor_id',actor_id,'handle',username,'workspace_bindings',json_array(json_object('workspace_id','ws_main','enabled',json('true'))))) WHERE actor_id IN ('placer','preferred')`); err != nil {
		t.Fatal(err)
	}
	w, err := s.CreateWork(ctx, "placer", "", map[string]any{"title": "Recurring audit", "assignee": "actor:placer", "cadence": map[string]any{"every_seconds": 60}})
	if err != nil {
		t.Fatal(err)
	}
	id := workString(w["id"])
	_, err = s.db.ExecContext(ctx, `UPDATE work_metadata SET metadata_json=json_set(metadata_json,'$.cadence_set_at',?) WHERE card_id=?`, loopTS(now), id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
func watcherStep(t *testing.T, s *Store, ctx context.Context, at time.Time) {
	t.Helper()
	if err := s.MaintainLoopHealth(ctx, at, DefaultWatcherHealthConfig()); err != nil {
		t.Fatal(err)
	}
}
func watcherCount(t *testing.T, s *Store, typ string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM events WHERE type=?`, typ).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
func watcherReceipt(t *testing.T, s *Store, ctx context.Context, id string, at time.Time, outcome string, stop bool) {
	t.Helper()
	_, err := s.AppendEvent(ctx, "placer", map[string]any{"id": watcherID(fmt.Sprint(id, at)), "ts": loopTS(at), "type": "run_recorded", "summary": "Audit receipt", "refs": []string{"card:" + id}, "payload": map[string]any{"run_id": loopTS(at), "outcome": outcome, "stop_rule_triggered": stop}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, `UPDATE events SET ts=? WHERE id=?`, loopTS(at), watcherID(fmt.Sprint(id, at))); err != nil {
		t.Fatal(err)
	}
}
func TestWatcherLoopEscalatesFallsBackAndRecovers(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	id := watcherLoopFixture(t, s, ctx, now)
	// A recently active agent remains the owner at the digest stage.
	if _, err := s.AppendEvent(ctx, "placer", map[string]any{"type": "message_posted", "refs": []string{}, "summary": "Working", "payload": map[string]any{"text": "Working"}}); err != nil {
		t.Fatal(err)
	}
	watcherStep(t, s, ctx, now.Add(3*time.Minute))
	if got := watcherNotices(t, s, ctx, "placer", false); len(got) != 0 {
		t.Fatal("early alarm", got)
	}
	watcherStep(t, s, ctx, now.Add(4*time.Minute))
	if got := watcherNotices(t, s, ctx, "placer", false); len(got) != 1 {
		t.Fatal("missing agent digest", got)
	}
	watcherStep(t, s, ctx, now.Add(6*time.Minute))
	if got := watcherNotices(t, s, ctx, "placer", false); len(got) != 2 {
		t.Fatal("missing decide escalation", got)
	}
	if n := watcherCount(t, s, "human_attention_requested"); n != 0 {
		t.Fatal("active agent decide opened an ask", n)
	}
	// Inactive assignee leaves a no-reply Watch item.
	at := now.Add(2 * time.Hour)
	watcherStep(t, s, ctx, at)
	watcherStep(t, s, ctx, at)
	check := func(want int) {
		t.Helper()
		b := briefBuild{s: s, ctx: WithRequestAccessScope(ctx, AccessScope{ActorID: "human"}), reader: BriefReader{Kind: "human", ActorID: "human"}, now: at}
		items, _, err := b.fyi()
		if err != nil || len(items) != want || watcherCount(t, s, "human_attention_requested") != 0 {
			t.Fatal(items, err)
		}
	}
	check(1)
	watcherReceipt(t, s, ctx, id, at.Add(time.Minute), "measured", false)
	watcherStep(t, s, ctx, at.Add(time.Minute))
	check(0)
}

func TestWatcherHumanOwnedLoopUsesWatch(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	id := watcherLoopFixture(t, s, ctx, now)
	if _, err := s.db.ExecContext(ctx, `UPDATE cards SET assignee='actor:human' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	watcherStep(t, s, ctx, now.Add(6*time.Minute))
	if got := watcherNotices(t, s, ctx, "human", false); len(got) != 1 || got[0].Title != missingReceiptReason+" No active agent is available to repair this loop. No reply needed." || watcherCount(t, s, "human_attention_requested") != 0 {
		t.Fatal(got)
	}
}

func TestWatcherStopRuleAsksOnceAndClearsOnReceipt(t *testing.T) {
	for _, timer := range []bool{false, true} {
		t.Run(fmt.Sprint(timer), func(t *testing.T) {
			s, ctx := attentionFixture(t)
			now := time.Now().UTC()
			id := watcherLoopFixture(t, s, ctx, now)
			if timer {
				if _, err := s.db.ExecContext(ctx, `UPDATE work_metadata SET metadata_json=json_set(metadata_json,'$.cadence.stop_after_unhealthy_seconds',120) WHERE card_id=?`, id); err != nil {
					t.Fatal(err)
				}
			} else {
				watcherReceipt(t, s, ctx, id, now, "infra_error", true)
			}
			watcherStep(t, s, ctx, now.Add(5*time.Minute))
			watcherStep(t, s, ctx, now.Add(5*time.Minute))
			if n := watcherCount(t, s, "human_attention_requested"); n != 1 {
				t.Fatal("stop ask", n)
			}
			watcherReceipt(t, s, ctx, id, now.Add(6*time.Minute), "measured", false)
			watcherStep(t, s, ctx, now.Add(6*time.Minute))
			if n := watcherCount(t, s, "human_attention_withdrawn"); n != 1 {
				t.Fatal("recovery", n)
			}
		})
	}
}
func TestWatcherAlarmWritesRollbackTogether(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	id := watcherLoopFixture(t, s, ctx, now)
	watcherReceipt(t, s, ctx, id, now, "infra_error", true)
	_, err := s.db.ExecContext(ctx, `CREATE TRIGGER fail_health_reminder BEFORE INSERT ON events WHEN NEW.type='message_posted' BEGIN SELECT RAISE(ABORT,'injected'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.MaintainLoopHealth(ctx, now.Add(2*time.Hour), DefaultWatcherHealthConfig()); err == nil {
		t.Fatal("expected failure")
	}
	if n := watcherCount(t, s, "human_attention_requested"); n != 0 {
		t.Fatal("partial ask", n)
	}
	if _, err = s.db.ExecContext(ctx, `DROP TRIGGER fail_health_reminder`); err != nil {
		t.Fatal(err)
	}
	if err = s.MaintainLoopHealth(ctx, now.Add(2*time.Hour), DefaultWatcherHealthConfig()); err != nil {
		t.Fatal(err)
	}
	if n := watcherCount(t, s, "human_attention_requested"); n != 1 {
		t.Fatal("retry", n)
	}
}

func TestWatcherStopRuleValidation(t *testing.T) {
	for _, v := range []any{true, false, "true", 1, nil} {
		e := map[string]any{"summary": "Receipt", "refs": []string{"card:loop"}, "payload": map[string]any{"run_id": "r", "outcome": "measured", "stop_rule_triggered": v}}
		err := ValidateRunRecorded(e)
		_, valid := v.(bool)
		if (err == nil) != valid {
			t.Fatalf("value=%v error=%v", v, err)
		}
	}
	for _, v := range []any{60, 3155760000, 59, 3155760001, "60"} {
		err := validateLoopMetadata(map[string]any{"cadence": map[string]any{"every_seconds": 60, "stop_after_unhealthy_seconds": v}})
		n, ok := v.(int)
		valid := ok && n >= 60 && n <= 3155760000
		if (err == nil) != valid {
			t.Fatalf("timer=%v error=%v", v, err)
		}
	}
}

func TestWatcherClosedAskReraisesOnlyWhenDue(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	id := watcherLoopFixture(t, s, ctx, now)
	watcherReceipt(t, s, ctx, id, now, "infra_error", true)
	cfg := DefaultWatcherHealthConfig()
	if err := s.MaintainLoopHealth(ctx, now.Add(2*time.Hour), cfg); err != nil {
		t.Fatal(err)
	}
	var ask string
	if err := s.db.QueryRowContext(ctx, `SELECT ask_id FROM watcher_health WHERE alarm_key=?`, "loop:"+id).Scan(&ask); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AppendHumanAttentionWithdrawal(ctx, "system", ask, map[string]any{"payload": map[string]any{"reason": "Human follow-through recorded"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.MaintainLoopHealth(ctx, now.Add(2*time.Hour+time.Minute), cfg); err != nil {
		t.Fatal(err)
	}
	if n := watcherCount(t, s, "human_attention_requested"); n != 1 {
		t.Fatal("immediate duplicate", n)
	}
	if err := s.MaintainLoopHealth(ctx, now.Add(3*time.Hour), cfg); err != nil {
		t.Fatal(err)
	}
	if n := watcherCount(t, s, "human_attention_requested"); n != 2 {
		t.Fatal("persistent incident not raised", n)
	}
}

func TestWatcherFailingAndStalledDebounce(t *testing.T) {
	for _, state := range []string{"failing", "stalled"} {
		t.Run(state, func(t *testing.T) {
			s, ctx := attentionFixture(t)
			now := time.Now().UTC()
			id := watcherLoopFixture(t, s, ctx, now)
			if state == "failing" {
				watcherReceipt(t, s, ctx, id, now.Add(-time.Minute), "infra_error", false)
				watcherReceipt(t, s, ctx, id, now, "infra_error", false)
			} else {
				if _, err := s.db.ExecContext(ctx, `UPDATE work_metadata SET metadata_json=json_set(metadata_json,'$.goal',json_object('metric','score','direction','up','target',1)) WHERE card_id=?`, id); err != nil {
					t.Fatal(err)
				}
				watcherReceipt(t, s, ctx, id, now, "measured", false)
			}
			watcherStep(t, s, ctx, now)
			watcherStep(t, s, ctx, now.Add(time.Minute))
			var level string
			if err := s.db.QueryRowContext(ctx, `SELECT level FROM watcher_health WHERE card_id=?`, id).Scan(&level); err != nil || level != "" {
				t.Fatal(level, err)
			}
			watcherStep(t, s, ctx, now.Add(2*time.Minute))
			if err := s.db.QueryRowContext(ctx, `SELECT level FROM watcher_health WHERE card_id=?`, id).Scan(&level); err != nil || level != "digest" {
				t.Fatal(level, err)
			}
			if state == "stalled" {
				watcherReceipt(t, s, ctx, id, now.Add(3*time.Minute), "measured", false)
			}
			watcherStep(t, s, ctx, now.Add(4*time.Minute))
			if got := watcherNotices(t, s, ctx, "placer", false); len(got) != 2 || !strings.Contains(got[1].Title, "Loop is "+state) {
				t.Fatal(state, got)
			}
			if watcherCount(t, s, "human_attention_requested") != 0 {
				t.Fatal("unexpected recovery ask")
			}
		})
	}
}

func TestWatcherOneFailedCardDoesNotBlockOtherAlarms(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	bad := watcherLoopFixture(t, s, ctx, now)
	good := watcherLoopFixture(t, s, ctx, now)
	_, err := s.db.ExecContext(ctx, `CREATE TRIGGER reject_one_alarm BEFORE INSERT ON events WHEN NEW.type='message_posted' AND json_extract(NEW.refs_json,'$[0]')='card:`+bad+`' BEGIN SELECT RAISE(ABORT,'one alarm failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.MaintainLoopHealth(ctx, now.Add(6*time.Minute), DefaultWatcherHealthConfig()); err == nil {
		t.Fatal("expected one card failure")
	}
	var level string
	if err = s.db.QueryRowContext(ctx, `SELECT level FROM watcher_health WHERE card_id=?`, good).Scan(&level); err != nil || level != "decide" {
		t.Fatal("unrelated alarm starved", level, err)
	}
}

type watcherNotice struct{ Title string }

func watcherNotices(t *testing.T, s *Store, ctx context.Context, actor string, asks bool) []watcherNotice {
	t.Helper()
	query := `SELECT COALESCE(json_extract(e.payload_json,'$.summary'),'') FROM events e
		WHERE e.type='message_posted' AND e.actor_id='system'
		AND json_extract(e.payload_json,'$.payload.source')='watcher_health'
		AND json_extract(e.payload_json,'$.payload.recipient_actor_id')=?`
	if asks {
		query = `SELECT json_extract(e.payload_json,'$.payload.title') FROM events e
			WHERE e.type='human_attention_requested' AND e.actor_id='system'
			AND json_extract(e.payload_json,'$.payload.recipient_actor_id')=?
			AND NOT EXISTS(SELECT 1 FROM human_attention_request_resolutions r WHERE r.request_event_id=e.id)`
	}
	rows, err := s.db.QueryContext(WithRequestAccessScope(ctx, AccessScope{ActorID: actor}), query, actor)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []watcherNotice
	for rows.Next() {
		var notice watcherNotice
		if err := rows.Scan(&notice.Title); err != nil {
			t.Fatal(err)
		}
		out = append(out, notice)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestWatcherHiddenParentClosesAskAndRestoreResumes(t *testing.T) {
	for _, parent := range []string{"boards", "topics"} {
		for _, field := range []string{"archived_at", "trashed_at"} {
			t.Run(parent+"/"+field, func(t *testing.T) {
				s, ctx := attentionFixture(t)
				now := time.Now().UTC()
				id := watcherLoopFixture(t, s, ctx, now)
				exec := func(q string, args ...any) {
					t.Helper()
					if _, err := s.db.ExecContext(ctx, q, args...); err != nil {
						t.Fatal(err)
					}
				}
				where := "id=(SELECT board_id FROM cards WHERE id=?)"
				if parent == "topics" {
					exec(`INSERT INTO topics(id,handle,title,summary,extensions_json,provenance_json,created_at,created_by,updated_at,updated_by) VALUES(?, 'project','Project','','{}','{}','now','placer','now','placer')`, id)
					exec(`UPDATE work_metadata SET metadata_json=json_set(metadata_json,'$.project_ref','topic:project') WHERE card_id=?`, id)
					where = "id=?"
				}
				watcherReceipt(t, s, ctx, id, now, "infra_error", true)
				at := now.Add(2 * time.Hour)
				watcherStep(t, s, ctx, at)
				if got := watcherNotices(t, s, ctx, "human", true); len(got) != 1 {
					t.Fatal("missing initial ask", got)
				}
				update := "UPDATE " + parent + " SET " + field + "=? WHERE " + where
				exec(update, loopTS(at), id)
				watcherStep(t, s, ctx, at.Add(time.Minute))
				watcherStep(t, s, ctx, at.Add(24*time.Hour))
				if got := watcherNotices(t, s, ctx, "human", true); len(got) != 0 || watcherCount(t, s, "human_attention_requested") != 1 {
					t.Fatal("hidden loop still watched", got)
				}
				exec(update, nil, id)
				watcherStep(t, s, ctx, at.Add(25*time.Hour))
				if got := watcherNotices(t, s, ctx, "human", true); len(got) != 1 || watcherCount(t, s, "human_attention_requested") != 2 {
					t.Fatal("restored loop not watched", got)
				}
			})
		}
	}
}
