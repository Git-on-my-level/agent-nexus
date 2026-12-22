package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"time"

	"agent-nexus-core/internal/auth"
)

func (s *Store) maintainWatcherLoop(ctx context.Context, id string, now time.Time, cfg WatcherHealthConfig) error {
	return s.watcherWriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		return s.evaluateWatcherLoop(ctx, tx, id, now, cfg)
	})
}

// evaluateWatcherLoop folds one loop's alarm. On a dry-run snapshot it returns
// errWatcherWriteNeeded at the first write instead of writing.
func (s *Store) evaluateWatcherLoop(ctx context.Context, tx *accessTx, id string, now time.Time, cfg WatcherHealthConfig) error {
	a, err := loadWatcherAlarm(ctx, tx, "loop:"+id, id)
	if err != nil {
		return err
	}
	// Retire legacy singleton and grouped recovery asks even if evidence has
	// become private or the loop is snoozed. Withdrawal is idempotent per ask.
	if a.Ask != "" {
		var legacy bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE id=? AND actor_id='system' AND json_extract(payload_json,'$.payload.watcher_health_kind')='recover')`, a.Ask).Scan(&legacy); err != nil {
			return err
		}
		if legacy {
			if err := watcherWrite(ctx); err != nil {
				return err
			}
			if err := s.withdrawWatcherAsk(ctx, a.Ask, "Watcher health recovered, monitoring ended, or responsibility changed."); err != nil {
				return err
			}
			a.Ask, a.Next = "", ""
			if err := saveWatcherAlarm(ctx, tx, a); err != nil {
				return err
			}
		}
	}
	card, err := s.loadBoardCardByGlobalID(ctx, tx, id, true)
	subject := "card:" + id
	if errors.Is(err, ErrNotFound) {
		return s.reconcileWatcherAlarm(ctx, tx, a, "", "", "", "", subject, "", nil, now, cfg, nil)
	}
	if err != nil {
		return err
	}
	thread := card.ThreadID.String
	var raw string
	// Keep hidden cards in the sweep so restoring a parent resumes monitoring.
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(wm.metadata_json,'') FROM cards c `+cardVisibilityJoins+
		` WHERE c.id=? AND `+cardLifecycleWhere([]string{"active"}), id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return s.reconcileWatcherAlarm(ctx, tx, a, "", "", "", thread, subject, "", nil, now, cfg, nil)
	}
	if err != nil {
		return err
	}
	m := watcherMetadata(raw)
	cadence := workMap(m["cadence"])
	if parseWatcherTime(workString(m["watcher_snoozed_until"])).After(now) {
		return nil
	}
	if (len(cadence) == 0 && m["watcher_retired"] == true) || card.ColumnKey == "done" || card.ColumnKey == "cancelled" || len(cadence) == 0 && len(workMap(m["goal"])) == 0 {
		return s.reconcileWatcherAlarm(ctx, tx, a, "", "", "", thread, subject, "", nil, now, cfg, nil)
	}
	owner := firstCardLeaseAssignee(card.Assignee.String)
	subjectCard := loopCard{id: id, phase: card.ColumnKey, created: card.CreatedAt, metadata: m}
	targets, err := s.watcherTargets(ctx, tx, owner, subjectCard, now, cfg, a)
	if errors.Is(err, errWatcherEvidenceUnavailable) {
		return saveWatcherAlarm(ctx, tx, a)
	}
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		return s.reconcileWatcherAlarm(ctx, tx, a, "", "", "", thread, subject, "", nil, now, cfg, nil)
	}
	target := targets[0]
	facts, stop := target.facts, target.stop
	loop := computeLoop(subjectCard, facts.loopFacts, now)
	state := workString(loop["health"])
	known := watcherHealthKnown(facts, state, len(workMap(m["goal"])) > 0)
	unhealthy := known && (state == "failing" || state == "overdue" || state == "stalled")
	every, _ := workInt(cadence["every_seconds"])
	if every == 0 {
		every, _ = workInt(cadence["progress_budget_seconds"])
		if every == 0 {
			every = 604800
		}
	}
	interval := time.Duration(every) * time.Second
	if unhealthy && a.Since == "" {
		since := now
		// Missed receipt boundaries are known without observing every prior tick.
		if state == "overdue" {
			since = parseWatcherTime(workString(loop["next_run_due_at"])).Add(interval)
		}
		a.Since = loopTS(since)
	}
	stopAfter, _ := workInt(cadence["stop_after_unhealthy_seconds"])
	if unhealthy && stopAfter > 0 && now.Sub(parseWatcherTime(a.Since)) >= time.Duration(stopAfter)*time.Second {
		stop = true
	}
	if stop {
		// Asks are for humans, even while the loop has an active agent owner.
		human, err := watcherHumanOwner(ctx, tx, owner, id)
		if err != nil {
			return err
		}
		if human == "" {
			return saveWatcherAlarm(ctx, tx, a)
		}
		// Don't forward a private stop assertion to a less privileged human.
		humanCtx := watcherScope(ctx, human)
		hf, hs, err := watcherLoopFacts(humanCtx, tx, id, now)
		if errors.Is(err, errWatcherEvidenceUnavailable) {
			return saveWatcherAlarm(ctx, tx, a)
		}
		if err != nil {
			return err
		}
		hloop := computeLoop(subjectCard, hf.loopFacts, now)
		hu := watcherHealthKnown(hf, workString(hloop["health"]), len(workMap(m["goal"])) > 0) && (hloop["health"] == "failing" || hloop["health"] == "overdue" || hloop["health"] == "stalled")
		if !hs && !(stopAfter > 0 && hu && now.Sub(parseWatcherTime(a.Since)) >= time.Duration(stopAfter)*time.Second) {
			return saveWatcherAlarm(ctx, tx, a)
		}
		presentation, err := watcherPresentationFacts(humanCtx, tx, card, cadence, hf, now)
		if err != nil {
			return err
		}
		reason := "The loop stop rule has tripped. Decide whether to retire it or fix and resume it."
		return s.reconcileWatcherAlarm(humanCtx, tx, a, "decide", human, "stop", thread, subject, reason, hf.refs, now, cfg, presentation)
	}
	if !known {
		return saveWatcherAlarm(ctx, tx, a)
	}
	if !unhealthy {
		return s.reconcileWatcherAlarm(ctx, tx, a, "", "", "", thread, subject, "", nil, now, cfg, nil)
	}
	age := now.Sub(parseWatcherTime(a.Since))
	if age.Seconds()/interval.Seconds() < float64(cfg.LoopDigestCadences) {
		return saveWatcherAlarm(ctx, tx, a)
	}
	level := "digest"
	if age.Seconds()/interval.Seconds() >= float64(cfg.LoopDecideCadences) {
		level = "decide"
		// Keep the handoff sticky between raises. Never skip the first agent
		// merely because the first sweep found a long-overdue loop.
		for i, t := range targets {
			if t.actor != a.Recipient || t.handle == "" {
				continue
			}
			target = t
			if i+1 < len(targets) && targets[i+1].handle != "" && (a.Level == "digest" || !parseWatcherTime(a.Next).After(now)) {
				target = targets[i+1]
			}
			break
		}
	}
	reason := "Loop is " + state + ": " + workString(loop["health_reason"]) + "."
	if state == "overdue" {
		reason = missingReceiptReason
	}
	delivery := "fyi"
	if target.handle != "" {
		delivery = "message"
		reason = "@" + target.handle + " " + reason + " " + repairInstructions
	} else {
		reason += " No active agent is available to repair this loop. No reply needed."
	}
	return s.reconcileWatcherAlarm(watcherScope(ctx, target.actor), tx, a, level, target.actor, delivery, thread, subject, reason, target.facts.refs, now, cfg, nil)
}

