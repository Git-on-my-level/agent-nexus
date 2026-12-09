package primitives

import (
	"agent-nexus-core/internal/askpresentation"
	"context"
	"encoding/json"
	"strings"
	"time"

	"agent-nexus-core/internal/plans"
)

// BriefSectionLimit caps every brief.v1 section.
const BriefSectionLimit = 50

const (
	briefAskCandidates  = 60
	briefDoneLimit      = 10
	briefAnsweredWindow = 7 * 24 * time.Hour
)

// BriefReader is the principal a brief is computed for.
type BriefReader struct {
	ActorID       string
	Kind          string // human | agent | service
	Display       string
	RollupSummary bool // summary compacts initiative and loop rollups
	// Visible applies the PM-private thread rule; nil admits every scoped row.
	Visible func(threadID, privateOwner string) bool
}

func (r BriefReader) human() bool { return r.Kind == "" || r.Kind == "human" }

func stripActor(id string) string { return strings.TrimPrefix(strings.TrimSpace(id), "actor:") }

// Brief computes brief.v1 for one reader over the materialized facts. Every
// statement is an indexed seek with a LIMIT; joins against cards and events
// go through the reader's scoped relations, so withheld rows never appear and
// counts never reveal them. Durations are computed against now.
func (s *Store) Brief(ctx context.Context, reader BriefReader, now time.Time) (map[string]any, error) {
	now = now.UTC()
	b := &briefBuild{s: s, ctx: ctx, reader: reader, now: now, actors: map[string]bool{}}
	decisions, decisionsTruncated, err := b.decisions()
	if err != nil {
		return nil, err
	}
	yourAsks, yourTruncated, err := b.yourAsks()
	if err != nil {
		return nil, err
	}
	answered, answeredTruncated, err := b.answered()
	if err != nil {
		return nil, err
	}
	// Initiatives are explicit top-level work; there are no fold suggestions.
	budget, err := s.InitiativeBudget(ctx)
	if err != nil {
		return nil, err
	}
	suggestions := []map[string]any{}
	initiatives, initiativesTruncated, err := b.initiatives()
	if err != nil {
		return nil, err
	}
	// The section may admit older roots than the recent budget cohort. Its
	// visible open rows are also a proven lower bound; never show less than them.
	visibleOpen := 0
	for _, item := range initiatives {
		if item["state"] != "done" {
			visibleOpen++
		}
	}
	budget["count"] = max(budget["count"].(int), visibleOpen)
	overTarget := initiativeOverTarget(budget)
	changes, err := s.InitiativeChanges(ctx, 50)
	if err != nil {
		return nil, err
	}
	loops, loopsTruncated, err := b.initiativeSection(true)
	if err != nil {
		return nil, err
	}

	digest, err := s.TrackingDigestPreview(ctx, reader.ActorID)
	if err != nil {
		return nil, err
	}
	if err = b.resolveActors(); err != nil {
		return nil, err
	}
	b.fillPrincipals(decisions, "requested_by")
	b.fillPrincipals(yourAsks, "requested_by")
	b.fillRewrites(decisions)
	b.fillRewrites(yourAsks)

	b.fillPrincipals(answered, "answered_by")
	for _, initiative := range append(append([]map[string]any{}, initiatives...), loops...) {
		if p, ok := initiative["promise"].(map[string]any); ok {
			b.fillPrincipals([]map[string]any{p}, "author")
		}
		if n, ok := initiative["note"].(map[string]any); ok {
			b.fillPrincipals([]map[string]any{n}, "author")
		}
	}
	result := map[string]any{
		"schema":             "brief.v1",
		"generated_at":       now.Format(time.RFC3339),
		"principal":          map[string]any{"id": reader.ActorID, "display": firstNonEmptyString(reader.Display, reader.ActorID), "kind": firstNonEmptyString(reader.Kind, "human")},
		"decisions":          nonNilMaps(decisions),
		"initiatives":        nonNilMaps(initiatives),
		"daily_digest":       digest,
		"loops":              nonNilMaps(loops),
		"initiative_budget":  budget,
		"initiative_changes": changes,
		"next_actions":       suggestions,
		"your_asks":          nonNilMaps(yourAsks),
		"answered_for_you":   nonNilMaps(answered),
		"truncated":          map[string]bool{"decisions": decisionsTruncated, "initiatives": initiativesTruncated, "loops": loopsTruncated, "your_asks": yourTruncated, "answered_for_you": answeredTruncated},
	}
	if overTarget != nil {
		result["over_target"] = overTarget
	}
	if err = b.outcomeSections(result); err != nil {
		return nil, err
	}
	if err = b.yourAskFollowups(yourAsks); err != nil {
		return nil, err
	}
	return result, nil
}

