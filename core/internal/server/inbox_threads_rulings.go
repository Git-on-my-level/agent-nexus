// Proposed operating rulings in the threaded Inbox. A row of standing_rulings
// with status 'proposed' is projected as a virtual thread "ruling:<id>": it
// is listed in a human's inbox mailbox, opens as a thread whose proposal
// offers Confirm or Withdraw, and is decided through the same
// /inbox/threads/{id}/decide route. The ruling row stays the record of the
// proposal; a clarifying conversation lives on a backing thread (see
// inbox_threads_ruling_backing.go). Per list request: one bounded seek of at
// most InboxThreadCountCap proposals (with their visibility check) and one
// batched backing-thread lookup.

package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"agent-nexus-core/internal/primitives"
)

const inboxRulingPrefix = "ruling:"

type inboxRulingStore interface {
	GetOperatingRulingByID(context.Context, string) (primitives.OperatingRuling, error)
	GetWithdrawnOperatingRuling(context.Context, string, string) (primitives.OperatingRuling, error)
	ListProposedOperatingRulings(context.Context, int) ([]primitives.OperatingRuling, error)
	CountProposedOperatingRulings(context.Context) (int, error)
	ConfirmOperatingRuling(context.Context, string, string, primitives.OperatingRulingDecision, time.Time) (primitives.OperatingRuling, error)
	WithdrawOperatingRulings(context.Context, string, bool, []string, time.Time) ([]primitives.OperatingRuling, error)
}

func isInboxRulingThread(threadID string) bool { return strings.HasPrefix(threadID, inboxRulingPrefix) }

// inboxRulingsForReader returns the ruling store when the reader decides
// rulings: a human (or an unauthenticated local reader). Agents never see
// proposals in their own inbox; they cannot confirm them.
func inboxRulingsForReader(r *http.Request, opts handlerOptions) (inboxRulingStore, bool) {
	rs, ok := opts.primitiveStore.(inboxRulingStore)
	if !ok || opts.primitiveStore == nil {
		return nil, false
	}
	if principal, found := cachedAuthenticatedPrincipal(r); found && principal != nil && !isHumanPrincipal(principal) {
		return nil, false
	}
	return rs, true
}

// inboxRulingOptions are the two choices a ruling proposal offers.
func inboxRulingOptions() []map[string]any {
	return []map[string]any{
		{"label": "Confirm ruling", "action": "confirm_ruling", "outcome": "answered", "recommended": true, "consequence": "Activates this standing ruling for agents in this scope."},
		{"label": "Withdraw proposal", "action": "withdraw_ruling", "outcome": "declined", "recommended": false, "consequence": "Dismisses this proposed ruling without activating it."},
	}
}

func inboxRulingTitle(r primitives.OperatingRuling) string {
	if t := strings.TrimSpace(r.Title); t != "" {
		return t
	}
	return "Ruling " + r.RulingID
}

func inboxRulingPreview(r primitives.OperatingRuling) string {
	parts := []string{r.RulingID}
	if where := strings.Trim(r.Scope+" / "+r.Topic, " /"); where != "" {
		parts = append(parts, where)
	}
	if line, _, _ := strings.Cut(strings.TrimSpace(r.Body), "\n"); strings.TrimSpace(line) != "" {
		parts = append(parts, strings.TrimSpace(line))
	}
	return truncateInboxRulingText(strings.Join(parts, " · "), 240)
}

func truncateInboxRulingText(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-1]) + "…"
}

// inboxRulingResolution is who closed a decided ruling and when.
func inboxRulingResolution(r primitives.OperatingRuling) (string, string) {
	if r.Status == "revoked" && r.RevokedAt != "" {
		return stripActorID(r.RevokedBy), r.RevokedAt
	}
	return stripActorID(r.DecidedBy), r.DecidedAt
}

func stripActorID(id string) string { return strings.TrimPrefix(strings.TrimSpace(id), "actor:") }

