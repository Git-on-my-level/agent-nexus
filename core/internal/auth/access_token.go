package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"agent-nexus-core/internal/resourceaccess"
)

func (s *Store) AuthenticateAccessToken(ctx context.Context, accessToken string) (Principal, error) {
	if s == nil || s.db == nil {
		return Principal{}, fmt.Errorf("auth store database is not initialized")
	}
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return Principal{}, ErrInvalidToken
	}
	var (
		agentID       string
		username      string
		actorID       string
		principalKind string
		authMethod    string
		authAdmin     bool
		metadataJSON  string
		agentRevoked  sql.NullString
		agentArchived sql.NullString
		expiresAtRaw  string
		tokenRevoked  sql.NullString
		seriesAdapter string
		accessTokenID string
	)
	err := resourceaccess.NewDB(s.db).QueryRowContext(
		ctx,
		fmt.Sprintf(`SELECT a.id, a.username, a.actor_id, %s, %s,
		        COALESCE(json_extract(a.metadata_json, '$.auth_admin'), 0), a.metadata_json,
		        a.revoked_at, t.expires_at, t.revoked_at, COALESCE(t.series_adapter,''), t.id,
		        (SELECT ha.archived_at FROM host_agents ha WHERE ha.agent_id = a.id)
		 FROM auth_access_tokens t
		 JOIN agents a ON a.id = t.agent_id
		 WHERE t.token_hash = ?`, principalKindExpr("a"), authMethodExpr("a")),
		hashToken(accessToken),
	).Scan(&agentID, &username, &actorID, &principalKind, &authMethod, &authAdmin, &metadataJSON, &agentRevoked, &expiresAtRaw, &tokenRevoked, &seriesAdapter, &accessTokenID, &agentArchived)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Principal{}, ErrInvalidToken
		}
		return Principal{}, fmt.Errorf("query access token: %w", err)
	}
	if tokenRevoked.Valid {
		return Principal{}, ErrInvalidToken
	}
	expiresAt, err := time.Parse(time.RFC3339Nano, expiresAtRaw)
	if err != nil {
		return Principal{}, fmt.Errorf("parse access token expiry: %w", err)
	}
	if time.Now().UTC().After(expiresAt) {
		return Principal{}, ErrInvalidToken
	}

	if agentRevoked.Valid {
		return Principal{}, ErrAgentRevoked
	} else if agentArchived.Valid { // archived host persona; see host_personas.go
		return Principal{}, ErrAgentArchived
	}

	return Principal{
		SeriesAdapter: seriesAdapter,
		AccessTokenID: accessTokenID,
		AgentID:       agentID,
		ActorID:       actorID,
		Username:      username,
		PrincipalKind: strings.TrimSpace(principalKind),
		AuthMethod:    strings.TrimSpace(authMethod),
		AuthAdmin:     authAdmin && seriesAdapter == "",
		Grants:        tokenGrants(metadataJSON, authAdmin, principalKind, seriesAdapter),
	}, nil
}
