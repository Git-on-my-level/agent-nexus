package primitives

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
)

type DerivedInboxListFilter struct {
	RecipientActorID        string
	ThreadID                string
	Limit                   int
	ActiveNotifications     bool
	BeforeCategory          int
	BeforeTrigger, BeforeID string
}

type DerivedInboxItem struct {
	LifecycleReady bool
	ID             string
	ThreadID       string
	Category       string
	TriggerAt      string
	DueAt          string
	HasDueAt       bool
	SourceEventID  string
	SourceCardID   string
	GeneratedAt    string
	Data           map[string]any
	SourceHash     string
}

type DerivedTopicProjection struct {
	ThreadID               string
	Stale                  bool
	LastActivityAt         string
	LatestStaleExceptionAt string
	InboxCount             int
	PendingDecisionCount   int
	RecommendationCount    int
	DecisionRequestCount   int
	DecisionCount          int
	ArtifactCount          int
	OpenCardCount          int
	DocumentCount          int
	GeneratedAt            string
	Data                   map[string]any
	SourceHash             string
}

type DerivedTopicProjectionDirtyEntry struct {
	ThreadID string
	DirtyAt  string
}

type DerivedTopicProjectionQueueStats struct {
	PendingCount  int
	OldestDirtyAt string
}

type TopicProjectionRefreshStatus struct {
	ThreadID               string
	DesiredGeneration      int64
	MaterializedGeneration int64
	InProgressGeneration   *int64
	QueuedAt               string
	StartedAt              string
	LastCompletedAt        string
	LastErrorAt            string
	LastErrorMessage       string
}

func (s TopicProjectionRefreshStatus) IsDirty() bool {
	return s.DesiredGeneration > s.MaterializedGeneration
}

func (s TopicProjectionRefreshStatus) InProgress() bool {
	return s.InProgressGeneration != nil
}

// ErrProjectionGenerationChanged means a snapshot was superseded before publication.
var ErrProjectionGenerationChanged = errors.New("projection generation changed")

func (s *Store) ReplaceDerivedInboxItems(ctx context.Context, threadID string, items []DerivedInboxItem, expectedGeneration ...int64) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("primitives store database is not initialized")
	}
	threadID = strings.TrimSpace(threadID)
	if threadID == "" {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin derived inbox transaction: %w", err)
	}
	defer func() {
		// After Commit, Rollback returns sql.ErrTxDone; that is normal (see database/sql Tx docs).
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			log.Printf("tx rollback failed: %v", err)
		}
	}()

	// Check under the same transaction as replacement: a separate read permits
	// an answer to commit between the generation check and the inserts.
	if len(expectedGeneration) > 0 {
		var generation int64
		err := tx.QueryRowContext(ctx, `SELECT desired_generation FROM topic_projection_refresh_status WHERE thread_id=?`, threadID).Scan(&generation)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check inbox projection generation: %w", err)
		}
		if generation != expectedGeneration[0] {
			return ErrProjectionGenerationChanged
		}
	}

	if err := replaceThreadInboxRows(ctx, tx, threadID, items); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit derived inbox transaction: %w", err)
	}
	return nil
}

func insertDerivedInboxItem(ctx context.Context, exec eventExec, threadID string, item DerivedInboxItem) error {
	item.ID = strings.TrimSpace(item.ID)
	if item.ID == "" {
		return fmt.Errorf("derived inbox item id is required")
	}
	item.ThreadID = firstNonEmptyDerivedString(item.ThreadID, threadID)
	if item.ThreadID == "" {
		return fmt.Errorf("derived inbox item thread_id is required")
	}
	item.Category = strings.TrimSpace(item.Category)
	if item.Category == "" {
		return fmt.Errorf("derived inbox item category is required")
	}
	item.TriggerAt = strings.TrimSpace(item.TriggerAt)
	if item.TriggerAt == "" {
		return fmt.Errorf("derived inbox item trigger_at is required")
	}
	persistedData := stripInboxDataForStore(item)
	dataJSON, sourceHash, err := marshalDerivedJSON(persistedData, item.SourceHash)
	if err != nil {
		return fmt.Errorf("marshal derived inbox item %s: %w", item.ID, err)
	}

	if _, err := exec.ExecContext(
		ctx,
		`INSERT INTO derived_inbox_items(id, thread_id, category, trigger_at, due_at, has_due_at, source_event_id, source_card_id, generated_at, data_json, source_hash)
		 SELECT * FROM (VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?))
		 WHERE NOT EXISTS (SELECT 1 FROM human_attention_request_resolutions WHERE request_event_id=?)`,
		item.ID,
		item.ThreadID,
		item.Category,
		item.TriggerAt,
		nullableString(item.DueAt),
		boolToInt(item.HasDueAt),
		nullableString(item.SourceEventID),
		nullableString(item.SourceCardID),
		firstNonEmptyDerivedString(item.GeneratedAt, time.Now().UTC().Format(time.RFC3339Nano)),
		dataJSON,
		sourceHash,
		strings.TrimSpace(item.SourceEventID),
	); err != nil {
		return fmt.Errorf("insert derived inbox item %s: %w", item.ID, err)
	}
	return nil
}

