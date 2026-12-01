package primitives

import (
	"context"
	"database/sql"
	"encoding/csv"
	"os"
	"path/filepath"
	"strconv"
	"testing"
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