// inboxRulingState is the thread state a ruling projects to.
func inboxRulingState(r primitives.OperatingRuling) primitives.InboxThreadState {
	id := inboxRulingPrefix + r.RulingID
	creator := stripActorID(r.CreatedBy)
	st := primitives.InboxThreadState{
		ThreadID: id, Mailbox: "inbox", Turn: "human", Subject: inboxRulingTitle(r), SubjectRef: id, OwnerAgentActorID: creator,
		Participants: []string{creator}, Unread: true, TurnCount: 1, OpenProposalEventID: id, OpenInboxItemID: id,
		LastActivityAt: r.CreatedAt, LastActorID: creator, LastPreview: inboxRulingPreview(r), CreatedAt: r.CreatedAt,
	}
	if r.Status != "proposed" {
		by, at := inboxRulingResolution(r)
		st.Mailbox, st.Turn, st.Unread, st.OpenProposalEventID, st.OpenInboxItemID = "done", "none", false, "", ""
		st.ResolvedBy, st.ResolvedAt = by, at
		if at != "" {
			st.LastActivityAt, st.LastActorID = at, by
		}
		if by != "" && by != creator {
			st.Participants = append(st.Participants, by)
		}
	}
	return st
}

// inboxRulingSummary is the InboxThreadSummary for a ruling thread.
func inboxRulingSummary(sc inboxSummaryContext, r primitives.OperatingRuling, st primitives.InboxThreadState) map[string]any {
	return inboxRulingOverlay(sc.summary(st), r)
}

func inboxRulingMatches(r primitives.OperatingRuling, f primitives.InboxThreadListFilter) bool {
	if f.Filter == "blocked" {
		return false
	}
	if ref := strings.TrimSpace(f.SubjectRef); ref != "" && ref != inboxRulingPrefix+r.RulingID && ref != r.Scope {
		return false
	}
	if q := strings.ToLower(strings.TrimSpace(f.Query)); q != "" {
		hay := strings.ToLower(strings.Join([]string{r.RulingID, r.Title, r.Body, r.Topic, r.Scope}, "\n"))
		if !strings.Contains(hay, q) {
			return false
		}
	}
	return true
}

// inboxRulingPage is one inbox list page with ruling threads merged in.
type inboxRulingPage struct {
	threads []primitives.InboxThreadState
	next    string
	rulings map[string]primitives.OperatingRuling
	// backed maps a page row that is a ruling's open backing thread to the
	// ruling it is listed as.
	backed map[string]primitives.OperatingRuling
	count  int
}

// mergeInboxRulings merges visible proposals into one inbox-mailbox page.
// Rulings carry no deadline or priority, so they sort in the final
// (unprioritized) segment by last_activity_at DESC, thread_id ASC, exactly as
// that segment's rows do, and share its cursor. dbThreads is the first
// `limit` rows after the cursor and dbNext says whether more exist, so the
// first `limit` of the merged sequence is exact. extras are backing threads
// the thread query omitted because its subject_ref and preview do not carry
// the ruling scope or body; they are the complete set, sorted the same way.
func mergeInboxRulings(f primitives.InboxThreadListFilter, all []primitives.OperatingRuling, dbThreads []primitives.InboxThreadState, dbNext string, limit int, extras []primitives.InboxThreadState) (inboxRulingPage, error) {
	page := inboxRulingPage{threads: dbThreads, next: dbNext, rulings: map[string]primitives.OperatingRuling{}, count: len(all)}
	pos, err := primitives.DecodeInboxCursorPosition(f.Cursor)
	if err != nil {
		return page, err
	}
	var candidates []primitives.InboxThreadState
	for _, r := range all {
		st := inboxRulingState(r)
		if !inboxRulingMatches(r, f) {
			continue
		}
		if pos.Set && pos.Final && !(st.LastActivityAt < pos.LastActivityAt || (st.LastActivityAt == pos.LastActivityAt && st.ThreadID > pos.Thread)) {
			continue
		}
		candidates = append(candidates, st)
		page.rulings[st.ThreadID] = r
	}
	var side []primitives.InboxThreadState
	for _, st := range extras {
		if inboxRowAfterCursor(f.Mailbox, pos, st) {
			side = append(side, st)
		}
	}
	if len(candidates) == 0 && len(side) == 0 {
		return page, nil
	}
	sort.SliceStable(candidates, func(i, j int) bool { return inboxFinalBefore(candidates[i], candidates[j]) })
	sort.SliceStable(side, func(i, j int) bool { return inboxFinalBefore(side[i], side[j]) })
	merged := make([]primitives.InboxThreadState, 0, limit+1)
	i, j, k := 0, 0, 0
	for len(merged) <= limit && (i < len(dbThreads) || j < len(side) || k < len(candidates)) {
		switch nextInboxMerge(dbThreads, side, candidates, i, j, k) {
		case 0:
			merged, i = append(merged, dbThreads[i]), i+1
		case 1:
			merged, j = append(merged, side[j]), j+1
		default:
			merged, k = append(merged, candidates[k]), k+1
		}
	}
	more := dbNext != "" || len(merged) > limit
	if len(merged) > limit {
		merged = merged[:limit]
	}
	page.threads, page.next = merged, ""
	if more && len(merged) > 0 {
		page.next = primitives.EncodeInboxMailboxCursorAfter(f.Mailbox, merged[len(merged)-1])
	}
	return page, nil
}

