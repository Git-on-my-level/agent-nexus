package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func (s *Store) PutDerivedTopicProjection(ctx context.Context, projection DerivedTopicProjection) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("primitives store database is not initialized")
	}
	projection.ThreadID = strings.TrimSpace(projection.ThreadID)
	if projection.ThreadID == "" {
		return fmt.Errorf("derived thread projection thread_id is required")
	}

	persistedData := stripTopicProjectionDataForStore(projection)
	dataJSON, sourceHash, err := marshalDerivedJSON(persistedData, projection.SourceHash)
	if err != nil {
		return fmt.Errorf("marshal derived thread projection %s: %w", projection.ThreadID, err)
	}

	_, err = s.db.ExecContext(
		ctx,
		`INSERT INTO derived_topic_views(
			thread_id, stale, last_activity_at, latest_stale_exception_at,
			inbox_count, pending_decision_count, recommendation_count, decision_request_count, decision_count,
			artifact_count, open_card_count, document_count, generated_at, data_json, source_hash
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(thread_id) DO UPDATE SET
			stale = excluded.stale,
			last_activity_at = excluded.last_activity_at,
			latest_stale_exception_at = excluded.latest_stale_exception_at,
			inbox_count = excluded.inbox_count,
			pending_decision_count = excluded.pending_decision_count,
			recommendation_count = excluded.recommendation_count,
			decision_request_count = excluded.decision_request_count,
			decision_count = excluded.decision_count,
			artifact_count = excluded.artifact_count,
			open_card_count = excluded.open_card_count,
			document_count = excluded.document_count,
			generated_at = excluded.generated_at,
			data_json = excluded.data_json,
			source_hash = excluded.source_hash`,
		projection.ThreadID,
		boolToInt(projection.Stale),
		nullableString(projection.LastActivityAt),
		nullableString(projection.LatestStaleExceptionAt),
		projection.InboxCount,
		projection.PendingDecisionCount,
		projection.RecommendationCount,
		projection.DecisionRequestCount,
		projection.DecisionCount,
		projection.ArtifactCount,
		projection.OpenCardCount,
		projection.DocumentCount,
		firstNonEmptyDerivedString(projection.GeneratedAt, time.Now().UTC().Format(time.RFC3339Nano)),
		dataJSON,
		sourceHash,
	)
	if err != nil {
		return fmt.Errorf("upsert derived thread projection %s: %w", projection.ThreadID, err)
	}
	return nil
}

func (s *Store) MarkDerivedTopicProjectionDirty(ctx context.Context, threadID string, dirtyAt string) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("primitives store database is not initialized")
	}
	threadID = strings.TrimSpace(threadID)
	if threadID == "" {
		return nil
	}
	dirtyAt = firstNonEmptyDerivedString(dirtyAt, time.Now().UTC().Format(time.RFC3339Nano))

	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO derived_topic_dirty_queue(thread_id, dirty_at)
		 VALUES (?, ?)
		ON CONFLICT(thread_id) DO UPDATE SET
			dirty_at = CASE
				WHEN derived_topic_dirty_queue.dirty_at <= excluded.dirty_at THEN derived_topic_dirty_queue.dirty_at
				ELSE excluded.dirty_at
			END`,
		threadID,
		dirtyAt,
	)
	if err != nil {
		return fmt.Errorf("upsert derived thread dirty queue %s: %w", threadID, err)
	}
	return nil
}

func (s *Store) ClearDerivedTopicProjectionDirty(ctx context.Context, threadID string) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("primitives store database is not initialized")
	}
	threadID = strings.TrimSpace(threadID)
	if threadID == "" {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM derived_topic_dirty_queue WHERE thread_id = ?`, threadID); err != nil {
		return fmt.Errorf("delete derived thread dirty queue %s: %w", threadID, err)
	}
	return nil
}

