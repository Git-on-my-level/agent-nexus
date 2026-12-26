package sqltext

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestSQLTextScalarFunctions(t *testing.T) {
	t.Parallel()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	tests := []struct {
		name  string
		query string
		arg   any
		want  string
	}{
		{name: "unicode lower", query: `SELECT anx_unicode_lower(?)`, arg: "ÉCLAIR-Mix", want: "éclair-mix"},
		{name: "unicode lower null", query: `SELECT anx_unicode_lower(?)`, arg: nil, want: ""},
		{name: "unicode trim", query: `SELECT anx_unicode_trim(?)`, arg: "\u00a0hello\t\n ", want: "hello"},
		{name: "unicode trim null", query: `SELECT anx_unicode_trim(?)`, arg: nil, want: ""},
		{name: "timestamp key converts offset to utc", query: `SELECT anx_timestamp_key(?)`, arg: "2026-05-01T20:30:00.123-05:00", want: "2026-05-02T01:30:00.123"},
		{name: "timestamp key trims trailing Z", query: `SELECT anx_timestamp_key(?)`, arg: "2026-05-02T01:30:00Z", want: "2026-05-02T01:30:00"},
		{name: "timestamp key rejects invalid input", query: `SELECT anx_timestamp_key(?)`, arg: "not-a-timestamp", want: ""},
		{name: "timestamp key handles null", query: `SELECT anx_timestamp_key(?)`, arg: nil, want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			if err := db.QueryRow(tc.query, tc.arg).Scan(&got); err != nil {
				t.Fatalf("query failed: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
