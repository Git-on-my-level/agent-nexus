package executor

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Git-on-my-level/agent-nexus/mcp/catalog"
)

func testTool(t *testing.T, commandID string) catalog.Tool {
	t.Helper()
	tool, ok := testCatalog(t).Lookup(catalog.ToolName(commandIDForCatalog(commandID)))
	if !ok {
		t.Fatalf("missing test tool %s", commandID)
	}
	if commandID == "boards.create.required" {
		tool.Metadata.CommandID = "boards.create"
	}
	return tool
}

func commandIDForCatalog(commandID string) string {
	if commandID == "boards.create.required" {
		return commandID
	}
	return commandID
}

func testCatalog(t *testing.T) *catalog.Catalog {
	t.Helper()
	cat, err := catalog.Build(catalog.CommandRegistry{Commands: []catalog.Command{
		{
			CommandID:  "cards.get",
			Group:      "cards",
			Method:     http.MethodGet,
			Path:       "/cards/{card_id}",
			PathParams: []string{"card_id"},
		},
		{
			CommandID: "cards.list",
			Group:     "cards",
			Method:    http.MethodGet,
			Path:      "/cards",
			InputMode: "none",
		},
		{
			CommandID:  "cards.patch",
			Group:      "cards",
			Method:     http.MethodPatch,
			Path:       "/cards/{card_id}",
			PathParams: []string{"card_id"},
			InputMode:  "json-body",
		},
		{
			CommandID: "boards.create",
			Group:     "boards",
			Method:    http.MethodPost,
			Path:      "/boards",
			InputMode: "json-body",
		},
		{
			CommandID: "boards.create.required",
			Group:     "boards",
			Method:    http.MethodPost,
			Path:      "/boards",
			InputMode: "json-body",
			BodySchema: catalog.FieldSchema{Required: []catalog.Field{
				{Name: "title", Type: "string"},
			}},
		},
	}}, catalog.Policy{
		ValidClassifications: []string{catalog.ClassificationExposedRead, catalog.ClassificationExposedWrite},
		Commands: map[string]catalog.PolicyEntry{
			"cards.get":              {Classification: catalog.ClassificationExposedRead},
			"cards.list":             {Classification: catalog.ClassificationExposedRead},
			"cards.patch":            {Classification: catalog.ClassificationExposedWrite},
			"boards.create":          {Classification: catalog.ClassificationExposedWrite},
			"boards.create.required": {Classification: catalog.ClassificationExposedWrite},
		},
	}, catalog.BuildOptions{})
	if err != nil {
		t.Fatalf("catalog.Build() error = %v", err)
	}
	return cat
}

func generatedTestCatalog(t *testing.T, allowed map[string]bool) *catalog.Catalog {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	mcpRoot := filepath.Dir(filepath.Dir(file))
	commandsFile, err := os.Open(filepath.Join(mcpRoot, "..", "contracts", "gen", "meta", "commands.json"))
	if err != nil {
		t.Fatalf("open commands metadata: %v", err)
	}
	defer commandsFile.Close()
	registry, err := catalog.LoadCommandRegistry(commandsFile)
	if err != nil {
		t.Fatalf("LoadCommandRegistry() error = %v", err)
	}
	policyFile, err := os.Open(filepath.Join(mcpRoot, "policy", "default_tool_policy.yaml"))
	if err != nil {
		t.Fatalf("open default policy: %v", err)
	}
	defer policyFile.Close()
	policy, err := catalog.LoadPolicy(policyFile)
	if err != nil {
		t.Fatalf("LoadPolicy() error = %v", err)
	}
	cat, err := catalog.Build(registry, policy, catalog.BuildOptions{AllowedClassifications: allowed})
	if err != nil {
		t.Fatalf("catalog.Build() error = %v", err)
	}
	return cat
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, payload any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}

func mustJSON(t *testing.T, payload any) []byte {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	return encoded
}
