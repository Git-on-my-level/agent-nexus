package auth

import (
	"context"
	"encoding/json"

	"agent-nexus-core/internal/resourceaccess"
)

type InboxIdentity struct{ Kind, Lifecycle string }

// InboxIdentities includes historical owners and humans omitted from the
// agent picker. One indexed principal lookup per admitted actor.
func (s *Store) InboxIdentities(ctx context.Context, ids []string) (map[string]InboxIdentity, error) {
	out := map[string]InboxIdentity{}
	if len(ids) == 0 {
		return out, nil
	}
	raw, _ := json.Marshal(ids)
	rows, err := resourceaccess.NewDB(s.db).QueryContext(ctx, `SELECT a.actor_id,`+principalKindExpr("a")+`,CASE WHEN a.revoked_at IS NOT NULL OR h.revoked_at IS NOT NULL THEN 'revoked' WHEN ha.archived_at IS NOT NULL OR hx.name IS NOT NULL THEN 'archived' ELSE 'active' END FROM json_each(?) j CROSS JOIN agents a ON a.id=(SELECT p.id FROM agents p WHERE p.actor_id=j.value ORDER BY p.revoked_at IS NOT NULL,p.created_at DESC,p.id DESC LIMIT 1) LEFT JOIN host_agents ha ON ha.agent_id=a.id LEFT JOIN hosts h ON h.id=ha.host_id LEFT JOIN host_exclusions hx ON hx.host_id=ha.host_id AND hx.name=ha.name`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var i InboxIdentity
		if err := rows.Scan(&id, &i.Kind, &i.Lifecycle); err != nil {
			return nil, err
		}
		out[id] = i
	}
	return out, rows.Err()
}
