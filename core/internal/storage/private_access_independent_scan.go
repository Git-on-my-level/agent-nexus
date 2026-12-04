package storage

import (
	"context"
	"database/sql"
	"fmt"
)

const (
	privateAccessScanReset = iota
	privateAccessScanRoots
	privateAccessScanSources
)

type privateAccessCursor struct {
	stage, input int
	first, last  any
}

func scanPrivateAccessIndependent(ctx context.Context, tx *sql.Tx, limit int, hasPM bool) (bool, error) {
	var pending bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ra_private_pending_scan)`).Scan(&pending); err != nil || !pending {
		return !pending, err
	}
	var cursor privateAccessCursor
	if err := tx.QueryRowContext(ctx, `SELECT stage,input,cursor1,cursor2 FROM ra_private_independent WHERE singleton=1`).
		Scan(&cursor.stage, &cursor.input, &cursor.first, &cursor.last); err != nil {
		return false, err
	}
	var done bool
	var err error
	switch cursor.stage {
	case privateAccessScanReset:
		err = cursor.clear(ctx, tx, limit)
	case privateAccessScanRoots:
		err = cursor.seedRoots(ctx, tx, limit)
	case privateAccessScanSources:
		done, err = cursor.scanSources(ctx, tx, limit, hasPM)
	default:
		err = fmt.Errorf("invalid independent private access stage %d", cursor.stage)
	}
	if err != nil || done {
		return done, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE ra_private_pending_scan SET batches_completed=batches_completed+1,
last_kind=(SELECT input FROM ra_private_independent),last_id=(SELECT cursor1 FROM ra_private_independent)`)
	return false, err
}

func (cursor privateAccessCursor) save(ctx context.Context, tx *sql.Tx, first, last any) error {
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_independent SET cursor1=?,cursor2=? WHERE singleton=1`, first, last)
	return err
}

func (cursor privateAccessCursor) advance(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_independent SET input=input+1,cursor1=NULL,cursor2=NULL WHERE singleton=1`)
	return err
}

func (cursor privateAccessCursor) nextStage(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_independent
SET stage=stage+1,input=0,cursor1=NULL,cursor2=NULL,scan_revision=revision WHERE singleton=1;
UPDATE ra_private_pending_scan SET phase=1
WHERE (SELECT stage FROM ra_private_independent WHERE singleton=1)=2`)
	return err
}

var privateAccessResetTables = [][2]string{
	{"ra_private_matches", "target_kind,target_id,source_kind,source_id"},
	{"ra_private_closure", "kind,id,unconditional,owner"},
	{"ra_private_spellings", "kind,id,mode,ref,is_ref"},
	{"ra_private_roots", "kind,id,unconditional,owner"},
}

func (cursor privateAccessCursor) clear(ctx context.Context, tx *sql.Tx, limit int) error {
	if cursor.input == len(privateAccessResetTables) {
		return cursor.nextStage(ctx, tx)
	}
	table, keys := privateAccessResetTables[cursor.input][0], privateAccessResetTables[cursor.input][1]
	result, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE ("+keys+") IN (SELECT "+keys+" FROM "+table+" ORDER BY "+keys+" LIMIT ?)", limit)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == int64(limit) {
		removed, _ := cursor.first.(int64)
		return cursor.save(ctx, tx, removed+n, nil)
	}
	return cursor.advance(ctx, tx)
}

func (cursor privateAccessCursor) seedRoots(ctx context.Context, tx *sql.Tx, limit int) error {
	type seedInput struct{ kind, id, order, table, where string }
	const pmOwner = `json_extract(body_json,'$.pm_actor_id')`
	seeds := []seedInput{
		{"'thread'", "id", pmOwner + ",id", "threads", "COALESCE(" + pmOwner + ",'')<>''"},
		{"'artifact'", "id", "id,id", "artifacts", "content_refs_json IS NULL"},
		{"kind", "id", "kind,id", "ra_private_provenance_tombstones", "1"},
	}
	if cursor.input == len(seeds) {
		return cursor.nextStage(ctx, tx)
	}
	seed := seeds[cursor.input]
	query := "SELECT DISTINCT " + seed.kind + "," + seed.id + "," + seed.order +
		" FROM " + seed.table + " WHERE " + seed.where
	args := []any{}
	if cursor.first != nil {
		query += " AND (" + seed.order + ")>(?,?)"
		args = append(args, cursor.first, cursor.last)
	}
	rows, err := tx.QueryContext(ctx, query+" ORDER BY "+seed.order+" LIMIT ?", append(args, limit)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var first, last any
	n := 0
	for rows.Next() {
		var kind, id string
		if err := rows.Scan(&kind, &id, &first, &last); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, privateAccessRefreshRoot("?1", "?2"), kind, id); err != nil {
			return err
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if n < limit {
		return cursor.advance(ctx, tx)
	}
	return cursor.save(ctx, tx, first, last)
}

var privateAccessScanTables = privateAccessMatchTables()

func (cursor privateAccessCursor) scanSources(ctx context.Context, tx *sql.Tx, limit int, hasPM bool) (bool, error) {
	if pruned, err := prunePrivateAccessRetiredMatches(ctx, tx, limit); err != nil || pruned {
		return false, err
	}
	var roots bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ra_private_roots)`).Scan(&roots); err != nil {
		return false, err
	}
	if !roots || cursor.input > len(privateAccessScanTables) {
		return cursor.finishPass(ctx, tx)
	}
	if cursor.input == len(privateAccessScanTables) {
		return false, cursor.scanRetained(ctx, tx, limit)
	}
	table := privateAccessScanTables[cursor.input]
	if table.name == "pm_records" && !hasPM {
		return false, cursor.advance(ctx, tx)
	}
	return false, cursor.scanTable(ctx, tx, table, limit)
}

