package primitives

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Indexes for a decision that the 50-item brief did not include. Scoped reads
// strip INDEXED BY idx_brief_*, so the predicates themselves have to seek.
const (
	idxBriefAsksInboxItem = "idx_brief_asks_inbox_item"
	idxBriefAsksBatch     = "idx_brief_asks_batch"
)

const (
	// Overfetch a fixed window before ranking reader-visible open blockers.
	briefDecisionCandidates = 4 * briefAskCandidates
	briefDecisionBudget     = briefDecisionCandidates + briefAskCandidates
	briefDecisionTieOrder   = `a.blocks_count DESC,` + briefPrioritySQL + `,a.created_at,a.ask_id`
)

var (
	// ErrBriefDecisionNotFound is an unknown ask, or one that is not a
	// decision for this reader.
	ErrBriefDecisionNotFound = errors.New("brief decision not found")
	// ErrBriefDecisionNotOpen is a visible ask whose state is no longer open.
	ErrBriefDecisionNotOpen = errors.New("brief decision not open")
	// ErrBriefDecisionCursor is a page token that does not name a visible ask.
	ErrBriefDecisionCursor = errors.New("brief decision cursor")
)

// decisions lists open asks addressed to the reader and includes unaddressed
// asks for human readers. An ask must have a backing thread so it can be answered.
func (b *briefBuild) decisions() ([]map[string]any, bool, error) {
	id, prefixed := b.readerIDs()
	addressed := `(a.recipient IN (?,?)`
	if b.reader.human() {
		addressed += ` OR a.recipient=''`
	}
	addressed += `) AND a.requester NOT IN (?,?)`
	// Default clocks move former undated asks into the dated cohort, where
	// backfilled deadlines can tie. Apply the indexed tiebreakers before
	// limiting candidates, then rank by visible open blockers during render.
	dated, err := b.queryAsks(`a.state='open' AND a.decide_by IS NOT NULL AND `+addressed+` ORDER BY a.decide_by,`+briefDecisionTieOrder+` LIMIT ?`, id, prefixed, id, prefixed, briefDecisionCandidates)
	if err != nil {
		return nil, false, err
	}
	undatedLimit := min(briefDecisionCandidates, briefDecisionBudget-len(dated))
	undated, err := b.queryAsks(`a.state='open' AND a.decide_by IS NULL AND `+addressed+` ORDER BY `+briefDecisionTieOrder+` LIMIT ?`, id, prefixed, id, prefixed, undatedLimit)
	if err != nil {
		return nil, false, err
	}
	return b.renderReaderDecisions(append(dated, undated...), len(dated) == briefDecisionCandidates || len(undated) == undatedLimit)
}

// BriefDecision is one ask rendered with the brief.v1 decision shape, including
// an open ask the brief cap left out. A batch member returns the group.
func (s *Store) BriefDecision(ctx context.Context, reader BriefReader, now time.Time, rawID string) (map[string]any, error) {
	if id, ok := operatingRulingDecisionID(rawID); ok {
		return lookupOperatingRulingDecision(s, ctx, now, id)
	}
	b := newBriefBuild(s, ctx, reader, now)
	rawID, err := s.InboxLookupID(ctx, rawID)
	if err != nil {
		return nil, err
	}
	row, err := b.lookupDecisionAsk(rawID)
	if errors.Is(err, ErrBriefDecisionNotFound) && strings.HasPrefix(rawID, "inbox:") {
		row, err = b.lookupProjectedBatchDecision(rawID)
	}
	if err != nil {
		return nil, err
	}
	if !b.askAddressedToReader(row) {
		return nil, ErrBriefDecisionNotFound
	}
	if row.State != "open" {
		return nil, ErrBriefDecisionNotOpen
	}
	rows, err := b.openBatchSiblings(row)
	if err != nil {
		return nil, err
	}
	items, err := b.renderDecisionItems(rows)
	if err != nil {
		return nil, err
	}
	if item := pickBriefDecision(items, rawID); item != nil {
		return item, nil
	}
	if len(items) > 0 {
		return items[0], nil
	}
	return nil, ErrBriefDecisionNotFound
}

