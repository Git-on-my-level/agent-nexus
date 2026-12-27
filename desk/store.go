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
	Create(context.Context, AgentID, Ask, bool) (Receipt, error)
	Apply(context.Context, ThreadID, Event) (Thread, error)
	Get(context.Context, WorkspaceID, ThreadID) (Thread, error)
	Find(context.Context, AgentID, string) (Receipt, error)
	Count(context.Context, AgentID) (int, error)
	Poll(context.Context, AgentID, []AskID, time.Duration) ([]Thread, error)
	List(context.Context, Mailbox, string) (Page, error)
	Agents(context.Context) ([]Agent, error)
	Claim(context.Context, AgentID, time.Time) (OutboxEvent, error)
	Ack(context.Context, AgentID, string, time.Time) error
	Put(context.Context, DashboardSnapshot) error
	Dashboards(context.Context, string) ([]DashboardSnapshot, error)
}
type Page struct {
	Threads []Thread
	Next    string
	Counts  map[Mailbox]int
}
