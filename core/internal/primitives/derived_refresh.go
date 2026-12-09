package primitives

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
)

func (s *Store) MarkTopicProjectionsDirty(ctx context.Context, threadIDs []string, queuedAt time.Time) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("primitives store database is not initialized")
	}

	threadIDs = uniqueNormalizedStrings(threadIDs)
	if len(threadIDs) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin projection refresh dirty transaction: %w", err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			log.Printf("tx rollback failed: %v", err)
		}
	}()

	if err := markTopicProjectionsDirtyTx(ctx, tx, threadIDs, queuedAt); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit projection refresh dirty transaction: %w", err)
	}
	return nil
}

// markTopicProjectionsDirtyTx shares the canonical write's commit boundary.
// Generations describe invalidation, leaving projection implementation/replay independent.
func markTopicProjectionsDirtyTx(ctx context.Context, tx *accessTx, threadIDs []string, queuedAt time.Time) error {
	threadIDs = uniqueNormalizedStrings(threadIDs)
	queuedAtText := queuedAt.UTC().Format(time.RFC3339Nano)
	for _, threadID := range threadIDs {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO derived_topic_dirty_queue(thread_id, dirty_at)
			 VALUES (?, ?)
			ON CONFLICT(thread_id) DO UPDATE SET
				dirty_at = CASE
					WHEN derived_topic_dirty_queue.dirty_at <= excluded.dirty_at THEN derived_topic_dirty_queue.dirty_at
					ELSE excluded.dirty_at
				END`,
			threadID,
			queuedAtText,
		); err != nil {
			return fmt.Errorf("mark derived thread projection %s dirty: %w", threadID, err)
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO topic_projection_refresh_status(
				thread_id, desired_generation, materialized_generation, queued_at, updated_at
			) VALUES (?, 1, 0, ?, ?)
			ON CONFLICT(thread_id) DO UPDATE SET
				desired_generation = topic_projection_refresh_status.desired_generation + 1,
				queued_at = CASE
					WHEN topic_projection_refresh_status.queued_at IS NULL OR topic_projection_refresh_status.queued_at > excluded.queued_at THEN excluded.queued_at
					ELSE topic_projection_refresh_status.queued_at
				END,
				updated_at = excluded.updated_at`,
			threadID,
			queuedAtText,
			queuedAtText,
		); err != nil {
			return fmt.Errorf("mark thread projection %s dirty: %w", threadID, err)
		}
	}

	return nil
}

func (s *Store) RequeueTopicProjectionRefresh(ctx context.Context, threadID string, queuedAt time.Time) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("primitives store database is not initialized")
	}

	threadID = strings.TrimSpace(threadID)
	if threadID == "" {
		return nil
	}

	queuedAtText := queuedAt.UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin projection refresh requeue transaction: %w", err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			log.Printf("tx rollback failed: %v", err)
		}
	}()

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO derived_topic_dirty_queue(thread_id, dirty_at)
		 VALUES (?, ?)
		ON CONFLICT(thread_id) DO UPDATE SET
			dirty_at = CASE
				WHEN derived_topic_dirty_queue.dirty_at <= excluded.dirty_at THEN derived_topic_dirty_queue.dirty_at
				ELSE excluded.dirty_at
			END`,
		threadID,
		queuedAtText,
	); err != nil {
		return fmt.Errorf("requeue derived thread projection %s: %w", threadID, err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO topic_projection_refresh_status(
			thread_id, desired_generation, materialized_generation, queued_at, updated_at
		) VALUES (?, 1, 0, ?, ?)
		ON CONFLICT(thread_id) DO UPDATE SET
			queued_at = CASE
				WHEN topic_projection_refresh_status.queued_at IS NULL OR topic_projection_refresh_status.queued_at > excluded.queued_at THEN excluded.queued_at
				ELSE topic_projection_refresh_status.queued_at
			END,
			updated_at = excluded.updated_at`,
		threadID,
		queuedAtText,
		queuedAtText,
	); err != nil {
		return fmt.Errorf("requeue thread projection %s: %w", threadID, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit projection refresh requeue transaction: %w", err)
	}
	return nil
}

