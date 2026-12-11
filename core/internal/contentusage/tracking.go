// Package contentusage owns the canonical accounting input inventory and the
// transactional per-table usage counters derived from it.
//
// Each accounted table carries AFTER INSERT/UPDATE/DELETE triggers that keep
// workspace_usage_counters.delta_bytes and delta_rows exact inside the writing
// transaction. A table's base_bytes/base_rows are filled once by an online seed
// (see Seed) and stay NULL until then. base + delta is the exact scan total of
// the table's billed columns, so quota enforcement reads ~40 rows instead of
// scanning the workspace.
package contentusage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// Tables excludes rebuildable indexes/projections, even when they hold text.
func Tables() []string {
	return []string{
		"events", "threads", "topics", "ref_edges", "agent_wakeups", "artifacts", "documents", "document_revisions",
		"boards", "cards", "card_revisions", "card_plans", "work_metadata", "work_observations",
		"runs", "agent_presence", "agent_progress_notes", "agent_sessions", "work_participants",
		"actors", "agents", "hosts", "secrets", "workspace_dashboard",
		"standing_rulings", "standing_ruling_withdrawals",
		"ask_policy", "ask_policy_revision", "ask_lint_findings", "ask_skip_signals", "ruling_matchers", "ruling_match_log",
		"observation_investigation_specs", "series_adapters", "series_definitions",
		"series_labels", "series_points", "series_daily",
	}
}

// CountersTable holds one row per accounted table that exists.
const CountersTable = "workspace_usage_counters"

const countersDDL = `CREATE TABLE IF NOT EXISTS workspace_usage_counters(table_name TEXT PRIMARY KEY, columns_hash TEXT NOT NULL, delta_bytes INTEGER NOT NULL DEFAULT 0, delta_rows INTEGER NOT NULL DEFAULT 0, base_bytes INTEGER, base_rows INTEGER) WITHOUT ROWID`

// accountingFormat versions the trigger body. Changing how bytes or rows are
// counted must change it so every table is reset and seeded again.
const accountingFormat = "workspace_usage_counters/v1"

// seedInlineRows bounds the scan Install may perform in its own transaction.
// Larger tables are left unseeded for the online seeder.
const seedInlineRows = 1024

type Database interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type Querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func accounted(table string) bool {
	for _, name := range Tables() {
		if name == table {
			return true
		}
	}
	return false
}

