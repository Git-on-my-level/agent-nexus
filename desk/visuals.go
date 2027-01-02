package desk

import (
	"agent-nexus-visualreport"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxDashboardLinks = 6

var (
	dashboardLinkSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,79}$`)
	dashboardLinkID   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,79}$`)
)

// DashboardLink points from an ask to a dashboard, optionally at one panel and
// with one entity pinned. An empty workspace means the ask's own workspace.
// The link grants nothing: the dashboard read checks its own authorization.
type DashboardLink struct {
	Workspace string `json:"workspace,omitempty"`
	Slug      string `json:"slug"`
	Label     string `json:"label,omitempty"`
	PanelID   string `json:"panel_id,omitempty"`
	Entity    string `json:"entity,omitempty"`
}

func (l DashboardLink) problems(path string) (out []string) {
	if !dashboardLinkSlug.MatchString(l.Slug) {
		out = append(out, path+".slug: must match "+dashboardLinkSlug.String())
	}
	for _, f := range []struct{ name, value string }{{"workspace", l.Workspace}, {"panel_id", l.PanelID}} {
		if f.value != "" && !dashboardLinkID.MatchString(f.value) {
			out = append(out, path+"."+f.name+": must match "+dashboardLinkID.String())
		}
	}
	for _, f := range []struct{ name, value string }{{"label", l.Label}, {"entity", l.Entity}} {
		if f.value != "" && (utf8.RuneCountInString(f.value) > 80 || strings.TrimSpace(f.value) == "" || strings.ContainsFunc(f.value, unicode.IsControl)) {
			out = append(out, path+"."+f.name+": must be nonempty printable text of at most 80 characters")
		}
	}
	return out
}

// check explains rejected links and visuals. Other malformed input keeps the
// plain invalid-request response.
func (q Ask) check() error {
	if !q.valid() {
		return Invalid
	}
	var details []string
	if len(q.DashboardLinks) > maxDashboardLinks {
		details = append(details, fmt.Sprintf("dashboard_links: at most %d links", maxDashboardLinks))
	} else {
		for i, link := range q.DashboardLinks {
			details = append(details, link.problems(fmt.Sprintf("dashboard_links[%d]", i))...)
		}
	}
	for _, problem := range visualreport.ValidateEmbeddedPanels(q.Visuals).Errors {
		details = append(details, "visuals"+strings.TrimPrefix(problem, "panels"))
	}
	if len(details) > 0 {
		return &ValidationError{Details: details}
	}
	return nil
}

// dashboardLinks names the workspace on every link, so a reader in the
// account-wide inbox can resolve it without the thread.
func (t Thread) dashboardLinks() []DashboardLink {
	out := make([]DashboardLink, len(t.Ask.DashboardLinks))
	for i, link := range t.Ask.DashboardLinks {
		if link.Workspace == "" {
			link.Workspace = string(t.Workspace)
		}
		out[i] = link
	}
	return out
}

func addVisuals(row obj, t Thread) {
	if len(t.Ask.DashboardLinks) > 0 {
		row["dashboard_links"] = t.dashboardLinks()
	}
	if len(t.Ask.Visuals) > 0 {
		row["visuals"] = t.Ask.Visuals
	}
}

// Desk asks carry no urgency, so the inbox and the open-asks feed report the
// same constant until one exists.
const askPriority = "normal"

func (q Ask) recommendedLabel() string {
	for _, o := range q.Options {
		if o.Recommended {
			return o.Label
		}
	}
	return ""
}

func inboxPath(w WorkspaceID, id ThreadID) string {
	return "/hosted/inbox?open=" + url.QueryEscape(string(w)) + "/" + url.QueryEscape(string(id))
}
