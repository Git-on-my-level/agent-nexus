package app

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed agent-facing-commands.json
var agentFacingCommandsJSON []byte

// agentFacingManifest records a justification for each native command and each
// named HTTP operation available through anx api.
type agentFacingManifest struct {
	Commands   map[string]string `json:"commands"`
	Operations map[string]string `json:"operations"`
}

func loadAgentFacingManifest() (agentFacingManifest, error) {
	var manifest agentFacingManifest
	err := json.Unmarshal(agentFacingCommandsJSON, &manifest)
	return manifest, err
}

var consumerManifest = sync.OnceValues(loadAgentFacingManifest)

func isAgentFacingOperation(commandID string) bool {
	manifest, err := consumerManifest()
	if err != nil {
		return false
	}
	_, ok := manifest.Operations[commandID]
	return ok
}