// accounting is the billed shape of one table: exactly the columns and row
// filter the canonical usage scan has always charged.
type accounting struct {
	table   string
	columns []string
	filter  string // Row predicate column; empty charges every row.
	hash    string
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func quoteIdent(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

// describe returns ok=false when the table does not exist (optional modules).
func describe(ctx context.Context, q Querier, table string) (accounting, bool, error) {
	a := accounting{table: table}
	rows, err := q.QueryContext(ctx, `SELECT name FROM pragma_table_xinfo(?) WHERE hidden=0 ORDER BY cid`, table)
	if err != nil {
		return a, false, err
	}
	var all []string
	for rows.Next() {
		var col string
		if err = rows.Scan(&col); err != nil {
			rows.Close()
			return a, false, err
		}
		all = append(all, col)
		// Rebuildable columns inside otherwise canonical tables.
		if strings.HasPrefix(col, "filter_") || col == "search_text" || col == "content_refs_json" {
			continue
		}
		a.columns = append(a.columns, col)
	}
	err = rows.Err()
	rows.Close()
	if err != nil || len(all) == 0 {
		return a, false, err
	}
	if table == "standing_rulings" && containsString(all, "ruling_id") {
		// Legacy answers retain their existing accounting and source-ask
		// visibility. Charge canonical operating proposals only.
		a.filter = "ruling_id"
	}
	sum := sha256.Sum256([]byte(accountingFormat + "\x00" + table + "\x00" + a.filter + "\x00" + strings.Join(a.columns, "\x00")))
	a.hash = hex.EncodeToString(sum[:])
	return a, true, nil
}

// bytesSQL is the billed size of one row. row is "", "NEW" or "OLD".
func (a accounting) bytesSQL(row string) string {
	if len(a.columns) == 0 {
		return "0"
	}
	prefix := ""
	if row != "" {
		prefix = row + "."
	}
	parts := make([]string, 0, len(a.columns))
	for _, col := range a.columns {
		parts = append(parts, `COALESCE(length(CAST(`+prefix+quoteIdent(col)+` AS BLOB)),0)`)
	}
	return "(" + strings.Join(parts, "+") + ")"
}

// rowSQL is 1 when the row is charged and 0 otherwise.
func (a accounting) rowSQL(row string) string {
	if a.filter == "" {
		return "1"
	}
	return "(CASE WHEN " + row + "." + quoteIdent(a.filter) + " IS NOT NULL THEN 1 ELSE 0 END)"
}

// ScanSQL is the authoritative full-table measurement used by seeding and audits.
func (a accounting) scanSQL() string {
	q := `SELECT COALESCE(SUM(` + a.bytesSQL("") + `),0),COUNT(*) FROM ` + quoteIdent(a.table)
	if a.filter != "" {
		q += ` WHERE ` + quoteIdent(a.filter) + ` IS NOT NULL`
	}
	return q
}

func triggerName(table, op string) string { return "workspace_usage_" + table + "_" + op }

func (a accounting) triggerSQL() []string {
	update := func(bytes, rows string) string {
		return ` BEGIN UPDATE workspace_usage_counters SET delta_bytes=delta_bytes+` + bytes + `,delta_rows=delta_rows+` + rows + ` WHERE table_name='` + a.table + `';END`
	}
	charge := func(row string) string {
		if a.filter == "" {
			return a.bytesSQL(row)
		}
		return a.bytesSQL(row) + "*" + a.rowSQL(row)
	}
	cols := make([]string, 0, len(a.columns))
	changed := make([]string, 0, len(a.columns))
	for _, col := range a.columns {
		cols = append(cols, quoteIdent(col))
		changed = append(changed, "OLD."+quoteIdent(col)+" IS NOT NEW."+quoteIdent(col))
	}
	on := ` ON ` + quoteIdent(a.table)
	out := []string{
		`CREATE TRIGGER ` + triggerName(a.table, "insert") + ` AFTER INSERT` + on + update(charge("NEW"), a.rowSQL("NEW")),
		`CREATE TRIGGER ` + triggerName(a.table, "delete") + ` AFTER DELETE` + on + update("-"+charge("OLD"), "-"+a.rowSQL("OLD")),
	}
	if len(cols) > 0 {
		out = append(out, `CREATE TRIGGER `+triggerName(a.table, "update")+` AFTER UPDATE OF `+strings.Join(cols, ",")+on+
			` WHEN `+strings.Join(changed, " OR ")+update(charge("NEW")+"-"+charge("OLD"), a.rowSQL("NEW")+"-"+a.rowSQL("OLD")))
	} else {
		// A table without billed columns still needs a complete trigger set.
		out = append(out, `CREATE TRIGGER `+triggerName(a.table, "update")+` AFTER UPDATE`+on+` WHEN 0 BEGIN SELECT 1;END`)
	}
	return out
}

func tableExists(ctx context.Context, q Querier, name string) (bool, error) {
	var ok bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name=?)`, name).Scan(&ok)
	return ok, err
}

// ensureCounters creates the counter table and retires the pre-counter dirty
// revision triggers. It issues no DDL once both are already in place.
func ensureCounters(ctx context.Context, tx Database) error {
	exists, err := tableExists(ctx, tx, CountersTable)
	if err != nil {
		return err
	}
	if !exists {
		if _, err = tx.ExecContext(ctx, countersDDL); err != nil {
			return err
		}
	}
	legacy, err := queryStrings(ctx, tx, `SELECT name FROM sqlite_schema WHERE (type='trigger' AND name LIKE 'background\_usage\_%' ESCAPE '\') OR (type='table' AND name='background_usage_revision')`)
	if err != nil {
		return err
	}
	for _, name := range legacy {
		kind := "TRIGGER"
		if name == "background_usage_revision" {
			kind = "TABLE"
		}
		if _, err = tx.ExecContext(ctx, `DROP `+kind+` IF EXISTS `+quoteIdent(name)); err != nil {
			return err
		}
	}
	return nil
}

func queryStrings(ctx context.Context, q Querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func Install(ctx context.Context, tx Database) error {
	if err := ensureCounters(ctx, tx); err != nil {
		return err
	}
	for _, table := range Tables() {
		if err := installTable(ctx, tx, table); err != nil {
			return err
		}
	}
	return nil
}

// InstallTable also supports optional modules initialized after core migrations.
// When the billed column set and triggers already match, it performs no DDL and
// no canonical row is read. Otherwise the triggers are replaced and the counter
// is reset in the same transaction, so no write is lost or double counted.
func InstallTable(ctx context.Context, tx Database, table string) error {
	if !accounted(table) {
		return fmt.Errorf("unsupported accounting table")
	}
	if err := ensureCounters(ctx, tx); err != nil {
		return err
	}
	return installTable(ctx, tx, table)
}

func installTable(ctx context.Context, tx Database, table string) error {
	a, ok, err := describe(ctx, tx, table)
	if err != nil {
		return err
	}
	if !ok {
		// A dropped optional table must not leave a stale counter behind.
		_, err = tx.ExecContext(ctx, `DELETE FROM workspace_usage_counters WHERE table_name=?`, table)
		return err
	}
	var hash string
	err = tx.QueryRowContext(ctx, `SELECT columns_hash FROM workspace_usage_counters WHERE table_name=?`, table).Scan(&hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var triggers int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_schema WHERE type='trigger' AND tbl_name=? AND name IN (?,?,?)`, table, triggerName(table, "insert"), triggerName(table, "update"), triggerName(table, "delete")).Scan(&triggers); err != nil {
		return err
	}
	if hash == a.hash && triggers == 3 {
		return nil
	}
	for _, op := range []string{"insert", "update", "delete"} {
		if _, err = tx.ExecContext(ctx, `DROP TRIGGER IF EXISTS `+triggerName(table, op)); err != nil {
			return err
		}
	}
	for _, q := range a.triggerSQL() {
		if _, err = tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("install usage trigger for %s: %w", table, err)
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO workspace_usage_counters(table_name,columns_hash,delta_bytes,delta_rows,base_bytes,base_rows) VALUES(?,?,0,0,NULL,NULL)
		ON CONFLICT(table_name) DO UPDATE SET columns_hash=excluded.columns_hash,delta_bytes=0,delta_rows=0,base_bytes=NULL,base_rows=NULL`, table, a.hash); err != nil {
		return err
	}
	// Small tables are measured exactly inside this transaction. The bound
	// keeps an upgrade of a large workspace from scanning before it serves.
	var sampled int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM `+quoteIdent(table)+` LIMIT ?)`, seedInlineRows+1).Scan(&sampled); err != nil {
		return err
	}
	if sampled > seedInlineRows {
		return nil
	}
	var bytes, rows int64
	if err = tx.QueryRowContext(ctx, a.scanSQL()).Scan(&bytes, &rows); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE workspace_usage_counters SET base_bytes=?,base_rows=? WHERE table_name=?`, bytes, rows, table)
	return err
}

// Measure scans one accounted table's billed bytes and charged rows. It is the
// reference used by seeding and by tests; never call it on a request path.
func Measure(ctx context.Context, q Querier, table string) (bytes, rows int64, ok bool, err error) {
	if !accounted(table) {
		return 0, 0, false, fmt.Errorf("unsupported accounting table")
	}
	a, ok, err := describe(ctx, q, table)
	if err != nil || !ok {
		return 0, 0, ok, err
	}
	err = q.QueryRowContext(ctx, a.scanSQL()).Scan(&bytes, &rows)
	return bytes, rows, err == nil, err
}

// Hash reports the current billed-shape hash of an existing accounted table.
func Hash(ctx context.Context, q Querier, table string) (string, bool, error) {
	a, ok, err := describe(ctx, q, table)
	return a.hash, ok, err
}
