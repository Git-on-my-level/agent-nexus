package desk

import (
	"agent-nexus-reviewlinks"
	"encoding/json"
	"time"
)

type WorkspaceID string
type AgentID string
type HumanID string
type AskID string
type ThreadID string
type SubjectRef string
type ReviewLink = reviewlinks.Link
type Assurance int

const (
	Relayed Assurance = iota + 1
	Witnessed
	Direct
)

type DeliveryState string

const (
	Recorded     DeliveryState = "recorded"
	Delivered    DeliveryState = "delivered"
	Acknowledged DeliveryState = "acknowledged"
	Failed       DeliveryState = "failed"
)

type EvidenceItem struct {
	Label string `json:"label"`
	Value string `json:"value"`
}
type LintFinding struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}
type Option struct {
	ID            string `json:"id,omitempty"`
	Recommended   bool   `json:"recommended,omitempty"`
	Consequence   string `json:"consequence,omitempty"`
	Reversibility string `json:"reversibility,omitempty"`
	Label         string `json:"label"`
	Value         string `json:"value"`
}
type Ask struct {
	explicitOptions []Option
	SupportsReplies bool            `json:"supports_replies,omitempty"`
	IfNoAnswer      string          `json:"if_no_answer,omitempty"`
	ExpiresAt       *time.Time      `json:"expires_at,omitempty"`
	Supersedes      ThreadID        `json:"supersedes,omitempty"`
	RequestState    json.RawMessage `json:"request_state,omitempty"`
	Evidence        []EvidenceItem  `json:"evidence,omitempty"`
	LintWarnings    []LintFinding   `json:"lint_warnings,omitempty"`
	Key             string          `json:"idempotency_key"`
	Title           string          `json:"title"`
	Body            string          `json:"body"`
	Subject         SubjectRef      `json:"subject_ref"`
	Situation       string          `json:"situation"`
	Impact          string          `json:"impact"`
	Approval        bool            `json:"approval"`
	Recommendation  string          `json:"recommendation"`
	Why             string          `json:"why"`
	Options         []Option        `json:"options"`
	Links           []ReviewLink    `json:"review_links"`
	Webhook         string          `json:"webhook_url,omitempty"`
	// Omit optional rich fields when empty so request hashes stored before they
	// existed still match a retry.
	DashboardLinks []DashboardLink   `json:"dashboard_links,omitempty"`
	Visuals        []json.RawMessage `json:"visuals,omitempty"`
	Attachments    []AttachmentRef   `json:"attachments,omitempty"`
	Items          []ChecklistItem   `json:"items,omitempty"`
}
type Answer struct {
	OptionID         string    `json:"option_id,omitempty"`
	Comment          string    `json:"comment,omitempty"`
	ProposalRevision int64     `json:"proposal_revision"`
	Text             string    `json:"response_text"`
	Assurance        Assurance `json:"assurance"`
	Evidence         string    `json:"evidence,omitempty"`
	Relayer          AgentID   `json:"relayer,omitempty"`
	Witness          AgentID   `json:"witness,omitempty"`
	Human            HumanID   `json:"human,omitempty"`
	At               time.Time `json:"created_at"`

	ItemVerdicts map[string]string `json:"item_verdicts,omitempty"`
}
type Entry struct {
	seq   int64         // 1-based desk_entries.seq when loaded from storage
	Kind  string        `json:"kind"`
	Body  string        `json:"body"`
	Actor PrincipalInfo `json:"actor"`
	At    time.Time     `json:"created_at"`
}
type PrincipalInfo struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Display string `json:"display"`
}
type Receipt struct {
	Workspace WorkspaceID `json:"workspace_id"`
	ID        ThreadID    `json:"thread_id"`
	AskID     AskID       `json:"ask_id"`
}
type Thread struct {
	Receipt
	ProposalRevision             int64      `json:"proposal_revision"`
	SupportsReplies              bool       `json:"supports_replies"`
	FollowUpPickupDueAt          *time.Time `json:"follow_up_pickup_due_at"`
	FollowUpDueAt                *time.Time `json:"follow_up_due_at"`
	FollowUpPickedUpAt           *time.Time `json:"follow_up_picked_up_at"`
	CloseReason                  string     `json:"close_reason,omitempty"`
	OverdueReason                string     `json:"overdue_reason,omitempty"`
	Expired                      bool       `json:"expired"`
	followUpVersion, answerFloor int64
	hasAnswer                    bool
	entriesTruncated             bool
	lastUsed                     *time.Time
	webhookOnline                bool
	decisions                    map[int64]Answer
	Agent                        AgentID    `json:"agent_id"`
	Ask                          Ask        `json:"ask"`
	Version                      int64      `json:"version"`
	Turn                         string     `json:"turn"`
	ClosedAt                     *time.Time `json:"closed_at"`
	SnoozedUntil                 *time.Time `json:"snoozed_until"`
	Last                         Entry      `json:"last"`
	Answers                      []Answer   `json:"answers,omitempty"`
	Entries                      []Entry    `json:"entries,omitempty"`
}
type Event struct {
	OptionID, Comment  string
	ProposalRevision   int64
	SupportsReplies    *bool
	ReturnAfterSeconds *int64
	revision           *revision
	system, validated  bool
	RequestKey         string
	requestBody        map[string]json.RawMessage
	Kind               string
	Actor              Principal
	At                 time.Time
	Ask                Ask
	Receipt            Receipt
	Body, Evidence     string
	Until              time.Time
	Version            int64

	ItemVerdicts map[string]string `json:"item_verdicts,omitempty"`
}
type Effect struct {
	Kind   string  `json:"kind"`
	Answer *Answer `json:"answer,omitempty"`
	Entry  Entry   `json:"entry"`
}
type OutboxEvent struct {
	Seq              int64           `json:"seq"`
	Version          int64           `json:"version"`
	ProposalRevision int64           `json:"proposal_revision"`
	RequestState     json.RawMessage `json:"request_state,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	Receipt
	Effect
	DeliveryID string    `json:"delivery_id"`
	Attempts   int       `json:"attempts"`
	LeaseUntil time.Time `json:"lease_until"`
}
type DashboardSnapshot struct {
	Slug       string          `json:"slug"`
	Generation int64           `json:"generation"`
	ValidUntil time.Time       `json:"valid_until"`
	ObservedAt time.Time       `json:"observed_at"`
	Report     json.RawMessage `json:"report"`
}
