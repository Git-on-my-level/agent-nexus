package auth

import (
	"agent-nexus-core/internal/resourceaccess"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"strings"
)

func wakeWebhooksEnabled() bool {
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("ANX_WAKE_WEBHOOKS")), "off")
}

// principalWebhookSQL is one indexed seek (ask_subscriptions_actor) for an
// enabled standing wake webhook. Revocation, archive and exclusion are
// applied by DescribeWakeRouting; a webhook never sets HostBridgeOnline.
const principalWebhookSQL = `EXISTS(SELECT 1 FROM agents wa JOIN ask_subscriptions sub ON sub.actor_id=wa.actor_id AND sub.ask_id='' AND sub.enabled=1 AND sub.kind='webhook' WHERE wa.id=selected.value)`

// Read only the host fields used by the selected principal page. Authority is
// still reloaded by the PM lookup on every check; this batches presentation data.
// Hostless principals return one row with NULL host columns so the same
// statement also reports their standing webhook.
func (s *Store) enrichPrincipalHosts(ctx context.Context, principals []AuthPrincipalSummary) error {
	ids := make([]string, 0, len(principals))
	positions := map[string]int{}
	for i, p := range principals {
		ids = append(ids, p.AgentID)
		positions[p.AgentID] = i
	}
	raw, _ := json.Marshal(ids)
	rows, err := resourceaccess.NewDB(s.db).QueryContext(ctx, `SELECT selected.value,ha.host_id,h.id,h.slug,h.revoked_at,ha.archived_at IS NOT NULL,`+wakePresenceSQL("h.id", "(SELECT actor_id FROM agents WHERE id=ha.agent_id)")+`,
 COALESCE((SELECT json_group_array(name) FROM host_exclusions WHERE host_id=ha.host_id),'[]'),`+principalWebhookSQL+`
 FROM json_each(?) selected LEFT JOIN host_agents ha ON ha.agent_id=selected.value
 LEFT JOIN hosts h ON h.id=ha.host_id`, string(raw))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var agentID, names string
		var archived, webhook bool
		var hostID, visibleID, slug, revoked, expiry sql.NullString
		if err := rows.Scan(&agentID, &hostID, &visibleID, &slug, &revoked, &archived, &expiry, &names, &webhook); err != nil {
			return err
		}
		i, ok := positions[agentID]
		if !ok {
			continue
		}
		p := &principals[i]
		p.WebhookOnline = webhook && wakeWebhooksEnabled()
		if !hostID.Valid {
			continue
		}
		if !visibleID.Valid {
			return ErrHostNotFound
		}
		p.HostID = hostID.String
		p.HostRevoked = revoked.Valid
		p.HostBridgeOnline = expiry.Valid && !expired(expiry.String) && !revoked.Valid
		// An archived persona is routed like an excluded one: no wakes.
		p.HostExcluded = archived
		var excluded []string
		if err := json.Unmarshal([]byte(names), &excluded); err != nil {
			return err
		}
		for _, name := range excluded {
			if strings.EqualFold(p.Username, name+"."+slug.String) {
				p.HostExcluded = true
			}
		}
		if p.HostRevoked || p.HostExcluded {
			p.WebhookOnline = false
		}
	}
	return rows.Err()
}
