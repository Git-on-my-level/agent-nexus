package storage

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"agent-nexus-core/internal/resourceaccess"
)

// A source that changes while its target is being scanned resets the target's
// cursor in that same write. New targets discovered transitively by the
// synchronous writer join the same queue. Only its empty check can clear the
// fence, and it runs under the writer reservation.
func scanPrivateAccessPage(ctx context.Context, tx *sql.Tx) (bool, error) {
	var job privateAccessScanJob
	err := tx.QueryRowContext(ctx, `SELECT kind,id,stage,cursor1,cursor2 FROM ra_private_change_log ORDER BY kind,id LIMIT 1`).
		Scan(&job.kind, &job.id, &job.stage, &job.first, &job.second)
	if err == sql.ErrNoRows {
		if _, err := tx.ExecContext(ctx, `DELETE FROM ra_private_pending_scan`); err != nil {
			return false, err
		}
		_, err = tx.ExecContext(ctx, `UPDATE resource_access_epoch SET version=version+1
WHERE singleton=1 AND (SELECT mode FROM ra_private_control WHERE singleton=1)='on'`)
		return err == nil, err
	}
	if err != nil {
		return false, err
	}
	if err := job.step(ctx, tx); err != nil {
		return false, fmt.Errorf("private access scan stage %d: %w", job.stage, err)
	}
	_, err = tx.ExecContext(ctx, `UPDATE ra_private_pending_scan SET batches_completed=batches_completed+1 WHERE singleton=1`)
	return false, err
}

type privateAccessScanJob struct {
	kind, id      string
	stage         int
	first, second any
}

func (j privateAccessScanJob) advance(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_change_log SET stage=stage+1,cursor1=NULL,cursor2=NULL WHERE kind=? AND id=?`, j.kind, j.id)
	return err
}

func (j privateAccessScanJob) save(ctx context.Context, tx *sql.Tx, first, second any) error {
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_change_log SET cursor1=?,cursor2=? WHERE kind=? AND id=?`, first, second, j.kind, j.id)
	return err
}

func (j privateAccessScanJob) finish(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM ra_private_change_log WHERE kind=? AND id=?`, j.kind, j.id)
	return err
}

func (j privateAccessScanJob) step(ctx context.Context, tx *sql.Tx) error {
	switch j.stage {
	case 0:
		return j.clearSpellings(ctx, tx)
	case 1:
		var reached bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ra_private_closure WHERE kind=? AND id=?)`, j.kind, j.id).Scan(&reached); err != nil {
			return err
		}
		if !reached {
			return j.clearMatches(ctx, tx)
		}
		return j.seedSpellings(ctx, tx)
	case 2:
		return j.identitySpellings(ctx, tx)
	case 3:
		return j.graphMatches(ctx, tx, 0)
	case 4:
		return j.graphMatches(ctx, tx, 2)
	case 5:
		return j.historicalMatches(ctx, tx)
	default:
		return fmt.Errorf("unknown scan stage")
	}
}

func (j privateAccessScanJob) clearSpellings(ctx context.Context, tx *sql.Tx) error {
	result, err := tx.ExecContext(ctx, `DELETE FROM ra_private_spellings WHERE kind=?1 AND id=?2 AND (mode,ref,is_ref) IN (
SELECT mode,ref,is_ref FROM ra_private_spellings WHERE kind=?1 AND id=?2 ORDER BY mode,ref,is_ref LIMIT ?3)`, j.kind, j.id, privateAccessChunk)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count == privateAccessChunk {
		return err
	}
	return j.advance(ctx, tx)
}

func (j privateAccessScanJob) clearMatches(ctx context.Context, tx *sql.Tx) error {
	result, err := tx.ExecContext(ctx, `DELETE FROM ra_private_matches WHERE target_kind=?1 AND target_id=?2 AND (source_kind,source_id) IN (
SELECT source_kind,source_id FROM ra_private_matches WHERE target_kind=?1 AND target_id=?2 ORDER BY source_kind,source_id LIMIT ?3)`, j.kind, j.id, privateAccessChunk)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count == privateAccessChunk {
		return err
	}
	return j.finish(ctx, tx)
}

