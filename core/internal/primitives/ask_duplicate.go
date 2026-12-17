package primitives

import (
	"context"
	"slices"
	"strings"

	"agent-nexus-core/internal/asklint"
)

// askDuplicateScan bounds the open asks one requester's new ask is compared
// with. The scan reads idx_brief_asks_requester newest first, so the cost per
// filed ask is constant however many asks the workspace holds.
const askDuplicateScan = 64

// DuplicateAskError reports that the requester already has the same question
// on the same card, still open or already decided. Filing is redirected to
// that ask instead of adding a second row to the human's decisions.
type DuplicateAskError struct {
	AskID           string
	State           string
	ResponseEventID string
	// SubjectKey is set when the match is an open ask with the same
	// subject_key rather than the same title on the same card.
	SubjectKey string
}

func (e *DuplicateAskError) Error() string {
	if e != nil && e.SubjectKey != "" {
		return "an ask about " + e.SubjectKey + " is already open: event:" + e.AskID
	}
	if e != nil && (e.State == "answered" || e.State == "rejected") {
		return "the same ask is already answered: event:" + e.AskID
	}
	return "the same ask is already open: event:" + e.AskID
}

// AskTitleKey reduces a title to the letters and digits a reader compares, so
// case, spacing, punctuation and invisible characters never make a repeat look
// new.
func AskTitleKey(title string) string {
	return asklint.TitleKey(title)
}

const exactAskPeerSQL = `SELECT a.ask_id,a.title,a.state,COALESCE(a.response_event_id,'') response_id,
	COALESCE(json_extract(e.payload_json,'$.payload.outcome'),'') outcome
	FROM (SELECT ask_id,title,state,response_event_id FROM brief_asks WHERE requester=? AND state IN ('open','answered','rejected')
	AND kind='ask' AND recipient=? AND subject_ref=? AND batch_id='' ORDER BY CASE state WHEN 'open' THEN 0 ELSE 1 END, created_at DESC LIMIT ?) a
	LEFT JOIN events e ON e.id=a.response_event_id`

// existingDuplicateAskTx returns the newest open or decided ask by the same
// requester, for the same recipient, about the same card, whose title reads
// the same. An open row wins over a decided one. The card is part of the key
// because a generic title ("Approve this merge?") is a different question on a
// different card. Batch members and other request kinds (review, escalate,
// recover) are never matched: a batch is one decision item already and a
// recovery alarm keeps its own single row. Withdrawn, retired and skipped
// asks are not matches, so those questions may be asked again. The excluded
// ids are the ask being replaced and the incoming event itself, so a client
// retry of the same event still reaches the idempotent replay path.
func existingDuplicateAskTx(ctx context.Context, tx *accessTx, requester, recipient, subject, title string, exclude ...string) (*DuplicateAskError, error) {
	key := AskTitleKey(title)
	if key == "" || strings.TrimSpace(requester) == "" {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, exactAskPeerSQL, requester, recipient, subject, askDuplicateScan)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, other, state, responseID, outcome string
		if err := rows.Scan(&id, &other, &state, &responseID, &outcome); err != nil {
			return nil, err
		}
		if outcome != "skipped" && !slices.Contains(exclude, id) && AskTitleKey(other) == key {
			return &DuplicateAskError{AskID: id, State: state, ResponseEventID: responseID}, rows.Err()
		}
	}
	return nil, rows.Err()
}
