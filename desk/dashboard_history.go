package desk

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"time"
)

const (
	dashboardHistoryKept    = 20
	dashboardHistoryDefault = 10
)

// migrateDashboardHistory starts the history of dashboards stored before it
// existed, so their next push already has something to compare with.
func migrateDashboardHistory(tx *sql.Tx) error {
	r, err := tx.Exec("INSERT OR IGNORE INTO desk_migrations VALUES ('dashboard-history')")
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return err
	}
	_, err = tx.Exec(`INSERT OR IGNORE INTO dashboard_history(workspace,slug,generation,observed_at,valid_until,report)
		SELECT workspace_id,slug,generation,observed_at,valid_until,report FROM desk_dashboards`)
	return err
}

// recordDashboard runs in the transaction that accepted the generation.
func recordDashboard(tx *sql.Tx, w WorkspaceID, d DashboardSnapshot) error {
	if _, err := tx.Exec("INSERT INTO dashboard_history(workspace,slug,generation,observed_at,valid_until,report) VALUES(?,?,?,?,?,?)",
		w, d.Slug, d.Generation, d.ObservedAt.Format(time.RFC3339Nano), d.ValidUntil.Format(time.RFC3339Nano), []byte(d.Report)); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM dashboard_history WHERE workspace=? AND slug=? AND generation NOT IN
		(SELECT generation FROM dashboard_history WHERE workspace=? AND slug=? ORDER BY generation DESC LIMIT ?)`,
		w, d.Slug, w, d.Slug, dashboardHistoryKept)
	return err
}

// DashboardHistory returns up to limit retained snapshots, newest first. The
// first one is the current snapshot.
func (s *scope) DashboardHistory(ctx context.Context, name string, limit int) ([]DashboardSnapshot, error) {
	if !s.allows(s.w) {
		return nil, Forbidden
	}
	if name == "" || limit < 1 {
		return nil, Invalid
	}
	rows, err := s.db.QueryContext(ctx, `SELECT slug,generation,valid_until,observed_at,report FROM dashboard_history
		WHERE workspace=? AND slug=? ORDER BY generation DESC LIMIT ?`, s.w, name, min(limit, dashboardHistoryKept))
	if err != nil {
		return nil, err
	}
	return scanDashboards(rows)
}

func dashboardHistoryRequest(s Scope, r *http.Request) (any, error) {
	name, limit := r.PathValue("slug"), dashboardHistoryDefault
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, Invalid
		}
		limit = n
	}
	rows, err := s.DashboardHistory(r.Context(), name, limit)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, sql.ErrNoRows
	}
	return obj{"slug": name, "entries": rows}, nil
}