func (s *Store) ListDerivedTopicProjectionDirtyEntries(ctx context.Context, limit int, now time.Time) ([]DerivedTopicProjectionDirtyEntry, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("primitives store database is not initialized")
	}
	if limit <= 0 {
		return []DerivedTopicProjectionDirtyEntry{}, nil
	}

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT thread_id, dirty_at
		   FROM (
				SELECT q.thread_id, q.dirty_at
				  FROM derived_topic_dirty_queue q
				  LEFT JOIN topic_projection_refresh_status r ON r.thread_id = q.thread_id
				 WHERE COALESCE(r.retry_after, 0) <= ?
				UNION ALL
				SELECT s.thread_id,
				       COALESCE(NULLIF(TRIM(s.queued_at), ''), NULLIF(TRIM(s.started_at), ''), NULLIF(TRIM(s.last_error_at), ''), s.updated_at) AS dirty_at
				  FROM topic_projection_refresh_status s
				 WHERE s.desired_generation > s.materialized_generation
				   AND s.retry_after <= ?
				   AND NOT EXISTS (
						SELECT 1
						  FROM derived_topic_dirty_queue q
						 WHERE q.thread_id = s.thread_id
				   )
		   )
		  ORDER BY dirty_at ASC, thread_id ASC
		  LIMIT ?`,
		now.UnixMilli(), now.UnixMilli(), limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query derived thread dirty queue: %w", err)
	}
	defer rows.Close()

	entries := make([]DerivedTopicProjectionDirtyEntry, 0, limit)
	for rows.Next() {
		var entry DerivedTopicProjectionDirtyEntry
		if err := rows.Scan(&entry.ThreadID, &entry.DirtyAt); err != nil {
			return nil, fmt.Errorf("scan derived thread dirty queue: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate derived thread dirty queue: %w", err)
	}
	return entries, nil
}

func (s *Store) GetDerivedTopicProjectionQueueStats(ctx context.Context) (DerivedTopicProjectionQueueStats, error) {
	if s == nil || s.db == nil {
		return DerivedTopicProjectionQueueStats{}, fmt.Errorf("primitives store database is not initialized")
	}

	var (
		stats         DerivedTopicProjectionQueueStats
		oldestDirtyAt sql.NullString
	)
	if err := s.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*), MIN(dirty_at)
		   FROM (
				SELECT q.thread_id, q.dirty_at
				  FROM derived_topic_dirty_queue q
				UNION ALL
				SELECT s.thread_id,
				       COALESCE(NULLIF(TRIM(s.queued_at), ''), NULLIF(TRIM(s.started_at), ''), NULLIF(TRIM(s.last_error_at), ''), s.updated_at) AS dirty_at
				  FROM topic_projection_refresh_status s
				 WHERE s.desired_generation > s.materialized_generation
				   AND NOT EXISTS (
						SELECT 1
						  FROM derived_topic_dirty_queue q
						 WHERE q.thread_id = s.thread_id
				   )
		   ) pending`,
	).Scan(&stats.PendingCount, &oldestDirtyAt); err != nil {
		return DerivedTopicProjectionQueueStats{}, fmt.Errorf("query derived thread dirty queue stats: %w", err)
	}
	stats.OldestDirtyAt = oldestDirtyAt.String
	return stats, nil
}

func (s *Store) GetDerivedTopicProjection(ctx context.Context, threadID string) (DerivedTopicProjection, error) {
	if s == nil || s.db == nil {
		return DerivedTopicProjection{}, fmt.Errorf("primitives store database is not initialized")
	}
	row := s.db.QueryRowContext(
		ctx,
		`SELECT thread_id, stale, last_activity_at, latest_stale_exception_at,
		        inbox_count, pending_decision_count, recommendation_count, decision_request_count, decision_count,
		        artifact_count, open_card_count, document_count, generated_at, data_json, source_hash
		   FROM derived_topic_views
		  WHERE thread_id = ?`,
		strings.TrimSpace(threadID),
	)
	projection, err := scanDerivedTopicProjection(row)
	if err == sql.ErrNoRows {
		return DerivedTopicProjection{}, ErrNotFound
	}
	if err != nil {
		return DerivedTopicProjection{}, err
	}
	return projection, nil
}