func (s *Store) listDerivedInboxItemsLegacy(ctx context.Context, filter DerivedInboxListFilter, db inboxQueryer, ids []string) ([]DerivedInboxItem, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("primitives store database is not initialized")
	}

	args := []any{}
	source := inboxCandidateSource(ids, &args)
	projection := `SELECT id, thread_id, category, trigger_at, due_at, has_due_at, source_event_id, source_card_id, generated_at, data_json, source_hash, lifecycle_ready FROM ` + source
	args = append(args, filter.RecipientActorID)
	clauses := []string{"(COALESCE(json_extract(data_json,'$.recipient_actor_id'),'')='' OR json_extract(data_json,'$.recipient_actor_id')=?)", currentReportReviewSQL}
	if threadID := strings.TrimSpace(filter.ThreadID); threadID != "" {
		clauses = append(clauses, "thread_id = ?")
		args = append(args, threadID)
	}
	rank := `CASE anx_unicode_trim(category) WHEN 'escalate' THEN 0 WHEN 'ask' THEN 1 WHEN 'review' THEN 2 ELSE 99 END`
	if filter.ActiveNotifications {
		clauses = append(clauses, "(i.lifecycle_ready=0 OR i.lifecycle_hidden=0)")
	}
	base := projection + " WHERE " + strings.Join(clauses, " AND ")
	order := " ORDER BY " + rank + ",trigger_at DESC,id ASC"
	query := base + order
	if filter.BeforeID != "" && filter.Limit > 0 {
		// Mixed ASC/DESC ordering cannot use a single row-value comparison.
		// Disjoint ranges each seek the index and return at most one page;
		// the final merge sorts only that bounded union, never earlier prefixes.
		ranges := []struct {
			where string
			args  []any
		}{
			{rank + "=? AND trigger_at=? AND id>?", []any{filter.BeforeCategory, filter.BeforeTrigger, filter.BeforeID}},
			{rank + "=? AND trigger_at<?", []any{filter.BeforeCategory, filter.BeforeTrigger}},
			{rank + ">?", []any{filter.BeforeCategory}},
		}
		parts := []string{}
		bound := []any{}
		for _, span := range ranges {
			parts = append(parts, "SELECT * FROM ("+base+" AND ("+span.where+")"+order+" LIMIT ?)")
			bound = append(bound, args...)
			bound = append(bound, span.args...)
			bound = append(bound, filter.Limit+1)
		}
		query = "SELECT * FROM (" + strings.Join(parts, " UNION ALL ") + ")" + order + " LIMIT ?"
		args = append(bound, filter.Limit+1)
	} else {
		if filter.BeforeID != "" {
			query = base + ` AND ((` + rank + `)>? OR ((` + rank + `)=? AND (trigger_at<? OR (trigger_at=? AND id>?))))` + order
			args = append(args, filter.BeforeCategory, filter.BeforeCategory, filter.BeforeTrigger, filter.BeforeTrigger, filter.BeforeID)
		}
		if filter.Limit > 0 {
			query += " LIMIT ?"
			args = append(args, filter.Limit+1)
		}
	}

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query derived inbox items: %w", err)
	}
	defer rows.Close()

	items := make([]DerivedInboxItem, 0)
	for rows.Next() {
		item, err := scanDerivedInboxItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate derived inbox items: %w", err)
	}

	sort.SliceStable(items, func(i int, j int) bool {
		left := items[i]
		right := items[j]
		leftOrder := derivedInboxCategoryOrder(left.Category)
		rightOrder := derivedInboxCategoryOrder(right.Category)
		if leftOrder != rightOrder {
			return leftOrder < rightOrder
		}
		if left.TriggerAt != right.TriggerAt {
			return left.TriggerAt > right.TriggerAt
		}
		return left.ID < right.ID
	})

	return items, nil
}

// GetDerivedInboxItem also serves mutation admission: batch responses need the
// stored member list to report which member was withdrawn since it was loaded.
func (s *Store) GetDerivedInboxItem(ctx context.Context, id string) (DerivedInboxItem, error) {
	return s.getDerivedInboxItem(ctx, id, false)
}

// GetOpenDerivedInboxItem is the point-read view of an open projection. A cached
// ID must stop returning an open request as soon as its source is resolved.
func (s *Store) GetOpenDerivedInboxItem(ctx context.Context, id string) (DerivedInboxItem, error) {
	return s.getDerivedInboxItem(ctx, id, true)
}

