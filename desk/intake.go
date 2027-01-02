package desk

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"agent-nexus-desk/internal/validate"
	"agent-nexus-reviewlinks"
)

type LintError struct{ Findings []LintFinding }

func (e *LintError) Error() string { return "ask_validation_failed" }

// Keep explicit option flags in storage. A recommendation inferred from
// text must disappear when the agent revises that text alone.
func (q Ask) stored() Ask {
	if q.explicitOptions != nil {
		q.Options = q.explicitOptions
	}
	return q
}

func (q *Ask) normalize() {
	if q.explicitOptions != nil {
		q.Options = q.explicitOptions
	}
	q.explicitOptions = q.Options
	q.Options = slices.Clone(q.Options)
	for i := range q.Options {
		o := &q.Options[i]
		if o.ID == "" {
			o.ID = o.Value
		}
		if o.ID == "" {
			o.ID = fmt.Sprintf("opt_%d", i+1)
		}
		if r := q.Recommendation; r != "" && (r == o.Label || r == o.Value || r == o.ID) {
			o.Recommended = true
		}
	}
}

func (q Ask) valid() bool {
	if len(q.Evidence) > 12 || len(q.RequestState) > 4096 || q.RequestState != nil && !json.Valid(q.RequestState) || !validate.Webhook(q.Webhook) || reviewlinks.ValidateLinks(reviewlinks.Objects(q.Links)) != nil || len(q.extras()) > 0 {
		return false
	}
	ids := map[string]bool{}
	for _, o := range q.Options {
		if ids[o.ID] {
			return false
		}
		ids[o.ID] = true
	}
	return true
}

func (q Ask) findings() []LintFinding {
	var out []LintFinding
	for _, f := range validate.Brief(q.Title, q.Body, q.Situation, q.Impact, q.Recommendation, q.Why, q.Approval, len(q.Options)) {
		out = append(out, LintFinding{f.Code, f.Field, f.Message, f.Fix["hint"].(string)})
	}
	return out
}

// A rejected request commits only the bounce. Check before recording
// idempotency keys or changing the previous proposal.
func intake(tx *sql.Tx, a Agent, q *Ask, now time.Time) error {
	q.normalize()
	if err := q.check(); err != nil {
		return err
	}
	q.LintWarnings = q.findings()
	if len(q.LintWarnings) == 0 {
		return nil
	}
	var lenient bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM desk_agents WHERE workspace_id=? AND agent_id=? AND lenient_intake=1)", a.Workspace, a.ID).Scan(&lenient); err != nil || lenient {
		return err
	}
	if strings.TrimSpace(string(q.Subject)) != "" {
		if _, err := tx.Exec("DELETE FROM desk_lint_bounces WHERE created_at<=?", now.Add(-time.Hour).UnixNano()); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM desk_lint_bounces WHERE workspace_id=? AND agent_id=? AND subject_ref=?", a.Workspace, a.ID, q.Subject).Scan(&n); err != nil {
			return err
		}
		if n >= 2 {
			return nil
		}
		if _, err := tx.Exec("INSERT INTO desk_lint_bounces VALUES(?,?,?,?)", a.Workspace, a.ID, q.Subject, now.UnixNano()); err != nil {
			return err
		}
	}
	return &LintError{q.LintWarnings}
}
