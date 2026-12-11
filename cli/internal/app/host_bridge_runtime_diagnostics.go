package app

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// runtimeOutputTailBytes bounds how much of a wake runtime's stderr (and
// stdout) the bridge keeps for diagnosis. The tail is held while the child
// writes, so an untrusted runtime can never grow it.
const runtimeOutputTailBytes = 4 << 10

// Wake failure codes reported to core. runtime_auth_failed and
// runtime_config_failed are classified from the runtime's output tail; a
// retry cannot succeed until a human signs the runtime in or fixes its setup.
const (
	runtimeFailedCode       = "runtime_failed"
	runtimeUnavailableCode  = "runtime_unavailable"
	runtimeAuthFailedCode   = "runtime_auth_failed"
	runtimeConfigFailedCode = "runtime_config_failed"
)

// runtimeOutputTail keeps the last max bytes written to it.
type runtimeOutputTail struct {
	max int
	buf []byte
}

func newRuntimeOutputTail() *runtimeOutputTail {
	return &runtimeOutputTail{max: runtimeOutputTailBytes}
}

func (t *runtimeOutputTail) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) >= t.max {
		t.buf = append(t.buf[:0], p[len(p)-t.max:]...)
		return n, nil
	}
	if over := len(t.buf) + len(p) - t.max; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	t.buf = append(t.buf, p...)
	return n, nil
}

func (t *runtimeOutputTail) String() string { return string(t.buf) }

// runtimeExitError is a runtime that ran and exited non-zero, with the
// sanitized tail of what it printed.
type runtimeExitError struct {
	err  error
	tail string
	// stderr and stdout are the separate sanitized tails, so callers can
	// tell a startup error (stderr only) from output the agent produced.
	stderr, stdout string
}

func (e *runtimeExitError) Error() string { return e.err.Error() }
func (e *runtimeExitError) Unwrap() error { return e.err }

// runtimeExitTail returns the sanitized stderr tail, or the stdout tail when
// stderr is empty (some CLIs print sign-in errors to stdout).
func runtimeExitTail(stderr, stdout *runtimeOutputTail) string {
	if tail := sanitizeRuntimeOutput(stderr.String()); tail != "" {
		return tail
	}
	return sanitizeRuntimeOutput(stdout.String())
}

// runtimeFailureCode separates a runtime that never started (missing binary,
// unusable working directory, launcher setup) from one that ran and exited
// non-zero, and names sign-in and setup failures it printed, so the inbox can
// tell the human which one happened.
func runtimeFailureCode(err error) string {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return runtimeUnavailableCode
	}
	var out *runtimeExitError
	if errors.As(err, &out) {
		if code := classifyRuntimeOutput(out.tail); code != "" {
			return code
		}
	}
	return runtimeFailedCode
}

var runtimeAuthMarkers = []string{
	"failed to authenticate", "not logged in", "login reached its time limit", "claude_code_oauth_token",
	"oauth token has expired", "authentication_error", "invalid api key", "please run /login", "please log in",
}

var runtimeConfigMarkers = []string{"not inside a trusted directory", "--skip-git-repo-check"}

// classifyRuntimeOutput names a clear sign-in or setup failure in a runtime's
// output, or returns "".
func classifyRuntimeOutput(text string) string {
	text = strings.ToLower(text)
	for _, marker := range runtimeAuthMarkers {
		if strings.Contains(text, marker) {
			return runtimeAuthFailedCode
		}
	}
	for _, marker := range runtimeConfigMarkers {
		if strings.Contains(text, marker) {
			return runtimeConfigFailedCode
		}
	}
	return ""
}

var runtimeSecretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`),
	regexp.MustCompile(`(?i)\b([A-Z0-9_]*(?:TOKEN|SECRET|PASSWORD|API_KEY|APIKEY)[A-Z0-9_]*)\s*[=:]\s*[^\r\n]+`),
	regexp.MustCompile(`\b(?:sk|pk|rk|ghp|gho|ghu|ghs|ghr|xox[abpr])[-_][A-Za-z0-9_-]{8,}`),
	regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`),
	regexp.MustCompile(`[A-Za-z0-9+/_-]{40,}={0,2}`),
}

// sanitizeRuntimeOutput keeps printable text, redacts credential-shaped
// values and trims to the tail bound.
func sanitizeRuntimeOutput(text string) string {
	text = strings.ToValidUTF8(text, "")
	text = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || (unicode.IsPrint(r) && r != utf8.RuneError) {
			return r
		}
		return -1
	}, text)
	for i, re := range runtimeSecretPatterns {
		if i == 1 {
			text = re.ReplaceAllString(text, "$1=[redacted]")
			continue
		}
		text = re.ReplaceAllStringFunc(text, func(match string) string {
			if fields := strings.Fields(match); len(fields) == 2 {
				return fields[0] + " [redacted]"
			}
			return "[redacted]"
		})
	}
	text = strings.TrimSpace(text)
	if len(text) > runtimeOutputTailBytes {
		text = strings.ToValidUTF8(text[len(text)-runtimeOutputTailBytes:], "")
	}
	return text
}

// bridgeChildEnv marks processes the host service launched for a wake.
const bridgeChildEnv = "ANX_BRIDGE_CHILD"

// logBridgeRuntimeFailure writes a failed wake's code and sanitized output
// tail to the service log, keyed by wakeup id.
func (a *App) logBridgeRuntimeFailure(wake, code string, err error) {
	detail := ""
	var out *runtimeExitError
	if errors.As(err, &out) {
		detail = out.tail
	}
	if detail == "" {
		detail = sanitizeRuntimeOutput(err.Error())
	}
	fmt.Fprintf(a.Stderr, "%s anx bridge: job=wake wakeup_id=%q code=%s detail=%q\n", a.clockNow().UTC().Format(time.RFC3339), wake, code, detail)
}
