package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

const (
	GrantAccessAdmin          = "access.admin"
	GrantAskTriage            = "asks.triage"
	GrantAskAnswerUnderRuling = "asks.answer_under_ruling"
)

var knownGrants = []string{GrantAccessAdmin, GrantAskTriage, GrantAskAnswerUnderRuling}
var ErrGrantReplayConflict = errors.New("grant request key conflict")

// ErrAdapterAdminRefused: access.admin is never added to an adapter name on a
// host. Every tool session on that machine claims the same name, so the grant
// would make any of them a workspace administrator.
var ErrAdapterAdminRefused = errors.New("adapter_admin_refused")

// ErrGrantsAlreadyHeld: an access request that would add nothing.
var ErrGrantsAlreadyHeld = errors.New("already_granted")

// GrantsConflictError reports that the caller's expected grants are stale.
type GrantsConflictError struct{ Current []string }

func (e *GrantsConflictError) Error() string { return "grants_conflict" }

// GrantRequestAlias is the older name agents used for access.admin.
const GrantRequestAlias = "auth-admin"

// CanonicalGrants orders and deduplicates grant names, accepting the
// auth-admin alias when aliases is true. Unknown names are invalid.
func CanonicalGrants(names []string, aliases bool) ([]string, error) {
	seen := map[string]bool{}
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if aliases && name == GrantRequestAlias {
			name = GrantAccessAdmin
		}
		if !slices.Contains(knownGrants, name) {
			return nil, ErrInvalidRequest
		}
		seen[name] = true
	}
	out := []string{}
	for _, grant := range knownGrants {
		if seen[grant] {
			out = append(out, grant)
		}
	}
	return out, nil
}

func sameGrants(a, b []string) bool {
	left, err := CanonicalGrants(a, false)
	if err != nil {
		return false
	}
	right, err := CanonicalGrants(b, false)
	return err == nil && slices.Equal(left, right)
}

// grantTarget is a live agent principal read inside a grant transaction.
type grantTarget struct {
	id, kind, actorID string
	archived          bool
	scope             AuthAdmin
	prior             []string
}

func loadGrantTargetTx(ctx context.Context, tx Transaction, target string) (grantTarget, error) {
	ctx = resourceaccess.WithoutPolicy(ctx)
	out := grantTarget{id: target}
	var metadata string
	var legacy bool
	err := tx.QueryRowContext(ctx, `SELECT `+principalKindExpr("a")+`,metadata_json,COALESCE(json_extract(metadata_json,'$.auth_admin'),0),actor_id,
		EXISTS(SELECT 1 FROM host_agents ha WHERE ha.agent_id=a.id AND ha.archived_at IS NOT NULL)
		FROM agents a WHERE id=? AND revoked_at IS NULL`, target).Scan(&out.kind, &metadata, &legacy, &out.actorID, &out.archived)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrAgentNotFound
	}
	if err != nil {
		return out, err
	}
	if out.kind != string(PrincipalKindAgent) {
		return out, ErrInvalidRequest
	}
	out.prior = principalGrants(metadata, legacy, out.kind)
	out.scope = AuthAdmin{PrincipalID: target}
	return out, authAdminHostScope(ctx, tx, &out.scope)
}

// checkGrantAdditions applies the rules for grants a write would add. Removing
// a grant is always allowed, so an adapter or archived agent that already
// holds one can be cleaned up.
func checkGrantAdditions(t grantTarget, next []string) error {
	var added []string
	for _, grant := range next {
		if !slices.Contains(t.prior, grant) {
			added = append(added, grant)
		}
	}
	if len(added) == 0 {
		return nil
	}
	if t.archived {
		return ErrAgentArchived
	}
	if t.scope.HostID == "" && (slices.Contains(added, GrantAskTriage) || slices.Contains(added, GrantAskAnswerUnderRuling)) {
		return fmt.Errorf("%w: asks grants are only for agents on a host", ErrInvalidRequest)
	}
	if slices.Contains(added, GrantAccessAdmin) && t.scope.HostID != "" && KnownAdapterNames[t.scope.AgentName] {
		return ErrAdapterAdminRefused
	}
	return nil
}

