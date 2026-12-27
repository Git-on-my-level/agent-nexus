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

type Option struct {
	Label string `json:"label"`
	Value string `json:"value"`
}
type Ask struct {
	Key            string       `json:"idempotency_key"`
	Title          string       `json:"title"`
	Body           string       `json:"body"`
	Subject        SubjectRef   `json:"subject_ref"`
	Situation      string       `json:"situation"`
	Impact         string       `json:"impact"`
	Approval       bool         `json:"approval"`
	Recommendation string       `json:"recommendation"`
	Why            string       `json:"why"`
	Options        []Option     `json:"options"`
	Links          []ReviewLink `json:"review_links"`
	Webhook        string       `json:"webhook_url,omitempty"`
}
type Answer struct {
	Text      string    `json:"response_text"`
	Assurance Assurance `json:"assurance"`
	Evidence  string    `json:"evidence,omitempty"`
	Relayer   AgentID   `json:"relayer,omitempty"`
	Witness   AgentID   `json:"witness,omitempty"`
	Human     HumanID   `json:"human,omitempty"`
	At        time.Time `json:"created_at"`
}
type Entry struct {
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
	Agent        AgentID    `json:"agent_id"`
	Ask          Ask        `json:"ask"`
	Version      int64      `json:"version"`
	Turn         string     `json:"turn"`
	ClosedAt     *time.Time `json:"closed_at"`
	SnoozedUntil *time.Time `json:"snoozed_until"`
	Last         Entry      `json:"last"`
	Answers      []Answer   `json:"answers,omitempty"`
	Entries      []Entry    `json:"entries,omitempty"`
}
type Event struct {
	RequestKey     string
	requestBody    map[string]json.RawMessage
	Kind           string
	Actor          Principal
	At             time.Time
	Ask            Ask
	Receipt        Receipt
	Body, Evidence string
	Until          time.Time
	Version        int64
}
type Effect struct {
	Kind   string  `json:"kind"`
	Answer *Answer `json:"answer,omitempty"`
	Entry  Entry   `json:"entry"`
}
type OutboxEvent struct {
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
