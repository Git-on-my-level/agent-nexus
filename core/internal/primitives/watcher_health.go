package primitives

import (
	"agent-nexus-core/internal/askpresentation"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"agent-nexus-core/internal/actors"
	"github.com/google/uuid"
)

// WatcherHealthConfig controls alarm delivery, never the promise/health fold.
type WatcherHealthConfig struct {
	LoopDigestCadences, LoopDecideCadences        int
	AgentActivityWithin, RepeatInitial, RepeatMax time.Duration
}

func DefaultWatcherHealthConfig() WatcherHealthConfig {
	return WatcherHealthConfig{LoopDigestCadences: 2, LoopDecideCadences: 4, AgentActivityWithin: time.Hour, RepeatInitial: time.Hour, RepeatMax: 24 * time.Hour}
}

type watcherAlarm struct {
	Key, Card, Since, Level, Recipient, Ask, Next, Thread string
	Episode, Raises                                       int
}

// Alarm writes take the writer through the nonblocking maintenance protocol so
// foreground requests keep priority. On contention the slice yields and is
// retried with backoff; nested event/attention helpers become savepoints.
func (s *Store) watcherWriteTransaction(ctx context.Context, run func(context.Context, *accessTx) error) error {
	delay := 5 * time.Millisecond
	for attempt := 0; ; attempt++ {
		err := s.db.MaintenanceWriteTransaction(ctx, watcherWriterWait, run)
		if err == nil || !sqliteBusyOrLocked(err) || attempt >= watcherWriterAttempts || ctx.Err() != nil {
			return err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		delay = min(delay*2, 250*time.Millisecond)
	}
}

const (
	watcherWriterWait     = 50 * time.Millisecond
	watcherWriterAttempts = 60
	watcherSweepPage      = 25
)

// MaintainLoopHealth walks indexed loop identities and existing alarm rows in
// pages of 25. The cursor rotates, so an unhealthy prefix cannot starve later
// loops; clean pages advance it in memory and it is persisted with the next
// write a sweep needs anyway (on restart a sweep resumes from that position). Every card is first evaluated on one read-only snapshot; only
// cards whose alarm state would change, and recovery asks that would change,
// are re-evaluated authoritatively in one short write slice. A steady-state
// sweep therefore never takes the writer. Card savepoints isolate failures.
func (s *Store) MaintainLoopHealth(ctx context.Context, now time.Time, cfg WatcherHealthConfig) error {
	var failures, dirtyFailures []error
	var after string
	var dirty []string
	var changes []watcherRecoveryChange
	recoveryDirty := false
	s.watcherSweep.Lock()
	defer s.watcherSweep.Unlock()
	err := s.db.ReadTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		ctx = withWatcherDryRun(ctx)
		var cardIDs []string
		var err error
		cardIDs, err = s.watcherSweepCards(ctx, tx)
		if err != nil {
			return err
		}
		if len(cardIDs) == watcherSweepPage {
			after = cardIDs[len(cardIDs)-1]
		}
		for _, id := range cardIDs {
			var change watcherRecoveryChange
			err := s.evaluateWatcherLoop(ctx, tx, id, now, cfg, &change)
			switch {
			case watcherWriteNeeded(err):
				dirty = append(dirty, id)
			case err != nil:
				failures = append(failures, err)
			default:
				changes = append(changes, change)
			}
		}
		if len(dirty) == 0 {
			err = s.reconcileWatcherRecovery(ctx, tx, changes)
			recoveryDirty = watcherWriteNeeded(err)
			if err != nil && !recoveryDirty {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return errors.Join(append(failures, err)...)
	}
	if len(dirty) == 0 && !recoveryDirty {
		s.watcherSweep.cursor, s.watcherSweep.loaded = after, true
		return errors.Join(failures...)
	}
	err = s.watcherWriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		dirtyFailures = nil
		all := append([]watcherRecoveryChange(nil), changes...)
		for _, id := range dirty {
			var change watcherRecoveryChange
			if err := s.maintainWatcherLoop(ctx, id, now, cfg, &change); err != nil {
				dirtyFailures = append(dirtyFailures, err)
				continue
			}
			all = append(all, change)
		}
		if len(dirty) > 0 || recoveryDirty {
			if err := s.reconcileWatcherRecovery(ctx, tx, all); err != nil {
				return err
			}
		}
		// Persist the in-memory round-robin position with this write.
		_, err := tx.ExecContext(ctx, `UPDATE watcher_health_cursor SET after_card_id=? WHERE singleton=1 AND after_card_id<>?`, after, after)
		return err
	})
	if err == nil {
		s.watcherSweep.cursor, s.watcherSweep.loaded = after, true
	}
	return errors.Join(append(append(failures, dirtyFailures...), err)...)
}

