package primitives

import (
	"encoding/json"
	"strings"
	"time"

	"agent-nexus-core/internal/plans"
)

type briefCardRow struct {
	briefInitiativeRow
	handle, title, phase, storedPhase, thread, owner, plan, assignee string
	outcome                                                          string
	progressDone, progressTotal                                      int
	loopAnnotated                                                    int
	loopLastRunAt                                                    string
}

func (b *briefBuild) queryInitiatives(loops bool, where string, args ...any) ([]briefCardRow, error) {
	ownerExpr := "''"
	if b.reader.Visible != nil {
		ownerExpr = `COALESCE((SELECT json_extract(t.body_json,'$.pm_actor_id') FROM threads t WHERE t.id=c.thread_id),'')`
	}
	boardFilter := "1=1"
	groupFilter := workIsInitiativeSQL("c") + " AND bi.loop_annotated=0 AND (bi.loop_last_run_at IS NULL OR bi.loop_last_run_at<'" + loopTS(b.now.Add(-loopWindow)) + "')"
	prefixArgs := []any{}
	source := ""
	if loops {
		boardFilter = "1=1"
		groupFilter = "(bi.loop_annotated=1 OR bi.loop_last_run_at>='" + loopTS(b.now.Add(-loopWindow)) + "')"
	}
	// Admit through the existing promise/evidence ordering index before the
	// reader-relative parent filter. A workspace full of grouped children must
	// not force an unbounded scan to fill a brief section. /work remains paged.
	admission := strings.TrimSuffix(where, " LIMIT ?")
	if loops {
		// Seek loop candidates before applying the promise category; ordinary
		// initiatives must add no scan work to the separate loop section.
		cutoff := loopTS(b.now.Add(-loopWindow))
		source = `(SELECT card_id FROM (SELECT card_id FROM work_grouping_brief_positions WHERE loop_annotated=1 ORDER BY loop_annotated_at DESC,card_id LIMIT 200)
		 UNION SELECT card_id FROM (SELECT card_id FROM work_grouping_brief_positions WHERE loop_last_run_at>='` + cutoff + `' ORDER BY loop_last_run_at DESC,card_id LIMIT 200)) loop_candidates
		 CROSS JOIN brief_initiatives bi ON bi.card_id=loop_candidates.card_id`
	}

	if source == "" {
		source, prefixArgs = b.initiativeSource(where, admission)
	}
	loopColumns := "bi.loop_annotated,COALESCE(bi.loop_last_run_at,'')"
	selectSQL := `SELECT bi.card_id,bi.open,COALESCE(bi.promise_at,''),bi.promise_what,bi.promise_source,bi.promise_source_ref,bi.promise_author,bi.promise_moves,COALESCE(bi.last_evidence_at,''),
	COALESCE(c.handle,''),c.title,` + workEffectivePhaseSQL("c") + `,c.column_key,COALESCE(c.thread_id,''),` + ownerExpr + `,COALESCE(p.body_json,''),bi.progress_done,bi.progress_total,COALESCE(c.assignee,''),` + loopColumns + `,substr(COALESCE(NULLIF(trim(json_extract(m.metadata_json,'$.goal.label')),''),NULLIF(trim(json_extract(m.metadata_json,'$.goal.metric')),''),c.summary,''),1,281)
 FROM ` + source + ` CROSS JOIN cards c ON c.id=bi.card_id LEFT JOIN card_plans p ON p.card_id=c.id LEFT JOIN work_metadata m ON m.card_id=c.id
	WHERE COALESCE(c.archived_at,'')='' AND COALESCE(c.trashed_at,'')='' AND ` + boardFilter + ` AND ` + groupFilter + ` AND `
	pred, predArgs := b.pmOwnerSQL("c.thread_id")
	queryArgs := append(prefixArgs, predArgs...)
	queryArgs = append(queryArgs, args...)
	rows, err := b.s.db.QueryContext(b.groupingContext(), selectSQL+pred+` AND `+where, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []briefCardRow{}
	for rows.Next() {
		var r briefCardRow
		if err = rows.Scan(&r.cardID, &r.open, &r.promiseAt, &r.what, &r.source, &r.sourceRef, &r.author, &r.moves, &r.lastEvidence, &r.handle, &r.title, &r.phase, &r.storedPhase, &r.thread, &r.owner, &r.plan, &r.progressDone, &r.progressTotal, &r.assignee, &r.loopAnnotated, &r.loopLastRunAt, &r.outcome); err != nil {
			return nil, err
		}
		if b.reader.Visible != nil && !b.reader.Visible(r.thread, r.owner) {
			continue
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// initiatives: promised (past first, then soonest), then no_promise (oldest
// evidence first), then recently done; at most BriefSectionLimit in all.
func (b *briefBuild) initiatives() ([]map[string]any, bool, error) { return b.initiativeSection(false) }
func (b *briefBuild) initiativeSection(loopsOnly bool) ([]map[string]any, bool, error) {
	rows, truncated, err := b.initiativeCandidates(loopsOnly)
	if err != nil {
		return nil, false, err
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.cardID)
	}
	counts, err := b.initiativeAskCounts(rows)
	if err != nil {
		return nil, false, err
	}
	notes, noteText, err := b.latestNotes(ids)
	if err != nil {
		return nil, false, err
	}
	moot, err := b.possiblyMoot(rows, noteText)
	if err != nil {
		return nil, false, err
	}
	participantIDs := ids
	assigned := map[string]bool{}
	if !b.reader.human() && stripActor(b.reader.ActorID) != "" {
		participantIDs = []string{}
		for _, r := range rows {
			if stripActor(r.assignee) == stripActor(b.reader.ActorID) {
				assigned[r.cardID] = true
			} else {
				participantIDs = append(participantIDs, r.cardID)
			}
		}
	}
	agentCards, err := b.participatingInitiativeCards(participantIDs)
	if err != nil {
		return nil, false, err
	}
	for id := range assigned {
		agentCards[id] = true
	}
	readerID, _ := b.readerIDs()
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		ref := "card:" + firstNonEmptyString(r.handle, r.cardID)
		state := r.fold().At(b.now)
		item := map[string]any{
			"id": r.cardID, "ref": ref, "title": r.title, "owner": nil, "state": state.State, "placement": briefPlacement(r.phase),
			"promise": nil, "past_promise_for_seconds": nil, "promise_moves": state.Moves, "last_evidence_at": nil,
			"progress": briefProgress(r.progressDone, r.progressTotal), "blocked_count": counts[r.cardID].blocked, "waiting_on_you_count": counts[r.cardID].waiting,
			"outcome": briefOutcome(r.outcome), "proposed": briefPlacement(r.phase) == "backlog", "stored_placement": briefStoredPlacement(r.phase, r.storedPhase),
			"note": nil, "possibly_moot": possiblyMootJSON(moot[r.cardID]),
		}
		if refs := boardCardAssigneeRefs(r.assignee); len(refs) > 0 {
			item["owner"] = refs[0]
		}
		if state.Promise != nil {
			p := map[string]any{"at": state.Promise.At.UTC().Format(time.RFC3339Nano), "what": state.Promise.What, "source": state.Promise.Source}
			if state.Promise.SourceRef != "" {
				p["source_ref"] = state.Promise.SourceRef
			}
			if state.Promise.Author != "" {
				p["author"] = stripActor(state.Promise.Author)
				b.actors[stripActor(state.Promise.Author)] = true
			}
			item["promise"] = p
		}
		if !b.reader.human() && readerID != "" {
			if agentCards[r.cardID] || (state.Promise != nil && stripActor(state.Promise.Author) == readerID) {
				item["yours"] = true
			}
		}
		if state.PastPromiseFor != nil {
			item["past_promise_for_seconds"] = int64(*state.PastPromiseFor / time.Second)
		}
		if !state.LastEvidenceAt.IsZero() {
			item["last_evidence_at"] = state.LastEvidenceAt.UTC().Format(time.RFC3339)
		}
		if n, ok := notes[r.cardID]; ok {
			item["note"] = n
			b.actors[anyStringValue(n["author"])] = true
		}
		out = append(out, item)
	}
	loopIDs := make([]string, 0, len(rows))
	loopCutoff := loopTS(b.now.Add(-loopWindow))
	for _, r := range rows {
		if r.loopAnnotated != 0 || r.loopLastRunAt >= loopCutoff {
			loopIDs = append(loopIDs, r.cardID)
		}
	}
	loops, _, loopErr := b.s.loadBriefLoopStates(b.ctx, loopIDs, b.now)
	if loopErr != nil {
		return nil, false, loopErr
	}
	for i, id := range ids {
		out[i]["loop"] = loops[id]
		if h, ok := cadenceTrackingHealth(loops[id], rows[i].phase, workString(out[i]["ref"]), b.now); ok {
			out[i]["state"] = h.State
			out[i]["promise"] = nil
			if h.Promise != nil {
				out[i]["promise"] = map[string]any{"at": h.Promise.At, "what": h.Promise.What, "source": h.Promise.Source, "source_ref": h.Promise.SourceRef}
			}
			out[i]["past_promise_for_seconds"] = h.PastPromiseForSeconds
			out[i]["promise_moves"] = 0
			out[i]["last_evidence_at"] = h.LastEvidenceAt
		}
	}
	if err := b.initiativeSeries(ids, out); err != nil {
		return nil, false, err
	}
	// Every admitted card can have stored children, independently of its checklist.
	hierarchy := out
	if err = enrichBriefHierarchy(b, hierarchy); err != nil {
		return nil, false, err
	}
	for _, item := range out {
		// Brief items are initiatives or loops by selection; the per-card tree
		// flags belong to work reads, not the brief.v1 contract.
		delete(item, "id")
		delete(item, "is_initiative")
		delete(item, "needs_home")
		dropNilField(item, "stored_placement")
	}
	return out, truncated, nil
}

// Assignment was already read with the admitted cards. The remaining IDs need
// only the indexed participant/session probe, never a second card hydration.
func (b *briefBuild) participatingInitiativeCards(ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	if b.reader.human() || strings.TrimSpace(b.reader.ActorID) == "" || len(ids) == 0 {
		return out, nil
	}
	seen := make(map[string]bool, len(ids))
	candidates := make([]string, 0, min(len(ids), BriefSectionLimit))
	for _, raw := range ids {
		cardID := strings.TrimSpace(raw)
		if cardID == "" || seen[cardID] {
			continue
		}
		seen[cardID] = true
		candidates = append(candidates, cardID)
		if len(candidates) >= BriefSectionLimit {
			break
		}
	}
	if len(candidates) == 0 {
		return out, nil
	}
	id, prefixed := b.readerIDs()
	encoded, _ := json.Marshal(candidates)
	rows, err := b.s.db.QueryContext(b.ctx, `SELECT j.value FROM json_each(?) j
		WHERE EXISTS(SELECT 1 FROM work_participants p WHERE p.actor_id=? AND p.actor_id<>'' AND p.card_id=j.value AND p.activity<>'left' AND p.session_active=1
			AND EXISTS(SELECT 1 FROM agent_sessions s WHERE s.id=p.session_id AND s.activity<>'closed' AND +s.actor_id IN (?,?)))`,
		string(encoded), id, id, prefixed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var cardID string
		if err = rows.Scan(&cardID); err != nil {
			return nil, err
		}
		out[cardID] = true
	}
	return out, rows.Err()
}

func briefPlacement(phase string) string {
	switch phase {
	case "backlog", "ready", "in_progress", "review", "done":
		return phase
	case "in_review":
		return "review"
	case "cancelled":
		return "done"
	case "blocked":
		return "in_progress"
	}
	if plans.Status(phase) == "done" {
		return "done"
	}
	return "backlog"
}

func briefProgress(done, total int) any {
	if total == 0 {
		return nil
	}
	return map[string]any{"done": done, "total": total}
}

type briefAskCounts struct{ blocked, waiting int }

// initiativeAskCounts counts open asks about each card (subject) and open asks
// whose blocks name it. Subject lookups use idx_brief_asks_subject; blocks
// seek at most two distinct refs per admitted card. Both counts use
// briefAnswerableAskJoin, the same eligibility as the decision list.
func (b *briefBuild) initiativeAskCounts(rows []briefCardRow) (map[string]briefAskCounts, error) {
	out := map[string]briefAskCounts{}
	if len(rows) == 0 {
		return out, nil
	}
	byRef := map[string]string{}
	refs := []string{}
	for _, r := range rows {
		for _, ref := range []string{"card:" + r.cardID, "card:" + r.handle} {
			if _, exists := byRef[ref]; ref != "card:" && !exists {
				byRef[ref] = r.cardID
				refs = append(refs, ref)
			}
		}
	}
	id, prefixed := b.readerIDs()
	encoded, _ := json.Marshal(refs)
	human := 0
	if b.reader.human() {
		human = 1
	}
	pred, predArgs := b.askThreadOwnerSQL()
	rows2, err := b.s.db.QueryContext(b.ctx, `SELECT a.subject_ref,a.recipient,a.requester FROM json_each(?) requested CROSS JOIN brief_asks a INDEXED BY idx_brief_asks_subject ON a.subject_ref=requested.value JOIN events e ON e.id=a.ask_id `+briefAnswerableAskJoin+`
		WHERE a.state='open' AND COALESCE(e.trashed_at,'')='' AND `+pred+` LIMIT 1000`, append([]any{string(encoded)}, predArgs...)...)
	if err != nil {
		return nil, err
	}
	for rows2.Next() {
		var subject, recipient, requester string
		if err = rows2.Scan(&subject, &recipient, &requester); err != nil {
			rows2.Close()
			return nil, err
		}
		c := out[byRef[subject]]
		c.blocked++
		if (recipient == id || recipient == prefixed || (recipient == "" && human == 1)) && stripActor(requester) != id {
			c.waiting++
		}
		out[byRef[subject]] = c
	}
	rows2.Close()
	if err = rows2.Err(); err != nil {
		return nil, err
	}
	rows3, err := b.s.db.QueryContext(b.ctx, briefAskBlockCountsSelect+pred+` GROUP BY k.ref`, append([]any{string(encoded)}, predArgs...)...)
	if err != nil {
		return nil, err
	}
	defer rows3.Close()
	for rows3.Next() {
		var ref string
		var n int
		if err = rows3.Scan(&ref, &n); err != nil {
			return nil, err
		}
		c := out[byRef[ref]]
		c.blocked += n
		out[byRef[ref]] = c
	}
	if err = rows3.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Bound the block lookup by the already-admitted card refs. CROSS JOIN keeps
// scoped ask predicates from turning this into a scan of every open ask.
// initiativeAskCounts deduplicates these bounded refs before encoding them.
const briefAskBlockCountsSelect = `SELECT k.ref,COUNT(*) FROM json_each(?) requested
 CROSS JOIN brief_ask_blocks k ON k.ref=requested.value
 CROSS JOIN brief_asks a ON a.ask_id=k.ask_id
 JOIN events e ON e.id=a.ask_id ` + briefAnswerableAskJoin + `
 WHERE a.state='open' AND a.subject_ref<>k.ref AND COALESCE(e.trashed_at,'')='' AND `

// latestNotes reads the newest live note per card in one statement: one
// indexed seek per card id through idx_brief_notes_card_ts, plus that note's
// payload so a cited event ref is visible without a second query. The second
// result is the citation text (body and next step), keyed by card id.
func (b *briefBuild) latestNotes(cardIDs []string) (map[string]map[string]any, map[string]string, error) {
	out := map[string]map[string]any{}
	texts := map[string]string{}
	if len(cardIDs) == 0 {
		return out, texts, nil
	}
	encoded, _ := json.Marshal(cardIDs)
	rows, err := b.s.db.QueryContext(b.ctx, `SELECT n.card_id,n.author,n.ts,n.excerpt,e.payload_json FROM json_each(?) j CROSS JOIN brief_notes n ON n.event_id=(
		SELECT x.event_id FROM brief_notes x JOIN events ev ON ev.id=x.event_id WHERE x.card_id=j.value AND x.automatic=0 AND x.kind='' AND COALESCE(ev.trashed_at,'')='' ORDER BY x.ts DESC LIMIT 1)
		JOIN events e ON e.id=n.event_id`, string(encoded))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, author, ts, excerpt, payload string
		if err = rows.Scan(&id, &author, &ts, &excerpt, &payload); err != nil {
			return nil, nil, err
		}
		at, _ := time.Parse(time.RFC3339Nano, ts)
		out[id] = map[string]any{"text": excerpt, "author": stripActor(author), "at": at.UTC().Format(time.RFC3339)}
		texts[id] = noteCitationText(payload)
	}
	return out, texts, rows.Err()
}

func possiblyMootJSON(m PossiblyMoot) map[string]any {
	out := map[string]any{"flagged": m.Flagged}
	if m.Reason != "" {
		out["reason"] = m.Reason
	}
	if m.Code != "" {
		out["code"] = m.Code
	}
	if m.AskRef != "" {
		out["ask_ref"] = m.AskRef
	}
	for key, value := range map[string]string{"decided_at": m.DecidedAt, "note_ref": m.NoteRef, "decided_by": m.DecidedBy, "ruling_ref": m.RulingRef} {
		if value != "" {
			out[key] = value
		}
	}
	return out
}

func (b *briefBuild) resolveActors() error {
	b.display = map[string]map[string]any{}
	ids := []string{}
	for id := range b.actors {
		if id != "" && len(ids) < 500 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	encoded, _ := json.Marshal(ids)
	rows, err := b.s.db.QueryContext(b.ctx, `SELECT a.id,a.display_name,EXISTS(SELECT 1 FROM agents g WHERE g.actor_id=a.id) FROM actors a WHERE a.id IN (SELECT value FROM json_each(?))`, string(encoded))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		var agent bool
		if err = rows.Scan(&id, &name, &agent); err != nil {
			return err
		}
		kind := "human"
		if agent {
			kind = "agent"
		}
		b.display[id] = map[string]any{"id": id, "display": firstNonEmptyString(name, id), "kind": kind}
	}
	return rows.Err()
}

func (b *briefBuild) fillPrincipals(items []map[string]any, field string) {
	for _, item := range items {
		id, ok := item[field].(string)
		if !ok {
			continue
		}
		if p, ok := b.display[id]; ok {
			item[field] = p
		} else {
			item[field] = map[string]any{"id": id, "display": firstNonEmptyString(id, "unknown")}
		}
	}
}

// briefMootRefBudget bounds the linked sources resolved for possibly_moot.
const briefMootRefBudget = 400

// possiblyMoot evaluates the overtaken flag with the same rule as plan reads
// (moot.go). Linked-source terminal state applies to parked cards (backlog
// and ready): plan step refs and related_refs, resolved through the batched,
// reader-scoped ref facts. The latest-note ask rule applies to every open
// phase. One metadata read plus at most two ref-fact batches, and only when
// a parked card is on the page. Ask resolution is a further batched
// primary-key lookup, and only when a latest note cites an event ref.
func (b *briefBuild) possiblyMoot(rows []briefCardRow, noteText map[string]string) (map[string]PossiblyMoot, error) {
	out := map[string]PossiblyMoot{}
	parked := []string{}
	planRefs := map[string][]string{}
	texts := map[string]string{}
	for _, r := range rows {
		if r.open != 1 {
			continue
		}
		if possiblyMootPhases[r.phase] {
			parked = append(parked, r.cardID)
			var p plans.Plan
			if r.plan != "" && json.Unmarshal([]byte(r.plan), &p) == nil {
				planRefs[r.cardID] = planStepRefs(p)
			}
		}
		if nextAskOpenPhase(r.phase) && noteText[r.cardID] != "" {
			texts[r.cardID] = noteText[r.cardID]
		}
	}
	if len(parked) == 0 && len(texts) == 0 {
		return out, nil
	}
	linked := map[string][]string{}
	facts := map[string]plans.Fact{}
	if len(parked) > 0 {
		encoded, _ := json.Marshal(parked)
		rows2, err := b.s.db.QueryContext(b.ctx, `SELECT card_id,COALESCE(json_extract(metadata_json,'$.related_refs'),'[]') FROM json_each(?) requested CROSS JOIN work_metadata WHERE card_id=requested.value`, string(encoded))
		if err != nil {
			return nil, err
		}
		related := map[string][]string{}
		for rows2.Next() {
			var id, raw string
			if err = rows2.Scan(&id, &raw); err != nil {
				rows2.Close()
				return nil, err
			}
			var refs []string
			_ = json.Unmarshal([]byte(raw), &refs)
			related[id] = refs
		}
		rows2.Close()
		if err = rows2.Err(); err != nil {
			return nil, err
		}
		refs, seen := []string{}, map[string]bool{}
		for _, id := range parked {
			linked[id] = possiblyMootLinked(append(append([]string{}, planRefs[id]...), related[id]...))
			for _, ref := range linked[id] {
				if !seen[ref] && len(refs) < briefMootRefBudget {
					seen[ref] = true
					refs = append(refs, ref)
				}
			}
		}
		for start := 0; start < len(refs); start += 200 {
			end := min(start+200, len(refs))
			previews, err := b.s.readRefFacts(b.ctx, refs[start:end], b.reader.Visible)
			if err != nil {
				return nil, err
			}
			for _, row := range previews {
				facts[row.Ref] = plans.Fact{Known: row.Resolvable, Status: row.Phase, MovementAt: row.MovementAt}
			}
		}
	}
	askMoot, err := b.s.nextAskMootFromNotes(b.ctx, texts, b.reader.Visible, b.now)
	if err != nil {
		return nil, err
	}
	for _, id := range parked {
		out[id] = mergeNextAsk(PossiblyMootFromFacts(linked[id], facts), askMoot[id])
	}
	for id, moot := range askMoot {
		if _, seen := out[id]; !seen {
			out[id] = moot
		}
	}
	return out, nil
}

// Brief outcomes are a bounded single line of canonical authored text.
func briefOutcome(text string) string {
	text = strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])
	runes := []rune(text)
	if len(runes) > 280 {
		text = string(runes[:280])
	}
	return text
}
