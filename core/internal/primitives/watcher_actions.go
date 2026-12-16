package primitives

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"agent-nexus-core/internal/askpresentation"
)

var ErrInvalidWatcherDecision = errors.New("invalid watcher decision")

func watcherPresentationFacts(ctx context.Context, tx *accessTx, card boardCardRow, cadence map[string]any, f watcherLoopRead, now time.Time) (map[string]any, error) {
	out := map[string]any{"card_ref": "card:" + card.CardID, "title": card.Title, "cadence": cadence, "stop_rule": workString(cadence["stop_rule"]), "last_run_at": f.LastRun, "last_run_age": "No recorded run"}
	if f.LastRun != nil {
		out["last_run_age"] = now.Sub(parseWatcherTime(*f.LastRun)).Round(time.Second).String() + " ago"
	}
	for key, id := range map[string]string{"assignee": stripActor(firstCardLeaseAssignee(card.Assignee.String)), "last_runner": f.lastRunner} {
		if id == "" {
			continue
		}
		display, host := id, ""
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(x.display_name,''),a.username),COALESCE(NULLIF(h.display_name,''),h.slug,'') FROM agents a LEFT JOIN actors x ON x.id=a.actor_id LEFT JOIN host_agents ha ON ha.agent_id=a.id LEFT JOIN hosts h ON h.id=ha.host_id WHERE a.actor_id=? ORDER BY a.revoked_at IS NOT NULL,a.created_at DESC LIMIT 1`, id).Scan(&display, &host)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		out[key] = map[string]any{"actor_id": id, "display": display, "host_display": host}
	}
	return out, nil
}

func finishCoreAskTx(ctx context.Context, tx *accessTx, ask, actor, at string) error {
	_, err := tx.ExecContext(ctx, `UPDATE inbox_thread_state SET mailbox='done',turn='none',resolved_at=?,resolved_by=?,snoozed_until='' WHERE thread_id=(SELECT thread_id FROM inbox_thread_entries WHERE event_id=?) AND latest_proposal_event_id=? AND open_proposal_event_id=''`, at, actor, ask, ask)
	return err
}

// Verify every member against its current alarm before applying a grouped
// decision. Stale membership or an inaccessible card rolls back the response.
func (s *Store) applyWatcherActionTx(ctx context.Context, tx *accessTx, askID, actor string, ask, response map[string]any) error {
	payload := asMapValue(response["payload"])
	action := workString(payload["action"])
	var selected bool
	for _, opt := range askpresentation.OptionsFor(ask, true, false) {
		if action == opt.Action && payload["outcome"] == opt.Outcome {
			selected = true
		}
	}
	if !selected {
		return fmt.Errorf("%w: choose a watcher option", ErrInvalidWatcherDecision)
	}
	target := workString(payload["notified_actor_id"])
	if action == "handoff_loop" {
		var eligible bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM agents a LEFT JOIN host_agents ha ON ha.agent_id=a.id LEFT JOIN hosts h ON h.id=ha.host_id LEFT JOIN host_exclusions hx ON hx.host_id=ha.host_id AND hx.name=ha.name WHERE a.actor_id=? AND a.id=? AND COALESCE(json_extract(a.metadata_json,'$.principal_kind'),'agent')='agent' AND a.revoked_at IS NULL AND ha.archived_at IS NULL AND h.revoked_at IS NULL AND hx.name IS NULL)`, target, workString(payload["notified_agent_id"])).Scan(&eligible); err != nil {
			return err
		}
		if !eligible {
			return fmt.Errorf("%w: handoff requires an active agent", ErrInvalidWatcherDecision)
		}
		visible, err := tx.ReadableValues(WithAccessScope(ctx, AccessScope{ActorID: target}), response["refs"])
		if err != nil {
			return err
		}
		if !visible {
			return fmt.Errorf("%w: target cannot read the decision evidence", ErrInvalidWatcherDecision)
		}
	}
	cards := []string{strings.TrimPrefix(workString(ask["subject_ref"]), "card:")}
	if members, ok := ask["watcher_recovery_members"].([]any); ok && len(members) > 0 {
		cards = nil
		for _, member := range members {
			cards = append(cards, workString(asMapValue(member)["card_id"]))
		}
	}
	at := workString(response["ts"])
	for _, id := range cards {
		var linked bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM watcher_health WHERE alarm_key=? AND card_id=? AND ask_id=?)`, "loop:"+id, id, askID).Scan(&linked); err != nil {
			return err
		}
		if !linked {
			return ErrHumanAttentionAlreadyResponded
		}
		card, err := s.loadBoardCardByGlobalID(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if card.ArchivedAt.Valid || card.TrashedAt.Valid || card.ColumnKey == "done" || card.ColumnKey == "cancelled" {
			return ErrHumanAttentionAlreadyResponded
		}
		if action == "handoff_loop" {
			if err := ensureNativeWorkMutation(ctx, tx, id); err != nil {
				if errors.Is(err, ErrInvalidBoardRequest) {
					return fmt.Errorf("%w: cannot reassign source-owned work", ErrInvalidWatcherDecision)
				}
				return err
			}
		}
		var changed sql.Result
		switch action {
		case "retire_loop":
			changed, err = tx.ExecContext(ctx, `UPDATE work_metadata SET metadata_json=json_set(json_remove(metadata_json,'$.cadence'),'$.watcher_retired',json('true')),version=version+1,updated_at=?,updated_by=? WHERE card_id=?`, at, actor, id)
		case "snooze_loop":
			until := parseWatcherTime(at).Add(7 * 24 * time.Hour)
			changed, err = tx.ExecContext(ctx, `UPDATE work_metadata SET metadata_json=json_set(metadata_json,'$.watcher_snoozed_until',?),version=version+1,updated_at=?,updated_by=? WHERE card_id=?`, loopTS(until), at, actor, id)
		case "handoff_loop":
			if !trackingActorCanRead(ctx, tx, target, id) {
				return fmt.Errorf("%w: target cannot read the loop", ErrInvalidWatcherDecision)
			}
			_, err = tx.ExecContext(ctx, `UPDATE cards SET assignee=?,updated_by=?,updated_at=? WHERE id=?`, "actor:"+target, actor, at, id)
			if err == nil {
				changed, err = tx.ExecContext(ctx, `UPDATE work_metadata SET metadata_json=json_set(metadata_json,'$.owner',?),version=version+1,updated_by=?,updated_at=? WHERE card_id=?`, "actor:"+target, actor, at, id)
			}
		}
		if err != nil {
			return err
		}
		if n, err := changed.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return ErrHumanAttentionAlreadyResponded
		}
		if action == "handoff_loop" {
			// A previous holder must not renew a lease or run expiry fallback after the handoff.
			_, err = tx.ExecContext(ctx, `UPDATE card_leases SET released_at=?,updated_at=? WHERE card_id=? AND holder_actor_id<>? AND released_at='' AND expired_event_id=''`, at, at, id, target)
			if err != nil {
				return err
			}
		}
	}
	return finishCoreAskTx(ctx, tx, askID, actor, at)
}

// withdrawOpenProposalTx closes the thread's still-open proposal when the
// thread is resolved, so brief_asks, the derived inbox item and the thread
// state agree that a Done thread is no longer an open ask. Watcher recovery
// asks stay human-only (an agent's resolving reply leaves them open); access
// requests keep their own grant/deny flow.
func withdrawOpenProposalTx(ctx context.Context, tx *accessTx, m InboxMutation, st InboxThreadState, reason string, agentSkipsWatcher bool) error {
	if st.OpenProposalEventID == "" {
		return nil
	}
	var watcher, access, resolved bool
	var requester string
	err := tx.QueryRowContext(ctx, `SELECT
		COALESCE(actor_id='system' AND json_extract(payload_json,'$.payload.watcher_health_kind') IN ('recover','stop'),0),
		EXISTS(SELECT 1 FROM access_requests WHERE request_event_id=events.id),
		EXISTS(SELECT 1 FROM human_attention_request_resolutions WHERE request_event_id=events.id),
		COALESCE(trim(json_extract(payload_json,'$.payload.requester_actor_id')),'')
		FROM events WHERE id=? AND type='human_attention_requested'`, st.OpenProposalEventID).Scan(&watcher, &access, &resolved, &requester)
	if errors.Is(err, sql.ErrNoRows) || access || resolved {
		return nil
	}
	if err != nil {
		return err
	}
	if watcher {
		if !m.ActorIsHuman && agentSkipsWatcher {
			return nil
		}
		if !m.ActorIsHuman {
			return ErrForbidden
		}
		requester = "system"
	}
	if reason == "" {
		reason = "Dismissed when the thread was resolved."
	}
	event, err := insertInboxEventTx(ctx, tx, m.ActorID, "human_attention_withdrawn", st.AnchorThreadID, st.ThreadID, "system", reason, []string{"event:" + st.OpenProposalEventID}, map[string]any{"reason": reason, "request_event_id": st.OpenProposalEventID, "requester_actor_id": requester, "withdrawn_by_actor_id": m.ActorID, "request_event_ref": "event:" + st.OpenProposalEventID, "inbox_item_id": st.OpenInboxItemID})
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO human_attention_request_resolutions(request_event_id,resolution_event_id,resolution_type,actor_id,created_at) VALUES(?,?,'withdrawn',?,?)`, st.OpenProposalEventID, event["id"], m.ActorID, event["ts"]); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM derived_inbox_items WHERE id=?`, st.OpenInboxItemID)
	return err
}
