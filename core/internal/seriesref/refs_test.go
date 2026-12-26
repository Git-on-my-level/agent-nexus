package seriesref

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestDurationAndLabels(t *testing.T) {
	if d, err := Duration("7d"); err != nil || d != 7*24*time.Hour {
		t.Fatalf("Duration(7d) = (%v, %v), want 7d", d, err)
	}
	if d, err := Duration("2h30m"); err != nil || d != 2*time.Hour+30*time.Minute {
		t.Fatalf("Duration(2h30m) = (%v, %v), want 2h30m", d, err)
	}
	for _, bad := range []string{"0d", "91d", "07d", "-1d", "notaduration"} {
		if _, err := Duration(bad); err == nil {
			t.Errorf("Duration(%q) succeeded, want error", bad)
		}
	}

	if err := Labels(map[string]string{"env": "prod", "region.code": "us-east-1"}); err != nil {
		t.Fatalf("Labels(valid) = %v", err)
	}
	tooMany := map[string]string{}
	for i := 0; i < 9; i++ {
		tooMany[string(rune('a'+i))] = "v"
	}
	if err := Labels(tooMany); !errors.Is(err, ErrCapacity) {
		t.Fatalf("Labels(9 entries) = %v, want ErrCapacity", err)
	}
	if err := Labels(map[string]string{"BadUpper": "v"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Labels(BadUpper) = %v, want ErrInvalid", err)
	}
}

func TestParseRef(t *testing.T) {
	ref, err := ParseRef("series:latency.p95?env=prod&_range=7d&_baseline=12.5")
	if err != nil {
		t.Fatalf("ParseRef(valid) error = %v", err)
	}
	if ref.Name != "latency.p95" || ref.Range != 7*24*time.Hour || ref.Labels["env"] != "prod" {
		t.Fatalf("unexpected parsed ref: %+v", ref)
	}
	if ref.Baseline == nil || *ref.Baseline != 12.5 {
		t.Fatalf("Baseline = %v, want 12.5", ref.Baseline)
	}

	for _, bad := range []string{
		"card:not-series",
		"series:BadName",
		"series:ok?_unknown=1",
		"series:ok?_range=500ms",
		"series:ok?_range=91d",
		"series:ok?_baseline=NaN",
		"series:ok?_baseline=Inf",
		"series:ok?env=a&env=b",
	} {
		if _, err := ParseRef(bad); err == nil {
			t.Errorf("ParseRef(%q) succeeded, want error", bad)
		}
	}
}

func openSeriesTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ddl := []string{
		`CREATE TABLE series_adapters (name TEXT PRIMARY KEY, expected_interval INTEGER NOT NULL, revoked_at TEXT)`,
		`CREATE TABLE series_definitions (name TEXT PRIMARY KEY, adapter TEXT NOT NULL, unit TEXT NOT NULL, kind TEXT NOT NULL)`,
		`CREATE TABLE series_labels (series TEXT NOT NULL, labels TEXT NOT NULL, PRIMARY KEY(series,labels))`,
		`CREATE TABLE series_points (series TEXT NOT NULL, labels TEXT NOT NULL, ts INTEGER NOT NULL, value REAL, state TEXT, PRIMARY KEY(series,labels,ts))`,
	}
	for _, stmt := range ddl {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("exec %s: %v", stmt, err)
		}
	}
	return db
}

