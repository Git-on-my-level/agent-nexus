package commandcenter

import (
	"context"
	"time"
)

// RecipientRoster admits the ranked identities before loading runs or event
// payloads. Only the explicit picker uses this ordering. Point lookups into
// the actor/date, agent/date and token indexes obtain each latest signal.
func (s *Store) RecipientRoster(ctx context.Context, now time.Time, limit int) ([]Summary, error) {
	source, ok := s.Identities.(interface {
		ListRecipients(context.Context, time.Time, int) ([]Identity, error)
	})
	if !ok || limit <= 0 {
		return []Summary{}, nil
	}
	limit = min(limit, 100)
	ids, err := source.ListRecipients(ctx, now, limit)
	if err != nil {
		return nil, err
	}
	rows, _, err := s.enrichRoster(ctx, now, ids, limit, true, false, true)
	return rows, err
}

// All online agents precede every other candidate. Within either partition
// a descending signal also puts the seven-day answer-only group before the
// offline group. The username is a deterministic tie-breaker for cold agents.
func (s SQLIdentities) ListRecipients(ctx context.Context, now time.Time, limit int) ([]Identity, error) {
	const eligible = ` AND COALESCE(a.revoked_at,'')='' AND COALESCE(ha.archived_at,'')='' AND a.actor_id<>''`
	const rank = `(anx_timestamp_key(CASE WHEN h.id IS NULL THEN json_extract(a.metadata_json,'$.wake_registration.bridge_expires_at')
 WHEN COALESCE(h.revoked_at,'')='' AND hx.name IS NULL AND bj.enabled=1 AND bj.ready=1 THEN bp.expires_at END)
 BETWEEN anx_timestamp_key(?) AND anx_timestamp_key(?)) IS TRUE DESC,
 max(anx_timestamp_key(CASE WHEN h.id IS NULL THEN json_extract(a.metadata_json,'$.wake_registration.bridge_checked_in_at')
 WHEN COALESCE(h.revoked_at,'')='' AND hx.name IS NULL AND bj.actor_id IS NOT NULL THEN bp.last_seen_at END),
 anx_timestamp_key((SELECT observed_at FROM agent_presence p WHERE p.agent_id=a.id)),
 anx_timestamp_key((SELECT r.last_observed_at FROM runs r WHERE r.agent_id=a.id ORDER BY anx_timestamp_key(r.last_observed_at) DESC,r.id DESC LIMIT 1)),
 anx_timestamp_key((SELECT e.ts FROM events e WHERE e.actor_id=a.actor_id ORDER BY anx_timestamp_key(e.ts) DESC,e.id DESC LIMIT 1)),
 anx_timestamp_key((SELECT MAX(t.created_at) FROM auth_access_tokens t WHERE t.agent_id=a.id))) DESC,a.username`
	return s.listAgentsWhere(ctx, eligible, []any{now.Add(time.Nanosecond).UTC().Format(time.RFC3339Nano), now.Add(BridgeFreshness).UTC().Format(time.RFC3339Nano)}, rank, limit)
}
