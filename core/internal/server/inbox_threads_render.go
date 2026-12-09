// Threaded inbox response shapes: thread summaries, actors, the bounded agent
// roster with live wake state, and typed timeline entries. Every lookup here is
// batched over one page (at most 100 threads, 100 agents, 200 entries).

package server

import (
	"agent-nexus-core/internal/askpresentation"
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"agent-nexus-core/internal/actors"
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/commandcenter"
	"agent-nexus-core/internal/primitives"
)

type inboxThreadStore interface {
	ListInboxThreads(context.Context, primitives.InboxThreadListFilter) ([]primitives.InboxThreadState, string, error)
	CountInboxThreads(context.Context, string) (map[string]int, map[string]int, error)
	UnsnoozeDueInboxThreads(context.Context, time.Time) (int64, error)
	GetInboxThread(context.Context, string, string) (primitives.InboxThreadState, error)
	GetInboxThreadReadable(context.Context, string, string) (primitives.InboxThreadState, error)
	ListInboxThreadLinks(context.Context, string, string, string, string, int) ([]primitives.InboxThreadLink, error)
	InboxThreadTimeline(context.Context, string) ([]primitives.InboxEntryRow, error)
	InboxThreadSubjects(context.Context, string, []string) (map[string]string, error)
	InboxCardSubjects(context.Context, []string) (map[string]primitives.InboxSubjectCard, error)
	InboxSubjectCardContext(context.Context, string) (primitives.InboxSubjectCard, bool, error)
	ComposeInboxThread(context.Context, primitives.InboxMutation, primitives.InboxComposeInput) (string, bool, error)
	ReplyInboxThread(context.Context, primitives.InboxMutation, string, primitives.InboxReplyInput) (string, bool, error)
	TransitionInboxThread(context.Context, primitives.InboxMutation, string, primitives.InboxTransitionInput) (string, bool, error)
	ForkInboxThread(context.Context, primitives.InboxMutation, string, primitives.InboxComposeInput) (string, bool, error)
	MarkInboxThreadRead(context.Context, string, bool) error
	GetInboxSettings(context.Context) (primitives.InboxSettings, error)
	PutInboxSettings(context.Context, string, string) (primitives.InboxSettings, error)
	StandingRulings(context.Context, bool) ([]primitives.StandingRuling, error)
	RecordInboxDecideItem(context.Context, string, string, string, string) error
	LookupInboxDecideItem(context.Context, string, string, string) (string, bool, error)
}

func requireInboxThreadStore(w http.ResponseWriter, opts handlerOptions) (inboxThreadStore, bool) {
	store, ok := opts.primitiveStore.(inboxThreadStore)
	if !ok || opts.primitiveStore == nil {
		writeError(w, http.StatusServiceUnavailable, "primitives_unavailable", "inbox thread store is not configured")
		return nil, false
	}
	return store, true
}

// inboxAgent is one roster entry with the fields the inbox needs.
type inboxAgent struct {
	ActorID, Display, Handle, Host, HostDisplay, WakeState, Lifecycle string
	// WakeTransport is "bridge" or "webhook" while WakeState is "online".
	WakeTransport string
	LastSignalAt  *string
	ActiveRun     map[string]any
}

type inboxRoster struct {
	agents     []inboxAgent
	byActor    map[string]inboxAgent
	names      map[string]string
	identities map[string]auth.InboxIdentity
	// total counts every eligible picker recipient matching the search (only
	// for agents=all); truncated is true when agents holds fewer of them.
	total     int
	truncated bool
}

// inboxPicker asks for the ranked workspace recipient roster (agents=all),
// optionally narrowed by agent_q.
type inboxPicker struct{ q string }

const inboxAnswerOnlyWindow = 7 * 24 * time.Hour

// inboxRosterCap bounds the agents whose liveness one inbox response reads.
const inboxRosterCap = 100