// writeGrantsTx stores next and records agent_grants_changed when it differs
// from the target's prior grants. meta adds context such as a request id.
func writeGrantsTx(ctx context.Context, tx Transaction, t grantTarget, next []string, actor Principal, meta map[string]any) error {
	if slices.Equal(t.prior, next) {
		return nil
	}
	encoded, _ := json.Marshal(next)
	if _, err := tx.ExecContext(ctx, `UPDATE agents SET metadata_json=json_set(metadata_json,'$.grants',json(?),'$.auth_admin',json(?)),updated_at=? WHERE id=?`, string(encoded), boolJSON(slices.Contains(next, GrantAccessAdmin)), hostNow(), t.id); err != nil {
		return err
	}
	metadata := map[string]any{"grants": next, "previous_grants": t.prior, "host_id": t.scope.HostID, "agent_name": t.scope.AgentName}
	for key, value := range meta {
		metadata[key] = value
	}
	return recordAuthAuditEventTx(ctx, tx, AuthAuditEventInput{EventType: "agent_grants_changed", ActorAgentID: actor.AgentID, ActorActorID: actor.ActorID, SubjectAgentID: t.id, SubjectActorID: t.actorID, Metadata: metadata})
}

// MergeGrantsTx adds grants to a live agent through the same rules and audit
// as SetGrants and never removes one. Access-request approval uses it, inside
// the caller's transaction, after rechecking human authority.
func MergeGrantsTx(ctx context.Context, tx Transaction, target string, add []string, actor Principal, meta map[string]any) (previous, next []string, err error) {
	if err = RequireHumanTx(ctx, tx, actor); err != nil {
		return nil, nil, err
	}
	t, err := loadGrantTargetTx(ctx, tx, target)
	if err != nil {
		return nil, nil, err
	}
	if next, err = CanonicalGrants(append(slices.Clone(t.prior), add...), false); err != nil {
		return nil, nil, err
	}
	if err = checkGrantAdditions(t, next); err != nil {
		return nil, nil, err
	}
	return t.prior, next, writeGrantsTx(ctx, tx, t, next, actor, meta)
}

// RequestableGrantsTx returns the grants an agent may still ask for: the
// requested set minus what it already holds, after the same validity rules a
// grant write applies. Its host scope is returned for display.
func RequestableGrantsTx(ctx context.Context, tx Transaction, principalID string, requested []string) ([]string, AuthAdmin, error) {
	t, err := loadGrantTargetTx(ctx, tx, principalID)
	if err != nil {
		return nil, t.scope, err
	}
	missing := []string{}
	for _, grant := range requested {
		if !slices.Contains(t.prior, grant) {
			missing = append(missing, grant)
		}
	}
	if len(missing) == 0 {
		return nil, t.scope, ErrGrantsAlreadyHeld
	}
	next, err := CanonicalGrants(append(slices.Clone(t.prior), missing...), false)
	if err != nil {
		return nil, t.scope, err
	}
	return missing, t.scope, checkGrantAdditions(t, next)
}

// clearGrantsTx removes every explicit grant from a principal, audited with
// the reason. Archive and restore use it so a dormant name never keeps or
// regains authority without a person granting it again.
func clearGrantsTx(ctx context.Context, tx Transaction, agentID string, actor Principal, reason string) error {
	t, err := loadGrantTargetTx(ctx, tx, agentID)
	if errors.Is(err, ErrAgentNotFound) || errors.Is(err, ErrInvalidRequest) {
		return nil
	}
	if err != nil || len(t.prior) == 0 {
		return err
	}
	return writeGrantsTx(ctx, tx, t, []string{}, actor, map[string]any{"reason": reason})
}

func principalGrants(metadata string, legacy bool, kind string) []string {
	if kind == string(PrincipalKindHuman) {
		return slices.Clone(knownGrants)
	}
	var stored struct {
		Grants    []string
		AuthAdmin bool `json:"auth_admin"`
	}
	_ = json.Unmarshal([]byte(metadata), &stored)
	out := []string{}
	for _, grant := range knownGrants {
		if ((legacy || stored.AuthAdmin) && grant == GrantAccessAdmin) || slices.Contains(stored.Grants, grant) {
			out = append(out, grant)
		}
	}
	return out
}

func tokenGrants(metadata string, legacy bool, kind, adapter string) []string {
	if adapter != "" {
		return []string{}
	}
	return principalGrants(metadata, legacy, kind)
}

type PrincipalGrants struct {
	PrincipalID    string   `json:"principal_id"`
	Grants         []string `json:"grants"`
	PreviousGrants []string `json:"previous_grants"`
}