const missingReceiptReason = "No run receipt arrived for more than two cadences."
const repairInstructions = "Check whether the job ran on its host. If it ran, fix the reporting. Otherwise, restart it through its normal supervisor. Record a receipt or a note. If repair fails, hand the card to the lead with what you tried."

var errWatcherEvidenceUnavailable = errors.New("watcher receipt candidates unavailable to recipient")

// Bounded subject/time index seeks, no aggregate over a receipt window and no
// decoding of receipt bodies, effect text, metrics or historical summaries.
type watcherLoopRead struct {
	loopFacts
	refs              []string
	lastRunner        string
	effectUnavailable bool
}

func watcherLoopFacts(ctx context.Context, tx *accessTx, id string, now time.Time) (watcherLoopRead, bool, error) {
	f := watcherLoopRead{}
	stop := false
	ids, err := queryStrings(ctx, tx, `SELECT id FROM watcher_run_positions WHERE subject_ref=? AND ts<=? ORDER BY ts DESC,id DESC LIMIT 2`, "card:"+id, loopTS(now))
	if err != nil {
		return f, false, err
	}
	encoded, _ := json.Marshal(ids)
	// At most two rows: order them here rather than in a temp B-tree.
	rows, err := tx.QueryContext(ctx, `SELECT id,ts,COALESCE(actor_id,''),json_extract(payload_json,'$.payload.outcome'),COALESCE(json_extract(payload_json,'$.payload.stop_rule_triggered'),0) FROM events WHERE id IN(SELECT value FROM json_each(?))`, string(encoded))
	if err != nil {
		return f, false, err
	}
	type runRow struct {
		id, at, runner, outcome string
		tripped                 bool
	}
	var runs []runRow
	for rows.Next() {
		var r runRow
		if err = rows.Scan(&r.id, &r.at, &r.runner, &r.outcome, &r.tripped); err != nil {
			rows.Close()
			return f, false, err
		}
		runs = append(runs, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return f, false, err
	}
	sort.Slice(runs, func(i, j int) bool {
		if runs[i].at != runs[j].at {
			return runs[i].at > runs[j].at
		}
		return runs[i].id > runs[j].id
	})
	for _, r := range runs {
		if len(f.Runs) == 0 {
			f.LastRun = &r.at
			f.lastRunner = r.runner
			stop = r.tripped
		}
		f.Runs = append(f.Runs, map[string]any{"at": r.at, "outcome": r.outcome})
		f.refs = appendUnique(f.refs, "event:"+r.id)
	}
	if len(f.Runs) != len(ids) {
		return f, false, errWatcherEvidenceUnavailable
	}
	effects, err := queryStrings(ctx, tx, `SELECT id FROM watcher_effect_positions WHERE subject_ref=? AND ts<=? ORDER BY ts DESC,id DESC LIMIT 1`, "card:"+id, loopTS(now))
	if err != nil {
		return f, false, err
	}
	if len(effects) > 0 {
		var effect string
		err = tx.QueryRowContext(ctx, `SELECT ts FROM events WHERE id=?`, effects[0]).Scan(&effect)
		if errors.Is(err, sql.ErrNoRows) {
			// An old private effect cannot suppress newer, public failure or
			// missed-run evidence. Only a goal/stall judgment needs it.
			f.effectUnavailable = true
			return f, stop, nil
		}
		if err != nil {
			return f, false, err
		}
		f.LastEffect = &effect
		f.refs = appendUnique(f.refs, "event:"+effects[0])
	}
	return f, stop, nil
}

type watcherTarget struct {
	actor, handle string
	facts         watcherLoopRead
	stop          bool
}

func watcherHumanOwner(ctx context.Context, tx *accessTx, owner, card string) (string, error) {
	actor, err := trackingActor(ctx, tx, owner)
	if err != nil {
		return "", err
	}
	if actor != "" {
		var human bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM agents WHERE actor_id=? AND revoked_at IS NULL AND json_extract(metadata_json,'$.principal_kind')='human')`, actor).Scan(&human); err != nil {
			return "", err
		}
		if human && watcherCanRead(ctx, tx, actor, card) {
			return actor, nil
		}
	}
	return watcherHumanRecipient(ctx, tx, card)
}

// Candidate identities are maintenance-only. Re-read the bounded evidence as
// each recipient before considering them, including the last receipt author.
func (s *Store) watcherTargets(ctx context.Context, tx *accessTx, owner string, card loopCard, now time.Time, cfg WatcherHealthConfig, a watcherAlarm) ([]watcherTarget, error) {
	id := card.id
	var reporter, parent string
	err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT actor_id FROM events WHERE id=(SELECT id FROM watcher_run_positions WHERE subject_ref=? AND ts<=? ORDER BY ts DESC,id DESC LIMIT 1)),''),COALESCE(p.assignee,'') FROM cards c LEFT JOIN cards p ON p.id=`+workParentSQL("c")+` WHERE c.id=?`, "card:"+id, loopTS(now), id).Scan(&reporter, &parent)
	if err != nil {
		return nil, err
	}
	refs := []string{owner, "actor:" + reporter, firstCardLeaseAssignee(parent)}
	if s.trackingLead != nil {
		refs = append(refs, "actor:"+stripActor(s.trackingLead()))
	}
	var targets []watcherTarget
	seen := map[string]bool{}
	since := loopTS(now.Add(-cfg.AgentActivityWithin))
	for _, ref := range refs {
		actor, err := trackingActor(ctx, tx, ref)
		if err != nil {
			return nil, err
		}
		if actor == "" || seen[actor] {
			continue
		}
		seen[actor] = true
		var metadata string
		principal := auth.AuthPrincipalSummary{ActorID: actor}
		err = tx.QueryRowContext(ctx, `SELECT a.username,a.metadata_json,COALESCE(ha.host_id,''),h.revoked_at IS NOT NULL,
 ha.archived_at IS NOT NULL OR EXISTS(SELECT 1 FROM host_exclusions x WHERE x.host_id=ha.host_id AND x.name=ha.name)
 FROM agents a LEFT JOIN host_agents ha ON ha.agent_id=a.id LEFT JOIN hosts h ON h.id=ha.host_id
 WHERE a.actor_id=? AND a.revoked_at IS NULL AND COALESCE(json_extract(a.metadata_json,'$.principal_kind'),'agent')='agent'
 AND (EXISTS(SELECT 1 FROM auth_access_tokens WHERE agent_id=a.id AND created_at>=? AND revoked_at IS NULL) OR EXISTS(SELECT 1 FROM events WHERE actor_id=a.actor_id AND ts>=?) OR EXISTS(SELECT 1 FROM agent_presence WHERE agent_id=a.id AND observed_at>=?))`, actor, since, since, since).Scan(&principal.Username, &metadata, &principal.HostID, &principal.HostRevoked, &principal.HostExcluded)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		handle := principal.Username
		if !auth.CanRouteMention(principal, metadata, cfg.WorkspaceID) || !watcherHandle.MatchString(handle) || !watcherCanRead(ctx, tx, actor, id) {
			continue
		}
		f, stop, err := watcherLoopFacts(watcherScope(ctx, actor), tx, id, now)
		if errors.Is(err, errWatcherEvidenceUnavailable) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !stop && f.effectUnavailable && len(workMap(card.metadata["goal"])) > 0 {
			state := workString(computeLoop(card, f.loopFacts, now)["health"])
			if !watcherHealthKnown(f, state, true) {
				continue
			}
		}
		targets = append(targets, watcherTarget{actor, handle, f, stop})
	}
	if len(targets) > 0 {
		watch, err := watcherNeedsFallback(ctx, tx, a, targets, now)
		if err != nil || !watch {
			return targets, err
		}
	}
	human, err := watcherHumanOwner(ctx, tx, owner, id)
	if err != nil || human == "" {
		return targets, err
	}
	f, stop, err := watcherLoopFacts(watcherScope(ctx, human), tx, id, now)
	if len(targets) > 0 && errors.Is(err, errWatcherEvidenceUnavailable) {
		return targets, nil
	}
	if err != nil {
		return nil, err
	}
	return []watcherTarget{{human, "", f, stop}}, nil
}

