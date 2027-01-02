package desk

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// Pointers distinguish omitted fields from an explicit clear. The update
// merges inside the same transaction as the version check.
type revision struct {
	Title           *string         `json:"title"`
	Situation       *string         `json:"situation"`
	Details         *string         `json:"details"`
	Impact          *string         `json:"impact"`
	Approval        *bool           `json:"approval"`
	Recommendation  *string         `json:"recommendation"`
	Why             *string         `json:"why"`
	Options         *[]Option       `json:"options"`
	IfNoAnswer      *string         `json:"if_no_answer"`
	ExpiresAt       json.RawMessage `json:"expires_at"`
	SupportsReplies *bool           `json:"supports_replies"`
	Evidence        *[]EvidenceItem `json:"evidence"`
	Links           *[]ReviewLink   `json:"review_links"`
	// Omit unset fields so retries hashed by an earlier version still match.
	DashboardLinks *[]DashboardLink   `json:"dashboard_links,omitempty"`
	Visuals        *[]json.RawMessage `json:"visuals,omitempty"`
	Attachments    *[]AttachmentRef   `json:"attachments,omitempty"`
	Items          *[]ChecklistItem   `json:"items,omitempty"`
}

func assign[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}
func (r revision) merge(q Ask) Ask {
	q = q.stored()
	q.explicitOptions = nil
	assign(&q.Title, r.Title)
	assign(&q.Situation, r.Situation)
	assign(&q.Body, r.Details)
	assign(&q.Impact, r.Impact)
	assign(&q.Approval, r.Approval)
	assign(&q.Recommendation, r.Recommendation)
	assign(&q.Why, r.Why)
	assign(&q.Options, r.Options)
	assign(&q.IfNoAnswer, r.IfNoAnswer)
	assign(&q.SupportsReplies, r.SupportsReplies)
	assign(&q.Evidence, r.Evidence)
	assign(&q.Links, r.Links)
	assign(&q.DashboardLinks, r.DashboardLinks)
	assign(&q.Visuals, r.Visuals)
	assign(&q.Attachments, r.Attachments)
	assign(&q.Items, r.Items)
	if r.ExpiresAt != nil {
		q.ExpiresAt = nil
		json.Unmarshal(r.ExpiresAt, &q.ExpiresAt)
	}
	return q
}

func agentSend(s Scope, a Agent, r *http.Request) (any, error) {
	var in struct {
		Body    string `json:"body"`
		Version int64  `json:"version"`
		Key     string `json:"request_key"`
		revision
	}
	revise := strings.HasSuffix(r.Pattern, "/revise")
	if revise {
		if decode(r, &in) != nil {
			return nil, Invalid
		}
		var expires *time.Time
		if in.ExpiresAt != nil && json.Unmarshal(in.ExpiresAt, &expires) != nil {
			return nil, Invalid
		}
	} else {
		var reply struct {
			Body            string `json:"body"`
			Version         int64  `json:"version"`
			Key             string `json:"request_key"`
			SupportsReplies *bool  `json:"supports_replies"`
		}
		if decode(r, &reply) != nil {
			return nil, Invalid
		}
		in.Body, in.Key, in.Version, in.SupportsReplies = reply.Body, reply.Key, reply.Version, reply.SupportsReplies
	}
	if key := r.Header.Get("Idempotency-Key"); key != "" {
		if in.Key != "" && key != in.Key {
			return nil, Invalid
		}
		in.Key = key
	}
	if in.Version < 0 {
		return nil, Invalid
	}
	e := Event{Actor: a, Kind: "reply", Body: in.Body, RequestKey: in.Key, Version: in.Version, SupportsReplies: in.SupportsReplies}
	if revise {
		e.Kind = "revise"
		e.revision = &in.revision
	}
	return s.Apply(r.Context(), ThreadID(r.PathValue("id")), e)
}

const maxConflictEntries = 50

type staleVersion struct {
	current   int64
	entries   []Entry
	truncated bool
}

func (*staleVersion) Error() string { return "conflict" }
func (*staleVersion) Unwrap() error { return Conflict }
func versionConflict(tx *sql.Tx, t Thread, version int64) error {
	rows, err := tx.Query("SELECT data FROM desk_entries WHERE workspace_id=? AND thread_id=? AND seq>? ORDER BY seq LIMIT ?", t.Workspace, t.ID, version, maxConflictEntries+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	stale := &staleVersion{current: t.Version, entries: []Entry{}}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return err
		}
		if len(stale.entries) == maxConflictEntries {
			stale.truncated = true
			break
		}
		var e Entry
		if err = json.Unmarshal(raw, &e); err != nil {
			return err
		}
		stale.entries = append(stale.entries, e)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return stale
}