// SetGrants replaces an agent's explicit grants. A non-nil expected makes the
// write conditional on the grants the caller last read.
func (s *Store) SetGrants(ctx context.Context, target string, requested, expected []string, key, hash string, actor Principal) (PrincipalGrants, error) {
	out := PrincipalGrants{PrincipalID: target, Grants: []string{}, PreviousGrants: []string{}}
	if requested == nil || strings.TrimSpace(key) != key || key == "" || len(key) > 128 {
		return out, ErrInvalidRequest
	}
	grants, err := CanonicalGrants(requested, false)
	if err != nil || len(grants) != len(requested) {
		return out, ErrInvalidRequest
	}
	if expected != nil {
		if canonical, err := CanonicalGrants(expected, false); err != nil || len(canonical) != len(expected) {
			return out, ErrInvalidRequest
		}
	}
	out.Grants = grants
	err = resourceaccess.NewDB(s.db).WriteTransaction(ctx, func(ctx context.Context, tx *resourceaccess.Tx) error {
		if err := RequireHumanTx(ctx, tx, actor); err != nil {
			return err
		}
		var raw, savedHash string
		err := tx.QueryRowContext(ctx, `SELECT request_hash,response_json FROM idempotency_replays WHERE scope='auth.grants.set' AND actor_id=? AND request_key=?`, actor.ActorID, key).Scan(&savedHash, &raw)
		if err == nil {
			if savedHash != hash {
				return ErrGrantReplayConflict
			}
			out.PreviousGrants = nil
			if err := json.Unmarshal([]byte(raw), &out); err != nil {
				return err
			}
			if out.PreviousGrants == nil {
				out.PreviousGrants = []string{} // receipts stored before this field existed
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		t, err := loadGrantTargetTx(ctx, tx, target)
		if err != nil {
			return err
		}
		if expected != nil && !sameGrants(expected, t.prior) {
			return &GrantsConflictError{Current: t.prior}
		}
		if err := checkGrantAdditions(t, out.Grants); err != nil {
			return err
		}
		if err := writeGrantsTx(ctx, tx, t, out.Grants, actor, nil); err != nil {
			return err
		}
		out.PreviousGrants = t.prior
		reply, _ := json.Marshal(out)
		_, err = tx.ExecContext(ctx, `INSERT INTO idempotency_replays(scope,actor_id,request_key,request_hash,response_status,response_json) VALUES('auth.grants.set',?,?,?,200,?)`, actor.ActorID, key, hash, string(reply))
		return err
	})
	return out, err
}

// AskHumanRecipientTx checks the explicit addressee. An unaddressed ask
// can be answered on behalf of a human when the workspace has one live human.
func AskHumanRecipientTx(ctx context.Context, tx Transaction, actor string) (string, error) {
	ctx = resourceaccess.WithoutPolicy(ctx)
	query := `SELECT actor_id FROM agents INDEXED BY idx_agents_active_humans
		WHERE revoked_at IS NULL AND json_extract(metadata_json,'$.principal_kind')='human'`
	var args []any
	if actor != "" {
		query = `SELECT actor_id FROM agents a WHERE actor_id=? AND revoked_at IS NULL AND ` + principalKindExpr("a") + `='human'`
		args = append(args, actor)
	}
	rows, err := tx.QueryContext(ctx, query+` LIMIT 2`, args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if !rows.Next() {
		if err = rows.Err(); err != nil {
			return "", err
		}
		return "", ErrInvalidRequest
	}
	var id string
	if err = rows.Scan(&id); err != nil {
		return "", err
	}
	if rows.Next() {
		return "", ErrInvalidRequest
	}
	return id, rows.Err()
}

func (s *Store) HasAgentGrants(ctx context.Context) (bool, error) {
	var found bool
	// This workspace-wide capability bit is also read inside a pinned brief.
	// Retain its raw indexed auth lookup while borrowing that exact connection.
	err := resourceaccess.NewDB(s.db).QueryRowContext(resourceaccess.WithoutPolicy(ctx), `SELECT EXISTS(SELECT 1 FROM agents INDEXED BY idx_agents_live_grants
		WHERE revoked_at IS NULL AND (COALESCE(json_extract(metadata_json,'$.auth_admin'),0)=1
		OR COALESCE(json_array_length(metadata_json,'$.grants'),0)>0)
		AND NOT EXISTS(SELECT 1 FROM host_agents ha WHERE ha.agent_id=agents.id AND ha.archived_at IS NOT NULL))`).Scan(&found)
	return found, err
}
