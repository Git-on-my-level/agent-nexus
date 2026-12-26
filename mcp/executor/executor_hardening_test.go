package executor

import (
	"math"
	"testing"

	"github.com/Git-on-my-level/agent-nexus/mcp/catalog"
)

func TestNewWorkspaceExecutorDefensivelyCopiesHeaderMaps(t *testing.T) {
	t.Parallel()

	additional := map[string]string{"X-Workspace": "ws-a"}
	authHeaders := map[string]string{"X-Auth-Scope": "scope-a"}

	exec := NewWorkspaceExecutor("http://127.0.0.1:8000", Options{
		Auth: AuthContext{
			BearerToken: "token-1",
			Headers:     authHeaders,
		},
		AdditionalHeaders: additional,
	})

	// Mutating caller-owned maps after construction must not affect executor headers.
	additional["X-Workspace"] = "ws-evil"
	additional["X-Injected"] = "yes"
	authHeaders["X-Auth-Scope"] = "scope-evil"

	headers := exec.requestHeaders("")
	if headers["X-Workspace"] != "ws-a" {
		t.Fatalf("X-Workspace = %q, want ws-a", headers["X-Workspace"])
	}
	if headers["X-Auth-Scope"] != "scope-a" {
		t.Fatalf("X-Auth-Scope = %q, want scope-a", headers["X-Auth-Scope"])
	}
	if _, leaked := headers["X-Injected"]; leaked {
		t.Fatalf("caller mutation leaked X-Injected into executor headers")
	}
}

func TestValidateQueryAcceptsIntAndInt64AndRejectsNonFiniteLimit(t *testing.T) {
	t.Parallel()

	tool := catalog.Tool{
		Name: "anx_cards_list",
		Metadata: catalog.Metadata{
			CommandID: "cards.list",
			Method:    "GET",
			Path:      "/cards",
		},
		InputSchema: map[string]any{
			"properties": map[string]any{
				"query": map[string]any{"type": "object"},
			},
		},
	}

	got, err := validateArguments(tool, map[string]any{
		"query": map[string]any{
			"since_seq": int64(42),
			"ids":       []any{1, int64(2), "three"},
		},
	}, 100)
	if err != nil {
		t.Fatalf("validateArguments() error = %v", err)
	}
	if got.Query["since_seq"] != int64(42) {
		t.Fatalf("since_seq = %#v, want int64(42)", got.Query["since_seq"])
	}
	ids, ok := got.Query["ids"].([]string)
	if !ok || len(ids) != 3 || ids[0] != "1" || ids[1] != "2" || ids[2] != "three" {
		t.Fatalf("ids = %#v, want [1 2 three]", got.Query["ids"])
	}

	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1.5} {
		if _, err := integerValue(bad); err == nil {
			t.Fatalf("integerValue(%v) succeeded, want error", bad)
		}
	}
}
