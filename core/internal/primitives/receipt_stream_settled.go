package primitives

import (
	"agent-nexus-core/internal/resourceaccess"

	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// settledReceiptDenials decides wakeup leaves from the independent projection
// once the reader proves it settled. A wakeup is hidden when it, its thread
// or its trigger event has an owner the reader is not admitted to; the
// statement captures the epoch the final scoped read validates, so a scan
// starting in between (which bumps the epoch) falls back to the canonical
// graph. The ids are the bounded page; every probe is a closure PK lookup.
func (s *Store) settledReceiptDenials(ctx context.Context, threadID, keys string) ([]byte, int64, bool, error) {
	scope, scoped := accessScopeFrom(ctx)
	if !scoped || !privateAccessReader(ctx) {
		return nil, 0, false, nil
	}
	proof, err := readPrivateProof(ctx, s.db)
	if err != nil || !proof.settled {
		return nil, 0, false, err
	}
	hidden := "p.thread_id<>?2 OR NOT (" + privateAccessOwnerVisible(scope, "'wakeup'", "p.wakeup_id") +
		") OR NOT (" + privateAccessOwnerVisible(scope, "'thread'", "p.thread_id") +
		") OR NOT (" + privateAccessOwnerVisible(scope, "'event'", "p.trigger_event_id") + ")"
	var data string
	var epoch int64
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT json_group_array(json_array('wakeup',p.wakeup_id))
  FROM json_each(?1) wanted JOIN agent_wakeup_snapshot_positions p ON p.wakeup_id=wanted.value WHERE `+hidden+`),'[]'),
  (SELECT version FROM resource_access_epoch WHERE singleton=1)
  WHERE EXISTS(SELECT 1 FROM main.ra_private_control c JOIN main.ra_private_independent i ON i.singleton=1
   WHERE c.singleton=1 AND c.mode='on' AND i.enabled=1) AND `+resourceaccess.PrivateScanSettledSQL, keys, threadID).Scan(&data, &epoch)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	if !json.Valid([]byte(data)) {
		return nil, 0, false, fmt.Errorf("settled receipt denials: invalid json")
	}
	return []byte(data), epoch, true, nil
}
