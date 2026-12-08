package app

import (
	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/profile"
)

// configuredIdentity is the last resort when --as, ANX_AS, agentctl and the
// harness did not name a principal and did not conflict. Exactly one host
// persona this machine has used wins. With none, exactly one local profile
// wins, or the profile named default when several remain. Several host
// personas are listed in the repair instead of guessed.
func (a *App) configuredIdentity(cfg config.Resolved) (string, string, bool) {
	names := a.knownHostPersonaNames(cfg)
	if len(names) == 1 {
		return names[0], "config:host-persona", true
	}
	if len(names) > 1 {
		return "", "", false
	}
	dir, err := a.configDir(cfg)
	if err != nil {
		return "", "", false
	}
	agents, err := profile.ListAgentsAt(dir)
	if err != nil || len(agents) == 0 {
		return "", "", false
	}
	if len(agents) == 1 && agentNamePattern.MatchString(agents[0]) {
		return agents[0], "config:profile", true
	}
	for _, agent := range agents {
		if agent == config.DefaultAgent && agentNamePattern.MatchString(agent) {
			return agent, "config:profile", true
		}
	}
	return "", "", false
}

func explicitIdentitySource(source string) bool {
	return source == "flag:--as" || source == "env:ANX_AS"
}
