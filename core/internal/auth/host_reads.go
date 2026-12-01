package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"agent-nexus-core/internal/resourceaccess"
)

func (s *Store) GetHost(ctx context.Context, id string) (Host, error) {
	var h Host
	var adapters string
	var revoked sql.NullString
	err := resourceaccess.NewDB(s.db).QueryRowContext(ctx, `SELECT h.id,h.slug,h.display_name,h.os_user,h.hostname,h.discovered_adapters_json,h.created_at,h.revoked_at,COALESCE((SELECT id FROM host_keys WHERE host_id=h.id ORDER BY created_at DESC LIMIT 1),'') FROM hosts h WHERE h.id=? OR h.slug=?`, id, id).Scan(&h.ID, &h.Slug, &h.DisplayName, &h.OSUser, &h.Hostname, &adapters, &h.CreatedAt, &revoked, &h.KeyID)
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrHostNotFound
	}
	if err != nil {
		return h, err
	}
	h.Ref = "host:" + h.ID
	h.Handle = h.Slug
	if revoked.Valid {
		h.RevokedAt = &revoked.String
	}
	json.Unmarshal([]byte(adapters), &h.DiscoveredAdapters)
	if h.DiscoveredAdapters == nil {
		h.DiscoveredAdapters = []string{}
	}
	h.ExcludedNames = []string{}
	h.Agents = []HostAgent{}
	rows, err := resourceaccess.NewDB(s.db).QueryContext(ctx, `SELECT name FROM host_exclusions WHERE host_id=? ORDER BY name`, h.ID)
	if err != nil {
		return h, err
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return h, err
		}
		h.ExcludedNames = append(h.ExcludedNames, n)
	}
	rows.Close()
	rows, err = resourceaccess.NewDB(s.db).QueryContext(ctx, `SELECT ha.name,ha.identity_kind,a.id,a.actor_id,a.username,a.revoked_at,ha.archived_at,a.metadata_json,`+wakePresenceSQL("ha.host_id", "a.actor_id")+` FROM host_agents ha JOIN agents a ON a.id=ha.agent_id WHERE ha.host_id=? ORDER BY ha.name`, h.ID)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var a HostAgent
		var rev, archived, expiry sql.NullString
		var metadata string
		if err := rows.Scan(&a.Name, &a.IdentityKind, &a.ID, &a.ActorID, &a.Handle, &rev, &archived, &metadata, &expiry); err != nil {
			return h, err
		}
		a.Grants = principalGrants(metadata, false, string(PrincipalKindAgent))
		a.ArchivedAt = nullStringPtr(archived)
		a.Ref = "actor:" + a.ActorID
		a.HostID = &h.ID
		a.HostSlug = &h.Slug
		a.DisplayName = a.Name + " on " + h.Slug
		a.State = "stale"
		a.BridgeOnline = expiry.Valid && !expired(expiry.String) && h.RevokedAt == nil && !rev.Valid
		for _, name := range h.ExcludedNames {
			if name == a.Name {
				a.BridgeOnline = false
			}
		}
		if rev.Valid {
			a.RevokedAt = &rev.String
		}
		h.Agents = append(h.Agents, a)
	}
	return h, rows.Err()
}
