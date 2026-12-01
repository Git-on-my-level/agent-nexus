package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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
	PrincipalID string   `json:"principal_id"`
	Grants      []string `json:"grants"`
}

func (s *Store) SetGrants(ctx context.Context, target string, requested []string, key, hash string, actor Principal) (PrincipalGrants, error) {
	out := PrincipalGrants{PrincipalID: target, Grants: []string{}}
	if requested == nil || strings.TrimSpace(key) != key || key == "" || len(key) > 128 {
		return out, ErrInvalidRequest
	}
	for _, grant := range knownGrants {
		if slices.Contains(requested, grant) {
			out.Grants = append(out.Grants, grant)
		}
	}
	if len(out.Grants) != len(requested) {
		return out, ErrInvalidRequest
	}
	err := resourceaccess.NewDB(s.db).WriteTransaction(ctx, func(ctx context.Context, tx *resourceaccess.Tx) error {
		if err := RequireHumanTx(ctx, tx, actor); err != nil {
			return err
		}
		var raw, savedHash string
		err := tx.QueryRowContext(ctx, `SELECT request_hash,response_json FROM idempotency_replays WHERE scope='auth.grants.set' AND actor_id=? AND request_key=?`, actor.ActorID, key).Scan(&savedHash, &raw)
		if err == nil {
			if savedHash != hash {
				return ErrGrantReplayConflict
			}
			return json.Unmarshal([]byte(raw), &out)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var kind, metadata string
		var legacy bool
		var targetActor string
		err = tx.QueryRowContext(ctx, `SELECT `+principalKindExpr("a")+`,metadata_json,COALESCE(json_extract(metadata_json,'$.auth_admin'),0),actor_id
			FROM agents a WHERE id=? AND revoked_at IS NULL AND NOT EXISTS
			(SELECT 1 FROM host_agents ha WHERE ha.agent_id=a.id AND ha.archived_at IS NOT NULL)`, target).Scan(&kind, &metadata, &legacy, &targetActor)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAgentNotFound
		}
		if err != nil {
			return err
		}
		if kind != string(PrincipalKindAgent) {
			return ErrInvalidRequest
		}
		prior := principalGrants(metadata, legacy, kind)
		admin := AuthAdmin{PrincipalID: target}
		if err := authAdminHostScope(ctx, tx, &admin); err != nil {
			return err
		}
		if admin.HostID == "" && (slices.Contains(out.Grants, GrantAskTriage) || slices.Contains(out.Grants, GrantAskAnswerUnderRuling)) {
			return ErrInvalidRequest
		}
		encoded, _ := json.Marshal(out.Grants)
		if !slices.Equal(prior, out.Grants) {
			if _, err := tx.ExecContext(ctx, `UPDATE agents SET metadata_json=json_set(metadata_json,'$.grants',json(?),'$.auth_admin',json(?)),updated_at=? WHERE id=?`, string(encoded), boolJSON(slices.Contains(out.Grants, GrantAccessAdmin)), hostNow(), target); err != nil {
				return err
			}
			if err := recordAuthAuditEventTx(ctx, tx, AuthAuditEventInput{EventType: "agent_grants_changed", ActorAgentID: actor.AgentID, ActorActorID: actor.ActorID, SubjectAgentID: target, SubjectActorID: targetActor, Metadata: map[string]any{"grants": out.Grants, "previous_grants": prior, "host_id": admin.HostID, "agent_name": admin.AgentName}}); err != nil {
				return err
			}
		}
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
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM agents INDEXED BY idx_agents_live_grants
		WHERE revoked_at IS NULL AND (COALESCE(json_extract(metadata_json,'$.auth_admin'),0)=1
		OR COALESCE(json_array_length(metadata_json,'$.grants'),0)>0)
		AND NOT EXISTS(SELECT 1 FROM host_agents ha WHERE ha.agent_id=agents.id AND ha.archived_at IS NOT NULL))`).Scan(&found)
	return found, err
}
