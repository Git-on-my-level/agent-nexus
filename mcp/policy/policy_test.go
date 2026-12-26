package policy_test

import (
	"strings"
	"testing"

	"github.com/Git-on-my-level/agent-nexus/mcp/catalog"
	"github.com/Git-on-my-level/agent-nexus/mcp/policy"
)

func TestDefaultToolPolicyYAMLParses(t *testing.T) {
	parsed, err := catalog.LoadPolicy(strings.NewReader(policy.DefaultToolPolicyYAML))
	if err != nil {
		t.Fatalf("LoadPolicy(DefaultToolPolicyYAML) error = %v", err)
	}
	if parsed.SchemaVersion <= 0 {
		t.Fatalf("SchemaVersion = %d, want > 0", parsed.SchemaVersion)
	}
	if len(parsed.ValidClassifications) == 0 {
		t.Fatal("ValidClassifications is empty")
	}
	if len(parsed.Commands) == 0 {
		t.Fatal("Commands map is empty")
	}
	if len(parsed.HostedDefaultCommands) == 0 {
		t.Fatal("HostedDefaultCommands is empty")
	}
	valid := map[string]bool{}
	for _, c := range parsed.ValidClassifications {
		valid[c] = true
	}
	for id, entry := range parsed.Commands {
		if !valid[entry.Classification] {
			t.Errorf("command %q has unknown classification %q", id, entry.Classification)
		}
	}
}
