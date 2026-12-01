package primitives

import (
	"context"
	"fmt"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

const legacyBatchLimit = 10

// CurationBatchMemberAsk is one still-open member of an accepted curation batch.
type CurationBatchMemberAsk struct {
	AskID, InboxItemID, Kind, Title, SubjectRef, ThreadID    string
	RequesterActor, RequesterAgent, RequesterLabel, Delivery string
}

// openCurationMemberFrom is the open-member eligibility inbox respond uses.
// briefAnswerableAskJoin drops a member whose thread row is missing, on both
// the scoped list and the unscoped count, so an orphan is not a hidden
// member and cannot be loaded. A scope-hidden member still has a thread row:
// the unscoped count includes it and the scoped list does not, which is the
// partial-set signal. No INDEXED BY on threads: a scoped read shadows it.
// Keep the bounded batch key as the driver before applying scoped ask filters.
const openCurationMemberFrom = `FROM curation_batch_members m
		CROSS JOIN brief_asks a ON a.ask_id=m.ask_id
		JOIN events e ON e.id=m.ask_id
		` + briefAnswerableAskJoin + `
		WHERE m.batch_key=? AND a.state='open' AND COALESCE(e.trashed_at,'')=''`

// OpenCurationBatchMembers lists open members of a curation batch.
// hidden is true when any open member is outside the caller's scoped events
// relation: the caller must not answer a partial set, and the bool carries
// no member id. The list is capped at legacyBatchLimit.
func (s *Store) OpenCurationBatchMembers(ctx context.Context, key string) ([]CurationBatchMemberAsk, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, false, nil
	}
	const memberSQL = `SELECT a.ask_id,a.inbox_item_id,a.kind,a.title,a.subject_ref,COALESCE(e.thread_id,''),
		COALESCE(json_extract(e.payload_json,'$.payload.requester_actor_id'),''),
		COALESCE(json_extract(e.payload_json,'$.payload.requester_agent_id'),''),
		COALESCE(json_extract(e.payload_json,'$.payload.requester_label'),''),
		COALESCE(json_extract(e.payload_json,'$.payload.delivery'),'')
		` + openCurationMemberFrom + `
		ORDER BY a.created_at,a.ask_id
		LIMIT ?`
	var total int
	if err := s.db.QueryRowContext(resourceaccess.WithoutPolicy(ctx), `SELECT COUNT(*) `+openCurationMemberFrom, key).Scan(&total); err != nil {
		return nil, false, err
	}
	if total > legacyBatchLimit {
		return nil, false, fmt.Errorf("curation batch has %d open members", total)
	}
	rows, err := s.db.QueryContext(ctx, memberSQL, key, legacyBatchLimit)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []CurationBatchMemberAsk{}
	for rows.Next() {
		var m CurationBatchMemberAsk
		if err = rows.Scan(&m.AskID, &m.InboxItemID, &m.Kind, &m.Title, &m.SubjectRef, &m.ThreadID, &m.RequesterActor, &m.RequesterAgent, &m.RequesterLabel, &m.Delivery); err != nil {
			return nil, false, err
		}
		out = append(out, m)
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
	}
	if len(out) != total {
		return nil, true, nil
	}
	return out, false, nil
}