func (j privateAccessScanJob) seedSpellings(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, privateAccessSpellingInsert+`
SELECT 'selector' mode,?1 kind,?2 id,?2 ref,0 is_ref WHERE ?2<>'' AND ?1 NOT LIKE 'filter/%'
AND ?1 NOT IN ('brief_loop','plan','work_evidence_record','work_evidence_alias','external_key')
UNION ALL SELECT mode,kind,id,ref,is_ref FROM (`+privateAccessSelectors(`SELECT ?1 kind,?2 id,?2 v
UNION ALL SELECT 'card',card_id,json_extract(metadata_json,'$.source.url')
FROM work_metadata WHERE ?1='card' AND card_id=?2 AND authority<>'nexus'`)+`)
) WHERE true ON CONFLICT DO NOTHING`, j.kind, j.id); err != nil {
		return err
	}
	return j.advance(ctx, tx)
}

var privateAccessSpellingInsert = `INSERT INTO ra_private_spellings(kind,id,mode,ref,is_ref,atom,prose_atom)
SELECT kind,id,mode,ref,is_ref,unhex(` + privateAccessAtomSQL + `),unhex(` + privateAccessProseSQL + `)
FROM (`

var privateAccessAtomSQL = resourceaccess.AtomKeySQL("ref")
var privateAccessProseSQL = resourceaccess.ProseKeySQL("ref")

func privateAccessSelectors(from string) string {
	return `SELECT 'selector' mode,s.kind,s.id,j.value ref,1 is_ref FROM (` + from + `) s CROSS JOIN
json_each(json_array(CASE WHEN kind='external_key' OR kind='card' AND (v LIKE 'http://%' OR v LIKE 'https://%')
THEN v ELSE kind||':'||v END,CASE WHEN kind='document' THEN 'doc:'||v END)) j
WHERE v<>'' AND j.value IS NOT NULL AND kind NOT LIKE 'filter/%'
AND kind NOT IN ('work_evidence_record','work_evidence_alias','document_history')`
}

func (j privateAccessScanJob) identitySpellings(ctx context.Context, tx *sql.Tx) error {
	query := `SELECT max(identity_id) FROM (SELECT identity_id FROM resource_access_identities WHERE kind=?1 AND resource_id=?2`
	args := []any{j.kind, j.id, privateAccessChunk}
	where := ""
	if j.first != nil {
		where = " AND identity_id>?4"
		args = append(args, j.first)
	}
	var upper sql.NullInt64
	if err := tx.QueryRowContext(ctx, query+where+` ORDER BY identity_id LIMIT ?3)`, args...).Scan(&upper); err != nil {
		return err
	}
	if !upper.Valid {
		return j.advance(ctx, tx)
	}
	args[2] = upper.Int64
	_, err := tx.ExecContext(ctx, privateAccessSpellingInsert+privateAccessSelectors(`
SELECT kind,resource_id id,ref v FROM resource_access_identities WHERE kind=?1 AND resource_id=?2 AND identity_id<=?3`+where)+
		`) WHERE true ON CONFLICT DO NOTHING`, args...)
	if err != nil {
		return err
	}
	return j.save(ctx, tx, upper.Int64, nil)
}

func (j privateAccessScanJob) graphMatches(ctx context.Context, tx *sql.Tx, ledger int) error {
	where := ` WHERE parent_kind=?1 AND parent_id=?2 AND ledger=?3`
	args := []any{j.kind, j.id, ledger, privateAccessChunk}
	if j.first != nil {
		where += ` AND (child_kind,child_id)>(?5,?6)`
		args = append(args, j.first, j.second)
	}
	const graph = ` FROM resource_access_admission_graph INDEXED BY idx_access_admission_graph_parent`
	var kind, id string
	err := tx.QueryRowContext(ctx, `SELECT child_kind,child_id FROM (SELECT child_kind,child_id`+
		graph+where+` ORDER BY child_kind,child_id LIMIT ?4) ORDER BY child_kind DESC,child_id DESC LIMIT 1`, args...).Scan(&kind, &id)
	if err == sql.ErrNoRows {
		return j.advance(ctx, tx)
	}
	if err != nil {
		return err
	}
	args[3] = kind
	// Number the high key explicitly to preserve the optional low-key bindings.
	where += ` AND (child_kind,child_id)<=(?4,?` + fmt.Sprint(len(args)+1) + `)`
	args = append(args, id)
	_, err = tx.ExecContext(ctx, `INSERT INTO ra_private_matches SELECT child_kind,child_id,parent_kind,parent_id`+
		graph+where+` ON CONFLICT DO NOTHING`, args...)
	if err != nil {
		return err
	}
	return j.save(ctx, tx, kind, id)
}

