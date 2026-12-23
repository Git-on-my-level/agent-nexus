package primitives

import (
	"agent-nexus-core/internal/asklint"
	"agent-nexus-core/internal/plans"
	"agent-nexus-core/internal/schema"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
)

// AppendTaskAttentionEvent accepts older clients' typed subjects while storing
// only task-addressed asks. The compatibility card and ask commit together.
// AppendEvent remains available for historical import and structured requests.
func (s *Store) AppendTaskAttentionEvent(ctx context.Context, actor string, event map[string]any) (map[string]any, error) {
	body := cloneMap(event)
	prepared, err := prepareEventForInsert(actor, body)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.checkWorkspaceWriteQuota(ctx, tx, 0, quotaWriteDelta{dbBytes: int64(len(prepared.PayloadJSON) + len(prepared.RefsJSON) + 4096)}, blobLedgerWritePlan{}); err != nil {
		return nil, err
	}
	stored, _, err := s.appendTaskAttentionEventTx(ctx, tx, actor, body)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return stored, nil
}

// AppendTaskAttentionEventWithReplay commits an ask or matcher-made fyi
// with its original receipt in the same transaction.
func (s *Store) AppendTaskAttentionEventWithReplay(ctx context.Context, actor, key, hash string, event map[string]any, render func(map[string]any) (int, map[string]any)) (IdempotencyReplay, error) {
	return s.executeWithReplayStatus(ctx, "events.create", actor, key, hash, func(ctx context.Context) (int, map[string]any, error) {
		stored, err := s.AppendTaskAttentionEvent(ctx, actor, event)
		if err != nil {
			return 0, nil, err
		}
		status, receipt := render(stored)
		return status, receipt, nil
	})
}