// BriefDecisionPage lists open asks addressed to the reader in brief order.
// limit 0 returns the total and no rows. The cursor is the last ask id of the
// previous page. Stored blocks_count orders the page; visible blocks can
// reorder a page after it is chosen, so callers dedupe against the brief.
func (s *Store) BriefDecisionPage(ctx context.Context, reader BriefReader, now time.Time, limit int, cursor string) ([]map[string]any, string, int, error) {
	if limit < 0 || limit > BriefSectionLimit {
		return nil, "", 0, fmt.Errorf("decision page limit %d", limit)
	}
	b := newBriefBuild(s, ctx, reader, now)
	total, err := b.countOpenDecisions()
	if err != nil {
		return nil, "", 0, err
	}
	if limit == 0 {
		return []map[string]any{}, "", total, nil
	}
	cursorID := ""
	if cursor != "" {
		cursorID, err = decodeDecisionCursor(cursor)
		if err != nil {
			return nil, "", 0, err
		}
		found, err := b.queryIndexedAsks("", `a.ask_id=? LIMIT 1`, cursorID)
		if err != nil {
			return nil, "", 0, err
		}
		if len(found) != 1 {
			return nil, "", 0, ErrBriefDecisionCursor
		}
	}
	id, prefixed := b.readerIDs()
	merged := []briefAskRow{}
	for _, recipient := range b.decisionRecipients() {
		where := decisionPageWhere(cursorID != "")
		args := []any{recipient, id, prefixed}
		if cursorID != "" {
			args = append(args, cursorID)
		}
		args = append(args, limit+1)
		// No INDEXED BY. Scope strips idx_brief_* hints, and the existing
		// recipient+state index already seeks this reader's open asks. The
		// sort is that set, then LIMIT, same bound as the count.
		rows, err := b.queryIndexedAsks("", where, args...)
		if err != nil {
			return nil, "", 0, err
		}
		merged = append(merged, rows...)
	}
	merged = dedupeAskRows(merged)
	sort.SliceStable(merged, func(i, j int) bool { return briefAskBefore(merged[i], merged[j]) })
	next := ""
	if len(merged) > limit {
		merged = merged[:limit]
		next = encodeDecisionCursor(merged[len(merged)-1].AskID)
	}
	if len(merged) == 0 {
		return []map[string]any{}, "", total, nil
	}
	items, err := b.renderDecisionItems(merged)
	if err != nil {
		return nil, "", 0, err
	}
	return items, next, total, nil
}

func newBriefBuild(s *Store, ctx context.Context, reader BriefReader, now time.Time) *briefBuild {
	return &briefBuild{s: s, ctx: ctx, reader: reader, now: now.UTC(), actors: map[string]bool{}}
}

