package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// All standing ask cards use one ordinary board. Its cards enter Unsorted.
// It grants no access: the board is loaded through the caller's scoped transaction
// on every use. Allocation, pointer replacement, card and ask commit together.
func standingAskBoardTx(ctx context.Context, tx *accessTx, actor string) (boardRow, error) {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT board_id FROM ask_subject_boards WHERE actor_id='system'`).Scan(&id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return boardRow{}, err
	}
	if id != "" {
		board, err := loadBoardRow(ctx, tx, id)
		if err == nil && !board.ArchivedAt.Valid && !board.TrashedAt.Valid {
			return board, nil
		}
		if err != nil && !errors.Is(err, ErrNotFound) {
			return boardRow{}, err
		}
	}
	// Never reuse a reserved identity: it may belong to an inaccessible board or
	// backing thread. Random handle seeds also avoid title-collision searches.
	id = uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	threadHandle, err := uniqueHandleTx(ctx, tx, "thread", "asks-"+id, "asks-"+id)
	if err != nil {
		return boardRow{}, err
	}
	boardHandle, err := uniqueHandleTx(ctx, tx, "board", "asks-"+id, "asks-"+id)
	if err != nil {
		return boardRow{}, err
	}
	body, err := json.Marshal(buildBoardBackingThreadBody(id, id, "Unsorted asks"))
	if err != nil {
		return boardRow{}, err
	}
	columns, err := json.Marshal(defaultBoardColumnSchema())
	if err != nil {
		return boardRow{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO threads(id,handle,kind,thread_id,updated_at,updated_by,body_json,provenance_json) VALUES(?,?,'thread',?,?,?,?,?)`, id, threadHandle, id, now, actor, string(body), inferredProvenanceJSON()); err != nil {
		return boardRow{}, err
	}
	if err = replaceRefEdges(ctx, tx, "thread", id, typedRefEdgeTargets(refEdgeTypeRef, []string{"board:" + id})); err != nil {
		return boardRow{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO boards(id,handle,title,owners_json,thread_id,refs_json,column_schema_json,created_at,created_by,updated_at,updated_by) VALUES(?,?,'Unsorted asks','[]',?,'[]',?,?,?,?,?)`, id, boardHandle, id, string(columns), now, actor, now, actor); err != nil {
		return boardRow{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO ask_subject_boards(actor_id,board_id) VALUES('system',?) ON CONFLICT(actor_id) DO UPDATE SET board_id=excluded.board_id`, id); err != nil {
		return boardRow{}, err
	}
	return loadBoardRow(ctx, tx, id)
}

// The standing card contains no ask text or evidence. Each event inherits the
// visibility of its own references.
func (s *Store) standingAskCardTx(ctx context.Context, tx *accessTx, actor string) (string, string, []string, error) {
	var id, ref, thread string
	err := tx.QueryRowContext(ctx, `SELECT c.id,'card:' || COALESCE(NULLIF(c.handle,''),c.id),c.thread_id
		FROM ask_subject_cards a CROSS JOIN cards c ON c.id=a.card_id JOIN boards b ON b.id=c.board_id
		WHERE a.actor_id=? AND c.archived_at IS NULL AND c.trashed_at IS NULL
		AND c.column_key NOT IN ('done','cancelled') AND b.archived_at IS NULL AND b.trashed_at IS NULL`, actor).Scan(&id, &ref, &thread)
	if err == nil {
		return ref, thread, nil, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, err
	}
	board, err := standingAskBoardTx(ctx, tx, actor)
	if err != nil {
		return "", "", nil, err
	}
	input, err := prepareBoardCardInsert(AddBoardCardInput{Title: "Asks", ColumnKey: "ready"})
	if err != nil {
		return "", "", nil, err
	}
	_, card, err := s.execBoardCardInsert(ctx, tx, board, actor, board.ID, input)
	if err != nil {
		return "", "", nil, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO ask_subject_cards(actor_id,card_id) VALUES(?,?)
		ON CONFLICT(actor_id) DO UPDATE SET card_id=excluded.card_id`, actor, card.CardID); err != nil {
		return "", "", nil, err
	}
	return "card:" + card.Handle.String, card.ThreadID.String, []string{board.ThreadID, card.ThreadID.String}, nil
}