func nonNilMaps(v []map[string]any) []map[string]any {
	if v == nil {
		return []map[string]any{}
	}
	return v
}

type briefBuild struct {
	s       *Store
	ctx     context.Context
	reader  BriefReader
	now     time.Time
	actors  map[string]bool
	display map[string]map[string]any
}

// Legacy in-process brief callers use Visible for the PM-private rule. Apply
// the equivalent canonical scope to the new grouping projections only; retain
// their existing explicit callback semantics for note/ask evidence reads.
func (b *briefBuild) groupingContext() context.Context {
	if b.reader.Visible != nil {
		if _, scoped := accessScopeFrom(b.ctx); !scoped {
			return WithAccessScope(b.ctx, AccessScope{ActorID: stripActor(b.reader.ActorID)})
		}
	}
	return b.ctx
}

type briefAskRow struct {
	BriefAsk
	thread, pmOwner, payload, creator, rawRefs string
	answeredAt, responder                      string
	responseText, outcome                      string
}

// briefAnswerableAskJoin is the eligibility inbox respond uses. The inbox
// projection is built per thread and writes no derived_inbox_items row when
// GetThread misses, so respond returns 404. Lifecycle leaves ask, review, and
// escalate items visible, so a present threads row is the shared predicate.
// threads.id is the primary key, so each candidate is one indexed lookup.
const briefAnswerableAskJoin = `JOIN threads brief_ask_thread ON brief_ask_thread.id=e.thread_id`

const briefAskSelect = `SELECT ` + briefAskColumns + `,COALESCE(e.thread_id,''),COALESCE(json_extract(brief_ask_thread.body_json,'$.pm_actor_id'),''),e.payload_json,e.actor_id,e.refs_json,
	COALESCE(a.answered_at,''),a.responder,COALESCE(json_extract(r.payload_json,'$.payload.response_text'),''),COALESCE(json_extract(r.payload_json,'$.payload.outcome'),'')
	FROM brief_asks a CROSS JOIN events e ON e.id=a.ask_id ` + briefAnswerableAskJoin + ` LEFT JOIN events r ON r.id=a.response_event_id AND a.response_event_id<>''`

// pmOwnerSQL keeps a PM-private thread out of a page or a count unless its
// owner is this reader. It is applied before LIMIT so another owner's rows
// cannot fill the window, and so counts cannot disclose those rows. The
// threads lookup is the primary key. A nil Visible admits every scoped row,
// matching the Go filter.
func (b *briefBuild) pmOwnerSQL(threadExpr string) (string, []any) {
	if b.reader.Visible == nil {
		return "1=1", nil
	}
	return `COALESCE((SELECT json_extract(t.body_json,'$.pm_actor_id') FROM threads t WHERE t.id=` + threadExpr + `),'') IN ('', ?)`, []any{stripActor(b.reader.ActorID)}
}

// askThreadOwnerSQL applies the PM-private rule to the thread row
// briefAnswerableAskJoin already required. A missing thread is not public.
func (b *briefBuild) askThreadOwnerSQL() (string, []any) {
	if b.reader.Visible == nil {
		return "1=1", nil
	}
	return `COALESCE(json_extract(brief_ask_thread.body_json,'$.pm_actor_id'),'') IN ('', ?)`, []any{stripActor(b.reader.ActorID)}
}