// inboxRowAfterCursor reports whether st still belongs after an inbox cursor.
// A cursor in an earlier inbox segment has not reached final-segment rows yet.
func inboxRowAfterCursor(mailbox string, pos primitives.InboxCursorPosition, st primitives.InboxThreadState) bool {
	if !pos.Set {
		return true
	}
	if (strings.TrimSpace(mailbox) == "" || strings.TrimSpace(mailbox) == "inbox") && !pos.Final && primitives.IsFinalInboxSegment(st) {
		return true
	}
	return st.LastActivityAt < pos.LastActivityAt || (st.LastActivityAt == pos.LastActivityAt && st.ThreadID > pos.Thread)
}

// nextInboxMerge returns 0 for the next database row, 1 for an omitted backing
// thread, or 2 for a virtual ruling. Non-final inbox rows sort ahead of the
// final segment; within a segment, newer last_activity_at wins.
func nextInboxMerge(db, side, cand []primitives.InboxThreadState, i, j, k int) int {
	bestKind := -1
	var best primitives.InboxThreadState
	consider := func(kind int, rows []primitives.InboxThreadState, idx int) {
		if idx >= len(rows) {
			return
		}
		st := rows[idx]
		if bestKind < 0 {
			bestKind, best = kind, st
			return
		}
		if !primitives.IsFinalInboxSegment(best) && primitives.IsFinalInboxSegment(st) {
			return
		}
		if primitives.IsFinalInboxSegment(best) && !primitives.IsFinalInboxSegment(st) {
			bestKind, best = kind, st
			return
		}
		if inboxFinalBefore(st, best) {
			bestKind, best = kind, st
		}
	}
	consider(0, db, i)
	consider(1, side, j)
	consider(2, cand, k)
	return bestKind
}

// inboxFinalBefore orders the final segment: newest first, then thread id.
func inboxFinalBefore(a, b primitives.InboxThreadState) bool {
	if a.LastActivityAt != b.LastActivityAt {
		return a.LastActivityAt > b.LastActivityAt
	}
	return a.ThreadID < b.ThreadID
}

