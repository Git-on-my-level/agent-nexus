package primitives

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// StandingSubscription is the secret-free view of an actor's standing
// (ask-independent) webhook. EndpointHost is the hostname only: paths and
// query strings can carry bearer tokens and are never returned.
type StandingSubscription struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Label        string `json:"label"`
	EndpointHost string `json:"endpoint_host"`
	Enabled      bool   `json:"enabled"`
	CreatedAt    string `json:"created_at"`
}

// standingWebhookLimit matches the per-actor subscription cap, so a list is
// always complete and bounded.
const standingWebhookLimit = 16

// ListStandingSubscriptions returns the caller's enabled standing webhooks
// through the actor index; another actor's rows are never visible.
func (s *Store) ListStandingSubscriptions(ctx context.Context, actor string) ([]StandingSubscription, error) {
	if strings.TrimSpace(actor) == "" {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,label,endpoint,enabled,created_at FROM ask_subscriptions WHERE actor_id=? AND ask_id='' AND enabled=1 AND kind='webhook' ORDER BY created_at,id LIMIT ?`, actor, standingWebhookLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StandingSubscription{}
	for rows.Next() {
		var v StandingSubscription
		var endpoint string
		var enabled int
		if err = rows.Scan(&v.ID, &v.Kind, &v.Label, &endpoint, &enabled, &v.CreatedAt); err != nil {
			return nil, err
		}
		v.Enabled = enabled == 1
		v.EndpointHost = webhookEndpointHost(endpoint)
		out = append(out, v)
	}
	return out, rows.Err()
}

// DisableStandingSubscription soft-disables one of the caller's standing
// webhooks so its delivery history survives. Unknown, foreign, ask-bound and
// already disabled subscriptions are all reported as not found.
func (s *Store) DisableStandingSubscription(ctx context.Context, actor, id string) error {
	if strings.TrimSpace(actor) == "" {
		return ErrForbidden
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("%w: subscription", ErrNotFound)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE ask_subscriptions SET enabled=0 WHERE id=? AND actor_id=? AND ask_id='' AND kind='webhook' AND enabled=1`, id, actor)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return fmt.Errorf("%w: subscription", ErrNotFound)
	}
	return nil
}

func webhookEndpointHost(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
