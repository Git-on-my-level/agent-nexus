package primitives

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestPrivateAccessShadow(t *testing.T) {
	path := os.Getenv("ANX_PRIVATE_ACCESS_SOURCE")
	if path == "" {
		t.Skip("set ANX_PRIVATE_ACCESS_SOURCE to a checkpointed SQLite copy under /tmp")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	db, err := openPrivateShadowSource(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	dir, err := os.MkdirTemp("/tmp", "anx-private-access-")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("output directory %s", dir)
	build, err := buildPrivateShadow(ctx, db, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("shadow build %s, %d source scan rounds", build.elapsed, build.rounds)
	privateShadowReportSize(t, ctx, db, dir)
	started := time.Now()
	principals, err := privateShadowPrincipals(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	readers := privateShadowReaders(ctx, principals, true, os.Getenv("ANX_PRIVATE_ACCESS_UNGROUPED") != "1")
	t.Logf("comparing %d principal scopes using %d representatives", len(principals), len(readers))
	privateShadowReportPrincipals(t, dir, readers)
	report := newPrivateShadowTSVReport(t, dir)
	total, compareErr := comparePrivateShadow(ctx, db, readers, privateShadowRelations(), report)
	if err := errors.Join(compareErr, report.close()); err != nil {
		t.Fatal(err)
	}
	t.Logf("compared %d decisions across %d rows (%d evaluated) in %s, %d mismatches", total.decisions, total.resources, total.evaluated, time.Since(started), total.mismatches)
	closureDiff := privateShadowReportClosure(t, ctx, db, dir)
	if total.mismatches != 0 || closureDiff != 0 {
		t.Fatalf("private access equivalence failed: %d row decisions and %d closure labels differ", total.mismatches, closureDiff)
	}
}

func privateShadowReportSize(t *testing.T, ctx context.Context, db *sql.DB, dir string) {
	t.Helper()
	var shadowBytes, oldBytes int64
	if err := db.QueryRowContext(ctx, `SELECT (SELECT page_count FROM pragma_page_count('shadow'))*(SELECT page_size FROM pragma_page_size('shadow'))`).Scan(&shadowBytes); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(sum(d.pgsize),0) FROM dbstat('main') d
JOIN main.sqlite_schema s ON s.name=d.name WHERE s.tbl_name GLOB 'resource_access_*'`).Scan(&oldBytes); err != nil {
		t.Fatal(err)
	}
	t.Logf("shadow allocated bytes %d, old resource_access_* B-tree bytes %d", shadowBytes, oldBytes)
	file, err := os.OpenFile(filepath.Join(dir, "size.tsv"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	out := csv.NewWriter(file)
	out.Comma = '\t'
	if err := out.Write([]string{"schema", "table", "bytes"}); err != nil {
		t.Fatal(err)
	}
	for _, schema := range []string{"shadow", "main"} {
		query := `SELECT s.tbl_name,sum(d.pgsize) FROM dbstat('` + schema + `') d JOIN ` + schema + `.sqlite_schema s ON s.name=d.name`
		if schema == "main" {
			query += ` WHERE s.tbl_name GLOB 'resource_access_*'`
		}
		rows, err := db.QueryContext(ctx, query+` GROUP BY s.tbl_name ORDER BY s.tbl_name`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var table string
			var bytes int64
			if err := rows.Scan(&table, &bytes); err != nil {
				t.Fatal(err)
			}
			if err := out.Write([]string{schema, table, strconv.FormatInt(bytes, 10)}); err != nil {
				t.Fatal(err)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		t.Fatal(err)
	}
}

type privateShadowTSVReport struct {
	countsFile, mismatchesFile *os.File
	counts, mismatches         *csv.Writer
}

func newPrivateShadowTSVReport(t *testing.T, dir string) *privateShadowTSVReport {
	t.Helper()
	open := func(name string, header []string) (*os.File, *csv.Writer) {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Close() })
		w := csv.NewWriter(f)
		w.Comma = '\t'
		if err := w.Write(header); err != nil {
			t.Fatal(err)
		}
		return f, w
	}
	cf, c := open("counts.tsv", []string{"kind", "resources", "decisions", "evaluated", "mismatches"})
	mf, m := open("mismatches.tsv", []string{"kind", "id", "principal", "old", "new"})
	return &privateShadowTSVReport{cf, mf, c, m}
}

func (r *privateShadowTSVReport) count(kind string, count privateShadowCounts) error {
	err := r.counts.Write([]string{kind, strconv.FormatInt(count.resources, 10), strconv.FormatInt(count.decisions, 10), strconv.FormatInt(count.evaluated, 10), strconv.FormatInt(count.mismatches, 10)})
	r.counts.Flush()
	r.mismatches.Flush()
	return errors.Join(err, r.counts.Error(), r.mismatches.Error())
}

func (r *privateShadowTSVReport) mismatch(kind, id, principal string, old, new bool) error {
	return r.mismatches.Write([]string{kind, id, principal, strconv.FormatBool(old), strconv.FormatBool(new)})
}

func (r *privateShadowTSVReport) close() error {
	r.counts.Flush()
	r.mismatches.Flush()
	return errors.Join(r.counts.Error(), r.mismatches.Error(), r.countsFile.Close(), r.mismatchesFile.Close())
}

// Check even reached vertices that have no live business row, including
// tombstones, external keys and synthetic history. These inputs are oracle
// only and are never queried during construction.
func privateShadowReportClosure(t *testing.T, ctx context.Context, db *sql.DB, dir string) int {
	t.Helper()
	rows, err := db.QueryContext(ctx, `WITH
old AS (
 SELECT kind,id,unconditional,owner FROM main.resource_access_admission_owners
 WHERE ledger=`+admissionLedgerSQL+`
), new AS (SELECT kind,id,unconditional,owner FROM shadow.ra_private_closure)
SELECT 'old_only',kind,id,unconditional,typeof(owner),quote(owner) FROM (SELECT * FROM old EXCEPT SELECT * FROM new)
UNION ALL
SELECT 'new_only',kind,id,unconditional,typeof(owner),quote(owner) FROM (SELECT * FROM new EXCEPT SELECT * FROM old)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	f, err := os.OpenFile(filepath.Join(dir, "closure-diff.tsv"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Comma = '\t'
	if err := w.Write([]string{"side", "kind", "id", "unconditional", "owner_type", "owner_sql"}); err != nil {
		t.Fatal(err)
	}
	n := 0
	for rows.Next() {
		var side, kind, id, ownerType, ownerSQL string
		var unconditional int
		if err := rows.Scan(&side, &kind, &id, &unconditional, &ownerType, &ownerSQL); err != nil {
			t.Fatal(err)
		}
		if err := w.Write([]string{side, kind, id, strconv.Itoa(unconditional), ownerType, ownerSQL}); err != nil {
			t.Fatal(err)
		}
		n++
	}
	w.Flush()
	if err := errors.Join(rows.Err(), w.Error()); err != nil {
		t.Fatal(err)
	}
	t.Logf("closure label differences %d", n)
	return n
}

func privateShadowReportPrincipals(t *testing.T, dir string, readers []privateShadowReader) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(dir, "principals.tsv"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Comma = '\t'
	if err := w.Write([]string{"principal", "representative"}); err != nil {
		t.Fatal(err)
	}
	for _, reader := range readers {
		for _, name := range reader.names {
			if err := w.Write([]string{name, reader.names[0]}); err != nil {
				t.Fatal(err)
			}
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		t.Fatal(err)
	}
}
