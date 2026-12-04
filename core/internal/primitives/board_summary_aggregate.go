package primitives

import (
	"agent-nexus-core/internal/resourceaccess"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// boardSummaryCounts is one board's membership rollup. Counts follow the
// scoped cards relation, so a hidden membership never contributes.
type boardSummaryCounts struct {
	columns                  map[string]int
	total                    int
	unresolved               int
	resolved                 int
	overdue                  int
	dueSoon                  int
	blocked                  int
	latestCardActivity       string
	parents                  int
	stale                    int
	documentCount            int
	latestProjectionActivity string
}

// aggregateBoardCardStats counts primary-board membership without hydrating
// card bodies or materializing the cards shadow. Hidden boards are omitted by
// the caller. A reader with denial roots subtracts admission-owner card ids
// so a revoked or inherited-private card on a visible board does not count.
func (s *Store) aggregateBoardCardStats(ctx context.Context, boardIDs []string, now time.Time) (map[string]boardSummaryCounts, error) {
	out := map[string]boardSummaryCounts{}
	if len(boardIDs) == 0 {
		return out, nil
	}
	hide, err := s.readerHidesCards(ctx)
	if err != nil {
		return nil, err
	}
	nowTS := now.UTC().Format(time.RFC3339Nano)
	horizonTS := now.UTC().Add(boardSummaryRiskHorizon).Format(time.RFC3339Nano)
	for _, boardID := range boardIDs {
		if err := s.aggregateOneBoard(ctx, out, boardID, nowTS, horizonTS, hide); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// readerHidesCards is true when this reader has a denial root. Owners of every
// root skip the admission probe; everyone else subtracts denied card ids.
func (s *Store) readerHidesCards(ctx context.Context) (bool, error) {
	scope, ok := accessScopeFrom(ctx)
	if !ok {
		return false, nil
	}
	constraint := "unconditional=1"
	args := []any{}
	if scope.ActorID == "" || scope.ActorID != scope.PMActorID {
		constraint = "(unconditional=1 OR owner<>?)"
		args = append(args, scope.ActorID)
	}
	query := `SELECT EXISTS(SELECT 1 FROM main.resource_access_admission_root_owners WHERE ` + constraint + ` LIMIT 1)`
	if s.pinnedPrivateAccessSettled(ctx) {
		query = "SELECT " + privateAccessActive(scope)
		args = nil
	} else if privateAccessReader(ctx) {
		legacy := "EXISTS(SELECT 1 FROM main.resource_access_admission_root_owners r WHERE " + candidateRootConstraintSQL(scope, "r") + ")"
		query = "SELECT " + privateAccessInlineDecision(choosePrivateAccess("'board_rollup'", legacy, "NOT ("+privateAccessReady+") OR "+privateAccessActive(scope)))
		args = nil
	}
	var hides bool
	err := s.db.QueryRowContext(ctx, query, args...).Scan(&hides)
	if err != nil {
		return false, fmt.Errorf("board summary denial roots: %w", err)
	}
	return hides, nil
}

// cardDenialSQL matches one card id against the reader's admission owners.
// The SQL must not name the cards relation; that would materialize its shadow.
func cardDenialSQL(ctx context.Context, idExpr string, settled bool) (string, []any) {
	constraint, args := cardDenialConstraint(ctx)
	if constraint == "" {
		return "0", nil
	}
	base := `EXISTS (SELECT 1 FROM main.resource_access_admission_owners r WHERE r.ledger=(` + admissionLedgerSQL + `) AND r.kind='card' AND r.id=` + idExpr
	if privateAccessReader(ctx) {
		scope, _ := accessScopeFrom(ctx)
		if settled {
			return "NOT (" + privateAccessOwnerVisible(scope, "'card'", idExpr) + ")", nil
		}
		canonical := base + " AND (" + candidateRootConstraintSQL(scope, "r") + "))"
		next := "NOT (" + privateAccessVisible(scope, "'card'", idExpr) + ")"
		return privateAccessInlineDecision(choosePrivateAccess("'card'", canonical, next)), nil
	}
	return base + " AND " + constraint + ")", args
}

func cardDenialConstraint(ctx context.Context) (string, []any) {
	scope, ok := accessScopeFrom(ctx)
	if !ok {
		return "", nil
	}
	if scope.ActorID == "" || scope.ActorID != scope.PMActorID {
		return "(r.unconditional=1 OR r.owner<>?)", []any{scope.ActorID}
	}
	return "r.unconditional=1", nil
}

func (s *Store) aggregateOneBoard(ctx context.Context, out map[string]boardSummaryCounts, boardID, nowTS, horizonTS string, hideDenied bool) error {
	// Column counts use the narrow board/column index. Due and resolution are
	// read only for the rows that can change risk or closed-done state.
	settled := s.pinnedPrivateAccessSettled(ctx)
	query := `SELECT column_key, n FROM main.board_column_counts WHERE board_id = ?`
	if _, scoped := accessScopeFrom(ctx); scoped && privateAccessReader(ctx) && !settled {
		query += " AND " + privateAccessInlineDecision("NOT ("+privateAccessOn+") OR "+privateAccessReady+" OR COALESCE("+resourceaccess.CompactReaderSQL+",0)")
	}
	rows, err := s.db.QueryContext(ctx, query, boardID)
	if err != nil {
		return fmt.Errorf("aggregate board columns: %w", err)
	}
	stat := out[boardID]
	if stat.columns == nil {
		stat.columns = map[string]int{}
	}
	for rows.Next() {
		var column string
		var n int
		if err := rows.Scan(&column, &n); err != nil {
			rows.Close()
			return fmt.Errorf("scan board columns: %w", err)
		}
		stat.columns[column] += n
		stat.total += n
		if column != "done" {
			stat.unresolved += n
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if hideDenied {
		if err := s.subtractDeniedBoardCards(ctx, &stat, boardID); err != nil {
			return err
		}
	}

	doneSQL := `SELECT CASE TRIM(COALESCE(resolution, ''))
		WHEN 'completed' THEN 'done' WHEN 'superseded' THEN 'done' WHEN 'unresolved' THEN '' ELSE TRIM(COALESCE(resolution, '')) END,
		COUNT(*)
		FROM main.board_rollup_done WHERE board_id = ?`
	doneArgs := []any{boardID}
	if hideDenied {
		pred, predArgs := cardDenialSQL(ctx, "board_rollup_done.id", settled)
		doneSQL += ` AND NOT ` + pred
		doneArgs = append(doneArgs, predArgs...)
	}
	doneSQL += ` GROUP BY 1`
	doneRows, err := s.db.QueryContext(ctx, doneSQL, doneArgs...)
	if err != nil {
		return fmt.Errorf("aggregate done board cards: %w", err)
	}
	for doneRows.Next() {
		var resolution string
		var n int
		if err := doneRows.Scan(&resolution, &n); err != nil {
			doneRows.Close()
			return err
		}
		if resolution == "done" {
			stat.resolved += n
		} else {
			stat.unresolved += n
		}
	}
	if err := doneRows.Err(); err != nil {
		doneRows.Close()
		return err
	}
	doneRows.Close()

	now, err := time.Parse(time.RFC3339Nano, nowTS)
	if err != nil {
		return err
	}
	horizon, err := time.Parse(time.RFC3339Nano, horizonTS)
	if err != nil {
		return err
	}
	dueSQL := `SELECT COALESCE(NULLIF(TRIM(column_key), ''), 'backlog'), due_at,
		CASE TRIM(COALESCE(resolution, '')) WHEN 'completed' THEN 'done' WHEN 'superseded' THEN 'done' WHEN 'unresolved' THEN '' ELSE TRIM(COALESCE(resolution, '')) END
		FROM main.board_rollup_dues WHERE board_id = ?`
	dueArgs := []any{boardID}
	if hideDenied {
		pred, predArgs := cardDenialSQL(ctx, "board_rollup_dues.id", settled)
		dueSQL += ` AND NOT ` + pred
		dueArgs = append(dueArgs, predArgs...)
	}
	dueRows, err := s.db.QueryContext(ctx, dueSQL, dueArgs...)
	if err != nil {
		return fmt.Errorf("aggregate board dues: %w", err)
	}
	defer dueRows.Close()
	overdueBlocked := 0
	for dueRows.Next() {
		var column, due, resolution string
		if err := dueRows.Scan(&column, &due, &resolution); err != nil {
			return err
		}
		if column == "done" && resolution == "done" {
			continue
		}
		switch dueRisk(column, due, now, horizon) {
		case "overdue":
			if column == "blocked" {
				overdueBlocked++
			} else {
				stat.overdue++
			}
		case "due_soon":
			stat.dueSoon++
		}
	}
	if err := dueRows.Err(); err != nil {
		return err
	}
	stat.overdue += overdueBlocked
	if blocked := stat.columns["blocked"]; blocked > overdueBlocked {
		stat.blocked += blocked - overdueBlocked
	}
	parentSQL := `SELECT COUNT(*) FROM main.board_rollup_parents WHERE board_id = ?`
	parentArgs := []any{boardID}
	if hideDenied {
		pred, predArgs := cardDenialSQL(ctx, "board_rollup_parents.id", settled)
		parentSQL += ` AND NOT ` + pred
		parentArgs = append(parentArgs, predArgs...)
	}
	parentRows, err := s.db.QueryContext(ctx, parentSQL, parentArgs...)
	if err != nil {
		return fmt.Errorf("aggregate board parents: %w", err)
	}
	defer parentRows.Close()
	if parentRows.Next() {
		if err := parentRows.Scan(&stat.parents); err != nil {
			return err
		}
	}
	out[boardID] = stat
	return parentRows.Err()
}

func (s *Store) subtractDeniedBoardCards(ctx context.Context, stat *boardSummaryCounts, boardID string) error {
	constraint, args := cardDenialConstraint(ctx)
	if constraint == "" {
		return nil
	}
	// CROSS JOIN keeps the owner index on the left. Probing placed rows by id
	// avoids scanning every card on the board.
	query := `SELECT v.column_key, COUNT(DISTINCT r.id)
		FROM main.resource_access_admission_owners r
		CROSS JOIN main.board_rollup_placed v ON v.id = r.id AND v.board_id = ?
		WHERE r.ledger = (` + admissionLedgerSQL + `) AND r.kind = 'card' AND ` + constraint + `
		GROUP BY v.column_key`
	if privateAccessReader(ctx) {
		scope, _ := accessScopeFrom(ctx)
		source := `SELECT id FROM (` + privateAccessDeniedLabels(scope) + `) WHERE kind='card'`
		if !s.pinnedPrivateAccessSettled(ctx) {
			denied := candidateRootConstraintSQL(scope, "r")
			source += `
				UNION ALL SELECT r.id FROM main.resource_access_admission_owners r
				WHERE NOT (` + privateAccessOn + `) AND r.ledger=(` + admissionLedgerSQL + `) AND r.kind='card' AND (` + denied + `)
				UNION ALL SELECT id FROM (` + privateAccessPendingRows(scope) + `) WHERE kind='card'`
		}
		query = "WITH " + privateAccessSettingsCTE + `, denied_cards(id) AS NOT MATERIALIZED (` + source + `)
			SELECT v.column_key,COUNT(DISTINCT r.id) FROM denied_cards r
			CROSS JOIN main.board_rollup_placed v ON v.id=r.id AND v.board_id=? GROUP BY v.column_key`
		args = nil
	}
	rows, err := s.db.QueryContext(ctx, query, append([]any{boardID}, args...)...)
	if err != nil {
		return fmt.Errorf("subtract denied board cards: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var column string
		var n int
		if err := rows.Scan(&column, &n); err != nil {
			return err
		}
		if n > stat.columns[column] {
			n = stat.columns[column]
		}
		stat.columns[column] -= n
		stat.total -= n
		if column != "done" {
			stat.unresolved -= n
		}
	}
	return rows.Err()
}

func dueRisk(column, due string, now, horizon time.Time) string {
	parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(due))
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, strings.TrimSpace(due))
		if err != nil {
			if column == "blocked" {
				return "blocked"
			}
			return ""
		}
	}
	if column == "blocked" {
		if !parsed.After(horizon) && parsed.Before(now) {
			return "overdue"
		}
		return "blocked"
	}
	if parsed.After(horizon) {
		return ""
	}
	if parsed.Before(now) {
		return "overdue"
	}
	return "due_soon"
}

func (s *Store) boardSummaryThreadStats(ctx context.Context, boards []boardRow, stats map[string]boardSummaryCounts) error {
	threads := map[string]struct{}{}
	boardsByThread := map[string][]string{}
	for _, board := range boards {
		threadID := strings.TrimSpace(board.ThreadID)
		if threadID == "" {
			continue
		}
		threads[threadID] = struct{}{}
		boardsByThread[threadID] = append(boardsByThread[threadID], board.ID)
	}
	needParents := false
	for _, stat := range stats {
		if stat.parents > 0 {
			needParents = true
			break
		}
	}
	if needParents {
		ids := make([]string, 0, len(boards))
		for _, board := range boards {
			ids = append(ids, board.ID)
		}
		encoded, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		parentSQL := `SELECT board_id, parent_thread_id
			FROM main.board_rollup_parents
			WHERE board_id IN (SELECT value FROM json_each(?))`
		parentArgs := []any{string(encoded)}
		if hide, err := s.readerHidesCards(ctx); err != nil {
			return err
		} else if hide {
			pred, predArgs := cardDenialSQL(ctx, "board_rollup_parents.id", s.pinnedPrivateAccessSettled(ctx))
			parentSQL += ` AND NOT ` + pred
			parentArgs = append(parentArgs, predArgs...)
		}
		rows, err := s.db.QueryContext(ctx, parentSQL, parentArgs...)
		if err != nil {
			return fmt.Errorf("query board parent threads: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var boardID, threadID string
			if err := rows.Scan(&boardID, &threadID); err != nil {
				return fmt.Errorf("scan board parent thread: %w", err)
			}
			threadID = strings.TrimSpace(threadID)
			if threadID == "" {
				continue
			}
			threads[threadID] = struct{}{}
			boardsByThread[threadID] = append(boardsByThread[threadID], boardID)
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	if len(threads) == 0 {
		return nil
	}
	ids := make([]string, 0, len(threads))
	for threadID := range threads {
		ids = append(ids, threadID)
	}
	projections, err := s.ListDerivedTopicProjections(ctx, ids)
	if err != nil {
		return err
	}
	seenDoc := map[string]map[string]struct{}{}
	staleThreads := map[string]bool{}
	for threadID, projection := range projections {
		if projection.Stale {
			staleThreads[threadID] = true
		}
		for _, boardID := range boardsByThread[threadID] {
			if seenDoc[boardID] == nil {
				seenDoc[boardID] = map[string]struct{}{}
			}
			if _, ok := seenDoc[boardID][threadID]; ok {
				continue
			}
			seenDoc[boardID][threadID] = struct{}{}
			stat := stats[boardID]
			stat.documentCount += projection.DocumentCount
			stat.latestProjectionActivity = maxRFC3339Timestamp(stat.latestProjectionActivity, projection.LastActivityAt)
			stats[boardID] = stat
		}
	}
	if len(staleThreads) == 0 {
		return nil
	}
	return s.countStaleOpenCards(ctx, boards, staleThreads, stats)
}

func (s *Store) countStaleOpenCards(ctx context.Context, boards []boardRow, staleThreads map[string]bool, stats map[string]boardSummaryCounts) error {
	ids := make([]string, 0, len(staleThreads))
	for threadID := range staleThreads {
		ids = append(ids, threadID)
	}
	encodedThreads, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	boardIDs := make([]string, 0, len(boards))
	for _, board := range boards {
		boardIDs = append(boardIDs, board.ID)
	}
	encodedBoards, err := json.Marshal(boardIDs)
	if err != nil {
		return err
	}
	col := `COALESCE(NULLIF(TRIM(json_extract(re.metadata_json, '$.column_key')), ''), ?)`
	resolution := `CASE TRIM(COALESCE(c.resolution, ''))
		WHEN 'completed' THEN 'done'
		WHEN 'superseded' THEN 'done'
		WHEN 'unresolved' THEN ''
		ELSE TRIM(COALESCE(c.resolution, ''))
	END`
	open := `CASE WHEN ` + col + ` <> 'done' THEN 1 WHEN ` + resolution + ` = 'done' THEN 0 ELSE 1 END`
	rows, err := s.db.QueryContext(ctx, `SELECT re.source_id, COUNT(*)
		FROM main.ref_edges re
		JOIN cards c ON c.id = re.target_id
		WHERE re.source_type = 'board' AND re.edge_type = ? AND re.target_type = 'card'
			AND re.source_id IN (SELECT value FROM json_each(?))
			AND c.archived_at IS NULL AND c.trashed_at IS NULL
			AND TRIM(COALESCE(c.parent_thread_id, '')) IN (SELECT value FROM json_each(?))
			AND `+open+` = 1
		GROUP BY re.source_id`, refEdgeTypeBoardCard, string(encodedBoards), string(encodedThreads), boardDefaultColumn)
	if err != nil {
		return fmt.Errorf("count stale board cards: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var boardID string
		var n int
		if err := rows.Scan(&boardID, &n); err != nil {
			return fmt.Errorf("scan stale board cards: %w", err)
		}
		stat := stats[boardID]
		stat.stale += n
		stats[boardID] = stat
	}
	return rows.Err()
}