func (s *Store) ListDerivedTopicProjections(ctx context.Context, threadIDs []string) (map[string]DerivedTopicProjection, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("primitives store database is not initialized")
	}

	threadIDs = uniqueNormalizedStrings(threadIDs)
	if len(threadIDs) == 0 {
		return map[string]DerivedTopicProjection{}, nil
	}

	placeholders := make([]string, 0, len(threadIDs))
	args := make([]any, 0, len(threadIDs))
	for _, threadID := range threadIDs {
		placeholders = append(placeholders, "?")
		args = append(args, threadID)
	}

	query := `SELECT thread_id, stale, last_activity_at, latest_stale_exception_at,
		        inbox_count, pending_decision_count, recommendation_count, decision_request_count, decision_count,
		        artifact_count, open_card_count, document_count, generated_at, data_json, source_hash
		   FROM derived_topic_views
		  WHERE thread_id IN (` + strings.Join(placeholders, ", ") + `)`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query derived thread projections: %w", err)
	}
	defer rows.Close()

	out := make(map[string]DerivedTopicProjection, len(threadIDs))
	for rows.Next() {
		projection, err := scanDerivedTopicProjection(rows)
		if err != nil {
			return nil, err
		}
		out[projection.ThreadID] = projection
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate derived thread projections: %w", err)
	}
	return out, nil
}

func scanDerivedTopicProjection(row scanDerivedInboxItemRower) (DerivedTopicProjection, error) {
	var (
		projection             DerivedTopicProjection
		stale                  int
		lastActivityAt         sql.NullString
		latestStaleExceptionAt sql.NullString
		dataJSON               string
		sourceHash             sql.NullString
	)
	if err := row.Scan(
		&projection.ThreadID,
		&stale,
		&lastActivityAt,
		&latestStaleExceptionAt,
		&projection.InboxCount,
		&projection.PendingDecisionCount,
		&projection.RecommendationCount,
		&projection.DecisionRequestCount,
		&projection.DecisionCount,
		&projection.ArtifactCount,
		&projection.OpenCardCount,
		&projection.DocumentCount,
		&projection.GeneratedAt,
		&dataJSON,
		&sourceHash,
	); err != nil {
		return DerivedTopicProjection{}, err
	}
	projection.Stale = stale != 0
	projection.LastActivityAt = lastActivityAt.String
	projection.LatestStaleExceptionAt = latestStaleExceptionAt.String
	projection.SourceHash = sourceHash.String
	if err := json.Unmarshal([]byte(dataJSON), &projection.Data); err != nil {
		return DerivedTopicProjection{}, fmt.Errorf("decode derived thread projection %s: %w", projection.ThreadID, err)
	}
	rehydrateTopicProjectionDataFromColumns(&projection)
	return projection, nil
}

// stripTopicProjectionDataForStore removes fields mirrored by derived_topic_views columns from persisted JSON.
func stripTopicProjectionDataForStore(p DerivedTopicProjection) map[string]any {
	var src map[string]any
	if p.Data != nil {
		src = p.Data
	} else {
		src = map[string]any{}
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	delete(out, "thread_id")
	delete(out, "stale")
	delete(out, "last_activity_at")
	delete(out, "latest_stale_exception_at")
	delete(out, "inbox_count")
	delete(out, "pending_decision_count")
	delete(out, "recommendation_count")
	delete(out, "decision_request_count")
	delete(out, "decision_count")
	delete(out, "artifact_count")
	delete(out, "open_card_count")
	delete(out, "document_count")
	delete(out, "generated_at")
	return out
}

func rehydrateTopicProjectionDataFromColumns(p *DerivedTopicProjection) {
	if p == nil {
		return
	}
	if p.Data == nil {
		p.Data = map[string]any{}
	}
	d := p.Data
	d["thread_id"] = p.ThreadID
	d["stale"] = p.Stale
	d["last_activity_at"] = p.LastActivityAt
	d["latest_stale_exception_at"] = p.LatestStaleExceptionAt
	d["inbox_count"] = p.InboxCount
	d["pending_decision_count"] = p.PendingDecisionCount
	d["recommendation_count"] = p.RecommendationCount
	d["decision_request_count"] = p.DecisionRequestCount
	d["decision_count"] = p.DecisionCount
	d["artifact_count"] = p.ArtifactCount
	d["open_card_count"] = p.OpenCardCount
	if _, ok := d["open_work_item_count"]; !ok {
		d["open_work_item_count"] = p.OpenCardCount
	}
	d["document_count"] = p.DocumentCount
	d["generated_at"] = p.GeneratedAt
}
