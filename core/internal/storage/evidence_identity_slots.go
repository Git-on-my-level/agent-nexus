package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Version 175 keys source_refs evidence records by source identity instead of
// array position. A positional slot ('refs:'||index) made inserting one entry
// anywhere but the end, removing one or reordering the list rewrite every
// later record, every lookup key and every authorization edge and admission
// contribution derived from them. On a card with ~560 source refs, one PATCH
// changed ~250k rows; on a large workspace the cascade held the writer for
// most of an hour. Source identities are unique per card (validated on every
// write path), so identity slots keep record IDs stable across reorders.
var evidenceIdentitySlotsMigration = migration{Version: 175, AfterApply: installEvidenceIdentitySlots, Verify: verifyEvidenceIdentitySlots}

const (
	positionalEvidenceSlot = `'refs:'||j.key AS slot`
	// Entries without a text identity keep their positional slot.
	identityEvidenceSlotExpr = `CASE WHEN json_type(j.value,'$.authority')='text' AND json_type(j.value,'$.connection_id')='text' AND json_type(j.value,'$.native_id')='text'
 THEN 'ref:'||json_array(json_extract(j.value,'$.authority'),json_extract(j.value,'$.connection_id'),json_extract(j.value,'$.native_id')) ELSE 'refs:'||j.key END`
	identityEvidenceSlot = identityEvidenceSlotExpr + ` AS slot`
)

func installEvidenceIdentitySlots(ctx context.Context, tx *sql.Tx) error {
	var view string
	err := tx.QueryRowContext(ctx, `SELECT sql FROM sqlite_schema WHERE type='view' AND name='work_evidence_entries'`).Scan(&view)
	if err == sql.ErrNoRows {
		return nil // no evidence index in this schema
	}
	if err != nil {
		return err
	}
	if !strings.Contains(view, identityEvidenceSlot) {
		if strings.Count(view, positionalEvidenceSlot) != 1 {
			return fmt.Errorf("work_evidence_entries has an unexpected source_refs slot")
		}
		view = strings.Replace(view, positionalEvidenceSlot, identityEvidenceSlot, 1)
		for _, q := range []string{`DROP VIEW work_evidence_entries`, view} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return fmt.Errorf("evidence identity slots: %w", err)
			}
		}
	}
	// Re-key existing records in place. Their IDs, evidence and lookup keys
	// are unchanged, so no authorization edge or admission row moves. A
	// conflicting identity (never written by a validated path) is left for the
	// card's next write to reconcile.
	// (No OR IGNORE: an outer conflict clause would override trigger bodies.)
	const identity = `'ref:'||json_array(json_extract(r.evidence_json,'$.authority'),json_extract(r.evidence_json,'$.connection_id'),json_extract(r.evidence_json,'$.native_id'))`
	_, err = tx.ExecContext(ctx, `UPDATE work_evidence_records AS r SET slot=`+identity+`
 WHERE r.slot GLOB 'refs:*' AND json_valid(r.evidence_json)
 AND json_type(r.evidence_json,'$.authority')='text' AND json_type(r.evidence_json,'$.connection_id')='text' AND json_type(r.evidence_json,'$.native_id')='text'
 AND NOT EXISTS(SELECT 1 FROM work_evidence_records o WHERE o.card_id=r.card_id AND o.slot=`+identity+`)`)
	if err != nil {
		return err
	}
	return keepStoredLongAtomEdges(ctx, tx)
}

// Delta triggers installed by restrictAdmissionUpdates compared the stored
// edge spelling with raw proposed atoms. Each update of a source holding an
// unchanged long atom (over 256 bytes) deleted that atom's sentinel edge right
// after re-proposing it: the edge was lost, its body garbage-collected and
// every admission contribution recomputed. Rewrite installed programs in place.
const (
	edgeDeltaKeepMarker = `target_ref NOT IN (WITH proposed(kind,id,ref) AS (`
	edgeDeltaRawTail    = `) SELECT ref FROM proposed)`
)

func keepStoredLongAtomEdges(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT name,sql FROM sqlite_schema WHERE type='trigger' AND instr(sql,?)>0`, edgeDeltaKeepMarker)
	if err != nil {
		return err
	}
	type trigger struct{ name, sql string }
	var triggers []trigger
	for rows.Next() {
		var t trigger
		if err := rows.Scan(&t.name, &t.sql); err != nil {
			rows.Close()
			return err
		}
		triggers = append(triggers, t)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, t := range triggers {
		program, changed := storedLongAtomEdgeProgram(t.sql)
		if !changed {
			continue
		}
		for _, q := range []string{`DROP TRIGGER "` + strings.ReplaceAll(t.name, `"`, `""`) + `"`, program} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return fmt.Errorf("keep long atom edges in %s: %w", t.name, err)
			}
		}
	}
	return nil
}

// storedLongAtomEdgeProgram rewrites each raw keep-list in a trigger program.
// A keep-list already in the stored form is left as written.
func storedLongAtomEdgeProgram(program string) (string, bool) {
	changed := false
	var out strings.Builder
	for {
		at := strings.Index(program, edgeDeltaKeepMarker)
		if at < 0 {
			break
		}
		head := at + len(edgeDeltaKeepMarker)
		out.WriteString(program[:head])
		program = program[head:]
		end := strings.Index(program, edgeDeltaRawTail)
		if next := strings.Index(program, edgeDeltaKeepMarker); end < 0 || (next >= 0 && next < end) {
			continue
		}
		out.WriteString(program[:end])
		out.WriteString(`) SELECT ` + storedAccessAtomSQL("ref") + ` FROM proposed)`)
		program = program[end+len(edgeDeltaRawTail):]
		changed = true
	}
	out.WriteString(program)
	return out.String(), changed
}

func verifyEvidenceIdentitySlots(ctx context.Context, tx *sql.Tx) error {
	var view sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT sql FROM sqlite_schema WHERE type='view' AND name='work_evidence_entries'`).Scan(&view)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if !strings.Contains(view.String, identityEvidenceSlot) {
		return fmt.Errorf("work_evidence_entries does not key source_refs evidence by identity")
	}
	rows, err := tx.QueryContext(ctx, `SELECT name,sql FROM sqlite_schema WHERE type='trigger' AND instr(sql,?)>0`, edgeDeltaKeepMarker)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name, program string
		if err := rows.Scan(&name, &program); err != nil {
			return err
		}
		if _, raw := storedLongAtomEdgeProgram(program); raw {
			return fmt.Errorf("trigger %s keeps raw spellings of long access atoms", name)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return nil
}