// loadInboxRulingPage adds a human reader's visible proposals to a list page
// and returns the count of those it adds to counts.inbox. A proposal with an
// open backing thread is listed once, as that thread's row in its mailbox
// (page.backed), and is already counted there. A scope or text filter the
// thread query cannot see still keeps that row: the thread's subject_ref is
// ruling:<id>, and its searchable text is the title plus latest reply.
func loadInboxRulingPage(ctx context.Context, rs inboxRulingStore, store any, f primitives.InboxThreadListFilter, dbThreads []primitives.InboxThreadState, dbNext string, limit int) (inboxRulingPage, error) {
	all, err := rs.ListProposedOperatingRulings(ctx, primitives.InboxThreadCountCap)
	if err != nil {
		return inboxRulingPage{}, err
	}
	links, err := inboxRulingLinks(ctx, store, f.ReaderActorID, all)
	if err != nil {
		return inboxRulingPage{}, err
	}
	onPage := map[string]struct{}{}
	for _, st := range dbThreads {
		onPage[st.ThreadID] = struct{}{}
	}
	unlinked := make([]primitives.OperatingRuling, 0, len(all))
	backed := map[string]primitives.OperatingRuling{}
	var injected []primitives.InboxThreadState
	for _, r := range all {
		link, ok := links[inboxRulingPrefix+r.RulingID]
		if !ok {
			unlinked = append(unlinked, r)
			continue
		}
		backed[link.ThreadID] = r
		if _, seen := onPage[link.ThreadID]; seen || !backingOmittedByRulingFilters(link, r, f) {
			continue
		}
		injected = append(injected, inboxBackingState(link))
	}
	if mailbox := strings.TrimSpace(f.Mailbox); mailbox != "" && mailbox != "inbox" {
		if len(injected) == 0 {
			return inboxRulingPage{threads: dbThreads, next: dbNext, backed: backed, count: len(unlinked)}, nil
		}
		page, err := mergeInboxRulings(f, nil, dbThreads, dbNext, limit, injected)
		page.backed, page.count = backed, len(unlinked)
		return page, err
	}
	page, err := mergeInboxRulings(f, unlinked, dbThreads, dbNext, limit, injected)
	page.backed = backed
	return page, err
}

// inboxListMailbox is the mailbox a list request reads. Empty means inbox.
func inboxListMailbox(f primitives.InboxThreadListFilter) string {
	if m := strings.TrimSpace(f.Mailbox); m != "" {
		return m
	}
	return "inbox"
}

// backingOmittedByRulingFilters reports that the thread query dropped an open
// conversation the ruling filter still accepts. filter=proposal stays on the
// thread query: a backing thread has no open proposal event.
func backingOmittedByRulingFilters(link primitives.InboxRulingThread, r primitives.OperatingRuling, f primitives.InboxThreadListFilter) bool {
	if link.Mailbox != inboxListMailbox(f) || !inboxRulingMatches(r, f) || !backingPostFilterPasses(link, f.Filter) {
		return false
	}
	ref := strings.TrimSpace(f.SubjectRef)
	q := strings.ToLower(strings.TrimSpace(f.Query))
	if ref == "" && q == "" {
		return false
	}
	subjectExcludes := ref != "" && ref != inboxRulingPrefix+r.RulingID
	queryExcludes := q != "" && !strings.Contains(strings.ToLower(link.Subject), q) && !strings.Contains(strings.ToLower(link.LastPreview), q)
	return subjectExcludes || queryExcludes
}

func backingPostFilterPasses(link primitives.InboxRulingThread, filter string) bool {
	switch filter {
	case "unread":
		return link.Unread
	case "proposal":
		return link.OpenProposalEventID != ""
	case "blocked":
		return false
	default:
		return true
	}
}

func inboxBackingState(link primitives.InboxRulingThread) primitives.InboxThreadState {
	return primitives.InboxThreadState{
		ThreadID: link.ThreadID, Mailbox: link.Mailbox, Turn: link.Turn, Subject: link.Subject, SubjectRef: link.SubjectRef,
		OwnerAgentActorID: link.OwnerAgentActorID, Unread: link.Unread, TurnCount: link.TurnCount, LastActivityAt: link.LastActivityAt,
		LastActorID: link.LastActorID, LastPreview: link.LastPreview, OpenProposalEventID: link.OpenProposalEventID,
		SnoozedUntil: link.SnoozedUntil, Priority: link.Priority, DecideBy: link.DecideBy,
	}
}

// inboxRulingSummaryThreads adds backing rows the thread query omitted so
// their delivery and names are loaded with the rest of the page.
func inboxRulingSummaryThreads(db []primitives.InboxThreadState, page inboxRulingPage) []primitives.InboxThreadState {
	if len(page.backed) == 0 {
		return db
	}
	have := map[string]struct{}{}
	for _, st := range db {
		have[st.ThreadID] = struct{}{}
	}
	extra := []primitives.InboxThreadState{}
	for _, st := range page.threads {
		if _, ok := page.backed[st.ThreadID]; !ok {
			continue
		}
		if _, ok := have[st.ThreadID]; ok {
			continue
		}
		extra = append(extra, st)
		have[st.ThreadID] = struct{}{}
	}
	if len(extra) == 0 {
		return db
	}
	return append(append([]primitives.InboxThreadState{}, db...), extra...)
}