// loadInboxRoster reads liveness for the named agents only, by index seeks
// through commandcenter.RosterForActors, so its cost follows the page and
// never the workspace roster. A picker (agents=all) instead reads the ranked,
// bounded (100) recipient roster, narrowed by its search text, and counts the
// eligible matches.
func loadInboxRoster(ctx context.Context, opts handlerOptions, now time.Time, actorIDs []string, picker *inboxPicker) inboxRoster {
	roster := inboxRoster{agents: []inboxAgent{}, byActor: map[string]inboxAgent{}, names: map[string]string{}}
	if opts.authStore != nil {
		ids := inboxActorSet(actorIDs)
		roster.identities, _ = opts.authStore.InboxIdentities(ctx, ids[:min(len(ids), 2*inboxRosterCap)])
	}
	if opts.runStore == nil {
		return roster
	}
	var summaries []commandcenter.Summary
	var err error
	if picker != nil {
		summaries, roster.total, err = opts.runStore.RecipientRosterPage(ctx, now, inboxRosterCap, picker.q)
		roster.truncated = roster.total > len(summaries)
	} else {
		summaries, err = opts.runStore.RosterForActors(ctx, inboxActorSet(actorIDs), inboxRosterCap, now)
	}
	if err != nil {
		return roster
	}
	for _, s := range summaries {
		if strings.TrimSpace(s.ActorID) == "" {
			continue
		}
		agent := inboxAgent{ActorID: s.ActorID, Display: firstNonEmptyString(s.DisplayName, s.Handle, s.Name), Handle: s.Handle, WakeState: inboxWakeState(s, now), LastSignalAt: s.LastSignalAt}
		agent.Lifecycle = "active"
		if s.RevokedAt != nil {
			agent.Lifecycle = "revoked"
		} else if s.ArchivedAt != nil {
			agent.Lifecycle = "archived"
		}
		if identity, ok := roster.identities[s.ActorID]; ok {
			agent.Lifecycle = identity.Lifecycle
		}
		if agent.Lifecycle != "active" {
			agent.WakeState = "offline"
		} else if agent.WakeState == "online" {
			agent.WakeTransport = commandcenter.WakeTransport(s.BridgeOnline, s.WebhookOnline)
		}
		if s.HostSlug != nil {
			agent.Host = *s.HostSlug
		}
		if s.HostDisplay != nil {
			agent.HostDisplay = *s.HostDisplay
		}
		if s.ActiveRun != nil {
			agent.ActiveRun = inboxActiveRun(s.ActiveRun, now)
		}
		if agent.Lifecycle == "active" {
			roster.agents = append(roster.agents, agent)
		}
		roster.byActor[agent.ActorID] = agent
	}
	if picker == nil {
		sort.SliceStable(roster.agents, func(i, j int) bool { return roster.agents[i].Display < roster.agents[j].Display })
	}
	return roster
}

