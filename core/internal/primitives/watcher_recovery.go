package primitives

import (
	"agent-nexus-core/internal/askpresentation"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"agent-nexus-core/internal/actors"
)

type watcherRecoveryMember struct {
	Card     string         `json:"card_id"`
	Thread   string         `json:"thread_id"`
	Reason   string         `json:"reason"`
	Evidence []string       `json:"evidence,omitempty"`
	Facts    map[string]any `json:"facts,omitempty"`
}

type watcherRecoveryChange struct {
	recipient, detachedRecipient, detachedAsk string
	facts                                     map[string]any
	member                                    *watcherRecoveryMember
}

// Recovery choices apply across loops. Stop rules have different choices and
// retain per-loop asks. Each recovery ask carries the evidence of every member
// so ordinary event visibility still applies if access to any member changes.
func (s *Store) reconcileWatcherRecovery(ctx context.Context, tx *accessTx, changes []watcherRecoveryChange) error {
	byRecipient := map[string][]watcherRecoveryChange{}
	for _, change := range changes {
		if change.recipient != "" {
			byRecipient[change.recipient] = append(byRecipient[change.recipient], watcherRecoveryChange{member: change.member})
		}
		if change.detachedRecipient != "" {
			byRecipient[change.detachedRecipient] = append(byRecipient[change.detachedRecipient], watcherRecoveryChange{detachedAsk: change.detachedAsk})
		}
	}
	for recipient, updates := range byRecipient {
		if err := s.reconcileWatcherRecoveryRecipient(ctx, tx, recipient, updates); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) reconcileWatcherRecoveryRecipient(ctx context.Context, tx *accessTx, recipient string, updates []watcherRecoveryChange) error {
	canonical := CanonicalMaintenanceContext(ctx)
	scoped := watcherScope(ctx, recipient)
	active, err := watcherRecoveryLinks(canonical, tx, recipient)
	if err != nil {
		return err
	}
	priorIDs := map[string]bool{}
	members := map[string]watcherRecoveryMember{}
	for _, ask := range active {
		priorIDs[ask] = true
	}
	for _, update := range updates {
		if update.detachedAsk != "" {
			priorIDs[update.detachedAsk] = true
		}
		if update.member != nil {
			members[update.member.Card] = *update.member
		}
	}

	var open []string
	openCards := map[string][]string{}
	unchanged := len(members) == 0
	for ask := range priorIDs {
		previous, err := loadWatcherRecoveryMembers(canonical, tx, ask)
		if err != nil {
			return err
		}
		if len(previous) == 0 {
			continue
		}
		open = append(open, ask)
		for _, member := range previous {
			openCards[ask] = append(openCards[ask], member.Card)
			if active[member.Card] != ask {
				unchanged = false
				continue
			}
			members[member.Card] = member
		}
	}

	cards := make([]string, 0, len(members))
	for card := range members {
		cards = append(cards, card)
	}
	sort.Strings(cards)
	var visible []watcherRecoveryMember
	var names, reasons, refs []string
	for _, card := range cards {
		member := members[card]
		memberRefs := append([]string{"card:" + card, "thread:" + member.Thread}, member.Evidence...)
		readable, err := tx.ReadableValues(scoped, memberRefs)
		if err != nil {
			return err
		}
		if !readable {
			unchanged = false
			continue
		}
		title, err := watcherLoopTitle(scoped, tx, card)
		if err != nil {
			return err
		}
		if title == "" {
			unchanged = false
			continue
		}
		// An older open ask can contribute members when the group changes.
		if strings.HasPrefix(member.Reason, "Loop is overdue:") {
			member.Reason = missingReceiptReason
		}
		visible = append(visible, member)
		names = append(names, title)
		reasons = append(reasons, fmt.Sprintf("- %s: %s", title, member.Reason))
		for _, ref := range memberRefs {
			refs = appendUnique(refs, ref)
		}
	}
	if unchanged && len(open) <= 1 {
		return nil
	}
	// One open ask already presenting exactly these loops stays: a member
	// that cannot be shown (unreadable or untitled) must not withdraw and
	// refile the same question on every tick.
	if len(open) == 1 && len(visible) > 0 && sameRecoveryCards(openCards[open[0]], visible) {
		for _, member := range visible {
			if active[member.Card] == open[0] {
				continue
			}
			if err := watcherWrite(ctx); err != nil {
				return err
			}
			if _, err := tx.ExecContext(canonical, `UPDATE watcher_health SET ask_id=? WHERE card_id=? AND recipient=?`, open[0], member.Card, recipient); err != nil {
				return err
			}
		}
		return nil
	}
	if err := watcherWrite(ctx); err != nil {
		return err
	}
	for _, ask := range open {
		if err = s.withdrawWatcherAsk(ctx, ask, "Watcher recovery questions updated as loop health or responsibility changed."); err != nil {
			return err
		}
	}

	next := ""
	if len(visible) > 0 {
		title := "Restore reliable runs for these loops?"
		impact := "The affected loops cannot provide reliable follow-through until they recover."
		why := "Allow time for recovery while preserving the loop."
		situation := strings.Join(reasons, "\n")
		options := askpresentation.WatcherOptions()
		proposals := askpresentation.Labels(options)
		evidence := make([]map[string]any, 0, len(visible))
		loopFacts := make([]map[string]any, 0, len(visible))
		for _, m := range visible {
			evidence = append(evidence, map[string]any{"label": "card:" + m.Card, "ref": "card:" + m.Card})
			if m.Facts != nil {
				loopFacts = append(loopFacts, m.Facts)
			}
		}
		if len(visible) == 1 {
			title = fmt.Sprintf("Restore reliable runs of %q?", names[0])
			situation = visible[0].Reason
		}
		// A group that also holds failing or stalled loops keeps the general copy.
		if !slices.ContainsFunc(visible, func(m watcherRecoveryMember) bool { return m.Reason != missingReceiptReason }) {
			title = "Check these loops and their run receipts?"
			if len(visible) == 1 {
				title = fmt.Sprintf("Check missing run receipts for %q?", names[0])
			}
			impact = "Without a receipt, the watcher cannot confirm whether a run took place."
			why = "Allow time to check the run and its receipt while preserving the loop."
		}
		lead := visible[0]
		event, err := s.AppendEvent(scoped, actors.SystemActorID, map[string]any{
			"type": "human_attention_requested", "thread_id": lead.Thread, "summary": title, "refs": refs,
			"payload": map[string]any{
				"kind": "ask", "title": title, "subject_ref": "card:" + lead.Card,
				"requester_actor_id": actors.SystemActorID, "recipient_actor_id": recipient,
				"response_proposals": proposals, "evidence": evidence, "options": options, "execution_mode": "core_action", "situation": situation, "loop_facts": loopFacts,
				"impact":              impact,
				"recommendation":      map[string]any{"action": proposals[1], "why": why},
				"watcher_health_kind": "recover", "watcher_recovery_members": visible,
			},
		})
		if err != nil {
			return err
		}
		next = workString(event["id"])
	}
	// Closed asks retain their per-loop backoff until that loop becomes due.
	for _, ask := range open {
		if _, err = tx.ExecContext(canonical, `UPDATE watcher_health SET ask_id='' WHERE recipient=? AND ask_id=?`, recipient, ask); err != nil {
			return err
		}
	}
	for _, member := range visible {
		if _, err = tx.ExecContext(canonical, `UPDATE watcher_health SET ask_id=? WHERE card_id=? AND recipient=?`, next, member.Card, recipient); err != nil {
			return err
		}
	}
	return nil
}

func sameRecoveryCards(cards []string, visible []watcherRecoveryMember) bool {
	if len(cards) != len(visible) {
		return false
	}
	seen := map[string]bool{}
	for _, card := range cards {
		seen[card] = true
	}
	for _, member := range visible {
		if !seen[member.Card] {
			return false
		}
	}
	return true
}

func watcherRecoveryLinks(ctx context.Context, tx *accessTx, recipient string) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT card_id,ask_id FROM watcher_health WHERE recipient=? AND card_id<>'' AND ask_id<>''`, recipient)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	links := map[string]string{}
	for rows.Next() {
		var card, ask string
		if err := rows.Scan(&card, &ask); err != nil {
			return nil, err
		}
		links[card] = ask
	}
	return links, rows.Err()
}

func loadWatcherRecoveryMembers(ctx context.Context, tx *accessTx, ask string) ([]watcherRecoveryMember, error) {
	var raw, refs, thread string
	err := tx.QueryRowContext(ctx, `
		SELECT payload_json,refs_json,COALESCE(thread_id,'') FROM events
		WHERE id=? AND actor_id='system' AND type='human_attention_requested'
		AND json_extract(payload_json,'$.payload.watcher_health_kind')='recover'
		AND NOT EXISTS(SELECT 1 FROM human_attention_request_resolutions WHERE request_event_id=events.id)`, ask).Scan(&raw, &refs, &thread)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var event struct {
		Payload struct {
			Members []watcherRecoveryMember `json:"watcher_recovery_members"`
			Subject string                  `json:"subject_ref"`
			Reason  string                  `json:"situation"`
		} `json:"payload"`
	}
	if err = json.Unmarshal([]byte(raw), &event); err != nil {
		return nil, err
	}
	if len(event.Payload.Members) != 0 {
		return event.Payload.Members, nil
	}
	// Before batching, a recovery ask represented one card.
	member := watcherRecoveryMember{Card: strings.TrimPrefix(event.Payload.Subject, "card:"), Thread: thread, Reason: event.Payload.Reason}
	if err = json.Unmarshal([]byte(refs), &member.Evidence); err != nil {
		return nil, err
	}
	return []watcherRecoveryMember{member}, nil
}

func (s *Store) withdrawWatcherAsk(ctx context.Context, ask, reason string) error {
	_, err := s.AppendHumanAttentionWithdrawal(CanonicalMaintenanceContext(ctx), actors.SystemActorID, ask, map[string]any{"payload": map[string]any{"reason": reason}})
	if errors.Is(err, ErrHumanAttentionAlreadyResponded) || errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}
