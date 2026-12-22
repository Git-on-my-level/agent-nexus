package primitives

import (
	"strings"
	"time"
)

const (
	// briefFYIScan bounds the fyi notes read before repeats collapse;
	// briefFYILimit bounds what a reader is shown.
	briefFYIScan   = 40
	briefFYILimit  = 10
	briefFYIWindow = 7 * 24 * time.Hour
	// briefFYICandidates caps the index rows examined, stale or not.
	briefFYICandidates = 200
)

// fillRewrites attaches the display principal of whoever rewrote an ask's
// presentation, on single decisions and on batch members.
func (b *briefBuild) fillRewrites(items []map[string]any) {
	for _, item := range items {
		if rewrite, ok := item["presentation_rewrite"].(map[string]any); ok {
			if p, ok := b.display[anyStringValue(rewrite["actor_id"])]; ok {
				rewrite["actor"] = p
			}
		}
		if batch, ok := item["batch"].(map[string]any); ok {
			if members, ok := batch["members"].([]map[string]any); ok {
				b.fillRewrites(members)
			}
		}
	}
}

// outcomeSections adds the sections that keep Decide to decisions: what agents
// told the reader without wanting an answer, and which of the reader's own
// asks someone else returned. Both are bounded index seeks.
func (b *briefBuild) outcomeSections(result map[string]any) error {
	fyi, fyiTruncated, err := b.fyi()
	if err != nil {
		return err
	}
	returned, err := b.returnedToYou()
	if err != nil {
		return err
	}
	openAsks, openTruncated, err := b.openAsks()
	if err != nil {
		return err
	}
	// Every earlier section is already filled, so the actor set can be reused
	// for these two without widening the first lookup.
	b.actors = map[string]bool{}
	for _, item := range fyi {
		b.actors[anyStringValue(item["author"])] = true
	}
	for _, item := range returned {
		b.actors[anyStringValue(item["returned_by"])] = true
	}
	for _, item := range openAsks {
		b.actors[anyStringValue(item["requested_by"])] = true
	}
	if err = b.resolveActors(); err != nil {
		return err
	}
	b.fillPrincipals(fyi, "author")
	b.fillPrincipals(returned, "returned_by")
	b.fillPrincipals(openAsks, "requested_by")
	lapsed, lapsedTruncated, err := b.lapsedAsks()
	if err != nil {
		return err
	}
	result["lapsed_asks"] = lapsed
	result["open_asks"] = openAsks
	result["fyi"], result["returned_to_you"] = fyi, returned
	if truncated, ok := result["truncated"].(map[string]bool); ok {
		truncated["open_asks"], truncated["fyi"] = openTruncated, fyiTruncated
		truncated["lapsed_asks"] = lapsedTruncated
	}
	return b.askPolicySections(result)
}

// trimSection keeps limit rows of a limit+1 read and reports whether more existed.
func trimSection[T any](rows []T, limit int) ([]T, bool) {
	if len(rows) > limit {
		return rows[:limit], true
	}
	return rows, false
}