func TestCompareRefsAndLatestRefs(t *testing.T) {
	db := openSeriesTestDB(t)
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	stmts := []string{
		`INSERT INTO series_adapters(name, expected_interval, revoked_at) VALUES ('a1', 60, NULL), ('a_rev', 60, '2026-06-01T00:00:00Z')`,
		`INSERT INTO series_definitions(name, adapter, unit, kind) VALUES ('cpu', 'a1', 'pct', 'gauge'), ('multi', 'a1', 'ms', 'gauge'), ('revoked_metric', 'a_rev', 'pct', 'gauge'), ('status', 'a1', '', 'state')`,
		`INSERT INTO series_labels(series, labels) VALUES ('cpu', '{"env":"prod"}'), ('multi', '{"env":"a"}'), ('multi', '{"env":"b"}'), ('revoked_metric', '{}'), ('status', '{}')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}

	insertPoint := func(series, labels string, at time.Time, val *float64, state *string) {
		if _, err := db.Exec(`INSERT INTO series_points(series, labels, ts, value, state) VALUES (?, ?, ?, ?, ?)`, series, labels, at.UnixNano(), val, state); err != nil {
			t.Fatal(err)
		}
	}
	v10, v25, v50 := 10.0, 25.0, 50.0
	sGreen, sRed := "green", "red"
	insertPoint("cpu", `{"env":"prod"}`, now.Add(-2*time.Hour), &v10, nil)
	insertPoint("cpu", `{"env":"prod"}`, now.Add(-10*time.Second), &v25, nil)
	insertPoint("multi", `{"env":"a"}`, now.Add(-5*time.Second), &v10, nil)
	insertPoint("multi", `{"env":"b"}`, now.Add(-5*time.Second), &v50, nil)
	insertPoint("revoked_metric", `{}`, now.Add(-5*time.Second), &v10, nil)
	insertPoint("status", `{}`, now.Add(-1*time.Hour), nil, &sGreen)
	insertPoint("status", `{}`, now.Add(-5*time.Second), nil, &sRed)

	refCPU, err := ParseRef("series:cpu?env=prod&_range=24h")
	if err != nil {
		t.Fatal(err)
	}
	refDeclared, err := ParseRef("series:cpu?env=prod&_range=24h&_baseline=20")
	if err != nil {
		t.Fatal(err)
	}
	refAmbiguous, err := ParseRef("series:multi?_range=24h")
	if err != nil {
		t.Fatal(err)
	}
	refRevoked, err := ParseRef("series:revoked_metric?_range=24h")
	if err != nil {
		t.Fatal(err)
	}
	refState, err := ParseRef("series:status?_range=24h")
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	metrics, err := CompareRefs(ctx, db, []Ref{refCPU, refDeclared, refAmbiguous, refRevoked, refState}, now)
	if err != nil {
		t.Fatalf("CompareRefs() error = %v", err)
	}

	cpu := metrics[refCPU.Ref]
	if cpu.Status != "ok" || cpu.Stale || cpu.Latest == nil || *cpu.Latest.Value != 25 || cpu.Change == nil || *cpu.Change != 15 || cpu.BaselineSource != "first_in_range" {
		t.Fatalf("unexpected cpu metric: %+v", cpu)
	}
	decl := metrics[refDeclared.Ref]
	if decl.Status != "ok" || decl.BaselineSource != "declared" || decl.Change == nil || *decl.Change != 5 || decl.ChangePercent == nil || *decl.ChangePercent != 25 {
		t.Fatalf("unexpected declared-baseline metric: %+v", decl)
	}
	if amb := metrics[refAmbiguous.Ref]; amb.Status != "ambiguous" || amb.Latest != nil {
		t.Fatalf("expected ambiguous metric, got %+v", amb)
	}
	if rev := metrics[refRevoked.Ref]; rev.Status != "stale" || !rev.Stale {
		t.Fatalf("expected revoked adapter metric to be stale, got %+v", rev)
	}
	if st := metrics[refState.Ref]; st.Status != "ok" || st.Changed == nil || !*st.Changed || st.Latest == nil || *st.Latest.State != "red" {
		t.Fatalf("unexpected state metric: %+v", st)
	}

	latest, err := LatestRefs(ctx, db, []Ref{refCPU, refAmbiguous}, now)
	if err != nil {
		t.Fatalf("LatestRefs() error = %v", err)
	}
	if latest[refCPU.Ref].Status != "ok" || latest[refCPU.Ref].Latest == nil || *latest[refCPU.Ref].Latest.Value != 25 {
		t.Fatalf("unexpected LatestRefs(cpu): %+v", latest[refCPU.Ref])
	}
	if latest[refAmbiguous.Ref].Status != "ambiguous" {
		t.Fatalf("unexpected LatestRefs(multi): %+v", latest[refAmbiguous.Ref])
	}

	// Capacity limits fail closed.
	overLatest := make([]Ref, 101)
	if _, err := LatestRefs(ctx, db, overLatest, now); !errors.Is(err, ErrCapacity) {
		t.Fatalf("LatestRefs(101) = %v, want ErrCapacity", err)
	}
	overCompare := make([]Ref, 201)
	if _, err := CompareRefs(ctx, db, overCompare, now); !errors.Is(err, ErrCapacity) {
		t.Fatalf("CompareRefs(201) = %v, want ErrCapacity", err)
	}
}
