package desk

import (
	"context"
	"time"
)

type Store interface {
	In(WorkspaceID) Scope
	ForHuman(HumanID, []WorkspaceID) Scope
}
type Scope interface {
	Events(context.Context, AgentID, *int64, time.Duration, int, []string) (EventPage, error)
	GetAgentWebhook(context.Context, Agent) (AgentWebhook, error)
	SetAgentWebhook(context.Context, Agent, string) error
	Create(context.Context, AgentID, Ask, bool) (Receipt, error)
	Apply(context.Context, ThreadID, Event) (Thread, error)
	Get(context.Context, WorkspaceID, ThreadID) (Thread, error)
	GetTail(context.Context, WorkspaceID, ThreadID, int, int64) (Thread, error)
	Header(context.Context, WorkspaceID, ThreadID) (Thread, error)
	Find(context.Context, AgentID, string) (Receipt, error)
	Count(context.Context, AgentID) (int, error)
	OpenAsks(context.Context, string) (OpenAsksPage, error)
	Poll(context.Context, AgentID, []AskID, time.Duration) ([]Thread, error)
	List(context.Context, Mailbox, string) (Page, error)
	Agents(context.Context) ([]Agent, error)
	Claim(context.Context, AgentID, time.Time) (OutboxEvent, error)
	Ack(context.Context, AgentID, string, int, time.Time) error
	FailedDeliveries(context.Context, AgentID, time.Time) (int, error)
	Put(context.Context, DashboardSnapshot) error
	DeleteDashboard(context.Context, string) (bool, error)
	Dashboards(context.Context, string) ([]DashboardSnapshot, error)
	DashboardHistory(context.Context, string, int) ([]DashboardSnapshot, error)
	PutAttachment(context.Context, Agent, []byte) (Attachment, error)
	GetAttachment(context.Context, WorkspaceID, string) (Attachment, error)
}
type Page struct {
	Threads []Thread
	Next    string
	Counts  map[Mailbox]int
}

// Counts is the wire representation of the mailbox totals. Page retains
// its map for callers indexing by Mailbox.
type Counts struct {
	Inbox   int `json:"inbox"`
	Waiting int `json:"waiting"`
	Snoozed int `json:"snoozed"`
	Done    int `json:"done"`
	Fyi     int `json:"fyi"`
}

func (p Page) MailboxCounts() Counts {
	return Counts{Inbox: p.Counts["inbox"], Waiting: p.Counts["waiting"], Snoozed: p.Counts["snoozed"], Done: p.Counts["done"], Fyi: p.Counts["fyi"]}
}