func (b *briefBuild) queryAsks(where string, args ...any) ([]briefAskRow, error) {
	pred, predArgs := b.askThreadOwnerSQL()
	rows, err := b.s.db.QueryContext(b.ctx, briefAskSelect+` WHERE COALESCE(e.trashed_at,'')='' AND `+pred+` AND `+where, append(predArgs, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []briefAskRow{}
	for rows.Next() {
		var a briefAskRow
		var created, decide, blocks string
		if err = rows.Scan(&a.AskID, &a.InboxItemID, &a.Kind, &a.Requester, &a.Recipient, &a.SubjectRef, &a.Title, &a.Priority, &a.State, &created, &decide, &blocks, &a.BlocksCount,
			&a.thread, &a.pmOwner, &a.payload, &a.creator, &a.rawRefs, &a.answeredAt, &a.responder, &a.responseText, &a.outcome); err != nil {
			return nil, err
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		if at, e := time.Parse(time.RFC3339Nano, decide); e == nil {
			a.DecideBy = &at
		}
		var refs []any
		_ = json.Unmarshal([]byte(blocks), &refs)
		for _, r := range refs {
			if text, ok := r.(string); ok && strings.TrimSpace(text) != "" && len(a.Blocks) < 20 {
				a.Blocks = append(a.Blocks, strings.TrimSpace(text))
			}
		}
		if b.reader.Visible != nil && !b.reader.Visible(a.thread, a.pmOwner) {
			continue
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (b *briefBuild) readerIDs() (string, string) {
	id := stripActor(b.reader.ActorID)
	return id, "actor:" + id
}

// briefDecisionMeta carries per-ask projection data alongside each rendered row.
type briefDecisionMeta struct {
	askID, thread, inboxKind, subject, batchID string
	created                                    time.Time
	question, context                          map[string]any // filed batch fields
}

// renderAsks returns the rendered items and, in the same order, the meta
// collapse uses to address a whole batch with one inbox id.
func (b *briefBuild) renderAsks(rows []briefAskRow, candidatesTruncated, ownAsk bool) ([]map[string]any, []briefDecisionMeta, bool, error) {
	presentationAsks := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		var event map[string]any
		if err := json.Unmarshal([]byte(row.payload), &event); err != nil {
			return nil, nil, false, err
		}
		presentationAsks = append(presentationAsks, map[string]any{"id": row.AskID, "payload": event["payload"]})
	}
	states, err := b.s.AskPresentationStates(b.ctx, presentationAsks)
	if err != nil {
		return nil, nil, false, err
	}
	for i := range rows {
		var event map[string]any
		_ = json.Unmarshal([]byte(rows[i].payload), &event)
		payload := asMapValue(event["payload"])
		ApplyAskPresentationState(payload, states[rows[i].AskID])
		rows[i].Title = anyStringValue(payload["title"])
		encoded, _ := json.Marshal(event)
		rows[i].payload = string(encoded)
	}
	asks := make([]BriefAsk, len(rows))
	index := map[string]briefAskRow{}
	for i, r := range rows {
		asks[i] = r.BriefAsk
		index[r.AskID] = r
	}
	open, err := b.openBlocks(rows)
	if err != nil {
		return nil, nil, false, err
	}
	for i := range asks {
		asks[i].Blocks = open[asks[i].AskID]
		asks[i].BlocksCount = len(asks[i].Blocks)
	}
	sortBriefAsks(asks)
	truncated := candidatesTruncated || len(asks) > BriefSectionLimit
	if len(asks) > BriefSectionLimit {
		asks = asks[:BriefSectionLimit]
	}
	subjects, err := b.cardTitles(collectSubjects(asks))
	if err != nil {
		return nil, nil, false, err
	}
	var reviewAskIDs []string
	for _, a := range asks {
		if a.Kind == "review" {
			reviewAskIDs = append(reviewAskIDs, a.AskID)
		}
	}
	accessRequests, err := b.s.AccessRequestsForEvents(b.ctx, reviewAskIDs)
	if err != nil {
		return nil, nil, false, err
	}
	details, err := b.askDetails(asks)
	if err != nil {
		return nil, nil, false, err
	}
	out := make([]map[string]any, 0, len(asks))
	metas := make([]briefDecisionMeta, 0, len(asks))
	for _, a := range asks {
		r := index[a.AskID]
		var event map[string]any
		_ = json.Unmarshal([]byte(r.payload), &event)
		payload, _ := event["payload"].(map[string]any)
		_, isAccess := accessRequests["event:"+a.AskID]
		kind := briefDecisionKind(a.Kind, isAccess)
		item := map[string]any{
			"ref": a.InboxItemID, "inbox_item_id": a.InboxItemID, "kind": kind, "title": a.Title,
			"requested_by": stripActor(a.Requester), "created_at": a.CreatedAt.UTC().Format(time.RFC3339),
			"age_seconds": int64(b.now.Sub(a.CreatedAt) / time.Second), "decide_by": nil, "overdue_for_seconds": nil,
			"blocks": a.blocksJSON(subjects), "blocks_count": a.BlocksCount,
		}
		var refs []string
		if err := json.Unmarshal([]byte(r.rawRefs), &refs); err != nil {
			return nil, nil, false, err
		}
		askpresentation.ProjectAskPresentation(item, payload, refs, askpresentation.IsWatcher(r.creator, payload), isAccess)
		if isAccess {
			item["decide_by"] = accessRequests["event:"+a.AskID].ExpiresAt
		}
		if rewrite, ok := item["presentation_rewrite"].(map[string]any); ok {
			b.actors[anyStringValue(rewrite["actor_id"])] = true
		}

		if a.AskID != "" {
			item["event_ref"] = "event:" + a.AskID
		}
		b.actors[stripActor(a.Requester)] = true
		if body := strings.TrimSpace(anyStringValue(payload["body"])); body != "" {
			item["body"] = body
		}
		if a.Priority != "" {
			item["priority"] = a.Priority
		}
		details[a.AskID].project(item, payload, ownAsk)
		if choice := askDefault(payload); choice != "" {
			item["default"] = choice
		}
		if a.DecideBy != nil {
			item["decide_by"] = a.DecideBy.UTC().Format(time.RFC3339)
			overdue := int64(0)
			if b.now.After(*a.DecideBy) {
				overdue = int64(b.now.Sub(*a.DecideBy) / time.Second)
			}
			item["overdue_for_seconds"] = overdue
		}
		if a.SubjectRef != "" {
			subject := map[string]any{"ref": a.SubjectRef}
			if title, ok := subjects[a.SubjectRef]; ok {
				subject["title"] = title
				item["subject"] = subject
			} else if !strings.HasPrefix(a.SubjectRef, "card:") {
				item["subject"] = subject
			}
		}
		out = append(out, item)
		metas = append(metas, withBriefDecisionPayload(briefDecisionMeta{
			askID: a.AskID, thread: r.thread, inboxKind: briefInboxKind(a.Kind),
			subject: a.SubjectRef, batchID: strings.TrimSpace(anyStringValue(payload["batch_id"])),
			created: briefEventTime(event, a.CreatedAt),
		}, payload))
	}
	if err := b.annotateDecisionMoot(out, metas); err != nil {
		return nil, nil, false, err
	}
	return out, metas, truncated, nil
}

// briefEventTime is the ask event's ts, which is what the inbox projection
// sorts on when it pins a filed batch's anchor. brief_asks.created_at is the
// same instant when the trigger stored it; the event ts wins when both parse.
func briefEventTime(event map[string]any, fallback time.Time) time.Time {
	if parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(anyStringValue(event["ts"]))); err == nil {
		return parsed
	}
	return fallback
}

func briefInboxKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "ask", "review", "escalate":
		return strings.ToLower(strings.TrimSpace(kind))
	default:
		return ""
	}
}

// collapseBatches groups questions filed together into their shared decision.
// Topic grouping leaves each question's response binding independent.
func (b *briefBuild) collapseBatches(items []map[string]any, metas []briefDecisionMeta) ([]map[string]any, error) {
	if len(metas) < 2 || len(metas) != len(items) {
		return items, nil
	}
	ids := make([]string, len(metas))
	keys := map[string]string{}
	for i, meta := range metas {
		ids[i] = meta.askID
		if meta.batchID != "" {
			keys[meta.askID] = "filed:" + meta.batchID
		}
	}
	if len(keys) == 0 {
		return items, nil
	}
	groups := map[string][]int{}
	for i, id := range ids {
		if key := keys[id]; key != "" {
			groups[key] = append(groups[key], i)
		}
	}
	anchors, mixed, err := b.filedBatchAnchors(groups)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(items))
	for i, id := range ids {
		key := keys[id]
		group := groups[key]
		if key == "" || len(group) < 2 || mixed[key] {
			out = append(out, items[i])
			continue
		}
		if group[0] != i {
			continue
		}
		items[i]["batch"] = briefBatchView(items, metas, key, group)
		if respondID := batchRespondInboxID(key, group, metas, anchors); respondID != "" {
			items[i]["ref"] = respondID
			items[i]["inbox_item_id"] = respondID
		}
		// The collapsed row is the first member. A later member can be the
		// one a decision or ruling overtook; keep that evidence on the decision.
		carryBatchDecisionMoot(items, group)
		out = append(out, items[i])
	}
	return out, nil
}

// batchRespondInboxID uses the same anchor as the inbox projection.
func batchRespondInboxID(key string, group []int, metas []briefDecisionMeta, anchors map[string]briefDecisionMeta) string {
	if strings.HasPrefix(key, "filed:") {
		batchID := strings.TrimPrefix(key, "filed:")
		page := metas[group[0]]
		anchor, ok := anchors[batchID]
		if !ok {
			anchor = page
			for _, mi := range group[1:] {
				if FiledBatchAnchorBefore(metas[mi].created, true, metas[mi].askID, anchor.created, true, anchor.askID) {
					anchor = metas[mi]
				}
			}
		}
		kind := anchor.inboxKind
		if kind == "" {
			kind = page.inboxKind
		}
		// Filed batches share one thread and kind. The page member supplies
		// the thread; the anchor supplies the event id the projection pins.
		if kind == "" || page.thread == "" || anchor.askID == "" || batchID == "" {
			return ""
		}
		return HumanAttentionInboxItemID(kind, page.thread, batchID, anchor.askID)
	}
	return ""
}

func (a BriefAsk) blocksJSON(titles map[string]string) []map[string]any {
	out := make([]map[string]any, 0, len(a.Blocks))
	for _, ref := range a.Blocks {
		item := map[string]any{"ref": ref}
		if title, ok := titles[ref]; ok {
			item["title"] = title
		}
		out = append(out, item)
	}
	return out
}

func collectSubjects(asks []BriefAsk) []string {
	refs := []string{}
	for _, a := range asks {
		if a.SubjectRef != "" {
			refs = append(refs, a.SubjectRef)
		}
		refs = append(refs, a.Blocks...)
	}
	return refs
}

func briefDecisionKind(kind string, isAccessRequest bool) string {
	if isAccessRequest {
		return "access"
	}
	switch kind {
	case "review", "report_review":
		return "review"
	default:
		return "ask"
	}
}

func briefProposals(payload map[string]any) []string {
	out := []string{}
	raw, _ := payload["response_proposals"].([]any)
	for _, p := range raw {
		if text := strings.TrimSpace(anyStringValue(p)); text != "" && len(out) < 6 {
			out = append(out, text)
		}
	}
	return out
}

// openBlocks drops blocks refs that reached a terminal state or that the
// reader cannot see (card refs only resolve through the scoped cards
// relation). Non-card refs pass through: they are already in the ask the
// reader can read.
func (b *briefBuild) openBlocks(rows []briefAskRow) (map[string][]string, error) {
	cardRefs := []string{}
	for _, r := range rows {
		for _, ref := range r.Blocks {
			if strings.HasPrefix(ref, "card:") {
				cardRefs = append(cardRefs, ref)
			}
		}
	}
	state, err := b.cardStates(cardRefs)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, r := range rows {
		kept := []string{}
		for _, ref := range r.Blocks {
			if strings.HasPrefix(ref, "card:") {
				phase, ok := state[ref]
				if !ok || plans.Status(phase) == "done" || phase == "cancelled" {
					continue
				}
			}
			kept = append(kept, ref)
		}
		out[r.AskID] = kept
	}
	return out, nil
}

// cardStates resolves at most 1000 card refs (id or handle) to their phase
// through the scoped cards relation; hidden, archived and trashed cards are
// absent.
func (b *briefBuild) cardStates(refs []string) (map[string]string, error) {
	out := map[string]string{}
	keys := briefCardKeys(refs)
	if len(keys) == 0 {
		return out, nil
	}
	encoded, _ := json.Marshal(keys)
	rows, err := b.s.db.QueryContext(b.ctx, `SELECT c.id,COALESCE(c.handle,''),c.column_key FROM cards c WHERE c.id IN (SELECT value FROM json_each(?)) AND COALESCE(c.archived_at,'')='' AND COALESCE(c.trashed_at,'')=''
		UNION SELECT c.id,COALESCE(c.handle,''),c.column_key FROM cards c INDEXED BY idx_cards_handle_unique WHERE c.handle IS NOT NULL AND trim(c.handle)<>'' AND c.handle IN (SELECT value FROM json_each(?)) AND COALESCE(c.archived_at,'')='' AND COALESCE(c.trashed_at,'')=''`, string(encoded), string(encoded))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, handle, phase string
		if err = rows.Scan(&id, &handle, &phase); err != nil {
			return nil, err
		}
		out["card:"+id] = phase
		if handle != "" {
			out["card:"+handle] = phase
		}
	}
	return out, rows.Err()
}

