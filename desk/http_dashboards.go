package desk

import (
	"database/sql"
	"net/http"
)

func dashboardRequest(s Scope, r *http.Request) (any, error) {
	name := r.PathValue("slug")
	if r.Method == "PUT" {
		var d DashboardSnapshot
		if decode(r, &d) != nil || d.Slug != "" && d.Slug != name {
			return nil, Invalid
		}
		d.Slug = name
		return d, s.Put(r.Context(), d)
	}
	if r.Method == "DELETE" {
		deleted, err := s.DeleteDashboard(r.Context(), name)
		if err != nil {
			return nil, err
		}
		return obj{"slug": name, "deleted": deleted}, nil
	}
	rows, err := s.Dashboards(r.Context(), name)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return obj{"dashboards": rows}, nil
	}
	if len(rows) == 0 {
		return nil, sql.ErrNoRows
	}
	return rows[0], nil
}
