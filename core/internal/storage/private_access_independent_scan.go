package storage

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sync"
)

const (
	privateAccessScanReset = iota
	privateAccessScanRoots
	privateAccessScanSources
)

// privateAccessInputDone names the position after a stage's last input.
const privateAccessInputDone = "$done"

const privateAccessRetainedInput = "$retained"

type privateAccessCursor struct {
	stage       int
	input       int
	inputs      []string
	first, last any
	programs    privateAccessPrograms
}

var privateAccessProgramCache sync.Map // fingerprint -> privateAccessPrograms

// currentPrivateAccessPrograms returns the installed program set. A schema
// change since install, such as an optional table appearing, reinstalls the
// programs and restarts the scan in this transaction.
func currentPrivateAccessPrograms(ctx context.Context, tx *sql.Tx, stored sql.NullString) (privateAccessPrograms, bool, error) {
	if stored.Valid {
		if cached, ok := privateAccessProgramCache.Load(stored.String); ok {
			set := cached.(privateAccessPrograms)
			hasPM, err := privateAccessSchemaHasTable(ctx, tx, "pm_records")
			if err != nil || hasPM == set.hasPM {
				return set, false, err
			}
		}
	}
	set, err := privateAccessMatcherProgramSet(ctx, tx)
	if err != nil {
		return set, false, err
	}
	if !stored.Valid || stored.String != set.fingerprint {
		return set, true, reinstallPrivateAccessMatcher(ctx, tx)
	}
	privateAccessProgramCache.Store(set.fingerprint, set)
	return set, false, nil
}

func privateAccessStageInputs(stage int, programs privateAccessPrograms) []string {
	switch stage {
	case privateAccessScanReset:
		names := make([]string, len(privateAccessResetTables))
		for i, table := range privateAccessResetTables {
			names[i] = table[0]
		}
		return names
	case privateAccessScanRoots:
		names := make([]string, len(privateAccessSeeds))
		for i, seed := range privateAccessSeeds {
			names[i] = seed.table
		}
		return names
	case privateAccessScanSources:
		names := make([]string, 0, len(programs.tables)+1)
		for _, table := range programs.tables {
			names = append(names, table.name)
		}
		return append(names, privateAccessRetainedInput)
	}
	return nil
}

func scanPrivateAccessIndependent(ctx context.Context, tx *sql.Tx, limit int) (bool, error) {
	var pending bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ra_private_pending_scan)`).Scan(&pending); err != nil || !pending {
		return !pending, err
	}
	var cursor privateAccessCursor
	var name, fingerprint sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT stage,input_name,cursor1,cursor2,matcher_fingerprint FROM ra_private_independent WHERE singleton=1`).
		Scan(&cursor.stage, &name, &cursor.first, &cursor.last, &fingerprint); err != nil {
		return false, err
	}
	programs, reset, err := currentPrivateAccessPrograms(ctx, tx, fingerprint)
	if err != nil || reset {
		return false, err
	}
	cursor.programs = programs
	if cursor.stage < privateAccessScanReset || cursor.stage > privateAccessScanSources {
		return false, fmt.Errorf("invalid independent private access stage %d", cursor.stage)
	}
	cursor.inputs = privateAccessStageInputs(cursor.stage, programs)
	switch {
	case !name.Valid:
		cursor.input, cursor.first, cursor.last = 0, nil, nil
	case name.String == privateAccessInputDone:
		cursor.input = len(cursor.inputs)
	default:
		cursor.input = slices.Index(cursor.inputs, name.String)
		if cursor.input < 0 {
			// This binary never wrote that cursor. Its key has no meaning
			// for any input here, so restart conservatively.
			return false, restartPrivateAccessScan(ctx, tx)
		}
	}
	var done bool
	switch cursor.stage {
	case privateAccessScanReset:
		err = cursor.clear(ctx, tx, limit)
	case privateAccessScanRoots:
		err = cursor.seedRoots(ctx, tx, limit)
	case privateAccessScanSources:
		done, err = cursor.scanSources(ctx, tx, limit)
	}
	if err != nil || done {
		return done, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE ra_private_pending_scan SET batches_completed=batches_completed+1,
last_kind=(SELECT input_name FROM ra_private_independent),last_id=(SELECT cursor1 FROM ra_private_independent)`)
	return false, err
}

func restartPrivateAccessScan(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
UPDATE ra_private_independent SET stage=0,input_name=NULL,cursor1=NULL,cursor2=NULL,
revision=revision+1,scan_revision=revision+1 WHERE singleton=1;
UPDATE ra_private_pending_scan SET phase=0,last_kind=NULL,last_id=NULL;`)
	return err
}

