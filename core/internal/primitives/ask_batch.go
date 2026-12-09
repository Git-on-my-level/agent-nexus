package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"agent-nexus-core/internal/asklint"
	"github.com/google/uuid"
)

// MaxAskBatchMembers bounds one filed ask batch. Per-request cost on every
// batch path (filing, derivation, answering) is bounded by this constant.
const MaxAskBatchMembers = 10
const MinAskBatchMembers = 2

// CurationBatchInboxPrefix is the brief respond id for an accepted curation
// batch. POST /inbox/{id}/respond with this id answers every open member.
const CurationBatchInboxPrefix = "inbox:curation-batch:"

// FiledBatchAnchorBefore reports whether member a is the older filed-batch
// anchor. The inbox projection and the brief both pin the respond id to the
// oldest member of the full batch, withdrawn or not and on the brief page or
// not. An earlier event time wins; a missing timestamp does not take part in
// that comparison. Equal times break the tie by event id. The brief lookup
// orders brief_asks by created_at, ask_id, and created_at stores this event time.
func FiledBatchAnchorBefore(aTime time.Time, aOK bool, aID string, bTime time.Time, bOK bool, bID string) bool {
	if aOK && bOK && !aTime.Equal(bTime) {
		return aTime.Before(bTime)
	}
	return aID < bID
}

// HumanAttentionInboxItemID is the derived inbox id. An empty subject or
// source segment is "none", matching the inbox projection.
func HumanAttentionInboxItemID(category, threadID, subjectID, sourceEventID string) string {
	if strings.TrimSpace(subjectID) == "" {
		subjectID = "none"
	}
	if strings.TrimSpace(sourceEventID) == "" {
		sourceEventID = "none"
	}
	return "inbox:" + category + ":" + threadID + ":" + subjectID + ":" + sourceEventID
}

// CurationBatchInboxItemID is the brief decision id for an accepted curation batch.
func CurationBatchInboxItemID(key string) string {
	return CurationBatchInboxPrefix + strings.TrimSpace(key)
}

// CurationBatchClaimID keys the atomic answer claim for a curation batch.
// It does not collide with filed batch ids (askbatch_…).
func CurationBatchClaimID(key string) string {
	return "curation:" + strings.TrimSpace(key)
}

// ErrHumanAttentionMemberWithdrawn reports that a batch member was withdrawn
// before its answer could commit. The error text carries the member's ask ref;
// every other member of the batch is left untouched.
var ErrHumanAttentionMemberWithdrawn = errors.New("human_attention_member_withdrawn")