// A posted mention is not proof of a queued wake. On the last agent's
// retry, look for this exact raise among the thread's newest 50 wakes. If delivery
// cannot be confirmed, keep Watch visible for one backoff before retrying.
func watcherNeedsFallback(ctx context.Context, tx *accessTx, a watcherAlarm, targets []watcherTarget, now time.Time) (bool, error) {
	if a.Level != "decide" || a.Ask != "" {
		return false, nil
	}
	if parseWatcherTime(a.Next).After(now) {
		if a.Raises < 2 || a.Recipient == targets[0].actor {
			return false, nil
		}
		var human bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM agents WHERE actor_id=? AND json_extract(metadata_json,'$.principal_kind')='human')`, a.Recipient).Scan(&human)
		return human, err
	}
	if targets[len(targets)-1].actor != a.Recipient {
		return false, nil
	}
	var queued bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (
 SELECT target_actor_id,status,trigger_event_id FROM agent_wakeups WHERE thread_id=(SELECT thread_id FROM cards WHERE id=?) ORDER BY created_at DESC,wakeup_id DESC LIMIT 50) r
 JOIN events e ON e.id=r.trigger_event_id JOIN watcher_health w ON w.alarm_key=?
 WHERE r.target_actor_id=? AND r.status<>'failed' AND e.actor_id='system' AND json_extract(e.payload_json,'$.payload.recipient_actor_id')=w.recipient
 AND json_extract(e.payload_json,'$.payload.request_key')=w.alarm_key||':'||w.episode||':'||(w.raise_count-1))`, a.Card, a.Key, a.Recipient).Scan(&queued)
	return !queued, err
}

// Only a complete router handle may become a mention.
var watcherHandle = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}[a-z0-9_]$`)

// Empty card selects an audience for a new human-owned PM health thread.
func watcherHumanRecipient(ctx context.Context, tx *accessTx, card string) (string, error) {
	humans, err := queryStrings(ctx, tx, `SELECT actor_id FROM agents INDEXED BY idx_agents_active_humans WHERE revoked_at IS NULL AND json_extract(metadata_json,'$.principal_kind')='human' ORDER BY actor_id LIMIT 200`)
	if err != nil {
		return "", err
	}
	for _, actor := range humans {
		if card == "" || watcherCanRead(ctx, tx, actor, card) {
			return actor, nil
		}
	}
	return "", nil
}

// Receipt failures and cadence misses have precedence over goal effects.
func watcherHealthKnown(f watcherLoopRead, state string, hasGoal bool) bool {
	return !f.effectUnavailable || !hasGoal || state == "failing" || state == "overdue"
}