func (cursor privateAccessCursor) name() string {
	if cursor.input >= len(cursor.inputs) {
		return privateAccessInputDone
	}
	return cursor.inputs[cursor.input]
}

func (cursor privateAccessCursor) save(ctx context.Context, tx *sql.Tx, first, last any) error {
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_independent SET input_name=?,cursor1=?,cursor2=? WHERE singleton=1`,
		cursor.name(), first, last)
	return err
}

func (cursor privateAccessCursor) advance(ctx context.Context, tx *sql.Tx) error {
	cursor.input++
	return cursor.save(ctx, tx, nil, nil)
}

func (cursor privateAccessCursor) nextStage(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_independent
SET stage=stage+1,input_name=NULL,cursor1=NULL,cursor2=NULL,scan_revision=revision WHERE singleton=1;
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
	if cursor.input == len(cursor.inputs) {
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

type privateAccessSeed struct{ kind, id, order, table, where string }

const privateAccessPMOwner = `json_extract(body_json,'$.pm_actor_id')`

var privateAccessSeeds = []privateAccessSeed{
	{"'thread'", "id", privateAccessPMOwner + ",id", "threads", "COALESCE(" + privateAccessPMOwner + ",'')<>''"},
	{"'artifact'", "id", "id,id", "artifacts", "content_refs_json IS NULL"},
	{"kind", "id", "kind,id", "ra_private_provenance_tombstones", "1"},
}

func (cursor privateAccessCursor) seedRoots(ctx context.Context, tx *sql.Tx, limit int) error {
	if cursor.input == len(cursor.inputs) {
		return cursor.nextStage(ctx, tx)
	}
	seed := privateAccessSeeds[cursor.input]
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
	type root struct {
		kind, id    string
		first, last any
	}
	var page []root
	for rows.Next() {
		var r root
		if err := rows.Scan(&r.kind, &r.id, &r.first, &r.last); err != nil {
			rows.Close()
			return err
		}
		page = append(page, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, r := range page {
		if _, err := tx.ExecContext(ctx, privateAccessRefreshRoot("?1", "?2"), r.kind, r.id); err != nil {
			return err
		}
	}
	if len(page) < limit {
		return cursor.advance(ctx, tx)
	}
	return cursor.save(ctx, tx, page[len(page)-1].first, page[len(page)-1].last)
}

func (cursor privateAccessCursor) scanSources(ctx context.Context, tx *sql.Tx, limit int) (bool, error) {
	if pruned, err := prunePrivateAccessRetiredMatches(ctx, tx, limit); err != nil || pruned {
		return false, err
	}
	var roots bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ra_private_roots)`).Scan(&roots); err != nil {
		return false, err
	}
	if !roots || cursor.input >= len(cursor.inputs) {
		return cursor.finishPass(ctx, tx)
	}
	if cursor.inputs[cursor.input] == privateAccessRetainedInput {
		return false, cursor.scanRetained(ctx, tx, limit)
	}
	return false, cursor.scanTable(ctx, tx, cursor.programs.tables[cursor.input], limit)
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

// scanTable pages an input by its key: rowid, or the single-column primary
// key of a WITHOUT ROWID table such as card_update_manifest_nodes.
func (cursor privateAccessCursor) scanTable(ctx context.Context, tx *sql.Tx, table *privateAccessMatchTable, limit int) error {
	key := cursor.programs.pages[table.name]
	query, args := privateAccessPageEndQuery(table.name, key, cursor.first, limit)
	var end any
	if err := tx.QueryRowContext(ctx, query, args...).Scan(&end); err != nil {
		return err
	}
	if end == nil {
		return cursor.advance(ctx, tx)
	}
	page := privateAccessPage{key: "page." + key, low: cursor.first, high: end}
	if table.name == "ref_edges" {
		if err := cursor.scanNavigation(ctx, tx, table, page); err != nil {
			return err
		}
		return cursor.save(ctx, tx, end, nil)
	}
	for _, input := range table.inputs {
		if privateAccessScanSkipsInput(table.name, input) {
			continue
		}
		if err := scanPrivateAccessInput(ctx, tx, table.name, input, page); err != nil {
			return err
		}
	}
	return cursor.save(ctx, tx, end, nil)
}

