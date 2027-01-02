package desk

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"net/http"
	"slices"
	"strings"
)

type Principal interface{ principal() }
type Agent struct {
	ID        AgentID
	Workspace WorkspaceID
}
type Human struct {
	ID         HumanID
	Workspaces []WorkspaceID
}

func (Agent) principal()                  {}
func (Human) principal()                  {}
func (h Human) allows(w WorkspaceID) bool { return w != "" && slices.Contains(h.Workspaces, w) }

type Authenticator interface {
	Principal(*http.Request) (Principal, error)
}
type Bearer struct {
	Store      *SQLiteStore
	Human      Human
	HumanToken string
}

func (s *SQLiteStore) Register(ctx context.Context, a Agent, token string) error {
	if a.ID == "" || a.Workspace == "" || token == "" {
		return Invalid
	}
	hash := sha256.Sum256([]byte(token))
	_, err := s.db.ExecContext(ctx, "INSERT INTO desk_agents(workspace_id,agent_id,token_hash) VALUES(?,?,?) ON CONFLICT(workspace_id,agent_id) DO UPDATE SET lenient_intake=CASE WHEN token_hash=excluded.token_hash THEN lenient_intake ELSE 0 END,webhook_secret=CASE WHEN token_hash=excluded.token_hash THEN webhook_secret ELSE x'' END,token_hash=excluded.token_hash", a.Workspace, a.ID, hash[:])
	return err
}
func (b Bearer) Principal(r *http.Request) (Principal, error) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		return nil, Forbidden
	}
	hash := sha256.Sum256([]byte(token))
	var a Agent
	err := b.Store.db.QueryRowContext(r.Context(), "SELECT workspace_id,agent_id FROM desk_agents WHERE token_hash=?", hash[:]).Scan(&a.Workspace, &a.ID)
	if err == nil {
		return a, nil
	}
	if err == sql.ErrNoRows && token == b.HumanToken && b.Human.ID != "" {
		return b.Human, nil
	}
	return nil, Forbidden
}
