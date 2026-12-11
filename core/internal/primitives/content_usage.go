package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"agent-nexus-core/internal/contentusage"
)

// Bill canonical row values, not SQLite allocation, indexes, WAL, FTS,
// authorization graphs or projections. Add new canonical content tables to
// contentusage.Tables; the allowlist prevents charging for internal tables.
var contentUsageTables = contentusage.Tables()

// ErrUsageSeeding reports canonical totals that are not yet measurable from
// transactional counters. It is returned only to maintenance summaries.
var ErrUsageSeeding = errors.New("workspace usage counters are seeding")

// quotaReader is a write transaction, or a handle bound to one, whose
// BEGIN IMMEDIATE already serializes every workspace writer.
type quotaReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// usageCounters are exact canonical totals maintained by table triggers.
type usageCounters struct {
	contentBytes int64
	rows         map[string]int64
	unseeded     map[string]bool
}

func (c usageCounters) contentReady() bool { return len(c.unseeded) == 0 }

func (c usageCounters) count(table string) (int64, bool) {
	return c.rows[table], !c.unseeded[table]
}

var accountedTablesJSON = func() string {
	encoded, _ := json.Marshal(contentusage.Tables())
	return string(encoded)
}()

// loadUsageCounters reads one row per accounted table. A table that exists
// without a seeded counter is unseeded; one that does not exist holds nothing.
func loadUsageCounters(ctx context.Context, q quotaReader) (usageCounters, error) {
	out := usageCounters{rows: map[string]int64{}, unseeded: map[string]bool{}}
	rows, err := q.QueryContext(CanonicalMaintenanceContext(ctx), `SELECT t.value,
		EXISTS(SELECT 1 FROM sqlite_schema s WHERE s.type='table' AND s.name=t.value),
		c.base_bytes IS NOT NULL AND c.base_rows IS NOT NULL,
		COALESCE(c.base_bytes,0)+COALESCE(c.delta_bytes,0),
		COALESCE(c.base_rows,0)+COALESCE(c.delta_rows,0)
		FROM json_each(?) t LEFT JOIN workspace_usage_counters c ON c.table_name=t.value`, accountedTablesJSON)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			// Counters not installed: nothing can be enforced from them.
			for _, table := range contentUsageTables {
				out.unseeded[table] = true
			}
			return out, nil
		}
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var table string
		var exists, seeded sql.NullBool
		var bytes, count int64
		if err := rows.Scan(&table, &exists, &seeded, &bytes, &count); err != nil {
			return out, err
		}
		if !exists.Bool {
			continue
		}
		if !seeded.Bool {
			out.unseeded[table] = true
			continue
		}
		out.contentBytes += bytes
		out.rows[table] = count
	}
	return out, rows.Err()
}

// logQuotaDegraded reports, once per boot, that counter-backed limits are not
// enforced while seeding. MaxUploadBytes is independent and stays enforced.
func (s *Store) logQuotaDegraded() {
	s.quotaDegraded.Do(func() { log.Printf("quota_enforcement=degraded reason=usage_seeding") })
}

// counterWorkspaceUsage is the canonical (unscoped) summary from counters. It
// reports ok=false while any metric it needs is unseeded.
func (s *Store) counterWorkspaceUsage(ctx context.Context, includeBlobBytes bool) (workspaceUsage, bool, error) {
	var usage workspaceUsage
	counters, err := loadUsageCounters(ctx, s.db)
	if err != nil {
		return usage, false, err
	}
	for _, metric := range []struct {
		table string
		total *int64
	}{{"artifacts", &usage.artifacts}, {"documents", &usage.documents}, {"document_revisions", &usage.docRevisions}, {"card_revisions", &usage.cardRevisions}, {"events", &usage.events}} {
		var ok bool
		if *metric.total, ok = counters.count(metric.table); !ok {
			return workspaceUsage{}, false, nil
		}
	}
	usage.revisions = usage.docRevisions + usage.cardRevisions
	if includeBlobBytes {
		if strings.TrimSpace(s.dbPath) != "" {
			if !counters.contentReady() {
				return workspaceUsage{}, false, nil
			}
			usage.contentBytes = counters.contentBytes
		}
		blobs, err := s.loadBlobUsageTotals(ctx)
		if err != nil {
			return workspaceUsage{}, false, fmt.Errorf("measure blob usage: %w", err)
		}
		usage.blobBytes, usage.blobObjects = blobs.Bytes, blobs.Objects
	}
	if usage.dbBytes, err = s.databaseUsageBytes(); err != nil {
		return workspaceUsage{}, false, fmt.Errorf("measure database usage: %w", err)
	}
	return usage, true, nil
}

// visibleContentUsageBytes measures the canonical content a scoped reader may
// see. Reader totals cannot come from shared counters without disclosing
// private content, so this remains a scan; it holds no lock and runs only for
// an explicit usage read or a rejected write's reader-facing details.
func (s *Store) visibleContentUsageBytes(ctx context.Context) (int64, error) {
	// Preserve blob-only behavior for stores without database accounting.
	if strings.TrimSpace(s.dbPath) == "" {
		return 0, nil
	}
	start := time.Now()
	defer func() {
		if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
			log.Printf("usage_scan scan_ms=%d scoped=%t", elapsed.Milliseconds(), isAccessScoped(ctx))
		}
	}()
	return s.measureDatabaseContentUsageBytes(ctx)
}

func isAccessScoped(ctx context.Context) bool { _, scoped := accessScopeFrom(ctx); return scoped }

func (s *Store) measureDatabaseContentUsageBytes(ctx context.Context) (int64, error) {
	var queries []string
	for _, table := range contentUsageTables {
		// Optional module tables may not yet exist. Schema discovery is bounded
		// by this fixed allowlist and does not read user records.
		rows, err := s.db.QueryContext(ctx, `SELECT name FROM pragma_table_xinfo(?) WHERE hidden=0 ORDER BY cid`, table)
		if err != nil {
			return 0, err
		}
		var sizes []string
		for rows.Next() {
			var column string
			if err := rows.Scan(&column); err != nil {
				rows.Close()
				return 0, err
			}
			// Rebuildable columns inside otherwise canonical tables.
			if strings.HasPrefix(column, "filter_") || column == "search_text" || column == "content_refs_json" {
				continue
			}
			identifier := `"` + strings.ReplaceAll(column, `"`, `""`) + `"`
			sizes = append(sizes, `COALESCE(length(CAST(`+identifier+` AS BLOB)),0)`)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return 0, err
		}
		if len(sizes) != 0 {
			query := `SELECT COALESCE(SUM(` + strings.Join(sizes, "+") + `),0) AS bytes FROM ` + table
			if table == "standing_rulings" {
				// Legacy answers retain their existing accounting and source-ask
				// visibility. Charge canonical operating proposals here.
				query += ` WHERE ruling_id IS NOT NULL`
			}
			queries = append(queries, query)
		}
	}
	if len(queries) == 0 {
		return 0, nil
	}
	var bytes int64
	if err := s.db.QueryRowContext(ctx, `SELECT SUM(bytes) FROM (`+strings.Join(queries, " UNION ALL ")+`)`).Scan(&bytes); err != nil {
		return 0, fmt.Errorf("sum canonical content: %w", err)
	}
	return bytes, nil
}