func (b *briefBuild) decisionRecipients() []string {
	id, prefixed := b.readerIDs()
	out := make([]string, 0, 3)
	seen := map[string]bool{}
	for _, value := range []string{id, prefixed} {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	if b.reader.human() && !seen[""] {
		out = append(out, "")
	}
	return out
}

func (b *briefBuild) askAddressedToReader(row briefAskRow) bool {
	id, prefixed := b.readerIDs()
	if row.Requester == id || row.Requester == prefixed {
		return false
	}
	if row.Recipient == id || row.Recipient == prefixed {
		return true
	}
	return b.reader.human() && strings.TrimSpace(row.Recipient) == ""
}

func (b *briefBuild) lookupDecisionAsk(raw string) (briefAskRow, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.Contains(raw, "/") {
		return briefAskRow{}, ErrBriefDecisionNotFound
	}
	// Two point lookups. An OR across ask id and inbox id can scan.
	askID := strings.TrimPrefix(raw, "event:")
	if askID != "" {
		rows, err := b.queryIndexedAsks("", `a.ask_id=? LIMIT 2`, askID)
		if err != nil {
			return briefAskRow{}, err
		}
		if row, ok := preferOpenAsk(rows); ok {
			return row, nil
		}
	}
	rows, err := b.queryIndexedAsks(idxBriefAsksInboxItem, `a.inbox_item_id=? LIMIT 2`, raw)
	if err != nil {
		return briefAskRow{}, err
	}
	if row, ok := preferOpenAsk(rows); ok {
		return row, nil
	}
	return briefAskRow{}, ErrBriefDecisionNotFound
}

// The batch's inbox ID belongs to the projection, while brief_asks stores
// each member's legacy ID. The projection identifies a live member even after
// the original anchor has been answered.
func (b *briefBuild) lookupProjectedBatchDecision(id string) (briefAskRow, error) {
	item, err := b.s.GetOpenDerivedInboxItem(b.ctx, id)
	if errors.Is(err, ErrNotFound) {
		return briefAskRow{}, ErrBriefDecisionNotFound
	}
	if err != nil {
		return briefAskRow{}, err
	}
	if batch, ok := item.Data["batch"].(map[string]any); !ok || batch == nil || item.SourceEventID == "" {
		return briefAskRow{}, ErrBriefDecisionNotFound
	}
	return b.lookupDecisionAsk("event:" + item.SourceEventID)
}

func preferOpenAsk(rows []briefAskRow) (briefAskRow, bool) {
	for _, row := range rows {
		if row.State == "open" {
			return row, true
		}
	}
	if len(rows) > 0 {
		return rows[0], true
	}
	return briefAskRow{}, false
}

func (b *briefBuild) openBatchSiblings(row briefAskRow) ([]briefAskRow, error) {
	batchID := rowBatchID(row)
	if batchID == "" {
		return []briefAskRow{row}, nil
	}
	addressed := `(a.recipient IN (?,?)`
	if b.reader.human() {
		addressed += ` OR a.recipient=''`
	}
	addressed += `) AND a.requester NOT IN (?,?)`
	id, prefixed := b.readerIDs()
	rows, err := b.queryIndexedAsks(idxBriefAsksBatch, `a.batch_id=? AND a.batch_id<>'' AND a.state='open' AND `+addressed+` ORDER BY a.created_at,a.ask_id LIMIT ?`, batchID, id, prefixed, id, prefixed, MaxAskBatchMembers)
	if err != nil {
		return nil, err
	}
	found := false
	for _, sibling := range rows {
		if sibling.AskID == row.AskID {
			found = true
			break
		}
	}
	if !found {
		rows = append([]briefAskRow{row}, rows...)
	}
	return rows, nil
}

func rowBatchID(row briefAskRow) string {
	var event map[string]any
	if json.Unmarshal([]byte(row.payload), &event) != nil {
		return ""
	}
	payload, _ := event["payload"].(map[string]any)
	if payload == nil {
		return ""
	}
	return strings.TrimSpace(anyStringValue(payload["batch_id"]))
}

func (b *briefBuild) countOpenDecisions() (int, error) {
	pred, predArgs := b.askThreadOwnerSQL()
	id, prefixed := b.readerIDs()
	total := 0
	for _, recipient := range b.decisionRecipients() {
		var n int
		args := append([]any{recipient, id, prefixed}, predArgs...)
		if err := b.s.db.QueryRowContext(b.ctx, briefDecisionCountSQL(pred), args...).Scan(&n); err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

func (b *briefBuild) renderDecisionItems(rows []briefAskRow) ([]map[string]any, error) {
	if len(rows) > BriefSectionLimit {
		rows = rows[:BriefSectionLimit]
	}
	items, _, err := b.renderReaderDecisions(rows, false)
	if err != nil {
		return nil, err
	}
	if err = b.resolveActors(); err != nil {
		return nil, err
	}
	b.fillPrincipals(items, "requested_by")
	b.fillRewrites(items)
	if items == nil {
		return []map[string]any{}, nil
	}
	return items, nil
}

func (b *briefBuild) renderReaderDecisions(rows []briefAskRow, candidatesTruncated bool) ([]map[string]any, bool, error) {
	items, metas, truncated, err := b.renderAsks(rows, candidatesTruncated, false)
	if err != nil {
		return nil, false, err
	}
	items, err = b.collapseBatches(items, metas)
	if err != nil {
		return nil, false, err
	}
	return items, truncated, b.s.AddInboxRefs(b.ctx, items, "inbox_item_id", "inbox_ref")
}

func (b *briefBuild) queryIndexedAsks(index, where string, args ...any) ([]briefAskRow, error) {
	switch index {
	case "", idxBriefAsksInboxItem, idxBriefAsksBatch:
	default:
		return nil, fmt.Errorf("unknown ask index %q", index)
	}
	pred, predArgs := b.askThreadOwnerSQL()
	rows, err := b.s.db.QueryContext(b.ctx, briefIndexedAskSQL(index, pred, where), append(predArgs, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []briefAskRow{}
	for rows.Next() {
		var a briefAskRow
		var created, decide, blocks string
		if err = rows.Scan(&a.AskID, &a.InboxItemID, &a.Kind, &a.Requester, &a.Recipient, &a.SubjectRef, &a.Title, &a.Priority, &a.State, &created, &decide, &blocks, &a.BlocksCount,
			&a.thread, &a.pmOwner, &a.payload, &a.answeredAt, &a.responder, &a.responseText, &a.outcome); err != nil {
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

func briefIndexedAskSQL(index, pred, where string) string {
	from := "FROM brief_asks a JOIN"
	if index != "" {
		from = "FROM brief_asks a INDEXED BY " + index + " JOIN"
	}
	query := strings.Replace(briefAskSelect, "FROM brief_asks a JOIN", from, 1)
	return query + ` WHERE COALESCE(e.trashed_at,'')='' AND ` + pred + ` AND ` + where
}

func briefDecisionCountSQL(pred string) string {
	return `SELECT COUNT(*) FROM brief_asks a
JOIN events e ON e.id=a.ask_id ` + briefAnswerableAskJoin + `
WHERE a.state='open' AND a.recipient=? AND a.requester NOT IN (?,?) AND COALESCE(e.trashed_at,'')='' AND ` + pred
}

func decisionNullFlag(alias string) string {
	return `CASE WHEN ` + alias + `.decide_by IS NULL OR ` + alias + `.decide_by='' THEN 1 ELSE 0 END`
}

func decisionRank(alias string) string {
	return strings.ReplaceAll(briefPrioritySQL, "a.priority", alias+".priority")
}

func decisionTupleList(alias string) string {
	return decisionNullFlag(alias) + `,COALESCE(` + alias + `.decide_by,''),-` + alias + `.blocks_count,` + decisionRank(alias) + `,` + alias + `.created_at,` + alias + `.ask_id`
}

func decisionTuple(alias string) string {
	return `(` + decisionTupleList(alias) + `)`
}

func decisionPageWhere(cursor bool) string {
	where := `a.state='open' AND a.recipient=? AND a.requester NOT IN (?,?)`
	if cursor {
		where += ` AND ` + decisionTuple("a") + `>(SELECT ` + decisionTupleList("c") + ` FROM brief_asks c WHERE c.ask_id=?)`
	}
	return where + ` ORDER BY ` + decisionOrder("a") + ` LIMIT ?`
}

func decisionOrder(alias string) string {
	return decisionNullFlag(alias) + `,` + alias + `.decide_by,` + alias + `.blocks_count DESC,` + decisionRank(alias) + `,` + alias + `.created_at,` + alias + `.ask_id`
}

func briefAskBefore(a, b briefAskRow) bool {
	aNil, bNil := a.DecideBy == nil, b.DecideBy == nil
	if aNil != bNil {
		return !aNil
	}
	if !aNil && !a.DecideBy.Equal(*b.DecideBy) {
		return a.DecideBy.Before(*b.DecideBy)
	}
	if a.BlocksCount != b.BlocksCount {
		return a.BlocksCount > b.BlocksCount
	}
	if pa, pb := briefPriority(a.Priority), briefPriority(b.Priority); pa != pb {
		return pa < pb
	}
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.Before(b.CreatedAt)
	}
	return a.AskID < b.AskID
}

func dedupeAskRows(rows []briefAskRow) []briefAskRow {
	seen := map[string]bool{}
	out := make([]briefAskRow, 0, len(rows))
	for _, row := range rows {
		if seen[row.AskID] {
			continue
		}
		seen[row.AskID] = true
		out = append(out, row)
	}
	return out
}

func encodeDecisionCursor(askID string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(askID))
}

func decodeDecisionCursor(cursor string) (string, error) {
	if cursor == "" || len(cursor) > 400 {
		return "", ErrBriefDecisionCursor
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || len(raw) == 0 || len(raw) > 200 {
		return "", ErrBriefDecisionCursor
	}
	id := string(raw)
	if strings.TrimSpace(id) != id || strings.ContainsAny(id, "\x00/") {
		return "", ErrBriefDecisionCursor
	}
	return id, nil
}

func pickBriefDecision(items []map[string]any, raw string) map[string]any {
	for _, item := range items {
		if decisionItemMatches(item, raw) {
			return item
		}
	}
	return nil
}

func decisionItemMatches(item map[string]any, raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	if anyStringValue(item["inbox_item_id"]) == raw || anyStringValue(item["ref"]) == raw || anyStringValue(item["event_ref"]) == raw {
		return true
	}
	askID := strings.TrimPrefix(raw, "event:")
	if askID != "" && anyStringValue(item["event_ref"]) == "event:"+askID {
		return true
	}
	batch, _ := item["batch"].(map[string]any)
	members, _ := batch["members"].([]map[string]any)
	for _, member := range members {
		if anyStringValue(member["inbox_item_id"]) == raw || anyStringValue(member["ref"]) == raw || anyStringValue(member["event_ref"]) == raw {
			return true
		}
		if askID != "" && anyStringValue(member["event_ref"]) == "event:"+askID {
			return true
		}
	}
	return false
}

// operatingRulingDecisionID accepts the typed ref or the bare date ID.
func operatingRulingDecisionID(raw string) (string, bool) {
	id := strings.TrimPrefix(strings.TrimSpace(raw), "ruling:")
	return id, ValidOperatingRulingID(id)
}

func lookupOperatingRulingDecision(s *Store, ctx context.Context, now time.Time, id string) (map[string]any, error) {
	rulings, err := s.readOperatingRulings(ctx, `WHERE ruling_id=? LIMIT 1`, id)
	if err != nil {
		return nil, err
	}
	if len(rulings) == 0 {
		return nil, ErrBriefDecisionNotFound
	}
	return operatingRulingBriefDecision(rulings[0], now), nil
}

// operatingRulingBriefDecision is the brief.v1 decision shape used both for
// an open proposal and for a confirmed, revoked or superseded ruling, so the
// Decide permalink can render the record instead of "no longer open".
func operatingRulingBriefDecision(r OperatingRuling, now time.Time) map[string]any {
	created, _ := time.Parse(time.RFC3339Nano, r.CreatedAt)
	author := stripActor(r.CreatedBy)
	item := map[string]any{
		"ref": "ruling:" + r.RulingID, "inbox_item_id": "ruling:" + r.RulingID, "kind": "ruling_proposal",
		"title": r.Title, "body": r.Body, "subject": map[string]any{"ref": "ruling:" + r.RulingID},
		"requested_by": map[string]any{"id": author, "display": author},
		"created_at":   r.CreatedAt, "age_seconds": int64(now.Sub(created) / time.Second),
		"decide_by": nil, "overdue_for_seconds": nil, "blocks": []map[string]any{}, "blocks_count": 0,
		"proposals": []string{}, "ruling_proposal": r.JSON(),
	}
	if r.Status == "proposed" {
		item["proposals"] = []string{"Confirm ruling"}
	}
	return item
}
