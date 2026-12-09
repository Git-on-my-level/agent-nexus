package app

import (
	"context"
	"os/exec"
	"testing"
)

func TestRuntimeFailureCodeSeparatesStartFromExit(t *testing.T) {
	if got := runtimeFailureCode(exec.CommandContext(context.Background(), "/nonexistent/anx-runtime").Run()); got != "runtime_unavailable" {
		t.Fatalf("start failure = %q, want runtime_unavailable", got)
	}
	if got := runtimeFailureCode(exec.CommandContext(context.Background(), "sh", "-c", "exit 3").Run()); got != "runtime_failed" {
		t.Fatalf("exit failure = %q, want runtime_failed", got)
	}
}
