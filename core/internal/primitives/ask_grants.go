package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	contractenums "agent-nexus-contracts-go-client/enums"
	"agent-nexus-core/internal/auth"
)

var askTopic = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

type AskTriage struct {
	Topic    *string `json:"topic,omitempty"`
	Priority *string `json:"priority,omitempty"`
	Note     string  `json:"note,omitempty"`
}

func loadAutomaticAsk(ctx context.Context, tx *accessTx, id string) (automaticAsk, error) {
	var ask automaticAsk
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT a.ask_id,a.inbox_item_id,COALESCE(e.thread_id,''),a.subject_ref,a.requester,a.recipient,e.payload_json
		FROM brief_asks a CROSS JOIN events e ON e.id=a.ask_id
		WHERE a.ask_id=? AND a.state='open' AND a.kind='ask' AND COALESCE(e.trashed_at,'')=''
		AND NOT EXISTS(SELECT 1 FROM access_requests ar WHERE ar.request_event_id=a.ask_id)`, id).Scan(&ask.id, &ask.inbox, &ask.thread, &ask.subject, &ask.requester, &ask.recipient, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ask, ErrNotFound
	}
	if err != nil {
		return ask, err
	}
	var wrapper map[string]any
	err = json.Unmarshal([]byte(raw), &wrapper)
	ask.payload = asMapValue(wrapper["payload"])
	return ask, err
}

func (s *Store) TriageAsk(ctx context.Context, actor auth.Principal, ref string, input AskTriage) (map[string]any, error) {
	if input.Topic != nil && *input.Topic != "" && !askTopic.MatchString(*input.Topic) {
		return nil, workInvalid("topic must be a slug")
	}
	if input.Priority != nil && *input.Priority != "" && !contractenums.IsPriority(*input.Priority) {
		return nil, workInvalid("priority must be p0, p1, p2 or p3")
	}
	if utf8.RuneCountInString(input.Note) > 2000 || (input.Topic == nil && input.Priority == nil && strings.TrimSpace(input.Note) == "") {
		return nil, workInvalid("provide a topic, priority or note of at most 2000 characters")
	}
	var out map[string]any
	err := s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		if err := auth.RequireGrantTx(ctx, tx, actor, auth.GrantAskTriage); err != nil {
			return err
		}
		ref, err := resolveResourceRef(ctx, tx, ResourceRefInput{Type: "event", Ref: ref})
		if err != nil {
			return err
		}
		ask, err := loadAutomaticAsk(ctx, tx, ref.ID)
		if err != nil {
			return err
		}
		var topic, priority string
		if _, err = tx.ExecContext(ctx, `UPDATE brief_asks SET topic=COALESCE(?,topic),priority=COALESCE(?,priority) WHERE ask_id=?`, input.Topic, input.Priority, ask.id); err != nil {
			return err
		}
		if err = tx.QueryRowContext(ctx, `SELECT topic,priority FROM brief_asks WHERE ask_id=?`, ask.id).Scan(&topic, &priority); err != nil {
			return err
		}
		out = map[string]any{"ask_id": "event:" + ask.id, "topic": topic, "priority": priority}
		if input.Note != "" {
			event, err := prepareEventForInsert(actor.ActorID, map[string]any{"type": "message_posted", "thread_id": ask.thread, "refs": []string{"thread:" + ask.thread, "event:" + ask.id}, "summary": "Ask triage note", "payload": map[string]any{"text": input.Note, "request_event_ref": "event:" + ask.id}})
			if err != nil {
				return err
			}
			if err = insertPreparedEvent(ctx, tx, event); err != nil {
				return err
			}
			out["note_event_ref"] = "event:" + anyStringValue(event.Body["id"])
		}
		return nil
	})
	return out, err
}

func activeRulingForAnswer(ctx context.Context, tx *accessTx, name string) (OperatingRuling, error) {
	return scanOperatingRuling(tx.QueryRowContext(ctx, "SELECT "+operatingRulingColumns+` FROM standing_rulings
		WHERE ruling_id=(SELECT ruling_id FROM standing_ruling_names WHERE name=?)
		AND status='active' AND revoked_at IS NULL
		AND (source_ask_id='' OR EXISTS(SELECT 1 FROM events e WHERE e.id=source_ask_id AND e.trashed_at IS NULL))`, name))
}

func (s *Store) ResolveAskUnderRuling(ctx context.Context, actor auth.Principal, ref, rulingRef, answer string) (map[string]any, error) {
	name, ok := strings.CutPrefix(rulingRef, "ruling:")
	if !ok || name == "" || answer == "" {
		return nil, workInvalid("under must be a ruling ref and answer must be a proposed choice")
	}
	if s.quota.enabled() && !replayOwnsQuota(ctx, s) {
		s.quotaMu.Lock()
		defer s.quotaMu.Unlock()
	}
	var out map[string]any
	err := s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		// Humans may resolve a reversible ask under a readable active ruling.
		// Agents need a live asks.answer_under_ruling grant for the same path.
		if actor.PrincipalKind != string(auth.PrincipalKindHuman) {
			if err := auth.RequireAgentTx(ctx, tx, actor); err != nil {
				return err
			}
			if err := auth.RequireGrantTx(ctx, tx, actor, auth.GrantAskAnswerUnderRuling); err != nil {
				return err
			}
		}
		resolved, err := resolveResourceRef(ctx, tx, ResourceRefInput{Type: "event", Ref: ref})
		if err != nil {
			return err
		}
		ask, err := loadAutomaticAsk(ctx, tx, resolved.ID)
		if err != nil {
			return err
		}
		if asMapValue(ask.payload["stakes"])["irreversible"] == true || !askHasChoice(ask.payload, answer) {
			return workInvalid("only a verbatim choice on a reversible ask can be recorded under a ruling")
		}
		ask.recipient, err = auth.AskHumanRecipientTx(ctx, tx, stripActor(ask.recipient))
		if err != nil {
			return err
		}
		ruling, err := activeRulingForAnswer(ctx, tx, name)
		if err != nil {
			return err
		}
		for _, actorID := range []string{ask.recipient, stripActor(ask.requester)} {
			if _, err = activeRulingForAnswer(WithRequestAccessScope(ctx, AccessScope{ActorID: actorID}), tx, ruling.RulingID); err != nil {
				return err
			}
		}
		event, err := s.resolveAutomaticAskTx(ctx, tx, ask, actor.ActorID, answer, "ruling:"+ruling.RulingID)
		if err != nil {
			return err
		}
		if err = recordStandingRulingUseTx(ctx, tx, ruling.RulingID, time.Now()); err != nil {
			return err
		}
		out = map[string]any{"event": event}
		return nil
	})
	return out, err
}
