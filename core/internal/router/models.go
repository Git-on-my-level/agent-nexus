package router

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"agent-nexus-core/internal/auth"
)

const (
	WakeArtifactKind   = "agent_wake"
	MessagePostedEvent = "message_posted"
)

type AgentRegistration = auth.AgentRegistration

type AgentBridgeCheckin struct {
	Handle            string   `json:"handle"`
	ActorID           string   `json:"actor_id"`
	WorkspaceID       string   `json:"workspace_id"`
	WorkspaceIDs      []string `json:"workspace_ids"`
	BridgeInstanceID  string   `json:"bridge_instance_id"`
	CheckedInAt       string   `json:"checked_in_at"`
	ExpiresAt         string   `json:"expires_at"`
	ProofSignatureB64 string   `json:"proof_signature_b64"`
}

func WakeupRequestKey(workspaceID string, threadID string, messageEventID string, actorID string) string {
	return "wake-req-" + sha256Text(workspaceID, threadID, messageEventID, actorID)[:24]
}

func WakeupArtifactID(workspaceID string, threadID string, messageEventID string, actorID string) string {
	return "wake_" + sha256Text(workspaceID, threadID, messageEventID, actorID)[:24]
}

func sha256Text(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}