func (j privateAccessScanJob) historicalMatches(ctx context.Context, tx *sql.Tx) error {
	switch j.kind {
	case "document_history":
		if _, err := tx.ExecContext(ctx, `INSERT INTO ra_private_matches VALUES('document',?,'document_history',?) ON CONFLICT DO NOTHING`, j.id, j.id); err != nil {
			return err
		}
	case "thread", "event":
		return j.historicalWakeups(ctx, tx)
	}
	return j.finish(ctx, tx)
}

func (j privateAccessScanJob) historicalWakeups(ctx context.Context, tx *sql.Tx) error {
	where := `thread_id=?1`
	key := `created_at,wakeup_id`
	from := ` FROM agent_wakeups INDEXED BY idx_agent_wakeups_thread_trigger_created WHERE `
	if j.kind == "event" {
		where = `trigger_event_id=?1`
		key = `rowid,rowid`
		from = ` FROM agent_wakeups INDEXED BY idx_wakeups_access_trigger_event WHERE `
	}
	args := []any{j.id, privateAccessChunk}
	if j.first != nil {
		where += ` AND (` + key + `)>(?3,?4)`
		args = append(args, j.first, j.second)
	}
	query := `SELECT wakeup_id,` + key + from + where + ` ORDER BY ` + key + ` LIMIT ?2`
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var wakeup string
	var first, second any
	n := 0
	for rows.Next() {
		if err := rows.Scan(&wakeup, &first, &second); err != nil {
			return err
		}
		if wakeup != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO ra_private_matches VALUES('wakeup',?,?,?) ON CONFLICT DO NOTHING`, wakeup, j.kind, j.id); err != nil {
				return err
			}
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if n < privateAccessChunk {
		return j.finish(ctx, tx)
	}
	return j.save(ctx, tx, first, second)
}

// RunPrivateAccessMaintenance prioritizes the serving index. Historical
// provenance gets a separate transaction periodically or while the scan is idle.
func (w *Workspace) RunPrivateAccessMaintenance(ctx context.Context, onError func(error)) {
	const scansPerProvenancePage = 8
	var scanPages int
	var provenanceDone bool
	delay := time.Second
	for compactMigrationWait(ctx, delay) {
		scanDone, err := w.MaintainPrivateAccessBatch(ctx)
		if err == nil && !scanDone {
			scanPages++
		}
		if err == nil && !provenanceDone && (scanDone || scanPages == scansPerProvenancePage) {
			scanPages = 0
			provenanceDone, err = w.MaintainPrivateAccessProvenanceBatch(ctx)
		}
		switch {
		case err == nil && scanDone && provenanceDone:
			delay = time.Second
		case err == nil:
			delay = 10 * time.Millisecond
		case compactMigrationRetryable(err):
			delay = 250 * time.Millisecond
		default:
			if ctx.Err() == nil && onError != nil {
				onError(err)
			}
			delay = time.Minute
		}
	}
}

func (w *Workspace) runServingPrivateAccess(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.RunPrivateAccessMaintenance(ctx, func(error) {
			log.Print("private access index: retrying bounded batch")
		})
	}()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	report := func() {
		decisions, mismatches := resourceaccess.TakePrivateAccessCompareCounts()
		if decisions != 0 {
			log.Printf("private_access_compare decisions=%d mismatches=%d", decisions, mismatches)
		}
	}
	for {
		select {
		case <-ticker.C:
			report()
		case <-ctx.Done():
			<-done
			report()
			return
		}
	}
}
