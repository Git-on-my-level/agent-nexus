package commandcenter

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// Keep only values in the cache. Every projection allocates its own pointers.
type liveSignal struct {
	identity                                                Identity
	card, note, presence, run, event, seen, expires, active sql.NullString
	total                                                   int
}

func (s *Store) liveSource() (SQLIdentities, bool) {
	source, ok := s.Identities.(SQLIdentities)
	if p, yes := s.Identities.(*SQLIdentities); yes {
		source, ok = *p, true
	}
	return source, ok && source.DB == s.DB
}

// Materialize the ranking inputs once. The page count reads that same set.
// Actor lookups instead drive the join from the bounded, distinct JSON keys.
func liveQuery(now time.Time, key string, limit int, page, active bool) (string, []any) {
	from := " FROM json_each(?1) ids CROSS JOIN agents a ON a.actor_id=ids.value"
	filter, order, total, materialize := "", "username", "0", "NOT MATERIALIZED"
	args := []any{key, now.Add(-ActiveRunFreshness).Format(time.RFC3339Nano), now.Add(RunObservationFutureSkew).Format(time.RFC3339Nano)}
	if page {
		from = " FROM agents a"
		filter = recipientEligible
		if key != "" {
			filter += recipientMatch
		}
		materialize = "MATERIALIZED"
		if active {
			total = "(SELECT count(*) FROM candidates)"
		}
		online := "(anx_timestamp_key(expiry) BETWEEN anx_timestamp_key(?4) AND anx_timestamp_key(?5)) IS TRUE"
		if wakeWebhooksEnabled() {
			online = "(" + online + " OR hook)"
		}
		order = online + ` DESC,max(anx_timestamp_key(seen),anx_timestamp_key(observed),
 anx_timestamp_key(latest_run),anx_timestamp_key(latest_event),anx_timestamp_key(used)) DESC,username`
		args = append(args, now.Add(time.Nanosecond).UTC().Format(time.RFC3339Nano), now.Add(BridgeFreshness).UTC().Format(time.RFC3339Nano))
	}
	projection := "NULL"
	if active {
		projection = `(SELECT json_array(r.id,r.adapter,r.model,r.card_ref,coalesce(r.started_at,r.last_observed_at),r.last_observed_at)
 FROM runs r WHERE r.agent_id=c.id AND r.state NOT IN ('completed','failed','cancelled') AND r.liveness='alive'
 AND anx_timestamp_key(r.last_observed_at) BETWEEN anx_timestamp_key(?2) AND anx_timestamp_key(?3)
 ORDER BY anx_timestamp_key(r.last_observed_at) DESC,r.id DESC LIMIT 1)`
	}
	if limit > 0 {
		order += " LIMIT ?"
		args = append(args, limit)
	}
	return `WITH candidates AS ` + materialize + ` (` + agentSelect + `,
 p.current_card_ref,p.note,p.observed_at AS observed,
 (SELECT r.last_observed_at FROM runs r WHERE r.agent_id=a.id ORDER BY anx_timestamp_key(r.last_observed_at) DESC,r.id DESC LIMIT 1) AS latest_run,
 (SELECT e.ts FROM events e WHERE e.actor_id=a.actor_id ORDER BY anx_timestamp_key(e.ts) DESC,e.id DESC LIMIT 1) AS latest_event,
 CASE WHEN h.id IS NULL THEN json_extract(a.metadata_json,'$.wake_registration.bridge_checked_in_at')
 WHEN COALESCE(h.revoked_at,'')='' AND hx.name IS NULL AND bj.actor_id IS NOT NULL THEN bp.last_seen_at END AS seen,
 CASE WHEN h.id IS NULL THEN json_extract(a.metadata_json,'$.wake_registration.bridge_expires_at')
 WHEN COALESCE(h.revoked_at,'')='' AND hx.name IS NULL AND bj.enabled=1 AND bj.ready=1 THEN bp.expires_at END AS expiry` + from + agentJoins +
		" LEFT JOIN agent_presence p ON p.agent_id=a.id" + agentWhere + filter +
		") SELECT c.*," + total + "," + projection + " FROM candidates c ORDER BY " + order, args
}

func (s *Store) liveRoster(ctx context.Context, source SQLIdentities, now time.Time, key string, limit int) ([]Summary, int, error) {
	query, args := liveQuery(now, key, limit, limit > 0, true)
	data, err := s.cachedSignals(ctx, now, rosterKey{input: key, limit: limit, hooks: wakeWebhooksEnabled()}, query, args, func() ([]liveSignal, error) {
		var signals []liveSignal
		_, err := source.readAgents(ctx, query, args, &signals)
		return signals, err
	})
	if err != nil {
		return nil, 0, err
	}
	rows := make([]Summary, len(data))
	total := 0
	for i, d := range data {
		total = d.total
		row := identitySummary(d.identity, now)
		row.CurrentCardRef, row.LastProgressNote, row.LastProgressAt = ptr(d.card), ptr(d.note), stringPtr(d.presence.String)
		row.LastSignalAt = stringPtr(later(later(later(d.identity.BridgeCheckedInAt, d.presence.String), d.run.String), d.event.String))
		if d.active.Valid {
			var fields [6]*string
			if err := json.Unmarshal([]byte(d.active.String), &fields); err != nil {
				return nil, 0, err
			}
			if activeAt(Run{Liveness: "alive", LastObservedAt: *fields[5]}, now) {
				start, _ := parseTime(*fields[4])
				row.ActiveRun = &ActiveRun{*fields[0], *fields[1], fields[2], max(0, int64(now.Sub(start).Seconds()))}
				if row.CurrentCardRef == nil {
					row.CurrentCardRef = fields[3]
				}
			}
		}
		rows[i] = row
	}
	return rows, total, nil
}