// privateAccessPageEndQuery finds the last key of the next page. The first
// page and resumed pages use separate statements: an `(?1 IS NULL OR k>?1)`
// predicate cannot use the key as a range constraint, so SQLite would scan
// the input from its start on every batch (O(N^2) over a full pass). The
// resumed statement is a plain `k>?1` range seek on the rowid or primary key.
func privateAccessPageEndQuery(table, key string, after any, limit int) (string, []any) {
	if after == nil {
		return `SELECT max(k) FROM (SELECT ` + key + ` k FROM ` + table + ` ORDER BY ` + key + ` LIMIT ?1)`, []any{limit}
	}
	return `SELECT max(k) FROM (SELECT ` + key + ` k FROM ` + table + ` WHERE ` + key + `>?1 ORDER BY ` + key + ` LIMIT ?2)`,
		[]any{after, limit}
}

// privateAccessPage bounds one page as page.key>?lo AND page.key<=?hi.
type privateAccessPage struct {
	key       string
	low, high any
}

func (page privateAccessPage) where() (string, []any) {
	if page.low == nil {
		return page.key + "<=?1", []any{page.high}
	}
	return page.key + ">?2 AND " + page.key + "<=?1", []any{page.high, page.low}
}

func scanPrivateAccessInput(ctx context.Context, tx *sql.Tx, table string, input privateAccessMatchInput, page privateAccessPage) error {
	where, args := page.where()
	if input.kind == "series" {
		_, err := tx.ExecContext(ctx, privateAccessRecordSeriesAtoms("page", input.key, table+" page CROSS JOIN ", where), args...)
		return err
	}
	// Compile one matcher per page. Only rows with old or new matches need
	// the write program and a possible fixed-point update.
	ids, err := privateAccessScanStrings(ctx, tx, privateAccessScanInputQuery(table, input, where), args...)
	if err != nil {
		return fmt.Errorf("find private access matches in %s: %w", table, err)
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, privateAccessReplaceScanMatches(input.kind), id); err != nil {
			return fmt.Errorf("match private access input in %s: %w", table, err)
		}
	}
	return nil
}

func privateAccessScanInputQuery(table string, input privateAccessMatchInput, where string) string {
	const key = "v.source_id"
	source := "SELECT DISTINCT CAST(" + input.expression("page") + " AS TEXT) source_id FROM " + table +
		" page WHERE " + where + input.typeGuard("page") + privateAccessScanFirstRevisionGuard(table, input) +
		privateAccessScanContributorGuard(table, input)
	return `WITH page_ids(source_id) AS MATERIALIZED (` + source + `)
SELECT source_id FROM page_ids v WHERE source_id IS NOT NULL AND (
EXISTS(SELECT 1 FROM ra_private_matches WHERE source_kind='` + input.kind + `' AND source_id=` + key + `)
OR EXISTS(SELECT 1 FROM (` + privateAccessScanMatchQuery(input.kind, key) + `)))`
}

func privateAccessScanStrings(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (cursor privateAccessCursor) finishPass(ctx context.Context, tx *sql.Tx) (bool, error) {
	var stable bool
	if err := tx.QueryRowContext(ctx, `SELECT revision=scan_revision FROM ra_private_independent WHERE singleton=1`).Scan(&stable); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ra_private_independent
SET input_name=NULL,cursor1=NULL,cursor2=NULL,scan_revision=revision WHERE singleton=1`); err != nil {
		return false, err
	}
	if !stable {
		return false, nil
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM ra_private_pending_scan;
UPDATE resource_access_epoch SET version=version+1 WHERE singleton=1;`)
	return err == nil, err
}