func (s *Store) watcherSweepCards(ctx context.Context, tx *accessTx) ([]string, error) {
	after := s.watcherSweep.cursor
	if !s.watcherSweep.loaded {
		if err := tx.QueryRowContext(ctx, `SELECT after_card_id FROM watcher_health_cursor WHERE singleton=1`).Scan(&after); err != nil {
			return nil, err
		}
	}
	ids, err := queryStrings(ctx, tx, `SELECT card_id FROM watcher_loop_candidates WHERE card_id>? ORDER BY card_id LIMIT 25`, after)
	if err != nil {
		return nil, err
	}
	active, err := queryStrings(ctx, tx, `SELECT card_id FROM watcher_health INDEXED BY idx_watcher_health_card WHERE card_id<>'' AND card_id>? ORDER BY card_id LIMIT 25`, after)
	if err != nil {
		return nil, err
	}
	ids = append(ids, active...)
	sort.Strings(ids)
	unique := []string{}
	for _, id := range ids {
		if len(unique) == 0 || unique[len(unique)-1] != id {
			unique = append(unique, id)
		}
	}
	return unique[:min(watcherSweepPage, len(unique))], nil
}

func loadWatcherAlarm(ctx context.Context, tx *accessTx, key, card string) (watcherAlarm, error) {
	a := watcherAlarm{Key: key, Card: card}
	if !watcherDryRun(ctx) {
		// Establish the row the recovery links update; writes are serialized.
		if _, err := tx.ExecContext(ctx, `INSERT INTO watcher_health(alarm_key,card_id) VALUES(?,?) ON CONFLICT DO NOTHING`, key, card); err != nil {
			return a, err
		}
	}
	err := tx.QueryRowContext(ctx, `SELECT unhealthy_since,episode,level,recipient,ask_id,raise_count,next_raise_at,thread_id FROM watcher_health WHERE alarm_key=?`, key).Scan(&a.Since, &a.Episode, &a.Level, &a.Recipient, &a.Ask, &a.Raises, &a.Next, &a.Thread)
	if errors.Is(err, sql.ErrNoRows) && watcherDryRun(ctx) {
		return a, nil
	}
	return a, err
}

