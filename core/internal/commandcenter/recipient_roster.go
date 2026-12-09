package commandcenter

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"agent-nexus-core/internal/resourceaccess"
)

// RecipientRosterQueryMax bounds the picker search text, matching the
// agent_q contract maxLength.
const RecipientRosterQueryMax = 100

// recipientEligible is the shared WHERE clause for picker candidates:
// unrevoked, unarchived agent principals with an actor.
const recipientEligible = ` AND COALESCE(a.revoked_at,'')='' AND COALESCE(ha.archived_at,'')='' AND a.actor_id<>''`

// recipientMatch narrows candidates to a case-insensitive substring of the
// handle, persona name, actor display name, host slug or host display name.
// The single bound argument is the lowercased query.
const recipientMatch = ` AND (instr(anx_unicode_lower(a.username),?1)>0 OR instr(anx_unicode_lower(COALESCE(ha.name,'')),?1)>0
 OR instr(anx_unicode_lower(COALESCE(x.display_name,'')),?1)>0 OR instr(anx_unicode_lower(COALESCE(h.slug,'')),?1)>0
 OR instr(anx_unicode_lower(COALESCE(h.display_name,'')),?1)>0)`

// RecipientRoster admits the ranked identities before loading runs or event
// payloads. Only the explicit picker uses this ordering. Point lookups into
// the actor/date, agent/date and token indexes obtain each latest signal.
func (s *Store) RecipientRoster(ctx context.Context, now time.Time, limit int) ([]Summary, error) {
	rows, _, err := s.recipientRoster(ctx, now, limit, "", false)
	return rows, err
}

// RecipientRosterPage is RecipientRoster narrowed by an optional search text,
// plus the number of eligible recipients matching it (the picker's honest
// "N of M" total). The count shares the ranking query's eligibility scan, so
// the page stays O(eligible agents) with at most limit (<= 100) enriched rows.
func (s *Store) RecipientRosterPage(ctx context.Context, now time.Time, limit int, q string) ([]Summary, int, error) {
	return s.recipientRoster(ctx, now, limit, q, true)
}

func (s *Store) recipientRoster(ctx context.Context, now time.Time, limit int, q string, count bool) ([]Summary, int, error) {
	source, ok := s.Identities.(interface {
		ListRecipientsMatching(context.Context, time.Time, int, string) ([]Identity, error)
		CountRecipients(context.Context, string) (int, error)
	})
	if !ok || limit <= 0 {
		return []Summary{}, 0, nil
	}
	limit = min(limit, 100)
	q = normalizeRecipientQuery(q)
	ids, err := source.ListRecipientsMatching(ctx, now, limit, q)
	if err != nil {
		return nil, 0, err
	}
	total := len(ids)
	if count && len(ids) >= limit {
		if total, err = source.CountRecipients(ctx, q); err != nil {
			return nil, 0, err
		}
	}
	rows, _, err := s.enrichRoster(ctx, now, ids, limit, true, false, true)
	return rows, total, err
}

// normalizeRecipientQuery trims, lowercases and bounds picker search text.
func normalizeRecipientQuery(q string) string {
	q = strings.ToLower(strings.TrimSpace(q))
	if r := []rune(q); len(r) > RecipientRosterQueryMax {
		q = string(r[:RecipientRosterQueryMax])
	}
	return q
}

// All online agents (a fresh bridge wake job or an enabled standing wake
// webhook) precede every other candidate. Within either partition
// a descending signal also puts the seven-day answer-only group before the
// offline group. The username is a deterministic tie-breaker for cold agents.
func (s SQLIdentities) ListRecipients(ctx context.Context, now time.Time, limit int) ([]Identity, error) {
	return s.ListRecipientsMatching(ctx, now, limit, "")
}

// ListRecipientsMatching is ListRecipients narrowed to a lowercased search
// text; an empty q matches every eligible recipient.
func (s SQLIdentities) ListRecipientsMatching(ctx context.Context, now time.Time, limit int, q string) ([]Identity, error) {
	onlineExpr := `(anx_timestamp_key(CASE WHEN h.id IS NULL THEN json_extract(a.metadata_json,'$.wake_registration.bridge_expires_at')
 WHEN COALESCE(h.revoked_at,'')='' AND hx.name IS NULL AND bj.enabled=1 AND bj.ready=1 THEN bp.expires_at END)
 BETWEEN anx_timestamp_key(?2) AND anx_timestamp_key(?3)) IS TRUE`
	if wakeWebhooksEnabled() {
		onlineExpr = `(` + onlineExpr + ` OR ` + webhookOnlineSQL + `)`
	}
	rank := onlineExpr + ` DESC,
 max(anx_timestamp_key(CASE WHEN h.id IS NULL THEN json_extract(a.metadata_json,'$.wake_registration.bridge_checked_in_at')
 WHEN COALESCE(h.revoked_at,'')='' AND hx.name IS NULL AND bj.actor_id IS NOT NULL THEN bp.last_seen_at END),
 anx_timestamp_key((SELECT observed_at FROM agent_presence p WHERE p.agent_id=a.id)),
 anx_timestamp_key((SELECT r.last_observed_at FROM runs r WHERE r.agent_id=a.id ORDER BY anx_timestamp_key(r.last_observed_at) DESC,r.id DESC LIMIT 1)),
 anx_timestamp_key((SELECT e.ts FROM events e WHERE e.actor_id=a.actor_id ORDER BY anx_timestamp_key(e.ts) DESC,e.id DESC LIMIT 1)),
 anx_timestamp_key((SELECT MAX(t.created_at) FROM auth_access_tokens t WHERE t.agent_id=a.id))) DESC,a.username`
	// ?1 is the search text; it stays bound (and unused) when q is empty so
	// the rank's ?2/?3 and the trailing LIMIT keep their positions.
	filter := recipientEligible
	if q != "" {
		filter += recipientMatch
	}
	args := []any{q, now.Add(time.Nanosecond).UTC().Format(time.RFC3339Nano), now.Add(BridgeFreshness).UTC().Format(time.RFC3339Nano)}
	return s.listAgentsWhere(ctx, filter, args, rank, limit)
}

// CountRecipients counts eligible recipients matching a lowercased search
// text with the same eligibility and match clauses as the ranked page.
func (s SQLIdentities) CountRecipients(ctx context.Context, q string) (int, error) {
	filter, args := recipientEligible, []any{}
	if q != "" {
		filter, args = filter+recipientMatch, []any{q}
	}
	var total int
	err := resourceaccess.NewDB(s.DB).QueryRowContext(ctx, `SELECT COUNT(*) FROM agents a
		LEFT JOIN actors x ON x.id=a.actor_id
		LEFT JOIN host_agents ha ON ha.agent_id=a.id
		LEFT JOIN hosts h ON h.id=ha.host_id
		WHERE COALESCE(json_extract(a.metadata_json,'$.principal_kind'),'agent')='agent'`+filter, args...).Scan(&total)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return total, err
}