// fyi reads the newest things agents told a human in the last week, through
// idx_brief_notes_fyi, joined to the reader's scoped cards and events so a
// withheld card never appears. A repeat of the same headline on the same card
// by the same author collapses into the newest, with a count: a daily digest
// is one row that says how many times it arrived. Current watcher request keys
// are checked within a fixed candidate page, before the display scan cap, so a
// recovered loop or an agent handoff clears its FYI without rewriting history.
func (b *briefBuild) fyi() ([]map[string]any, bool, error) {
	out := []map[string]any{}
	if !b.reader.human() {
		return out, false, nil
	}
	since := b.now.Add(-briefFYIWindow).Format(time.RFC3339)
	// A full page is reported as truncated even when every row in it is stale.
	truncated := false
	if err := b.s.db.QueryRowContext(b.ctx, `SELECT EXISTS(SELECT 1 FROM brief_notes INDEXED BY idx_brief_notes_fyi WHERE kind='fyi' AND ts>=? ORDER BY ts DESC LIMIT 1 OFFSET ?)`, since, briefFYICandidates).Scan(&truncated); err != nil {
		return nil, false, err
	}
	rows, err := b.s.db.QueryContext(b.ctx, `WITH candidates AS MATERIALIZED (
 SELECT event_id,card_id,author,ts,title,excerpt FROM brief_notes INDEXED BY idx_brief_notes_fyi WHERE kind='fyi' AND ts>=? ORDER BY ts DESC LIMIT ?)
 SELECT n.event_id,n.author,n.ts,n.title,n.excerpt,c.id,COALESCE(c.handle,''),c.title,COALESCE(c.thread_id,''),COALESCE((SELECT json_extract(t.body_json,'$.pm_actor_id') FROM threads t WHERE t.id=c.thread_id),'')
 FROM candidates n CROSS JOIN events e ON e.id=n.event_id CROSS JOIN cards c ON c.id=n.card_id
 WHERE COALESCE(e.trashed_at,'')='' AND COALESCE(c.trashed_at,'')='' AND
 CASE WHEN e.actor_id='system' AND json_extract(e.payload_json,'$.payload.source')='watcher_health'
 THEN EXISTS(SELECT 1 FROM watcher_health w WHERE w.alarm_key='loop:'||c.id AND w.level<>'' AND json_extract(e.payload_json,'$.payload.request_key')=w.alarm_key||':'||w.episode||':'||(w.raise_count-1))
 ELSE 1 END
 ORDER BY n.ts DESC LIMIT ?`, since, briefFYICandidates, briefFYIScan+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	seen := map[string]map[string]any{}
	scanned := 0
	for rows.Next() {
		if scanned == briefFYIScan {
			return out, true, nil
		}
		var event, author, ts, title, excerpt, cardID, handle, cardTitle, thread, private string
		if err = rows.Scan(&event, &author, &ts, &title, &excerpt, &cardID, &handle, &cardTitle, &thread, &private); err != nil {
			return nil, false, err
		}
		scanned++
		if b.reader.Visible != nil && !b.reader.Visible(thread, private) {
			continue
		}
		key := stripActor(author) + "\x00" + cardID + "\x00" + AskTitleKey(firstNonEmpty(title, excerpt))
		if prior, ok := seen[key]; ok {
			prior["repeats"] = prior["repeats"].(int) + 1
			continue
		}
		if len(out) >= briefFYILimit {
			truncated = true
			continue
		}
		at, _ := time.Parse(time.RFC3339Nano, ts)
		item := map[string]any{"ref": "event:" + event, "title": firstNonEmpty(strings.TrimSpace(title), excerpt), "text": excerpt, "author": stripActor(author), "at": at.UTC().Format(time.RFC3339),
			"subject": map[string]any{"ref": "card:" + firstNonEmpty(handle, cardID), "title": cardTitle}, "repeats": 0}
		seen[key] = item
		out = append(out, item)
	}
	return out, truncated, rows.Err()
}

// returnedToYou lists the reader's asks that someone else closed in the last
// week, with the public reason, so an asker learns from orient that its
// question was retired and why. It seeks idx_brief_asks_answered.
func (b *briefBuild) returnedToYou() ([]map[string]any, error) {
	out := []map[string]any{}
	if b.reader.human() {
		return out, nil
	}
	id, prefixed := b.readerIDs()
	since := b.now.Add(-briefAnsweredWindow).Format(time.RFC3339)
	// An expired access request lapses like an ask but cannot be reopened, so
	// it carries no undo (one unique-index probe per listed row).
	rows, err := b.s.db.QueryContext(b.ctx, `SELECT a.ask_id,a.inbox_item_id,a.title,a.answered_at,a.responder,COALESCE(json_extract(r.payload_json,'$.payload.reason'),''),r.type,r.id,
 EXISTS(SELECT 1 FROM access_requests ar WHERE ar.request_event_id=a.ask_id)
 FROM brief_asks a JOIN events e ON e.id=a.ask_id JOIN events r ON r.id=a.response_event_id
 WHERE a.requester IN (?,?) AND a.state='withdrawn' AND a.answered_at>=? AND a.responder NOT IN (?,?,'') AND COALESCE(e.trashed_at,'')='' ORDER BY a.answered_at DESC,a.ask_id LIMIT ?`, id, prefixed, since, id, prefixed, briefFYILimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ask, inbox, title, at, by, reason, kind, event string
		var access bool
		if err = rows.Scan(&ask, &inbox, &title, &at, &by, &reason, &kind, &event, &access); err != nil {
			return nil, err
		}
		item := map[string]any{"ref": inbox, "event_ref": "event:" + ask, "title": title, "returned_by": stripActor(by), "reason": reason}
		if t, e := time.Parse(time.RFC3339Nano, at); e == nil {
			item["returned_at"] = t.UTC().Format(time.RFC3339)
		}
		if access {
			item["access_request"] = true
		} else if kind == AskRetiredEventType || (kind == "human_attention_withdrawn" && by == "system" && reason == askLapseReason) {
			item["undo_argv"] = []string{"anx", "ask", "retire", "event:" + ask, "--undo"}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// openAsks lists other requesters' open asks an agent reader may see, oldest
// deadline first: what a human is being asked right now. An agent doing
// upkeep reads it to find a stale or duplicated question it can retire; its
// own asks are your_asks. One page through idx_brief_asks_upkeep_order, scoped
// like every other ask read, so a withheld ask never appears.
func (b *briefBuild) openAsks() ([]map[string]any, bool, error) {
	out := []map[string]any{}
	if b.reader.human() {
		return out, false, nil
	}
	id, prefixed := b.readerIDs()
	rows, err := b.queryAsks(`a.state='open' AND a.kind IN ('ask','review') AND a.requester NOT IN (?,?) AND a.recipient NOT IN (?,?) ORDER BY a.decide_by,a.created_at,a.ask_id LIMIT ?`, id, prefixed, id, prefixed, BriefSectionLimit+1)
	if err != nil {
		return nil, false, err
	}
	rows, truncated := trimSection(rows, BriefSectionLimit)
	for _, r := range rows {
		item := map[string]any{"event_ref": "event:" + r.AskID, "title": r.Title, "requested_by": stripActor(r.Requester), "age_seconds": int64(b.now.Sub(r.CreatedAt) / time.Second)}
		if r.SubjectRef != "" {
			item["subject_ref"] = r.SubjectRef
		}
		out = append(out, item)
	}
	return out, truncated, nil
}

// lapsedAsks reads the current human's visible lapses within the decision
// history window. The partial resolution-time index drives a bounded page.
// An expired access request is not a reopenable ask and is left out.
func (b *briefBuild) lapsedAsks() ([]map[string]any, bool, error) {
	out := []map[string]any{}
	if !b.reader.human() {
		return out, false, nil
	}
	id, prefixed := b.readerIDs()
	since := b.now.Add(-briefAnsweredWindow).Format(time.RFC3339)
	rows, err := b.s.db.QueryContext(b.groupingContext(), `WITH candidates AS (
		SELECT * FROM (SELECT ask_id FROM brief_asks INDEXED BY idx_brief_asks_lapse
			WHERE state='withdrawn' AND responder='system' AND recipient=? AND answered_at>=?
			ORDER BY answered_at DESC,ask_id LIMIT ?)
		UNION
		SELECT * FROM (SELECT ask_id FROM brief_asks INDEXED BY idx_brief_asks_lapse
			WHERE state='withdrawn' AND responder='system' AND recipient=? AND answered_at>=?
			ORDER BY answered_at DESC,ask_id LIMIT ?)
		UNION
		SELECT * FROM (SELECT ask_id FROM brief_asks INDEXED BY idx_brief_asks_lapse
			WHERE state='withdrawn' AND responder='system' AND recipient='' AND answered_at>=?
			ORDER BY answered_at DESC,ask_id LIMIT ?)
	)
	SELECT a.ask_id,a.title,r.id
		FROM candidates c CROSS JOIN brief_asks a ON a.ask_id=c.ask_id
		CROSS JOIN events e ON e.id=a.ask_id CROSS JOIN events r ON r.id=a.response_event_id
		WHERE r.type='human_attention_withdrawn' AND json_extract(r.payload_json,'$.payload.reason')='expired'
		AND COALESCE(e.trashed_at,'')='' AND COALESCE(r.trashed_at,'')=''
		AND NOT EXISTS(SELECT 1 FROM access_requests ar WHERE ar.request_event_id=a.ask_id)
		ORDER BY a.answered_at DESC,a.ask_id LIMIT ?`, id, since, BriefSectionLimit+1, prefixed, since, BriefSectionLimit+1, since, BriefSectionLimit+1, BriefSectionLimit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var ask, title, withdrawal string
		if err = rows.Scan(&ask, &title, &withdrawal); err != nil {
			return nil, false, err
		}
		out = append(out, map[string]any{"event_ref": "event:" + ask, "title": title, "if_retirement": "event:" + withdrawal})
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
	}
	out, truncated := trimSection(out, BriefSectionLimit)
	return out, truncated, nil
}