func briefCardKeys(refs []string) []string {
	seen := map[string]bool{}
	keys := []string{}
	for _, ref := range refs {
		if key := strings.TrimPrefix(ref, "card:"); key != ref && key != "" && !seen[key] && len(keys) < 1000 {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	return keys
}

// cardTitles resolves visible card titles for at most 1000 refs.
func (b *briefBuild) cardTitles(refs []string) (map[string]string, error) {
	out := map[string]string{}
	keys := briefCardKeys(refs)
	if len(keys) == 0 {
		return out, nil
	}
	encoded, _ := json.Marshal(keys)
	rows, err := b.s.db.QueryContext(b.ctx, `SELECT c.id,COALESCE(c.handle,''),c.title,COALESCE(c.thread_id,''),COALESCE((SELECT json_extract(t.body_json,'$.pm_actor_id') FROM threads t WHERE t.id=c.thread_id),'') FROM cards c WHERE c.id IN (SELECT value FROM json_each(?)) AND COALESCE(c.trashed_at,'')=''
		UNION SELECT c.id,COALESCE(c.handle,''),c.title,COALESCE(c.thread_id,''),COALESCE((SELECT json_extract(t.body_json,'$.pm_actor_id') FROM threads t WHERE t.id=c.thread_id),'') FROM cards c INDEXED BY idx_cards_handle_unique WHERE c.handle IS NOT NULL AND trim(c.handle)<>'' AND c.handle IN (SELECT value FROM json_each(?)) AND COALESCE(c.trashed_at,'')=''`, string(encoded), string(encoded))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, handle, title, thread, owner string
		if err = rows.Scan(&id, &handle, &title, &thread, &owner); err != nil {
			return nil, err
		}
		if b.reader.Visible != nil && !b.reader.Visible(thread, owner) {
			continue
		}
		out["card:"+id] = title
		if handle != "" {
			out["card:"+handle] = title
		}
	}
	return out, rows.Err()
}

func (b *briefBuild) answered() ([]map[string]any, bool, error) {
	id, prefixed := b.readerIDs()
	since := b.now.Add(-briefAnsweredWindow).Format(time.RFC3339)
	rows, err := b.queryAsks(`a.requester IN (?,?) AND a.state='answered' AND a.answered_at>=? ORDER BY a.answered_at DESC,a.ask_id LIMIT ?`, id, prefixed, since, BriefSectionLimit+1)
	if err != nil {
		return nil, false, err
	}
	truncated := len(rows) > BriefSectionLimit
	if truncated {
		rows = rows[:BriefSectionLimit]
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		var event map[string]any
		_ = json.Unmarshal([]byte(r.payload), &event)
		payload, _ := event["payload"].(map[string]any)
		proposals := briefProposals(payload)
		answer := strings.TrimSpace(r.responseText)
		item := map[string]any{
			"ref": r.InboxItemID, "inbox_item_id": r.InboxItemID, "title": r.Title, "answer": answer,
			"answered_at": r.answeredAt, "answered_by": stripActor(r.responder),
			"followed_recommendation": len(proposals) > 0 && answer == proposals[0],
		}
		if at, e := time.Parse(time.RFC3339Nano, r.answeredAt); e == nil {
			item["answered_at"] = at.UTC().Format(time.RFC3339)
		}
		if r.outcome != "" {
			item["outcome"] = r.outcome
		}
		b.actors[stripActor(r.responder)] = true
		out = append(out, item)
	}
	return out, truncated, nil
}