// findInboxRuling reads a ruling the reader can see, or the archived copy of
// a proposal the reader withdrew.
func findInboxRuling(ctx context.Context, rs inboxRulingStore, reader, rulingID string) (primitives.OperatingRuling, error) {
	if !primitives.ValidOperatingRulingID(rulingID) {
		return primitives.OperatingRuling{}, primitives.ErrNotFound
	}
	r, err := rs.GetOperatingRulingByID(ctx, rulingID)
	if errors.Is(err, primitives.ErrNotFound) && reader != "" {
		return rs.GetWithdrawnOperatingRuling(ctx, rulingID, reader)
	}
	return r, err
}

// inboxRulingSituation presents the ruling as markdown.
func inboxRulingSituation(r primitives.OperatingRuling) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**%s**", r.RulingID)
	if r.Scope != "" {
		fmt.Fprintf(&b, " · scope `%s`", r.Scope)
	}
	if r.Topic != "" {
		fmt.Fprintf(&b, " · topic `%s`", r.Topic)
	}
	if body := strings.TrimSpace(r.Body); body != "" {
		b.WriteString("\n\n" + body)
	}
	if len(r.Relations) > 0 {
		rels := make([]string, 0, len(r.Relations))
		for _, rel := range r.Relations {
			if rel.RulingID != "" {
				rels = append(rels, rel.Kind+" "+rel.RulingID)
			} else {
				rels = append(rels, rel.Kind)
			}
		}
		b.WriteString("\n\n**Relations:** " + strings.Join(rels, ", "))
	}
	if m := r.Matcher; m != nil {
		desc := fmt.Sprintf("%d predicate(s)", len(m.Predicates))
		if m.Regex != "" {
			desc += ", regex on " + firstNonEmptyString(m.RegexField, "text")
		}
		if m.Effect != "" {
			desc += ", effect " + m.Effect
		}
		if m.Mode != "" {
			desc += ", mode " + m.Mode
		}
		b.WriteString("\n\n**Applies to asks matching:** " + desc)
	}
	return b.String()
}

// inboxRulingEntries is the timeline: the proposal, then how it was closed.
func inboxRulingEntries(r primitives.OperatingRuling, st primitives.InboxThreadState, roster inboxRoster) []map[string]any {
	id := st.ThreadID
	status := "answered"
	switch r.Status {
	case "proposed":
		status = "open"
	case "withdrawn":
		status = "withdrawn"
	}
	options := inboxRulingOptions()
	proposal := map[string]any{
		"id": id, "inbox_item_id": id, "kind": "proposal", "proposal_kind": "ruling_proposal", "status": status, "revision": 0,
		"superseded_by": "", "execution_mode": "core_action", "created_at": r.CreatedAt, "actor": roster.actor(stripActorID(r.CreatedBy)),
		"title": inboxRulingTitle(r), "situation": inboxRulingSituation(r), "body": r.Body, "details": "", "impact": "",
		"recommendation_why": "", "if_no_answer": "", "decide_by": "", "stakes": nil, "alternatives": []any{},
		"options": options, "proposals": []string{"Confirm ruling", "Withdraw proposal"}, "blocks": []map[string]any{}, "blocks_count": 0,
		"refs": []string{id}, "links": []map[string]any{}, "review_links": []map[string]any{}, "subject_ref": id,
	}
	if status == "withdrawn" {
		proposal["meta"] = map[string]any{"reason": "Withdrawn from the Inbox"}
	}
	entries := []map[string]any{proposal}
	if r.Status == "proposed" {
		return entries
	}
	decision := func(chosen, outcome, by, at string) map[string]any {
		return map[string]any{
			"id": id + ":decision", "kind": "decision", "created_at": at, "actor": roster.actor(by), "proposal_event_id": id,
			"chosen_text": chosen, "outcome": outcome, "ruling_ref": "", "can_promote_ruling": false,
		}
	}
	system := func(subtype, text, by, at string) map[string]any {
		return map[string]any{"id": id + ":" + subtype, "kind": "system", "created_at": at, "actor": roster.actor(by), "subtype": subtype, "text": text, "meta": map[string]any{}}
	}
	decidedBy := stripActorID(r.DecidedBy)
	switch r.Status {
	case "withdrawn":
		entries = append(entries, decision("Withdraw proposal", "declined", decidedBy, r.DecidedAt))
	case "superseded":
		text := "The proposal was superseded"
		if r.SupersededBy != "" {
			text += " by ruling:" + r.SupersededBy
		}
		entries = append(entries, system("superseded", text, decidedBy, r.DecidedAt))
	default:
		if r.DecidedAt != "" {
			entries = append(entries, decision("Confirm ruling", "answered", decidedBy, r.DecidedAt))
		}
		if r.Status == "revoked" {
			by := stripActorID(r.RevokedBy)
			entries = append(entries, system("withdrawn", anyString(roster.actor(by)["display"])+" revoked the ruling", by, r.RevokedAt))
		}
	}
	return entries
}