func prunePrivateAccessRetiredMatches(ctx context.Context, tx *sql.Tx, limit int) (bool, error) {
	var kind, id string
	err := tx.QueryRowContext(ctx, `SELECT kind,id FROM ra_private_retired_targets ORDER BY kind,id LIMIT 1`).Scan(&kind, &id)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM ra_private_matches
WHERE (target_kind,target_id)=(?1,?2) AND (source_kind,source_id) IN (
	SELECT source_kind,source_id FROM ra_private_matches WHERE (target_kind,target_id)=(?1,?2)
	ORDER BY source_kind,source_id LIMIT ?3
)`, kind, id, limit)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n == int64(limit) {
		return err == nil, err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM ra_private_retired_targets WHERE (kind,id)=(?,?)`, kind, id)
	return true, err
}

func (cursor privateAccessCursor) scanTable(ctx context.Context, tx *sql.Tx, table *privateAccessMatchTable, limit int) error {
	query := "SELECT rowid FROM " + table.name
	var args []any
	if cursor.first != nil {
		query += " WHERE rowid>?"
		args = append(args, cursor.first)
	}
	var end sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT max(rowid) FROM (`+query+` ORDER BY rowid LIMIT ?)`, append(args, limit)...).Scan(&end); err != nil {
		return err
	}
	if !end.Valid {
		return cursor.advance(ctx, tx)
	}
	if table.name == "ref_edges" {
		if err := cursor.scanNavigation(ctx, tx, table, end.Int64); err != nil {
			return err
		}
		return cursor.save(ctx, tx, end.Int64, nil)
	}
	for _, input := range table.inputs {
		if err := cursor.scanInput(ctx, tx, table.name, input, end.Int64); err != nil {
			return err
		}
	}
	return cursor.save(ctx, tx, end.Int64, nil)
}

func (cursor privateAccessCursor) scanInput(ctx context.Context, tx *sql.Tx, table string, input privateAccessMatchInput, end int64) error {
	if input.kind == "series" {
		where := "page.rowid<=?1"
		args := []any{end}
		if cursor.first != nil {
			where += " AND page.rowid>?2"
			args = append(args, cursor.first)
		}
		_, err := tx.ExecContext(ctx, privateAccessRecordSeriesAtoms("page", input.key, table+" page CROSS JOIN ", where), args...)
		return err
	}
	// Compile one matcher per page. Only rows with old or new matches need
	// the write program and a possible fixed-point update.
	const key = "v.source_id"
	source := "SELECT DISTINCT CAST(" + input.expression("page") + " AS TEXT) source_id FROM " + table +
		" page WHERE page.rowid<=?1" + input.typeGuard("page")
	args := []any{end}
	if cursor.first != nil {
		source += " AND page.rowid>?2"
		args = append(args, cursor.first)
	}
	source += privateAccessScanContributorGuard(table, input)
	query := `WITH page_ids(source_id) AS MATERIALIZED (` + source + `)
SELECT source_id FROM page_ids v WHERE source_id IS NOT NULL AND (
EXISTS(SELECT 1 FROM ra_private_matches WHERE source_kind='` + input.kind + `' AND source_id=` + key + `)
OR EXISTS(SELECT 1 FROM (` + privateAccessScanMatchQuery(input.kind, key) + `)))`
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("find private access matches in %s: %w", table, err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return fmt.Errorf("scan private access inputs in %s: %w", table, err)
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, privateAccessReplaceScanMatches(input.kind), id); err != nil {
			return fmt.Errorf("match private access input in %s: %w", table, err)
		}
	}
	return nil
}

func (cursor privateAccessCursor) scanRetained(ctx context.Context, tx *sql.Tx, limit int) error {
	query := `SELECT DISTINCT source_kind,source_id FROM ra_private_provenance_atoms`
	var args []any
	if cursor.first != nil {
		query += ` WHERE (source_kind,source_id)>(?,?)`
		args = append(args, cursor.first, cursor.last)
	}
	// The canonical pages already checked canonical inputs. A retained group
	// needs a full refresh only when it has a match to recheck or one of its
	// own atoms matches. Keep the limit inside the CTE so sparse matches still
	// advance the cursor by a bounded number of source groups.
	query = `WITH page(source_kind,source_id) AS MATERIALIZED (` + query + ` ORDER BY source_kind,source_id LIMIT ?),
spelling_width(n) AS MATERIALIZED (
	SELECT max(length(CAST(ref AS BLOB))) FROM ra_private_spellings WHERE mode IN ('exact','published')
)
SELECT v.source_kind,v.source_id,EXISTS(
	SELECT 1 FROM ra_private_matches m WHERE (m.source_kind,m.source_id)=(v.source_kind,v.source_id)
) OR EXISTS(
	SELECT 1 FROM ra_private_provenance_atoms a
	WHERE (a.source_kind,a.source_id)=(v.source_kind,v.source_id) AND (` + privateAccessRetainedAtomMatch + `)
)
FROM page v ORDER BY v.source_kind,v.source_id`
	rows, err := tx.QueryContext(ctx, query, append(args, limit)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var kind, id string
	n := 0
	for rows.Next() {
		var matched bool
		if err := rows.Scan(&kind, &id, &matched); err != nil {
			return err
		}
		if !privateAccessKnownKind(kind) {
			return fmt.Errorf("unsupported retained private access source kind %q", kind)
		}
		if matched {
			if _, err := tx.ExecContext(ctx, privateAccessReplaceScanMatches(kind), id); err != nil {
				return err
			}
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if n < limit {
		return cursor.advance(ctx, tx)
	}
	return cursor.save(ctx, tx, kind, id)
}

func (cursor privateAccessCursor) finishPass(ctx context.Context, tx *sql.Tx) (bool, error) {
	var stable bool
	if err := tx.QueryRowContext(ctx, `SELECT revision=scan_revision FROM ra_private_independent WHERE singleton=1`).Scan(&stable); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ra_private_independent
SET input=0,cursor1=NULL,cursor2=NULL,scan_revision=revision WHERE singleton=1`); err != nil {
		return false, err
	}
	if !stable {
		return false, nil
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM ra_private_pending_scan;
UPDATE resource_access_epoch SET version=version+1 WHERE singleton=1;`)
	return err == nil, err
}
