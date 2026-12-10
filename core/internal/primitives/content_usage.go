package primitives

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"agent-nexus-core/internal/contentusage"
	"agent-nexus-core/internal/requesttiming"
)

// Bill canonical row values, not SQLite allocation, indexes, WAL, FTS,
// authorization graphs or projections. Add new canonical content tables here;
// the allowlist prevents accidentally charging for new internal tables.
var contentUsageTables = contentusage.Tables()

const contentUsageCacheTTL = 30 * time.Second

// A measured scan can round to zero milliseconds.
const noUsageScan time.Duration = -1

func (s *Store) databaseContentUsageBytes(ctx context.Context) (int64, error) {
	// Preserve blob-only behavior for stores without database accounting.
	if strings.TrimSpace(s.dbPath) == "" {
		return 0, nil
	}
	var lockWait time.Duration
	scan := noUsageScan
	defer func() { logUsageScan(ctx, lockWait, scan, log.Printf) }()
	measure := func() (int64, error) {
		start := time.Now()
		defer func() { scan = time.Since(start) }()
		return s.measureDatabaseContentUsageBytes(ctx)
	}
	if _, scoped := accessScopeFrom(ctx); scoped {
		// Never share canonical totals with readers or cache authorization decisions.
		return measure()
	}
	start := time.Now()
	s.contentUsageMu.Lock()
	lockWait = time.Since(start)
	defer s.contentUsageMu.Unlock()
	if !s.contentUsageAt.IsZero() && time.Since(s.contentUsageAt) < contentUsageCacheTTL {
		return s.contentUsageBytes, nil
	}
	bytes, err := measure()
	if err != nil {
		return 0, err
	}
	s.contentUsageBytes = bytes
	s.contentUsageAt = time.Now()
	return bytes, nil
}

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

func logUsageScan(ctx context.Context, wait, scan time.Duration, print func(string, ...any)) {
	if wait <= 100*time.Millisecond && scan <= 100*time.Millisecond {
		return
	}
	if scan == noUsageScan {
		print("usage_scan lock_wait_ms=%d caller=%s", wait.Milliseconds(), requesttiming.Op(ctx))
	} else {
		print("usage_scan lock_wait_ms=%d scan_ms=%d caller=%s", wait.Milliseconds(), scan.Milliseconds(), requesttiming.Op(ctx))
	}
}