// inboxActorSet strips actor: prefixes and drops blanks and duplicates,
// keeping first-seen order (page order) so the cap keeps the visible agents.
func inboxActorSet(ids []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, id := range ids {
		id = strings.TrimPrefix(strings.TrimSpace(id), "actor:")
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// inboxPageActors names the agents a set of threads shows: owners and
// explicit recipients.
func inboxPageActors(threads []primitives.InboxThreadState, extra ...string) []string {
	out := append([]string{}, extra...)
	for _, st := range threads {
		out = append(out, st.OwnerAgentActorID, st.RecipientActorID)
	}
	return out
}

func inboxWakeState(s commandcenter.Summary, now time.Time) string {
	if s.RevokedAt != nil || s.ArchivedAt != nil {
		return "offline"
	}
	if s.BridgeOnline || s.WebhookOnline {
		return "online"
	}
	for _, at := range []*string{s.LastSignalAt, s.LastUsedAt} {
		if at == nil {
			continue
		}
		if parsed, err := time.Parse(time.RFC3339Nano, *at); err == nil && now.Sub(parsed) <= inboxAnswerOnlyWindow {
			return "answer_only"
		}
	}
	return "offline"
}

func inboxActiveRun(run *commandcenter.ActiveRun, now time.Time) map[string]any {
	summary := run.Adapter
	if run.Model != nil && *run.Model != "" {
		summary += " · " + *run.Model
	}
	return map[string]any{"id": run.RunID, "started_at": now.Add(-time.Duration(run.DurationSeconds) * time.Second).UTC().Format(time.RFC3339), "summary": strings.TrimSpace(summary)}
}

func (a inboxAgent) recipient() map[string]any {
	var run any
	if a.ActiveRun != nil {
		run = a.ActiveRun
	}
	out := map[string]any{"actor_kind": "agent", "lifecycle": a.Lifecycle, "id": a.ActorID, "display": a.Display, "host": a.Host, "wake_state": a.WakeState, "active_run": run}
	for key, value := range map[string]string{"host_display": a.HostDisplay, "handle": a.Handle, "wake_transport": a.WakeTransport} {
		if value != "" {
			out[key] = value
		}
	}
	if a.LastSignalAt != nil {
		out["last_signal_at"] = *a.LastSignalAt
	}
	return out
}

func (r inboxRoster) recipients() []map[string]any {
	out := make([]map[string]any, 0, len(r.agents))
	for _, a := range r.agents {
		out = append(out, a.recipient())
	}
	return out
}

// waitingActive counts waiting threads whose owner agent has an active run.
func (r inboxRoster) waitingActive(waitingByOwner map[string]int) int {
	n := 0
	for owner, count := range waitingByOwner {
		if a, ok := r.byActor[strings.TrimPrefix(owner, "actor:")]; ok && a.ActiveRun != nil {
			n += count
		}
	}
	return n
}

// loadNames batch-resolves display names for actors outside the roster.
func (r *inboxRoster) loadNames(ctx context.Context, opts handlerOptions, ids []string) {
	var missing []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := r.byActor[id]; ok {
			continue
		}
		if _, ok := r.names[id]; ok {
			continue
		}
		missing = append(missing, id)
	}
	if len(missing) == 0 || opts.actorRegistry == nil {
		return
	}
	names, err := opts.actorRegistry.DisplayNames(ctx, uniqueServerStrings(missing))
	if err != nil {
		return
	}
	for id, name := range names {
		r.names[id] = name
	}
}

func (r inboxRoster) actor(id string) map[string]any {
	id = strings.TrimSpace(id)
	if a, ok := r.byActor[id]; ok {
		return map[string]any{"id": id, "display": a.Display, "kind": "agent", "host": a.Host}
	}
	if id == "" || actors.IsReservedServiceActorID(id) {
		return map[string]any{"id": id, "display": firstNonEmptyString(r.names[id], "system"), "kind": "system", "host": ""}
	}
	return map[string]any{"id": id, "display": firstNonEmptyString(r.names[id], strings.TrimPrefix(id, "actor:")), "kind": "human", "host": ""}
}

func inboxDelivery(st primitives.InboxThreadState, roster inboxRoster) any {
	if st.Mailbox != "waiting" || st.OwnerAgentActorID == "" {
		return nil
	}
	agent, ok := roster.byActor[st.OwnerAgentActorID]
	out := map[string]any{"target_actor_id": st.OwnerAgentActorID, "target_display": st.OwnerAgentActorID, "target_host": "", "started_at": "", "run_id": "", "reason": ""}
	if !ok {
		out["state"] = "queued"
		return out
	}
	out["target_display"], out["target_host"] = agent.Display, agent.Host
	switch {
	case agent.ActiveRun != nil:
		out["state"], out["run_id"], out["started_at"] = "running", agent.ActiveRun["id"], agent.ActiveRun["started_at"]
	case agent.WakeState == "online":
		out["state"] = "delivered"
	case agent.WakeState == "answer_only":
		out["state"], out["reason"] = "queued", "Agent is not wakeable now; it reads the thread on its next run."
	default:
		out["state"], out["reason"] = "offline", "Agent has not been seen for 7 days; reroute to an online agent."
	}
	return out
}

type inboxSummaryContext struct {
	legacyAccess map[string]primitives.AccessRequest
	roster       inboxRoster
	parents      map[string]string
	subjects     map[string]primitives.InboxSubjectCard
	moot         map[string]primitives.PossiblyMoot
	now          time.Time
}

func newInboxSummaryContext(ctx context.Context, opts handlerOptions, store inboxThreadStore, reader string, threads []primitives.InboxThreadState, roster inboxRoster, now time.Time) inboxSummaryContext {
	var parents, refs, people, legacyReviews []string
	for _, st := range threads {
		if st.SpawnedFromThreadID != "" {
			parents = append(parents, st.SpawnedFromThreadID)
		}
		if st.SubjectRef != "" {
			refs = append(refs, st.SubjectRef)
		}
		if st.DecideBy == "" && strings.HasPrefix(st.OpenInboxItemID, "inbox:review:") {
			legacyReviews = append(legacyReviews, st.OpenProposalEventID)
		}
		people = append(people, st.LastActorID, st.ResolvedBy)
		people = append(people, st.Participants...)
	}
	roster.loadNames(ctx, opts, people)
	c := inboxSummaryContext{roster: roster, parents: map[string]string{}, subjects: map[string]primitives.InboxSubjectCard{}, now: now}
	if access, ok := opts.primitiveStore.(*primitives.Store); ok && len(legacyReviews) > 0 {
		c.legacyAccess, _ = access.AccessRequestsForEvents(ctx, legacyReviews)
	}
	if m, err := store.InboxThreadSubjects(ctx, reader, parents); err == nil {
		c.parents = m
	}
	if m, err := store.InboxCardSubjects(ctx, refs); err == nil {
		c.subjects = m
	}
	c.moot = inboxThreadDecisionMoot(ctx, opts, threads)
	return c
}

func (c inboxSummaryContext) summary(st primitives.InboxThreadState) map[string]any {
	var owner, subjectItem, spawned any
	if st.OwnerAgentActorID != "" {
		if a, ok := c.roster.byActor[st.OwnerAgentActorID]; ok {
			owner = a.recipient()
		} else {
			actorKind, lifecycle := "agent", "unknown"
			if id, ok := c.roster.identities[st.OwnerAgentActorID]; ok {
				actorKind, lifecycle = id.Kind, id.Lifecycle
			}
			if actors.IsReservedServiceActorID(st.OwnerAgentActorID) {
				actorKind, lifecycle = "system", "active"
			}
			owner = map[string]any{"actor_kind": actorKind, "lifecycle": lifecycle, "id": st.OwnerAgentActorID, "display": c.roster.actor(st.OwnerAgentActorID)["display"], "host": "", "wake_state": "offline", "active_run": nil}
		}
	}
	if st.SubjectRef != "" {
		if card, ok := c.subjects[st.SubjectRef]; ok {
			subjectItem = map[string]any{"ref": card.Ref, "title": card.Title, "state": card.State, "owner": card.Owner}
		} else {
			subjectItem = map[string]any{"ref": st.SubjectRef, "title": st.SubjectRef, "state": "", "owner": ""}
		}
	}
	if st.SpawnedFromThreadID != "" {
		if subject, ok := c.parents[st.SpawnedFromThreadID]; ok {
			spawned = map[string]any{"thread_id": st.SpawnedFromThreadID, "ref": "thread:" + st.SpawnedFromThreadID, "subject": subject}
		}
	}
	if req, ok := c.legacyAccess["event:"+st.OpenProposalEventID]; ok {
		st.DecideBy = req.ExpiresAt
	}
	overdue := 0
	if st.OpenProposalEventID != "" && st.DecideBy != "" {
		if at, err := time.Parse(time.RFC3339Nano, st.DecideBy); err == nil && c.now.After(at) {
			overdue = int(c.now.Sub(at).Seconds())
		}
	}
	out := map[string]any{
		"thread_id": st.ThreadID, "ref": "thread:" + st.ThreadID, "subject": st.Subject, "subject_ref": st.SubjectRef,
		"mailbox": st.Mailbox, "turn": st.Turn, "unread": st.Unread, "turn_count": st.TurnCount, "owner_agent": owner,
		"last_actor": c.roster.actor(st.LastActorID), "last_activity_at": st.LastActivityAt, "last_preview": st.LastPreview,
		"priority": st.Priority, "decide_by": st.DecideBy, "overdue_for_seconds": overdue, "snoozed_until": st.SnoozedUntil,
		"has_open_proposal": st.OpenProposalEventID != "", "open_inbox_item_id": st.OpenInboxItemID, "stakes": nil,
		"blocks_count": st.BlocksCount, "subject_item": subjectItem, "spawned_from": spawned, "delivery": inboxDelivery(st, c.roster),
	}
	// Present only when an open proposal is overtaken by a decision made
	// elsewhere (subject_decided or linked_ruling); evidence, never a close.
	if moot, ok := c.moot[st.ThreadID]; ok && moot.Flagged {
		out["possibly_moot"] = moot
	}
	return out
}

// inboxTimelineEntries turns timeline rows into typed entries. Proposal status
// and superseded_by come from the resolution rows already joined on the page.
func inboxTimelineEntries(rows []primitives.InboxEntryRow, roster inboxRoster, cards map[string]primitives.InboxSubjectCard) []map[string]any {
	withdrawReason := map[string]string{}
	for _, row := range rows {
		if row.Type == humanAttentionWithdrawnEventType {
			withdrawReason[row.EventID] = anyString(row.Payload["reason"])
		}
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		p := row.Payload
		base := map[string]any{"id": row.EventID, "kind": row.Kind, "created_at": row.TS, "actor": roster.actor(row.ActorID)}
		switch row.Kind {
		case "proposal":
			status, superseded := "open", ""
			switch row.ResolutionType {
			case "answered":
				status = "answered"
			case "withdrawn":
				status = "withdrawn"
				if reason := withdrawReason[row.ResolutionEvent]; strings.HasPrefix(reason, "Superseded by event:") {
					status, superseded = "superseded", strings.TrimPrefix(reason, "Superseded by event:")
				}
			}
			for _, key := range []string{"impact", "recommendation", "recommendation_why", "details", "if_no_answer", "decide_by"} {
				base[key] = ""
			}
			base["stakes"] = nil
			base["alternatives"] = []any{}
			askpresentation.ProjectAskPresentation(base, p, row.Refs, askpresentation.IsWatcher(row.ActorID, p), row.AccessExpiresAt != "")
			if row.AccessExpiresAt != "" {
				base["decide_by"] = row.AccessExpiresAt
			}
			if status == "withdrawn" {
				base["meta"] = map[string]any{"reason": withdrawReason[row.ResolutionEvent]}
			}
			blocks := []map[string]any{}
			for _, ref := range stringSliceAny(p["blocks"]) {
				b := map[string]any{"ref": ref}
				if c, ok := cards[ref]; ok {
					b["title"] = c.Title
				}
				blocks = append(blocks, b)
			}
			base["blocks"], base["blocks_count"] = blocks, len(blocks)
			revision := p["presentation_revision"]
			if revision == nil {
				revision = 0
			}
			for k, v := range map[string]any{
				"inbox_item_id": row.InboxItemID, "revision": revision, "superseded_by": superseded, "title": anyString(p["title"]),
				"status": status,
			} {
				base[k] = v
			}
		case "decision":
			base["proposal_event_id"], base["chosen_text"], base["outcome"] = row.RequestEventID, anyString(p["response_text"]), anyString(p["outcome"])
			base["ruling_ref"], base["can_promote_ruling"] = anyString(p["basis"]), anyString(p["basis"]) == ""
		case "message":
			base["body"] = firstNonEmptyString(p["body"], p["text"])
			base["to_actor_id"], base["settled"] = anyString(p["to_actor_id"]), p["settled"] == true
			base["links"], base["evidence"] = inboxList(p["links"]), inboxList(p["evidence"])
		default:
			subtype, text := inboxSystemText(row, roster)
			base["subtype"], base["text"], base["meta"] = subtype, text, p
		}
		out = append(out, base)
	}
	return out
}

func inboxList(v any) []any {
	if list, ok := v.([]any); ok {
		return list
	}
	return []any{}
}

func inboxSystemText(row primitives.InboxEntryRow, roster inboxRoster) (string, string) {
	who := anyString(roster.actor(row.ActorID)["display"])
	p := row.Payload
	switch row.Type {
	case "inbox_thread_resolved":
		return "resolved", who + " resolved the thread"
	case "inbox_thread_reopened":
		return "reopened", who + " reopened the thread"
	case "inbox_thread_snoozed":
		if until := anyString(p["until"]); until != "" {
			return "snoozed", who + " snoozed the thread until " + until
		}
		return "snoozed", who + " unsnoozed the thread"
	case "inbox_thread_rerouted":
		return "rerouted", who + " handed the thread to " + anyString(roster.actor(anyString(p["to_actor_id"]))["display"])
	case "inbox_thread_forked":
		return "forked", who + " forked \"" + anyString(p["child_subject"]) + "\""
	}
	if reason := anyString(p["reason"]); strings.HasPrefix(reason, "Superseded by event:") {
		return "superseded", "The proposal was superseded by a revised one"
	}
	if reason := anyString(p["reason"]); reason != "" {
		return "withdrawn", who + " withdrew the proposal: " + reason
	}
	return "withdrawn", who + " withdrew the proposal"
}