func (s *Store) getDerivedInboxItem(ctx context.Context, id string, openOnly bool) (DerivedInboxItem, error) {
	if s == nil || s.db == nil {
		return DerivedInboxItem{}, fmt.Errorf("primitives store database is not initialized")
	}

	// Keep canonical resolution admission in the same statement as the scoped
	// projection lookup. No second read or unscoped payload lookup is needed.
	resolutionFilter := ""
	if openOnly {
		resolutionFilter = ` AND NOT EXISTS (
   SELECT 1 FROM human_attention_request_resolutions r
   WHERE r.request_event_id=derived_inbox_items.source_event_id
  )`
	}
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, thread_id, category, trigger_at, due_at, has_due_at, source_event_id, source_card_id, generated_at, data_json, source_hash, lifecycle_ready
		 FROM derived_inbox_items WHERE id = ? AND `+currentReportReviewSQL+resolutionFilter,
		strings.TrimSpace(id),
	)
	item, err := scanDerivedInboxItem(row)
	if err == sql.ErrNoRows {
		return DerivedInboxItem{}, ErrNotFound
	}
	if err != nil {
		return DerivedInboxItem{}, err
	}
	return item, nil
}

type scanDerivedInboxItemRower interface {
	Scan(dest ...any) error
}

func scanDerivedInboxItem(row scanDerivedInboxItemRower) (DerivedInboxItem, error) {
	var (
		item          DerivedInboxItem
		dueAt         sql.NullString
		hasDueAt      int
		sourceEventID sql.NullString
		sourceCard    sql.NullString
		dataJSON      string
		sourceHash    sql.NullString
	)
	if err := row.Scan(
		&item.ID,
		&item.ThreadID,
		&item.Category,
		&item.TriggerAt,
		&dueAt,
		&hasDueAt,
		&sourceEventID,
		&sourceCard,
		&item.GeneratedAt,
		&dataJSON,
		&sourceHash,
		&item.LifecycleReady,
	); err != nil {
		return DerivedInboxItem{}, err
	}
	item.HasDueAt = hasDueAt != 0
	item.DueAt = dueAt.String
	item.SourceEventID = sourceEventID.String
	item.SourceCardID = sourceCard.String
	item.SourceHash = sourceHash.String
	if err := json.Unmarshal([]byte(dataJSON), &item.Data); err != nil {
		return DerivedInboxItem{}, fmt.Errorf("decode derived inbox item %s: %w", item.ID, err)
	}
	rehydrateDerivedInboxDataFromColumns(&item)
	return item, nil
}

func marshalDerivedJSON(data map[string]any, explicitHash string) (string, string, error) {
	if data == nil {
		data = map[string]any{}
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return "", "", err
	}
	sourceHash := strings.TrimSpace(explicitHash)
	if sourceHash == "" {
		sum := sha256.Sum256(encoded)
		sourceHash = hex.EncodeToString(sum[:])
	}
	return string(encoded), sourceHash, nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func InboxCategoryRank(category string) int { return derivedInboxCategoryOrder(category) }
func derivedInboxCategoryOrder(category string) int {
	switch strings.TrimSpace(category) {
	case "escalate":
		return 0
	case "ask":
		return 1
	case "review":
		return 2
	default:
		return 99
	}
}

// stripInboxDataForStore removes fields mirrored by derived_inbox_items columns from persisted JSON.
func stripInboxDataForStore(item DerivedInboxItem) map[string]any {
	var src map[string]any
	if item.Data != nil {
		src = item.Data
	} else {
		src = map[string]any{}
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	delete(out, "id")
	delete(out, "thread_id")
	delete(out, "category")
	delete(out, "trigger_at")
	delete(out, "source_event_time")
	delete(out, "generated_at")
	if item.SourceEventID != "" {
		delete(out, "source_event_id")
	}
	if item.SourceCardID != "" {
		delete(out, "card_id")
	}
	if item.HasDueAt {
		delete(out, "due_at")
	}
	return out
}

func rehydrateDerivedInboxDataFromColumns(item *DerivedInboxItem) {
	if item == nil {
		return
	}
	if item.Data == nil {
		item.Data = map[string]any{}
	}
	d := item.Data
	d["id"] = item.ID
	d["thread_id"] = item.ThreadID
	if strings.TrimSpace(fmt.Sprint(d["kind"])) == "" || d["kind"] == nil {
		d["kind"] = item.Category
	}
	if item.TriggerAt != "" {
		d["trigger_at"] = item.TriggerAt
		if _, ok := d["source_event_time"]; !ok {
			d["source_event_time"] = item.TriggerAt
		}
	}
	if se := strings.TrimSpace(item.SourceEventID); se != "" {
		d["source_event_id"] = se
	}
	if sc := strings.TrimSpace(item.SourceCardID); sc != "" {
		d["card_id"] = sc
	}
	if item.HasDueAt && item.DueAt != "" {
		d["due_at"] = item.DueAt
	}
	if gen := strings.TrimSpace(item.GeneratedAt); gen != "" {
		d["generated_at"] = gen
	}
}

func firstNonEmptyDerivedString(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}