func (s *Store) MarkTopicProjectionRefreshStarted(ctx context.Context, threadID string, startedAt time.Time) (int64, error) {
	if s == nil || s.db == nil {
		return 0, fmt.Errorf("primitives store database is not initialized")
	}

	threadID = strings.TrimSpace(threadID)
	if threadID == "" {
		return 0, nil
	}

	startedAtText := startedAt.UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin projection refresh started transaction: %w", err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			log.Printf("tx rollback failed: %v", err)
		}
	}()

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO topic_projection_refresh_status(
			thread_id, desired_generation, materialized_generation, updated_at
		) VALUES (?, 0, 0, ?)
		ON CONFLICT(thread_id) DO NOTHING`,
		threadID,
		startedAtText,
	); err != nil {
		return 0, fmt.Errorf("ensure thread projection %s refresh status: %w", threadID, err)
	}

	var (
		desiredGeneration      int64
		materializedGeneration int64
	)
	if err := tx.QueryRowContext(
		ctx,
		`SELECT desired_generation, materialized_generation
		   FROM topic_projection_refresh_status
		  WHERE thread_id = ?`,
		threadID,
	).Scan(&desiredGeneration, &materializedGeneration); err != nil {
		return 0, fmt.Errorf("load thread projection %s generations: %w", threadID, err)
	}
	if desiredGeneration <= materializedGeneration {
		if _, err := tx.ExecContext(
			ctx,
			`UPDATE topic_projection_refresh_status
			    SET in_progress_generation = NULL,
			        updated_at = ?
			  WHERE thread_id = ?`,
			startedAtText,
			threadID,
		); err != nil {
			return 0, fmt.Errorf("clear redundant thread projection %s refresh start: %w", threadID, err)
		}
		if err := tx.Commit(); err != nil {
			return 0, fmt.Errorf("commit redundant projection refresh started transaction: %w", err)
		}
		return 0, nil
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE topic_projection_refresh_status
		    SET in_progress_generation = ?,
		        started_at = ?,
		        updated_at = ?
		  WHERE thread_id = ?`,
		desiredGeneration,
		startedAtText,
		startedAtText,
		threadID,
	); err != nil {
		return 0, fmt.Errorf("mark thread projection %s refresh started: %w", threadID, err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit projection refresh started transaction: %w", err)
	}
	return desiredGeneration, nil
}

