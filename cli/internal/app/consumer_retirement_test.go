package app

import (
	"strings"
	"testing"

	"agent-nexus-cli/internal/registry"
)

func TestRetiredConsumerOpsAreUnavailable(t *testing.T) {
	t.Parallel()
	for _, path := range []string{
		"access index status",
		"debug actors create",
		"debug derived rebuild",
		"debug meta ops health",
		"primitives",
		"primitives guide",
	} {
		t.Run(path, func(t *testing.T) {
			args := strings.Fields(path)
			for _, invocation := range [][]string{args, append([]string{"help"}, args...)} {
				raw := runCLIForTest(t, t.TempDir(), nil, nil, append([]string{"--json"}, invocation...))
				code := asMap(assertEnvelopeError(t, raw)["error"])["code"]
				if code != "unknown_command" && code != "unknown_subcommand" {
					t.Fatalf("%v returned %s", invocation, raw)
				}
			}
		})
	}

	meta, err := registry.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{
		"access.index.status", "actors.create", "auth.passkey.dev.login", "auth.passkey.dev.register",
		"derived.rebuild", "ops.blob.usage.rebuild", "ops.health", "ops.usage.summary", "usage.summary.v1",
	} {
		cmd, ok := meta.CommandByID(id)
		if !ok || cmd.Path == "" {
			t.Fatalf("HTTP operation %q is missing", id)
		}
		for _, name := range []string{cmd.CommandID, cmd.OperationID} {
			raw := runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "api", name})
			if got := asMap(assertEnvelopeError(t, raw)["error"])["code"]; got != "unknown_operation" {
				t.Errorf("named API operation %q returned %s", name, raw)
			}
		}
	}
}

func TestConsumerOpsCategoryDistinguishesWorkspaceIdentity(t *testing.T) {
	for _, path := range []string{
		"storage-maintenance compact", "storage migrate", "deploy preview", "release ship",
		"host-ops restart", "platform admin list", "debug sql", "meta ops health",
		"auth passkey dev login", "ops.health", "/v1/usage/summary",
		"agent-nexus-cli/internal/storage/maintenance",
	} {
		if !forbiddenConsumerSurface(path) {
			t.Errorf("expected ops category for %q", path)
		}
	}
	for _, path := range []string{
		"host enroll", "host revoke", "auth admins grant", "auth access-requests request",
		"debug events list", "debug meta docs", "bridge install", "update",
	} {
		if forbiddenConsumerSurface(path) {
			t.Errorf("agent-facing command %q matched an ops category", path)
		}
	}
}