// loadInboxRulingDetail builds InboxThreadDetail for a ruling in any status.
func loadInboxRulingDetail(ctx context.Context, opts handlerOptions, rs inboxRulingStore, reader, rulingID string) (map[string]any, error) {
	r, err := findInboxRuling(ctx, rs, reader, rulingID)
	if err != nil {
		return nil, err
	}
	st := inboxRulingState(r)
	conversation, err := loadInboxRulingConversation(ctx, opts, reader, rulingID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	people := append([]string{}, st.Participants...)
	if r.RevokedBy != "" {
		people = append(people, stripActorID(r.RevokedBy))
	}
	people = append(people, conversation.actors...)
	roster := loadInboxRoster(ctx, opts, now, people, nil)
	roster.loadNames(ctx, opts, people)
	sc := inboxSummaryContext{roster: roster, parents: map[string]string{}, subjects: map[string]primitives.InboxSubjectCard{}, now: now}
	summary := inboxRulingSummary(sc, r, st)
	ids := append([]string{}, st.Participants...)
	if b := conversation.state; b != nil {
		ids = append(ids, b.Participants...)
		if store, ok := opts.primitiveStore.(inboxThreadStore); ok && r.Status == "proposed" && b.Mailbox != "done" {
			summary = inboxRulingBackedSummary(newInboxSummaryContext(ctx, opts, store, reader, []primitives.InboxThreadState{*b}, roster, now), r, *b)
		}
	}
	participants := []map[string]any{}
	for _, p := range uniqueServerStrings(ids) {
		participants = append(participants, roster.actor(p))
	}
	entries := inboxRulingEntries(r, st, roster)
	entries = append(append(entries[:1:1], conversation.entries(roster)...), entries[1:]...)
	var resolvedBy any
	if st.ResolvedBy != "" {
		resolvedBy = roster.actor(st.ResolvedBy)
	}
	subject := map[string]any{
		"ref": st.ThreadID, "title": inboxRulingTitle(r), "state": r.Status, "owner": anyString(roster.actor(st.OwnerAgentActorID)["display"]),
		"promise": "", "progress": nil, "evidence": []string{}, "sibling_threads": []map[string]any{}, "standing_rulings": []map[string]any{},
		"ruling_proposal": r.JSON(),
	}
	return map[string]any{
		"thread": summary, "participants": participants, "summary_text": "", "resolved_at": st.ResolvedAt,
		"resolved_by": resolvedBy, "child_threads": []map[string]any{}, "entries": entries,
		"context": subject, "agents": roster.recipients(),
	}, nil
}

func handleGetInboxRulingThread(w http.ResponseWriter, r *http.Request, opts handlerOptions, threadID string) {
	rs, ok := opts.primitiveStore.(inboxRulingStore)
	if !ok || opts.primitiveStore == nil {
		writeError(w, http.StatusNotFound, "not_found", "inbox thread not found")
		return
	}
	detail, err := loadInboxRulingDetail(r.Context(), opts, rs, inboxReader(r), strings.TrimPrefix(threadID, inboxRulingPrefix))
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read ruling thread")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// handleInboxRulingAction serves POST /inbox/threads/ruling:{id}/{action}.
// read marks the ruling's conversation (a proposal without one stays unread
// until decided); reply asks a clarifying question; snooze hides an open
// conversation; decide confirms or withdraws; every other action is refused.
func handleInboxRulingAction(w http.ResponseWriter, r *http.Request, opts handlerOptions, threadID, action string) {
	rs, ok := opts.primitiveStore.(inboxRulingStore)
	if !ok || opts.primitiveStore == nil {
		writeError(w, http.StatusNotFound, "not_found", "inbox thread not found")
		return
	}
	rulingID := strings.TrimPrefix(threadID, inboxRulingPrefix)
	switch action {
	case "read":
		var req inboxTransitionRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		if _, err := findInboxRuling(r.Context(), rs, inboxReader(r), rulingID); err != nil {
			writeInboxThreadError(w, r, err, "failed to read ruling thread")
			return
		}
		if err := markInboxRulingRead(r.Context(), opts, inboxReader(r), rulingID, req.Unread); err != nil {
			writeInboxThreadError(w, r, err, "failed to mark ruling thread")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"thread_id": threadID, "unread": req.Unread})
	case "reply":
		handleReplyInboxRuling(w, r, opts, rs, rulingID)
	case "snooze":
		handleSnoozeInboxRuling(w, r, opts, rs, rulingID)
	case "decide":
		handleDecideInboxRuling(w, r, opts, rs, rulingID)
	default:
		writeError(w, http.StatusBadRequest, "invalid_request", "a ruling proposal is discussed with a reply and decided with Confirm ruling or Withdraw proposal")
	}
}

func handleDecideInboxRuling(w http.ResponseWriter, r *http.Request, opts handlerOptions, rs inboxRulingStore, rulingID string) {
	principal, ok := requireHumanPrincipal(w, r, opts)
	if !ok {
		return
	}
	var req inboxDecideRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	key := strings.TrimSpace(req.RequestKey)
	if key == "" || len(key) > 128 {
		writeError(w, http.StatusBadRequest, "invalid_request", "request_key is required and must be at most 128 characters")
		return
	}
	if _, err := findInboxRuling(r.Context(), rs, principal.ActorID, rulingID); err != nil {
		writeInboxThreadError(w, r, err, "failed to read ruling thread")
		return
	}
	index := -1
	if req.ProposalIndex != nil {
		index = *req.ProposalIndex
	}
	var scope, reason string
	var run func(context.Context) (map[string]any, error)
	switch {
	case req.Action == "confirm_ruling" || (req.Action == "" && index == 0):
		scope, reason = "rulings.confirm", "Ruling confirmed"
		run = func(ctx context.Context) (map[string]any, error) {
			ruling, err := rs.ConfirmOperatingRuling(ctx, principal.ActorID, rulingID, primitives.OperatingRulingDecision{Principal: *principal}, time.Now())
			if err != nil {
				return nil, err
			}
			return map[string]any{"ruling": ruling.JSON()}, nil
		}
	case req.Action == "withdraw_ruling" || (req.Action == "" && index == 1):
		scope, reason = "rulings.withdraw", "Ruling proposal withdrawn"
		run = func(ctx context.Context) (map[string]any, error) {
			if _, err := rs.WithdrawOperatingRulings(ctx, principal.ActorID, true, []string{rulingID}, time.Now()); err != nil {
				return nil, err
			}
			return map[string]any{"withdrawn": []string{rulingID}}, nil
		}
	default:
		writeError(w, http.StatusBadRequest, "invalid_request", "action must be confirm_ruling or withdraw_ruling")
		return
	}
	fingerprint := map[string]any{"ruling_id": rulingID, "via": "inbox", "scope": scope}
	if _, _, err := executeAtomicMutation(r.Context(), opts.primitiveStore, scope, principal.ActorID, key, fingerprint, http.StatusOK, run); err != nil {
		writeOperatingRulingResult(w, r, 0, nil, err)
		return
	}
	if !resolveInboxRulingBacking(w, r, opts, rulingID, reason) {
		return
	}
	detail, err := loadInboxRulingDetail(r.Context(), opts, rs, principal.ActorID, rulingID)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read ruling thread")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}