func (s *Store) GetTopicProjectionRefreshStatuses(ctx context.Context, threadIDs []string) (map[string]TopicProjectionRefreshStatus, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("primitives store database is not initialized")
	}

	threadIDs = uniqueNormalizedStrings(threadIDs)
	if len(threadIDs) == 0 {
		return map[string]TopicProjectionRefreshStatus{}, nil
	}

	placeholders := make([]string, 0, len(threadIDs))
	args := make([]any, 0, len(threadIDs))
	for _, threadID := range threadIDs {
		placeholders = append(placeholders, "?")
		args = append(args, threadID)
	}

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT thread_id, desired_generation, materialized_generation, in_progress_generation, queued_at, started_at, completed_at, last_error_at, last_error
		   FROM topic_projection_refresh_status
		  WHERE thread_id IN (`+strings.Join(placeholders, ", ")+`)`,
		args...,
	)
	if err != nil {
		return nil, fmt.Errorf("query thread projection refresh status: %w", err)
	}
	defer rows.Close()

	out := make(map[string]TopicProjectionRefreshStatus, len(threadIDs))
	for rows.Next() {
		status, err := scanTopicProjectionRefreshStatus(rows)
		if err != nil {
			return nil, err
		}
		out[status.ThreadID] = status
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate thread projection refresh status: %w", err)
	}
	return out, nil
}

func (s *Store) MarkTopicProjectionRefreshSucceeded(ctx context.Context, threadID string, completedGeneration int64, completedAt time.Time) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("primitives store database is not initialized")
	}

	threadID = strings.TrimSpace(threadID)
	if threadID == "" || completedGeneration <= 0 {
		return nil
	}

	completedAtText := completedAt.UTC().Format(time.RFC3339Nano)
	if _, err := s.db.ExecContext(
		ctx,
		`INSERT INTO topic_projection_refresh_status(
			thread_id, desired_generation, materialized_generation, completed_at, updated_at
		) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(thread_id) DO UPDATE SET
			materialized_generation = CASE
				WHEN topic_projection_refresh_status.materialized_generation < excluded.materialized_generation THEN excluded.materialized_generation
				ELSE topic_projection_refresh_status.materialized_generation
			END,
			in_progress_generation = CASE
				WHEN COALESCE(topic_projection_refresh_status.in_progress_generation, 0) <= excluded.materialized_generation THEN NULL
				ELSE topic_projection_refresh_status.in_progress_generation
			END,
			queued_at = CASE
				WHEN topic_projection_refresh_status.desired_generation <= CASE
					WHEN topic_projection_refresh_status.materialized_generation < excluded.materialized_generation THEN excluded.materialized_generation
					ELSE topic_projection_refresh_status.materialized_generation
				END THEN NULL
				ELSE topic_projection_refresh_status.queued_at
			END,
			completed_at = excluded.completed_at,
			failure_count = 0,
			retry_after = 0,
			last_error = NULL,
			last_error_at = NULL,
			updated_at = excluded.updated_at`,
		threadID,
		completedGeneration,
		completedGeneration,
		completedAtText,
		completedAtText,
	); err != nil {
		return fmt.Errorf("mark thread projection %s refresh succeeded: %w", threadID, err)
	}
	return nil
}

func (s *Store) MarkTopicProjectionRefreshFailed(ctx context.Context, threadID string, failedGeneration int64, failedAt time.Time, message string) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("primitives store database is not initialized")
	}

	threadID = strings.TrimSpace(threadID)
	if threadID == "" {
		return nil
	}

	failedAtText := failedAt.UTC().Format(time.RFC3339Nano)
	message = strings.TrimSpace(message)
	if _, err := s.db.ExecContext(
		ctx,
		`INSERT INTO topic_projection_refresh_status(
			thread_id, desired_generation, materialized_generation, last_error_at, last_error, updated_at, failure_count, retry_after
		) VALUES (?, 1, 0, ?, ?, ?, 1, ?)
		ON CONFLICT(thread_id) DO UPDATE SET
			in_progress_generation = CASE
				WHEN ? > 0 AND COALESCE(topic_projection_refresh_status.in_progress_generation, 0) <= ? THEN NULL
				ELSE topic_projection_refresh_status.in_progress_generation
			END,
			failure_count = MIN(topic_projection_refresh_status.failure_count + 1, 7),
			retry_after = ? + MIN(5000 * (1 << MIN(topic_projection_refresh_status.failure_count, 6)), 300000),
			last_error_at = excluded.last_error_at,
			last_error = excluded.last_error,
			updated_at = excluded.updated_at`,
		threadID,
		failedAtText,
		message,
		failedAtText,
		failedAt.Add(5*time.Second).UnixMilli(),
		failedGeneration,
		failedGeneration,
		failedAt.UnixMilli(),
	); err != nil {
		return fmt.Errorf("mark thread projection %s refresh failed: %w", threadID, err)
	}
	return nil
}

func scanTopicProjectionRefreshStatus(row scanDerivedInboxItemRower) (TopicProjectionRefreshStatus, error) {
	var (
		status               TopicProjectionRefreshStatus
		inProgressGeneration sql.NullInt64
		queuedAt             sql.NullString
		startedAt            sql.NullString
		lastCompletedAt      sql.NullString
		lastErrorAt          sql.NullString
		lastError            sql.NullString
	)
	if err := row.Scan(
		&status.ThreadID,
		&status.DesiredGeneration,
		&status.MaterializedGeneration,
		&inProgressGeneration,
		&queuedAt,
		&startedAt,
		&lastCompletedAt,
		&lastErrorAt,
		&lastError,
	); err != nil {
		return TopicProjectionRefreshStatus{}, err
	}
	if inProgressGeneration.Valid {
		value := inProgressGeneration.Int64
		status.InProgressGeneration = &value
	}
	status.QueuedAt = queuedAt.String
	status.StartedAt = startedAt.String
	status.LastCompletedAt = lastCompletedAt.String
	status.LastErrorAt = lastErrorAt.String
	status.LastErrorMessage = lastError.String
	return status, nil
}
