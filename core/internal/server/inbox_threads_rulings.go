// Proposed operating rulings in the threaded Inbox. A row of standing_rulings
// with status 'proposed' is projected as a virtual thread "ruling:<id>": it
// is listed in a human's inbox mailbox, opens as a thread whose single
// proposal offers Confirm or Withdraw, and is decided through the same
// /inbox/threads/{id}/decide route. The ruling row stays the only record;
// no inbox_thread_state row is written. Per list request: one bounded seek of
// at most InboxThreadCountCap proposals (with their visibility check).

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
	out := sc.summary(st)
	out["ref"] = st.ThreadID
	out["subject_item"] = map[string]any{"ref": st.ThreadID, "title": inboxRulingTitle(r), "state": r.Status, "owner": ""}
	if r.Status == "proposed" {
		out["open_proposal"] = map[string]any{
			"inbox_item_id": st.ThreadID, "kind": "ruling_proposal", "title": inboxRulingTitle(r), "execution_mode": "core_action",
			"proposals": []string{"Confirm ruling", "Withdraw proposal"},
		}
	}
	return out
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
	count   int
}

// mergeInboxRulings merges visible proposals into one inbox-mailbox page.
// Rulings carry no deadline or priority, so they sort in the final
// (unprioritized) segment by rtrim(last_activity_at,'Z') DESC, thread_id ASC,
// exactly as that segment's rows do, and share its cursor. dbThreads is the first
// `limit` rows after the cursor and dbNext says whether more exist, so the
// first `limit` of the merged sequence is exact.
func mergeInboxRulings(f primitives.InboxThreadListFilter, all []primitives.OperatingRuling, dbThreads []primitives.InboxThreadState, dbNext string, limit int) (inboxRulingPage, error) {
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
		activity, cursorAt := inboxActivityAt(st.LastActivityAt), inboxActivityAt(pos.LastActivityAt)
		if pos.Set && pos.Final && !(activity < cursorAt || (activity == cursorAt && st.ThreadID > pos.Thread)) {
			continue
		}
		candidates = append(candidates, st)
		page.rulings[st.ThreadID] = r
	}
	if len(candidates) == 0 {
		return page, nil
	}
	sort.SliceStable(candidates, func(i, j int) bool { return inboxFinalBefore(candidates[i], candidates[j]) })
	merged := make([]primitives.InboxThreadState, 0, limit+1)
	i, j := 0, 0
	for len(merged) <= limit && (i < len(dbThreads) || j < len(candidates)) {
		takeDB := j >= len(candidates) || (i < len(dbThreads) && (!primitives.IsFinalInboxSegment(dbThreads[i]) || inboxFinalBefore(dbThreads[i], candidates[j])))
		if takeDB {
			merged, i = append(merged, dbThreads[i]), i+1
		} else {
			merged, j = append(merged, candidates[j]), j+1
		}
	}
	more := dbNext != "" || len(merged) > limit
	if len(merged) > limit {
		merged = merged[:limit]
	}
	page.threads, page.next = merged, ""
	if more && len(merged) > 0 {
		page.next = primitives.EncodeInboxCursorAfter(merged[len(merged)-1])
	}
	return page, nil
}

// inboxActivityAt matches rtrim(created_at,'Z') on the proposal seek and the
// final inbox segment. time.RFC3339Nano omits a zero fraction, so an
// exact-second value would otherwise sort after a later fraction in that second.
func inboxActivityAt(ts string) string { return strings.TrimRight(ts, "Z") }

// inboxFinalBefore orders the final segment: newest first, then thread id.
func inboxFinalBefore(a, b primitives.InboxThreadState) bool {
	left, right := inboxActivityAt(a.LastActivityAt), inboxActivityAt(b.LastActivityAt)
	if left != right {
		return left > right
	}
	return a.ThreadID < b.ThreadID
}

// loadInboxRulingPage adds a human reader's visible proposals to a list page
// and returns their count for counts.inbox.
func loadInboxRulingPage(ctx context.Context, rs inboxRulingStore, f primitives.InboxThreadListFilter, dbThreads []primitives.InboxThreadState, dbNext string, limit int) (inboxRulingPage, error) {
	if mailbox := strings.TrimSpace(f.Mailbox); mailbox != "" && mailbox != "inbox" {
		n, err := rs.CountProposedOperatingRulings(ctx)
		return inboxRulingPage{threads: dbThreads, next: dbNext, count: n}, err
	}
	all, err := rs.ListProposedOperatingRulings(ctx, primitives.InboxThreadCountCap)
	if err != nil {
		return inboxRulingPage{}, err
	}
	return mergeInboxRulings(f, all, dbThreads, dbNext, limit)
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
	now := time.Now().UTC()
	people := append([]string{}, st.Participants...)
	if r.RevokedBy != "" {
		people = append(people, stripActorID(r.RevokedBy))
	}
	roster := loadInboxRoster(ctx, opts, now, people, nil)
	roster.loadNames(ctx, opts, people)
	sc := inboxSummaryContext{roster: roster, parents: map[string]string{}, subjects: map[string]primitives.InboxSubjectCard{}, now: now}
	participants := []map[string]any{}
	for _, p := range st.Participants {
		participants = append(participants, roster.actor(p))
	}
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
		"thread": inboxRulingSummary(sc, r, st), "participants": participants, "summary_text": "", "resolved_at": st.ResolvedAt,
		"resolved_by": resolvedBy, "child_threads": []map[string]any{}, "entries": inboxRulingEntries(r, st, roster),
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
// read is a no-op (a proposal stays unread until decided); decide confirms
// or withdraws; every other action is refused.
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
		writeJSON(w, http.StatusOK, map[string]any{"thread_id": threadID, "unread": req.Unread})
	case "decide":
		handleDecideInboxRuling(w, r, opts, rs, rulingID)
	default:
		writeError(w, http.StatusBadRequest, "invalid_request", "a ruling proposal is decided with Confirm ruling or Withdraw proposal")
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
	var scope string
	var run func(context.Context) (map[string]any, error)
	switch {
	case req.Action == "confirm_ruling" || (req.Action == "" && index == 0):
		scope = "rulings.confirm"
		run = func(ctx context.Context) (map[string]any, error) {
			ruling, err := rs.ConfirmOperatingRuling(ctx, principal.ActorID, rulingID, primitives.OperatingRulingDecision{Principal: *principal}, time.Now())
			if err != nil {
				return nil, err
			}
			return map[string]any{"ruling": ruling.JSON()}, nil
		}
	case req.Action == "withdraw_ruling" || (req.Action == "" && index == 1):
		scope = "rulings.withdraw"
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
	detail, err := loadInboxRulingDetail(r.Context(), opts, rs, principal.ActorID, rulingID)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read ruling thread")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// inboxDBThreads drops ruling threads, which have no inbox_thread_state row
// for the summary context's batched lookups.
func inboxDBThreads(threads []primitives.InboxThreadState, rulings map[string]primitives.OperatingRuling) []primitives.InboxThreadState {
	if len(rulings) == 0 {
		return threads
	}
	out := make([]primitives.InboxThreadState, 0, len(threads))
	for _, st := range threads {
		if _, ok := rulings[st.ThreadID]; !ok {
			out = append(out, st)
		}
	}
	return out
}