// AppendTaskAttentionEventBatch files N related asks as one atomic batch: the
// server-assigned batch id lands in every member's payload, and either every
// member commits or none does. When requestKey is set, the filing replay row
// commits inside the same transaction as the member events (the
// asks.batch.create scope, shaped like AppendEventWithReplay), so a crash
// after commit or a concurrent same-key create replays the original batch
// instead of filing a second one. Callers must have validated the member
// events; bodies are cloned so the caller's maps are never mutated.
func (s *Store) AppendTaskAttentionEventBatch(ctx context.Context, actor, requestKey, requestHash string, events []map[string]any) (map[string]any, bool, error) {
	if len(events) < MinAskBatchMembers || len(events) > MaxAskBatchMembers {
		return nil, false, fmt.Errorf("ask batch must contain %d to %d asks", MinAskBatchMembers, MaxAskBatchMembers)
	}
	bodies := make([]map[string]any, 0, len(events))
	dbBytes := 0
	for _, event := range events {
		body := cloneMap(event)
		if strings.TrimSpace(anyStringValue(asMapValue(body["payload"])["batch_id"])) != "" {
			return nil, false, workInvalid("batch_id is assigned by the server")
		}
		prepared, err := prepareEventForInsert(actor, body)
		if err != nil {
			return nil, false, err
		}
		dbBytes += len(prepared.PayloadJSON) + len(prepared.RefsJSON) + 4096
		bodies = append(bodies, body)
	}
	batchID := "askbatch_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	for _, body := range bodies {
		// cloneMap is shallow: re-clone the payload so the caller's maps are
		// never mutated (a retry's idempotency hash must see identical input).
		payload := cloneMap(asMapValue(body["payload"]))
		payload["batch_id"] = batchID
		body["payload"] = payload
	}
	if s.quota.enabled() && !replayOwnsQuota(ctx, s) {
		s.quotaMu.Lock()
		defer s.quotaMu.Unlock()
		if s.quota.MaxBlobBytes > 0 {
			if err := s.ensureBlobUsageLedgerInitialized(ctx); err != nil {
				return nil, false, err
			}
		}
	}
	if err := s.checkWorkspaceWriteQuota(ctx, 0, quotaWriteDelta{dbBytes: int64(dbBytes)}, blobLedgerWritePlan{}); err != nil {
		return nil, false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	if requestKey != "" {
		// Replay inside the filing transaction: an exact retry returns the
		// original batch and a changed body conflicts before anything writes.
		var replay IdempotencyReplay
		var raw string
		err = tx.QueryRowContext(ctx, `SELECT request_hash,response_status,response_json FROM idempotency_replays WHERE scope='asks.batch.create' AND actor_id=? AND request_key=?`, actor, requestKey).Scan(&replay.RequestHash, &replay.Status, &raw)
		if err == nil {
			if replay.RequestHash != requestHash {
				return nil, false, ErrConflict
			}
			if err := json.Unmarshal([]byte(raw), &replay.Response); err != nil {
				return nil, false, err
			}
			return replay.Response, true, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, false, err
		}
	}
	stored := make([]map[string]any, 0, len(bodies))
	var warnings []map[string]any
	lintMembers := make([]asklint.Result, 0, len(bodies))
	for _, body := range bodies {
		storedBody, _, err := s.appendTaskAttentionEventTx(ctx, tx, actor, body)
		if err != nil {
			if found, ok := lintError(err); ok {
				lintMembers = append(lintMembers, found)
				continue
			}
			return nil, false, err
		}
		member, ok := storedBody["ask_lint"].(asklint.Result)
		if !ok {
			member = emptyAskLint()
		}
		lintMembers = append(lintMembers, member)
		delete(storedBody, "ask_lint")
		stored = append(stored, storedBody)
		if warning := AskReviewLintWarning(storedBody, member); warning != nil {
			warnings = append(warnings, warning)
		}
	}
	lint := combinedAskLint(lintMembers)
	if lint.Blocked {
		return nil, false, &AskLintError{Result: lint}
	}
	response := map[string]any{"batch_id": batchID, "events": stored, "ask_lint": lint}
	if len(warnings) > 0 {
		response["warnings"] = warnings
	}
	if requestKey != "" {
		encoded, err := json.Marshal(response)
		if err != nil {
			return nil, false, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO idempotency_replays(scope,actor_id,request_key,request_hash,response_status,response_json) VALUES('asks.batch.create',?,?,?,201,?)`, actor, requestKey, requestHash, string(encoded)); err != nil {
			return nil, false, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, false, err
	}
	return response, false, nil
}

// HumanAttentionBatchResponseMember is one member answer inside an atomic
// batch response. Notify carries that member's wake decision; delivery=none
// members pass requested=false so no wake batch row is queued for them.
type HumanAttentionBatchResponseMember struct {
	SourceEventID string
	InboxItemID   string
	Event         map[string]any
	Notify        map[string]any
}

// HumanAttentionBatchResponseResult is the stored outcome of one member answer.
type HumanAttentionBatchResponseResult struct {
	AskRef      string         `json:"ask_ref"`
	Event       map[string]any `json:"event"`
	TaskOutcome any            `json:"task_outcome"`
}

// AppendHumanAttentionBatchResponse records one answer per batch member in a
// single transaction: every member event, resolution, claim and wake entry
// commits together, and the whole batch replays through one claim row.
func (s *Store) AppendHumanAttentionBatchResponse(
	ctx context.Context,
	actorID string,
	batchID string,
	inboxItemID string,
	key string,
	hash string,
	members []HumanAttentionBatchResponseMember,
	responseFields ...map[string]any,
) (map[string]any, bool, error) {
	return s.appendHumanAttentionBatchResponse(ctx, actorID, batchID, inboxItemID, key, hash, members, false, responseFields...)
}

// AppendHumanAttentionBatchPartialResponse answers some open members of a
// filed batch and leaves the rest open. It commits exactly like a full batch
// response, with two differences: the claim row is keyed by the batch id and
// the first answered member (each member is answered once, so the key is
// unique per submission), and the batch's derived inbox row stays for the
// projection to rebuild from the members still open.
func (s *Store) AppendHumanAttentionBatchPartialResponse(
	ctx context.Context,
	actorID string,
	batchID string,
	inboxItemID string,
	key string,
	hash string,
	members []HumanAttentionBatchResponseMember,
	responseFields ...map[string]any,
) (map[string]any, bool, error) {
	return s.appendHumanAttentionBatchResponse(ctx, actorID, batchID, inboxItemID, key, hash, members, true, responseFields...)
}

// partialBatchClaimSeparator joins a batch id and a member id in the claim key
// of a partial submission; full submissions keep the bare batch id.
const partialBatchClaimSeparator = "#"

func (s *Store) appendHumanAttentionBatchResponse(
	ctx context.Context,
	actorID string,
	batchID string,
	inboxItemID string,
	key string,
	hash string,
	members []HumanAttentionBatchResponseMember,
	partial bool,
	responseFields ...map[string]any,
) (map[string]any, bool, error) {
	if strings.TrimSpace(batchID) == "" || len(members) == 0 {
		return nil, false, fmt.Errorf("batch id and members are required")
	}
	if s.quota.enabled() && !replayOwnsQuota(ctx, s) {
		s.quotaMu.Lock()
		defer s.quotaMu.Unlock()
	}
	dbBytes := 0
	type preparedMember struct {
		member   HumanAttentionBatchResponseMember
		prepared preparedEvent
	}
	preparedMembers := make([]preparedMember, 0, len(members))
	for _, member := range members {
		prepared, err := prepareEventForInsert(actorID, member.Event)
		if err != nil {
			return nil, false, err
		}
		dbBytes += len(prepared.PayloadJSON) + len(prepared.RefsJSON) + 512
		preparedMembers = append(preparedMembers, preparedMember{member: member, prepared: prepared})
	}
	if err := s.checkWorkspaceWriteQuota(ctx, 0, quotaWriteDelta{dbBytes: int64(dbBytes)}, blobLedgerWritePlan{}); err != nil {
		return nil, false, err
	}
	ctx, closeAdmission := withResponseMutationReads(ctx)
	defer closeAdmission()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	results := make([]HumanAttentionBatchResponseResult, 0, len(preparedMembers))
	for _, pm := range preparedMembers {
		payload := asMapValue(pm.prepared.Body["payload"])
		if err := insertPreparedEvent(ctx, tx, pm.prepared); err != nil {
			return nil, false, err
		}
		resolution, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO human_attention_request_resolutions(request_event_id,resolution_event_id,resolution_type,actor_id,created_at) VALUES(?,?,'answered',?,?)`,
			pm.member.SourceEventID, pm.prepared.Body["id"], actorID, pm.prepared.Body["ts"])
		if err != nil {
			return nil, false, err
		}
		inserted, err := resolution.RowsAffected()
		if err != nil {
			return nil, false, err
		}
		if inserted == 0 {
			if err := tx.Rollback(); err != nil {
				return nil, false, err
			}
			if key != "" {
				replay, replayErr := s.HumanAttentionBatchResponseReplay(ctx, actorID, key, hash)
				if replayErr == nil {
					return replay, true, nil
				}
				if !errors.Is(replayErr, ErrNotFound) {
					return nil, false, replayErr
				}
			}
			// A member withdrawn after the reader loaded the item must not be
			// reported as "already answered": name it so the caller can refresh
			// against the shrunk batch, and leave the other members untouched.
			var resolutionType string
			if err := s.db.QueryRowContext(ctx, `SELECT resolution_type FROM human_attention_request_resolutions WHERE request_event_id=?`, pm.member.SourceEventID).Scan(&resolutionType); err == nil && resolutionType == "withdrawn" {
				return nil, false, fmt.Errorf("%w: %s", ErrHumanAttentionMemberWithdrawn, "event:"+pm.member.SourceEventID)
			}
			return nil, false, ErrHumanAttentionAlreadyResponded
		}
		if _, err := recordAnswerDispositionTx(ctx, tx, pm.member.SourceEventID, anyStringValue(pm.prepared.Body["id"]), actorID, anyStringValue(pm.prepared.Body["ts"]), time.Now().UTC()); err != nil {
			return nil, false, err
		}
		if err := recordAskSkipSignalTx(ctx, tx, pm.member.SourceEventID, payload, time.Now()); err != nil {
			return nil, false, err
		}
		if err := s.applyAccessDecisionTx(ctx, tx, pm.member.SourceEventID, actorID, anyStringValue(payload["outcome"]), accessDecisionReason(payload), anyStringValue(pm.prepared.Body["ts"])); err != nil {
			return nil, false, err
		}
		taskOutcome, err := s.applyAskTaskOutcomeTx(ctx, tx, actorID, pm.member.SourceEventID, pm.prepared.Body)
		if err != nil {
			return nil, false, err
		}
		// Member claims keep request_key empty: the (actor_id, request_key)
		// unique index there is per row, and the batch replays through its own
		// claim row. The row still marks the member answered for claim checks.
		memberResponse := map[string]any{"event": pm.prepared.Body, "task_outcome": taskOutcome}
		memberRaw, err := json.Marshal(memberResponse)
		if err != nil {
			return nil, false, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO human_attention_response_claims(request_event_id,inbox_item_id,actor_id,request_key,request_hash,response_event_id,response_json,created_at) VALUES(?,?,?,'','',?,?,?)`,
			pm.member.SourceEventID, pm.member.InboxItemID, actorID, pm.prepared.Body["id"], string(memberRaw), time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return nil, false, err
		}
		if err := queueHumanAttentionAnswerWakeBatchTx(ctx, tx, pm.member.SourceEventID, pm.prepared.Body, pm.member.Notify); err != nil {
			return nil, false, err
		}
		results = append(results, HumanAttentionBatchResponseResult{
			// The ask's own ref, echoing the request's ask_ref so consumers
			// can correlate; the answer event id lives in Event["id"].
			AskRef:      "event:" + pm.member.SourceEventID,
			Event:       pm.prepared.Body,
			TaskOutcome: taskOutcome,
		})
	}
	// The stored and returned shapes must match exactly: normalize through
	// JSON so the claim row and the in-memory response carry the same []any.
	raw, err := json.Marshal(results)
	if err != nil {
		return nil, false, err
	}
	var answersAny []any
	if err := json.Unmarshal(raw, &answersAny); err != nil {
		return nil, false, err
	}
	response := map[string]any{}
	if len(responseFields) > 0 {
		for k, v := range responseFields[0] {
			response[k] = v
		}
	}
	response["batch_id"], response["answers"] = batchID, answersAny
	raw, err = json.Marshal(response)
	if err != nil {
		return nil, false, err
	}
	claimID := batchID
	if partial {
		claimID = batchID + partialBatchClaimSeparator + members[0].SourceEventID
	}
	claimResult, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO human_attention_batch_response_claims(batch_id,inbox_item_id,actor_id,request_key,request_hash,response_json,created_at) VALUES(?,?,?,?,?,?,?)`,
		claimID, inboxItemID, actorID, key, hash, string(raw), time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, false, err
	}
	claimed, err := claimResult.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	if claimed == 0 {
		if err := tx.Rollback(); err != nil {
			return nil, false, err
		}
		if key != "" {
			replay, replayErr := s.HumanAttentionBatchResponseReplay(ctx, actorID, key, hash)
			if replayErr == nil {
				return replay, true, nil
			}
			if !errors.Is(replayErr, ErrNotFound) {
				return nil, false, replayErr
			}
		}
		return nil, false, ErrHumanAttentionAlreadyResponded
	}
	// Drop the batch row and each member row. Filed batches share one derived
	// id; a curation batch has one derived row per member. A partial answer
	// keeps the batch row: the projection rebuilds it from the open members.
	drop := map[string]struct{}{strings.TrimSpace(inboxItemID): {}}
	if partial {
		drop = map[string]struct{}{}
	}
	for _, pm := range preparedMembers {
		if partial {
			break
		}
		if id := strings.TrimSpace(pm.member.InboxItemID); id != "" {
			drop[id] = struct{}{}
		}
	}
	for id := range drop {
		if id == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM derived_inbox_items WHERE id=?`, id); err != nil {
			return nil, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return response, false, nil
}

// HumanAttentionBatchResponseReplay resolves a retried batch submit before
// consulting the open inbox projection, which the answered batch has left.
func (s *Store) HumanAttentionBatchResponseReplay(ctx context.Context, actorID, key, hash string) (map[string]any, error) {
	if key == "" {
		return nil, ErrNotFound
	}
	var storedHash, raw string
	err := s.db.QueryRowContext(ctx, `SELECT request_hash,response_json FROM human_attention_batch_response_claims WHERE actor_id=? AND request_key=?`, actorID, key).Scan(&storedHash, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if storedHash != hash {
		return nil, ErrHumanAttentionIdempotencyConflict
	}
	var response map[string]any
	if err := json.Unmarshal([]byte(raw), &response); err != nil {
		return nil, err
	}
	return response, nil
}

// HumanAttentionBatchResponseClaimed reports whether the batch has been
// answered already.
func (s *Store) HumanAttentionBatchResponseClaimed(ctx context.Context, batchID string) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM human_attention_batch_response_claims WHERE batch_id=?`, strings.TrimSpace(batchID)).Scan(&count)
	return count > 0, err
}

// HumanAttentionBatchResponseRequest recovers the answered batch behind an
// inbox item id so authorization can consult the stored response after the
// open projection row is gone.
func (s *Store) HumanAttentionBatchResponseRequest(ctx context.Context, inboxItemID string) (map[string]any, error) {
	var raw string
	var batchID string
	err := s.db.QueryRowContext(ctx, `SELECT batch_id,response_json FROM human_attention_batch_response_claims WHERE inbox_item_id=?`, strings.TrimSpace(inboxItemID)).Scan(&batchID, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var response map[string]any
	if err := json.Unmarshal([]byte(raw), &response); err != nil {
		return nil, err
	}
	batchID, _, _ = strings.Cut(batchID, partialBatchClaimSeparator)
	response["batch_id"] = batchID
	return response, nil
}

// SaveHumanAttentionBatchResponseResult replaces the stored combined response
// (the handler attaches hygiene and derived fields after commit).
func (s *Store) SaveHumanAttentionBatchResponseResult(ctx context.Context, batchID string, response map[string]any) error {
	raw, err := json.Marshal(response)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE human_attention_batch_response_claims SET response_json=? WHERE batch_id=?`, string(raw), strings.TrimSpace(batchID))
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return fmt.Errorf("batch response claim missing for %s", batchID)
	}
	return nil
}

// AskBatchQuestionFields copies a member's display order and per-question
// fields onto its section of a derived batch item or brief member.
func AskBatchQuestionFields(dst, payload map[string]any) {
	if position := AskBatchPosition(payload); position > 0 {
		dst["position"] = position
	}
	if payload["multi_select"] == true {
		dst["multi_select"] = true
	}
	if note := strings.TrimSpace(anyStringValue(payload["note"])); note != "" {
		dst["note"] = note
	}
}

// AskBatchPosition is a member's 1-based question number, 0 when the batch
// was filed before positions existed.
func AskBatchPosition(payload map[string]any) int {
	switch value := payload["batch_position"].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	}
	return 0
}
