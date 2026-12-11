// Work patching: annotation validation, reference validation, native-mutation
// checks, and PatchWork.

package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// WorkAnnotationKeys returns the keys writable through local work annotations.
func WorkAnnotationKeys() []string {
	return []string{"top_level", "cadence", "goal", "measure", "labels", "roles", "project_ref", "priority", "next_actor", "next_action", "blockers", "wake_condition", "start_at", "due_at", "relations", "executions", "workspace_move", "plan", "source_refs"}
}

// ValidateWorkAnnotations is shared by proposal validation and canonical writes.
func ValidateWorkAnnotations(patch map[string]any) error {
	allowed := WorkAnnotationKeys()
	allowedSet := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		allowedSet[key] = true
	}
	invalid := []string{}
	for key := range patch {
		if !allowedSet[key] {
			invalid = append(invalid, key)
		}
	}
	sort.Strings(invalid)
	if len(invalid) > 0 {
		return workInvalid("annotation keys %s are not allowed; allowed keys: %s", strings.Join(invalid, ", "), strings.Join(allowed, ", "))
	}
	if len(patch) == 0 {
		return workInvalid("annotation patch required; expected a nonempty JSON object")
	}
	return validateWorkLocal(patch)
}

func (s *Store) PatchWork(ctx context.Context, actor, identifier string, version int64, patch map[string]any) (workResult map[string]any, workErr error) {
	if actor == "" {
		return nil, workInvalid("actor required")
	}
	if err := ValidateWorkAnnotations(patch); err != nil {
		return nil, err
	}
	// The work tree decides initiatives; a top_level annotation would be a
	// silent no-op. Point at the one hierarchy verb instead.
	if _, ok := patch["top_level"]; ok {
		return nil, workInvalid("top_level is replaced by the work tree: use anx work move %s --root --reason <why> (or --under <parent>)", firstNonEmptyString(identifier, "<card>"))
	}
	patch = workClone(patch)
	if err := s.validateWorkReferences(ctx, patch); err != nil {
		return nil, err
	}
	w, err := s.GetWork(ctx, identifier)
	if err != nil {
		return nil, err
	}
	id := workString(w["id"])
	if err = s.ensureWorkMetadata(ctx, id, actor); err != nil {
		return nil, err
	}
	m, v, _, _, _, err := s.workMetadata(ctx, id)
	if err != nil {
		return nil, err
	}
	if v != version {
		return nil, ErrConflict
	}
	eventPayload, provenance, err := workPatchEvent(m, patch)
	if err != nil {
		return nil, err
	}
	sourceChanged := sourceEvidenceChanged(m["source_refs"], patch["source_refs"])
	for k, val := range patch {
		m[k] = val
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, ok := patch["cadence"]; ok {
		m["cadence_set_at"] = now
	}
	if _, ok := patch["next_action"]; ok {
		m["next_action_at"] = now
	}
	// Pin the reader's canonical denial set for this flat transaction. It is
	// recomputed after any authority-epoch change and every consuming statement
	// is epoch-guarded, so checks inside the writer stop rebuilding the
	// recursive closure per statement while keeping the same answer.
	ctx, closeAdmission := withResponseMutationReads(ctx)
	defer closeAdmission()
	endWait := InboxPhase(ctx, "writer_wait")
	tx, err := mutationTxBegin(ctx, s.db)
	endWait()
	if err != nil {
		return nil, err
	}
	// The transaction now holds the workspace writer: from here any
	// failure leaves the outcome unknown unless it is a deterministic
	// request rejection.
	defer func() {
		if workErr != nil {
			workErr = mutationOutcomeAfterBegin(workErr)
		}
	}()
	endHold := InboxPhase(ctx, "writer_hold")
	defer endHold()
	defer tx.Rollback()
	// A recovery checkpoint has its own CAS version and deliberately does not
	// bump the work annotation version. Merge its latest value while holding the
	// writer so an otherwise valid annotation patch cannot erase a concurrent
	// checkpoint written after the snapshot above.
	var latestMetadataJSON string
	if err = tx.QueryRowContext(ctx, `SELECT metadata_json FROM work_metadata WHERE card_id=?`, id).Scan(&latestMetadataJSON); err != nil {
		return nil, err
	}
	var latestMetadata map[string]any
	if err = json.Unmarshal([]byte(latestMetadataJSON), &latestMetadata); err != nil {
		return nil, err
	}
	if checkpoint, ok := latestMetadata[recoveryCheckpointKey]; ok {
		m[recoveryCheckpointKey] = checkpoint
	} else {
		delete(m, recoveryCheckpointKey)
	}
	// Preserve concurrent observation progress: observations do not bump the
	// annotation version, and must not be overwritten by this earlier snapshot.
	// The retained evidence refs are resolved from the row under the writer
	// and stored as a marker while they equal source_refs (see
	// sourceEvidenceRefsSame), so a large list is never written twice.
	retained, hadRetained := effectiveSourceEvidenceRefs(latestMetadata)
	if sourceChanged {
		m[sourceEvidenceKey] = time.Now().UTC().Format(time.RFC3339Nano)
		retained, hadRetained = m["source_refs"], true
	} else {
		m[sourceEvidenceKey] = latestMetadata[sourceEvidenceKey]
	}
	if hadRetained {
		setSourceEvidenceRefs(m, retained)
	} else {
		m[sourceEvidenceRefsKey] = nil
	}
	endMetadata := InboxPhase(ctx, "metadata_update")
	res, err := tx.ExecContext(ctx, `UPDATE work_metadata SET metadata_json=?,version=version+1,updated_at=?,updated_by=? WHERE card_id=? AND version=?`, workJSON(m), now, actor, id, version)
	endMetadata()
	if err != nil {
		return nil, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, ErrConflict
	}
	if err = insertWorkEventWithManifest(ctx, tx, actor, w, "card_updated", "Work annotations updated", eventPayload, provenance); err != nil {
		return nil, err
	}

	// A request abandoned while it held the writer must not commit work its
	// caller can no longer observe; roll back instead.
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	endCommit := InboxPhase(ctx, "commit")
	err = tx.Commit()
	endCommit()
	endHold()
	if err != nil {
		return nil, &MutationOutcomeUnknown{Cause: err}
	}
	endHydrate := InboxPhase(ctx, "hydrate")
	defer endHydrate()
	out, err := s.GetWork(ctx, id)
	if err != nil {
		return nil, &MutationOutcomeUnknown{Cause: err}
	}
	return out, nil
}

func (s *Store) validateWorkReferences(ctx context.Context, m map[string]any) error {
	if ref := workString(m["project_ref"]); ref != "" {
		resolved, err := s.ResolveResourceRef(ctx, ResourceRefInput{Type: "topic", Ref: ref})
		if err != nil {
			return workLocalInvalid("project_ref", "must resolve to an existing workspace topic")
		}
		m["project_ref"] = resolved.CanonicalRef
	}
	if ref := workString(m["topic_ref"]); ref != "" {
		resolved, err := s.ResolveResourceRef(ctx, ResourceRefInput{Type: "topic", Ref: ref})
		if err != nil {
			return workLocalInvalid("topic_ref", "must resolve to an existing workspace topic")
		}
		m["topic_ref"] = resolved.CanonicalRef
	}
	if ref := workString(m["document_ref"]); ref != "" {
		resolved, err := s.ResolveResourceRef(ctx, ResourceRefInput{Type: "document", Ref: ref})
		if err != nil {
			return workLocalInvalid("document_ref", "must resolve to an existing workspace document")
		}
		m["document_ref"] = resolved.CanonicalRef
	}
	if _, exists := m["related_refs"]; exists {
		refs, err := optionalStringListField(m, "related_refs")
		if err != nil {
			return workLocalInvalid("related_refs", "must be an array of typed refs")
		}
		m["related_refs"] = refs
	}
	if value, ok := m["relations"]; ok {
		b, _ := json.Marshal(value)
		var relations []map[string]any
		if json.Unmarshal(b, &relations) != nil {
			return workLocalInvalid("relations", "must contain objects")
		}
		for _, relation := range relations {
			ref := workString(relation["ref"])
			kind := workString(relation["kind"])
			typ := ""
			if kind == "parent" || kind == "child" || kind == "depends_on" || kind == "merged_into" {
				typ = "card"
			}
			resolved, err := s.ResolveResourceRef(ctx, ResourceRefInput{Type: typ, Ref: ref})
			if err != nil {
				if errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalidResourceRef) {
					return workLocalInvalid("relations", "relation ref must resolve inside this workspace")
				}
				return fmt.Errorf("resolve work relation: %w", err)
			}
			relation["ref"] = resolved.CanonicalRef
		}
		m["relations"] = relations
	}
	return nil
}

// ensureNativeWorkMutation prevents the legacy card surface from silently
// overriding an external system's source-owned state.
func ensureNativeWorkMutation(ctx context.Context, q queryRower, cardID string) error {
	var authority string
	err := q.QueryRowContext(ctx, `SELECT authority FROM work_metadata WHERE card_id=?`, cardID).Scan(&authority)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if authority != "nexus" {
		return invalidBoardRequest("external work is source-owned; request an authorized PM action")
	}
	return nil
}