// saveWatcherAlarm writes only a changed alarm. A dry run reports that a write
// is needed instead of writing; an absent row equals the blank alarm.
func saveWatcherAlarm(ctx context.Context, tx *accessTx, a watcherAlarm) error {
	// Internal clock state never leaves maintenance; recipient-scoped content
	// writes are checked separately before the state advances.
	ctx = CanonicalMaintenanceContext(ctx)
	current := watcherAlarm{Key: a.Key, Card: a.Card}
	err := tx.QueryRowContext(ctx, `SELECT unhealthy_since,episode,level,recipient,ask_id,raise_count,next_raise_at,thread_id FROM watcher_health WHERE alarm_key=?`, a.Key).Scan(&current.Since, &current.Episode, &current.Level, &current.Recipient, &current.Ask, &current.Raises, &current.Next, &current.Thread)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if current == a {
		return nil
	}
	if err := watcherWrite(ctx); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE watcher_health SET unhealthy_since=?,episode=?,level=?,recipient=?,ask_id=?,raise_count=?,next_raise_at=?,thread_id=? WHERE alarm_key=?`, a.Since, a.Episode, a.Level, a.Recipient, a.Ask, a.Raises, a.Next, a.Thread, a.Key)
	return err
}

func (s *Store) reconcileWatcherAlarm(ctx context.Context, tx *accessTx, a watcherAlarm, level, recipient, askKind string, thread, subject, reason string, evidence []string, now time.Time, cfg WatcherHealthConfig, change *watcherRecoveryChange) error {
	ask := askKind != ""
	var previousAskKind string
	if a.Ask != "" {
		err := tx.QueryRowContext(CanonicalMaintenanceContext(ctx), `SELECT COALESCE(json_extract(payload_json,'$.payload.watcher_health_kind'),'') FROM events WHERE id=?`, a.Ask).Scan(&previousAskKind)
		if errors.Is(err, sql.ErrNoRows) {
			a.Ask = ""
		} else if err != nil {
			return err
		}
	}
	if a.Ask != "" && (level == "" || !ask || a.Recipient != recipient || previousAskKind != askKind) {
		if previousAskKind == "recover" {
			change.detachedAsk, change.detachedRecipient = a.Ask, a.Recipient
		} else if err := watcherWrite(ctx); err != nil {
			return err
		} else if err := s.withdrawWatcherAsk(ctx, a.Ask, "Watcher health recovered, monitoring ended, or responsibility changed."); err != nil {
			return err
		}
		a.Ask = ""
	}
	if level == "" {
		if a.Since != "" || a.Level != "" || a.Ask != "" {
			a.Episode++
		}
		a.Since = ""
		a.Level = ""
		a.Recipient = ""
		a.Ask = ""
		a.Next = ""
		a.Raises = 0
		return saveWatcherAlarm(ctx, tx, a)
	}
	if a.Since == "" {
		a.Since = loopTS(now)
	}
	due := a.Level != level || a.Recipient != recipient || a.Next == "" || !parseWatcherTime(a.Next).After(now) || ask && a.Ask == ""
	if !due {
		if askKind == "recover" {
			change.recipient = recipient
		}
		return saveWatcherAlarm(ctx, tx, a)
	}
	if err := watcherWrite(ctx); err != nil {
		return err
	}
	key := fmt.Sprintf("%s:%d:%d", a.Key, a.Episode, a.Raises)
	if ask && a.Ask != "" {
		var resolved bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM human_attention_request_resolutions WHERE request_event_id=?)`, a.Ask).Scan(&resolved); err != nil {
			return err
		}
		if resolved {
			a.Ask = ""
		}
	}
	if askKind == "recover" {
		// Reconciliation also folds any legacy singleton recovery asks
		// still open for this recipient.
		change.recipient = recipient
		if a.Ask == "" {
			change.member = &watcherRecoveryMember{Card: a.Card, Thread: thread, Reason: reason, Evidence: evidence, Facts: change.facts}
		}
	} else if ask && a.Ask == "" {
		a.Ask = uuid.NewString()
		title := "Retire or resume this loop?"
		options := askpresentation.WatcherOptions()
		proposals := askpresentation.Labels(options)
		_, err := s.AppendEvent(ctx, actors.SystemActorID, map[string]any{"id": a.Ask, "type": "human_attention_requested", "thread_id": thread, "refs": append([]string{"thread:" + thread, subject}, evidence...), "summary": title, "payload": map[string]any{"kind": "ask", "title": title, "subject_ref": subject, "requester_actor_id": actors.SystemActorID, "recipient_actor_id": recipient, "response_proposals": proposals, "evidence": []map[string]any{{"label": subject, "ref": subject}}, "options": options, "execution_mode": "core_action", "loop_facts": []map[string]any{change.facts}, "situation": reason, "impact": "The watcher cannot provide reliable follow-through until it recovers.", "recommendation": map[string]any{"action": proposals[1], "why": "Allow time to inspect the stop rule while preserving the loop."}, "request_key": key, "watcher_health_kind": askKind}})
		if err != nil {
			return err
		}
	}
	refs := append([]string{subject, "thread:" + thread}, evidence...)
	if a.Ask != "" {
		refs = append(refs, "event:"+a.Ask)
	}
	if _, err := s.AppendEvent(ctx, actors.SystemActorID, map[string]any{"type": "message_posted", "thread_id": thread, "refs": refs, "summary": reason, "payload": map[string]any{"text": reason, "title": reason, "kind": "fyi", "subject_ref": subject, "recipient_actor_id": recipient, "automatic": true, "source": "watcher_health", "request_key": key}}); err != nil {
		return err
	}
	interval := cfg.RepeatInitial
	for i := 0; i < a.Raises && interval < cfg.RepeatMax; i++ {
		interval = min(interval*2, cfg.RepeatMax)
	}
	a.Raises++
	a.Level = level
	a.Recipient = recipient
	a.Next = loopTS(now.Add(interval))
	return saveWatcherAlarm(ctx, tx, a)
}
func watcherLoopTitle(ctx context.Context, tx *accessTx, cardID string) (string, error) {
	var title string
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(title,'') FROM cards WHERE id=?`, cardID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return strings.TrimSpace(title), err
}

func parseWatcherTime(v string) time.Time { t, _ := time.Parse(time.RFC3339Nano, v); return t }

// Only numeric state and scoped receipt facts cross this boundary.
func watcherMetadata(raw string) map[string]any {
	var m map[string]any
	_ = json.Unmarshal([]byte(raw), &m)
	return m
}
