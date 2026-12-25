package app

import (
	"bytes"
	"strings"
	"testing"

	"agent-nexus-cli/internal/errnorm"
)

func TestRenderErrorTextModeIncludesHintLine(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	a := &App{Stderr: &stderr}
	err := errnorm.FromHTTPFailure(409, []byte(`{"error":{"code":"conflict","message":"board has been updated; refresh and retry","recoverable":true,"hint":"generic"}}`))
	exit := a.renderError(machineCommandIdentity{Command: "boards", CommandID: "boards.get"}, false, err)
	if exit != 4 {
		t.Fatalf("expected exit 4, got %d", exit)
	}
	out := stderr.String()
	if !strings.Contains(out, "error conflict: ") {
		t.Fatalf("expected error line, got %q", out)
	}
	if !strings.HasPrefix(out, "error conflict: ") {
		t.Fatalf("unexpected format: %q", out)
	}
	if !strings.Contains(out, "if_board_updated_at") || !strings.Contains(out, "if_board_updated_at") {
		t.Fatalf("expected hint line with token name, got %q", out)
	}
}

func backtickCommands(s string) []string {
	var out []string
	for {
		start := strings.Index(s, "`")
		if start < 0 {
			return out
		}
		s = s[start+1:]
		end := strings.Index(s, "`")
		if end < 0 {
			return out
		}
		out = append(out, s[:end])
		s = s[end+1:]
	}
}

func tokenizeHintCommand(cmd string) []string {
	fields := strings.Fields(cmd)
	if len(fields) > 0 && fields[0] == "anx" {
		fields = fields[1:]
	}
	for i, f := range fields {
		if f == "<id>" || f == "<ref>" {
			fields[i] = "decision-1"
		}
	}
	return fields
}

func TestRenderQuotaError(t *testing.T) {
	t.Parallel()
	message := "Workspace artifact limit reached (996/1000). This operation needs 5 more. Remove content or raise the configured workspace limit."
	err := errnorm.FromHTTPFailure(409, []byte(`{"error":{"code":"quota_exceeded","message":"`+message+`","recoverable":false},"quota":{"metric":"artifacts","current":996,"limit":1000,"delta":5,"projected":1001}}`))
	var stderr bytes.Buffer
	a := &App{Stderr: &stderr}
	if exit := a.renderError(machineCommandIdentity{Command: "work create", CommandID: "work.create"}, false, err); exit != 4 {
		t.Fatalf("exit=%d", exit)
	}
	if !strings.Contains(stderr.String(), message) || strings.Contains(strings.ToLower(stderr.String()), "retry once") || errnorm.RecoverableValue(err) {
		t.Fatalf("bad quota output: %s", stderr.String())
	}
}
