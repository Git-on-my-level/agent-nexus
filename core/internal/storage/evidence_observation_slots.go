package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Existing workspaces already recorded 175. Replace just the persisted view,
// leaving positional observation rows readable through their existing IDs.
// The next metadata upsert reconciles them using the usual per-card delta.
var observationSlotsMigration = migration{Version: 178, AfterApply: installObservationSlots}

const positionalObservationSlot = `'obs:'||j.key`

// Observation evidence need not have a source triple or even be unique.
// Partition by the bounded lookup fields and rank siblings by payload so that
// reordering distinct variants or exact duplicates preserves the multiset.
// Keep card_id in the partition so SQLite can push the trigger's filter down.
const observationEntries = `SELECT card_id,'observation:'||identity||':'||occurrence,evidence_json FROM (
 SELECT card_id,identity,evidence_json,
 row_number() OVER (PARTITION BY card_id,identity ORDER BY evidence_json) AS occurrence
 FROM (
 SELECT m.card_id,json_array(json_extract(j.value,'$.authority'),json_extract(j.value,'$.connection_id'),
 json_extract(j.value,'$.native_id'),json_extract(j.value,'$.url'),json_extract(j.value,'$.identifier')) AS identity,
 json_patch(j.value,json_object('observed_at',COALESCE(NULLIF(json_extract(j.value,'$.observed_at'),''),json_extract(o.body_json,'$.observed_at'),''))) AS evidence_json
 FROM work_metadata m JOIN work_observations o ON o.id=m.latest_observation_id,json_each(o.body_json,'$.evidence') j
 WHERE j.type='object' AND CAST(j.key AS INTEGER)<2000
 ))`

func installObservationSlots(ctx context.Context, tx *sql.Tx) error {
	var view string
	err := tx.QueryRowContext(ctx, `SELECT sql FROM sqlite_schema WHERE type='view' AND name='work_evidence_entries'`).Scan(&view)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.Contains(view, observationEntries) {
		return nil
	}
	before, tail, ok := strings.Cut(view, `SELECT m.card_id,`+positionalObservationSlot)
	_, after, end := strings.Cut(tail, ` UNION ALL SELECT m.card_id,'source',`)
	if !ok || !end {
		return fmt.Errorf("unexpected work_evidence_entries observation projection")
	}
	if _, err = tx.ExecContext(ctx, `DROP VIEW work_evidence_entries`); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, before+observationEntries+` UNION ALL SELECT m.card_id,'source',`+after)
	return err
}