// appendTaskAttentionEventTx validates and inserts one task-addressed ask
// inside an open transaction. Batch filing reuses it so N asks commit or roll
// back together. On success the caller owns commit.
func (s *Store) appendTaskAttentionEventTx(ctx context.Context, tx *accessTx, actor string, body map[string]any) (map[string]any, []string, error) {
	payload := cloneMap(asMapValue(body["payload"]))
	body["payload"] = payload
	// Binding to an inbox thread can fill supersedes in; only a requester who
	// named the ask may close one filed by somebody else.
	explicitSupersedes := strings.TrimSpace(anyStringValue(payload["supersedes"])) != ""
	if err := bindInboxThreadForAskTx(ctx, tx, body, payload); err != nil {
		return nil, nil, err
	}
	subject := strings.TrimSpace(anyStringValue(payload["subject_ref"]))
	prepared, err := prepareEventForInsert(actor, body)
	if err != nil {
		return nil, nil, err
	}
	var projectionThreads []string
	var existing string
	err = tx.QueryRowContext(ctx, `SELECT id FROM events WHERE id=?`, prepared.Body["id"]).Scan(&existing)
	if err == nil {
		return nil, nil, ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, err
	}
	subjectType := ""
	if subject != "" {
		subjectType, _, err = schema.SplitTypedRef(subject)
		if err != nil {
			return nil, nil, workInvalid("subject_ref must be a typed reference")
		}
	}
	if subjectType != "card" {
		refs, err := normalizeStringSlice(body["refs"])
		if err != nil {
			return nil, nil, err
		}
		var related []string
		if payload["related_refs"] != nil {
			related, err = normalizeStringSlice(payload["related_refs"])
			if err != nil {
				return nil, nil, err
			}
		}
		if subject != "" {
			related = append(related, subject)
		}
		if thread := anyStringValue(body["thread_id"]); thread != "" {
			refs = append(refs, "thread:"+thread)
		}
		var thread string
		subject, thread, projectionThreads, err = s.standingAskCardTx(ctx, tx, actor)
		if err != nil {
			return nil, nil, err
		}
		body["thread_id"] = thread
		body["thread_ref"] = "thread:" + thread
		body["refs"] = uniqueSortedStrings(append(append(refs, related...), subject, "thread:"+thread))
		payload["related_refs"] = uniqueSortedStrings(related)
	} else {
		resolved, err := resolveResourceRef(ctx, tx, ResourceRefInput{Type: "card", Ref: subject})
		if err != nil {
			return nil, nil, err
		}
		var phase, archived, trashed, cardThread string
		err = tx.QueryRowContext(ctx, `SELECT `+projectedWorkStringSQL("phase", `c.column_key`)+`,COALESCE(c.archived_at,''),COALESCE(c.trashed_at,''),COALESCE(c.thread_id,'') FROM cards c LEFT JOIN work_metadata m ON m.card_id=c.id LEFT JOIN work_observations o ON o.id=m.latest_observation_id WHERE c.id=?`, resolved.ID).Scan(&phase, &archived, &trashed, &cardThread)
		if err != nil {
			return nil, nil, err
		}
		if phase == "done" || phase == "cancelled" || archived != "" || trashed != "" {
			return nil, nil, ErrHumanAttentionAlreadyResponded
		}
		subject = resolved.CanonicalRef
		if anyStringValue(body["thread_id"]) == "" && cardThread != "" {
			refs, err := normalizeStringSlice(body["refs"])
			if err != nil {
				return nil, nil, err
			}
			body["thread_id"] = cardThread
			body["refs"] = uniqueSortedStrings(append(refs, "thread:"+cardThread, subject))
		}
	}
	var topic string
	if raw, exists := payload["topic"]; exists {
		var ok bool
		topic, ok = raw.(string)
		if !ok || !askTopic.MatchString(topic) {
			return nil, nil, workInvalid("topic must be a slug")
		}
	}
	kind := strings.TrimSpace(anyStringValue(payload["kind"]))
	now := time.Now().UTC()
	lintAsk, err := readAskLintPayload(payload, now)
	if err != nil {
		return nil, nil, err
	}
	var proposals []string
	if raw := payload["response_proposals"]; raw != nil {
		proposals, err = normalizeStringSlice(raw)
		if err != nil {
			return nil, nil, workInvalid("response_proposals must be strings")
		}
	}
	distinct := map[string]bool{}
	for _, proposal := range proposals {
		if proposal = strings.TrimSpace(proposal); proposal != "" {
			distinct[proposal] = true
		}
	}
	proposals = pairApprovalOption(payload, proposals, distinct)
	subjectKey, err := askPayloadSubjectKey(payload)
	if err != nil {
		return nil, nil, err
	}
	superseded, err := supersedableAskTx(ctx, tx, actor, subject, subjectKey, payload, explicitSupersedes)
	if err != nil {
		return nil, nil, err
	}
	if subjectKey != "" && strings.TrimSpace(anyStringValue(payload["batch_id"])) == "" {
		// One open ask per decided thing: a refile coalesces onto it. Superseding
		// that ask (payload.supersedes) is how a requester revises it. An ask
		// this filing cannot close still coalesces, so a key keeps one open row.
		excluded := []string{superseded.id, anyStringValue(prepared.Body["id"])}
		duplicate, err := openAskBySubjectKeyTx(ctx, tx, subjectKey, excluded...)
		if err != nil {
			return nil, nil, err
		}
		if duplicate != nil {
			return nil, nil, duplicate
		}
	}
	if kind == "" || kind == "ask" || kind == "approval" {
		if choice, exists := payload["default"]; exists {
			text, ok := choice.(string)
			if !ok || text == "" || !slices.Contains(proposals, text) {
				return nil, nil, workInvalid("default must equal one response proposal")
			}
		}
		raw := anyStringValue(payload["by"])
		if raw == "" {
			payload["by"] = now.Add(plans.NoPromiseFallback).Format(time.RFC3339Nano)
		}
	}
	var result *asklint.Result
	var hits []matchedAskRuling
	if (kind == "" || kind == "ask" || kind == "approval") && len(distinct) < 2 {
		askToTell(body, payload, subject, "")
	} else {
		result, hits, err = s.prepareAskFilingTx(ctx, tx, actor, subject, anyStringValue(prepared.Body["id"]), body, payload, lintAsk, now)
		if err != nil {
			return nil, nil, err
		}
	}
	asMapValue(body["payload"])["subject_ref"] = subject
	body["id"] = prepared.Body["id"]
	prepared, err = prepareEventForInsert(actor, body)
	if err != nil {
		return nil, nil, err
	}
	if err = insertPreparedEvent(ctx, tx, prepared); err != nil {
		return nil, nil, err
	}
	// A filing turned into an fyi replaces nothing, so the old ask stays open.
	if body["type"] == "human_attention_requested" {
		thread, err := s.supersedeAskTx(ctx, tx, actor, superseded, prepared.Body)
		if err != nil {
			return nil, nil, err
		}
		if thread != "" {
			projectionThreads = append(projectionThreads, thread)
		}
	}
	if result != nil {
		if err = storeAskLintTx(ctx, tx, anyStringValue(prepared.Body["id"]), *result, now); err != nil {
			return nil, nil, err
		}
		prepared.Body["ask_lint"] = *result
	}
	if err = recordMatcherHitsTx(ctx, tx, anyStringValue(prepared.Body["id"]), hits, asMapValue(prepared.Body["payload"]), now); err != nil {
		return nil, nil, err
	}
	if topic != "" && body["type"] == "human_attention_requested" {
		if _, err = tx.ExecContext(ctx, `UPDATE brief_asks SET topic=? WHERE ask_id=?`, topic, prepared.Body["id"]); err != nil {
			return nil, nil, err
		}
	}

	if err = markTopicProjectionsDirtyTx(ctx, tx, projectionThreads, time.Now().UTC()); err != nil {
		return nil, nil, err
	}
	return prepared.Body, projectionThreads, nil
}

func askToTell(body, payload map[string]any, subject, basis string) {
	title := anyStringValue(payload["title"])
	text := firstNonEmpty(anyStringValue(payload["situation"]), anyStringValue(payload["body"]), title)
	body["type"], body["summary"] = "message_posted", title
	tell := map[string]any{"kind": "fyi", "title": title, "text": text, "body": text, "subject_ref": subject}
	if basis != "" {
		tell["redirected_by_ruling"] = basis
	}
	body["payload"] = tell
}
