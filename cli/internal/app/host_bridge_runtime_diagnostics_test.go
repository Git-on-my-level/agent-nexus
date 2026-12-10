package app

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"testing"

	hostbridge "agent-nexus-cli/internal/bridge"
	"agent-nexus-cli/internal/config"
)

func TestRuntimeOutputTailKeepsBoundedTail(t *testing.T) {
	tail := newRuntimeOutputTail()
	for i := 0; i < 3; i++ {
		_, _ = tail.Write(bytes.Repeat([]byte{'a' + byte(i)}, runtimeOutputTailBytes-10))
	}
	_, _ = tail.Write([]byte("END"))
	got := tail.String()
	if len(got) != runtimeOutputTailBytes || !strings.HasSuffix(got, "cEND") {
		t.Fatalf("tail len=%d suffix=%q", len(got), got[len(got)-8:])
	}
	big := newRuntimeOutputTail()
	_, _ = big.Write(append(bytes.Repeat([]byte("x"), 3*runtimeOutputTailBytes), "last"...))
	if len(big.String()) != runtimeOutputTailBytes || !strings.HasSuffix(big.String(), "last") {
		t.Fatalf("large write tail len=%d", len(big.String()))
	}
}

func TestBridgeRuntimeFailureClassifiesOutputTail(t *testing.T) {
	a := newTestApp(t)
	cfg := config.Resolved{As: "worker", BaseURL: "https://anx.invalid", ConfigDir: t.TempDir()}
	for _, tc := range []struct {
		name, script, want string
	}{
		{"stderr auth", `echo "Failed to authenticate. API Error: 401 authentication_error token=sk-ant-oat01-SECRETSECRETSECRET" >&2; exit 1`, runtimeAuthFailedCode},
		{"stdout auth when stderr empty", `echo "Not logged in · Please run /login"; exit 1`, runtimeAuthFailedCode},
		{"expired login", `echo "Your login reached its time limit." >&2; exit 2`, runtimeAuthFailedCode},
		{"untrusted directory", `echo "Not inside a trusted directory and --skip-git-repo-check was not specified." >&2; exit 1`, runtimeConfigFailedCode},
		{"plain failure", `echo "segfault in model" >&2; exit 3`, runtimeFailedCode},
	} {
		r := hostbridge.Runtime{Argv: []string{"/bin/sh", "-c", tc.script}, CWD: t.TempDir()}
		err := a.launchBridgeRuntime(context.Background(), cfg, r, "prompt", nil)
		if got := runtimeFailureCode(err); got != tc.want {
			t.Fatalf("%s: code %q want %q (%v)", tc.name, got, tc.want, err)
		}
		var buf bytes.Buffer
		a.Stderr = &buf
		a.logBridgeRuntimeFailure("wake-123", runtimeFailureCode(err), err)
		line := buf.String()
		if !strings.Contains(line, `wakeup_id="wake-123"`) || !strings.Contains(line, "code="+tc.want) || strings.Contains(line, "SECRETSECRET") || strings.Count(line, "\n") != 1 {
			t.Fatalf("%s: log line %q", tc.name, line)
		}
	}
	if got := runtimeFailureCode(a.launchBridgeRuntime(context.Background(), cfg, hostbridge.Runtime{Argv: []string{"/nonexistent/anx-runtime"}, CWD: t.TempDir()}, "", nil)); got != runtimeUnavailableCode {
		t.Fatalf("missing binary = %q", got)
	}
	if got := runtimeFailureCode(exec.Command("sh", "-c", "exit 1").Run()); got != runtimeFailedCode {
		t.Fatalf("bare exit error = %q", got)
	}
}

func TestBridgeRuntimeChildMarker(t *testing.T) {
	a := newTestApp(t)
	cfg := config.Resolved{As: "worker", BaseURL: "https://anx.invalid", ConfigDir: t.TempDir()}
	r := hostbridge.Runtime{Argv: []string{"/bin/sh", "-c", `test "$` + bridgeChildEnv + `" = 1`}, CWD: t.TempDir()}
	if err := a.launchBridgeRuntime(context.Background(), cfg, r, "", nil); err != nil {
		t.Fatalf("runtime did not see %s: %v", bridgeChildEnv, err)
	}
}

func TestSanitizeRuntimeOutputRedactsCredentials(t *testing.T) {
	in := "Authorization: Bearer abcdefghijklmnop\nCLAUDE_CODE_OAUTH_TOKEN=sk-ant-oat01-abcdefghijklmnop\n" +
		"DB_PASSWORD=correct horse battery staple\nkey ghp_abcdefghijklmnopqrst\n" +
		"jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.c2lnbmF0dXJlc2lnbmF0dXJl\x1b[31m red\x00"
	out := sanitizeRuntimeOutput(in)
	for _, leaked := range []string{"abcdefghijklmnop", "horse", "battery", "staple", "ghp_", "eyJhbGci", "\x1b", "\x00"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("leaked %q: %q", leaked, out)
		}
	}
	if !strings.Contains(out, "CLAUDE_CODE_OAUTH_TOKEN=[redacted]") || !strings.Contains(out, "DB_PASSWORD=[redacted]") || classifyRuntimeOutput(out) != runtimeAuthFailedCode {
		t.Fatalf("sanitized output lost its diagnosis: %q", out)
	}
}
