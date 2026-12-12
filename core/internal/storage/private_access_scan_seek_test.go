package storage

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"testing"
)

// Resumed scan pages must seek the input's rowid or primary key. A predicate
// SQLite cannot use as a range constraint rescans the input from its start on
// every batch, which is quadratic over a full pass on a large workspace.
func TestPrivateAccessScanResumedPagesSeek(t *testing.T) {
	ws := independentTestWorkspace(t)
	prepareIndependent(t, ws)
	ctx := context.Background()
	tx, err := ws.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	programs, err := privateAccessMatcherProgramSet(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if len(programs.tables) == 0 {
		t.Fatal("no scanned inputs")
	}
	for _, table := range programs.tables {
		key := programs.pages[table.name]
		query, args := privateAccessPageEndQuery(table.name, key, "0", 512)
		plan := explainPrivateAccessPlan(t, tx, query, args...)
		scan := regexp.MustCompile(`\bSCAN ` + regexp.QuoteMeta(table.name) + `\b`)
		search := regexp.MustCompile(`\bSEARCH ` + regexp.QuoteMeta(table.name) + `\b.*\((rowid|` + regexp.QuoteMeta(strings.Trim(key, `"`)) + `)>\?\)`)
		if scan.MatchString(plan) || !search.MatchString(plan) {
			t.Errorf("resumed page of %s (by %s) does not seek its key:\n%s", table.name, key, plan)
		}
		// The former nullable predicate is the regression this guards.
		legacy := `SELECT max(k) FROM (SELECT ` + key + ` k FROM ` + table.name + ` WHERE (?1 IS NULL OR ` + key + `>?1) ORDER BY ` + key + ` LIMIT ?2)`
		if !scan.MatchString(explainPrivateAccessPlan(t, tx, legacy, "0", 512)) {
			t.Logf("nullable predicate on %s no longer scans; the guard is still required", table.name)
		}
		first, firstArgs := privateAccessPageEndQuery(table.name, key, nil, 512)
		if strings.Contains(first, "?2") || len(firstArgs) != 1 {
			t.Errorf("first page of %s binds a cursor: %s", table.name, first)
		}
		explainPrivateAccessPlan(t, tx, first, firstArgs...)
	}
}

func explainPrivateAccessPlan(t *testing.T, tx interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, query string, args ...any) string {
	t.Helper()
	rows, err := tx.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}
