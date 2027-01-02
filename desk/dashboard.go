package desk

import (
	"agent-nexus-visualreport"
	"context"
	"database/sql"
	"regexp"
	"time"
)

var slug = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

func (s *scope) Put(ctx context.Context, d DashboardSnapshot) error {
	if !s.agent() {
		return Forbidden
	}
	if !slug.MatchString(d.Slug) {
		return &ValidationError{Details: []string{"slug: must match ^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$"}}
	}
	if len(d.Report) > 128<<10 {
		return &ValidationError{Details: []string{"report: exceeds 128 KiB limit"}}
	}
	if res := visualreport.ValidateSnapshot(d.Report); !res.Valid {
		details := res.Errors
		if len(details) == 0 {
			details = []string{"report: not a valid anx.visual-report snapshot"}
		}
		return &ValidationError{Details: details}
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		if err := checked(tx.Exec(`INSERT INTO desk_dashboards VALUES(?,?,?,?,?,?) ON CONFLICT(workspace_id,slug) DO UPDATE SET generation=excluded.generation,valid_until=excluded.valid_until,observed_at=excluded.observed_at,report=excluded.report WHERE excluded.generation>generation`, s.w, d.Slug, d.Generation, d.ValidUntil.Format(time.RFC3339Nano), d.ObservedAt.Format(time.RFC3339Nano), []byte(d.Report))); err != nil {
			return err
		}
		return recordDashboard(tx, s.w, d)
	})
}
func (s *scope) DeleteDashboard(ctx context.Context, name string) (bool, error) {
	if !s.agent() {
		return false, Forbidden
	}
	if !slug.MatchString(name) {
		return false, &ValidationError{Details: []string{"slug: must match ^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$"}}
	}
	var n int64
	err := s.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM dashboard_history WHERE workspace=? AND slug=?", s.w, name); err != nil {
			return err
		}
		res, err := tx.Exec(`DELETE FROM desk_dashboards WHERE workspace_id=? AND slug=?`, s.w, name)
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	return err == nil && n > 0, err
}
func (s *scope) Dashboards(ctx context.Context, name string) ([]DashboardSnapshot, error) {
	if !s.allows(s.w) || s.human && name == "" {
		return nil, Forbidden
	}
	q := "SELECT slug,generation,valid_until,observed_at,report FROM desk_dashboards WHERE workspace_id=?"
	args := []any{s.w}
	if name != "" {
		q += " AND slug=?"
		args = append(args, name)
	}
	rows, err := s.db.QueryContext(ctx, q+" ORDER BY slug", args...)
	if err != nil {
		return nil, err
	}
	return scanDashboards(rows)
}
func scanDashboards(rows *sql.Rows) ([]DashboardSnapshot, error) {
	defer rows.Close()
	out := []DashboardSnapshot{}
	for rows.Next() {
		var d DashboardSnapshot
		var until, at string
		if err := rows.Scan(&d.Slug, &d.Generation, &until, &at, &d.Report); err != nil {
			return nil, err
		}
		d.ValidUntil, _ = time.Parse(time.RFC3339Nano, until)
		d.ObservedAt, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, d)
	}
	return out, rows.Err()
}
