package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	hostbridge "agent-nexus-cli/internal/bridge"
)

const bridgeRestartCommand = "anx bridge stop && anx bridge start"

// bridgeDaemonVersion compares the version the running service recorded in
// status.json with this binary. A running service with no recorded version
// predates version reporting, so it is older than this binary. It returns the
// doctor check and, when stale, the warning bridge status shows.
func bridgeDaemonVersion(running bool, state *localBridgeState, current string) (map[string]any, string) {
	check := map[string]any{"check": "daemon_version", "ok": true, "binary_version": current}
	if !running || state == nil {
		return check, ""
	}
	check["running_version"] = state.Version
	if state.Version == current {
		return check, ""
	}
	warning := "stale_daemon: running " + state.Version + ", binary on disk is " + current + "; restart bridge: " + bridgeRestartCommand
	if state.Version == "" {
		warning = "stale_daemon: the running service predates version reporting, binary on disk is " + current + "; restart bridge: " + bridgeRestartCommand
	}
	check["ok"], check["detail"], check["repair"] = false, warning, bridgeRestartCommand
	return check, warning
}

// bridgeRuntimeAuth is a sign-in probe result: ready, auth_failed or unknown.
type bridgeRuntimeAuth struct {
	State  string
	Detail string
}

// bridgeRuntimeAuthTimeout bounds one runtime sign-in probe in doctor.
const bridgeRuntimeAuthTimeout = 10 * time.Second

// bridgeRuntimeAuthProbe checks whether a preset runtime is signed in. Tests
// replace it; the default runs the adapter's own read-only status command.
var bridgeRuntimeAuthProbe = defaultBridgeRuntimeAuthProbe

// runtimeAuthStatusArgv is the read-only sign-in status command for a preset
// runtime, or nil when the adapter has none.
func runtimeAuthStatusArgv(r hostbridge.Runtime) []string {
	if len(r.Argv) == 0 {
		return nil
	}
	switch r.Adapter {
	case "claude":
		return []string{r.Argv[0], "auth", "status"}
	case "codex":
		// login status inherits the wake cwd. Without this flag an untrusted
		// directory exits non-zero even when the runtime is signed in.
		return []string{r.Argv[0], "login", "status", "--skip-git-repo-check"}
	}
	return nil
}

func runtimeAuthLoginHint(adapter string) string {
	switch adapter {
	case "claude":
		return "claude auth login"
	case "codex":
		return "codex login"
	}
	return "the runtime's sign-in command"
}

func defaultBridgeRuntimeAuthProbe(ctx context.Context, r hostbridge.Runtime) (bridgeRuntimeAuth, bool) {
	argv := runtimeAuthStatusArgv(r)
	if argv == nil {
		return bridgeRuntimeAuth{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, bridgeRuntimeAuthTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	configureAnswerCommand(cmd)
	cmd.Dir = r.CWD
	env := os.Environ()
	for k, v := range r.Env {
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	stderr, stdout := newRuntimeOutputTail(), newRuntimeOutputTail()
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	return classifyRuntimeAuthStatus(err, ctx.Err() != nil, sanitizeRuntimeOutput(stdout.String()+"\n"+stderr.String())), true
}

// classifyRuntimeAuthStatus reads a sign-in status command's outcome. A
// signed-out report, or a non-zero exit that is not a setup failure, is
// auth_failed. A directory or trust failure is runtime_config_failed, the
// same split wake uses. A probe that could not run or timed out is unknown,
// never a false ready.
func classifyRuntimeAuthStatus(err error, timedOut bool, output string) bridgeRuntimeAuth {
	lower := strings.ToLower(output)
	code := classifyRuntimeOutput(output)
	signedOut := code == runtimeAuthFailedCode ||
		strings.Contains(strings.ReplaceAll(lower, " ", ""), `"loggedin":false`)
	var exit *exec.ExitError
	switch {
	case timedOut:
		return bridgeRuntimeAuth{State: "unknown", Detail: "sign-in status check timed out"}
	case err != nil && !errors.As(err, &exit):
		return bridgeRuntimeAuth{State: "unknown", Detail: sanitizeRuntimeOutput(err.Error())}
	case signedOut:
		return bridgeRuntimeAuth{State: "auth_failed", Detail: truncateHook(output, 512)}
	case code == runtimeConfigFailedCode:
		return bridgeRuntimeAuth{State: "runtime_config_failed", Detail: truncateHook(output, 512)}
	case err != nil:
		return bridgeRuntimeAuth{State: "auth_failed", Detail: truncateHook(output, 512)}
	}
	return bridgeRuntimeAuth{State: "ready"}
}

// bridgeRuntimeAuthChecks probes each wake runtime's sign-in once per
// distinct runtime binary and environment. Doctor only: it runs commands.
func bridgeRuntimeAuthChecks(ctx context.Context, r hostbridge.Registry) ([]map[string]any, map[string]string) {
	checks := []map[string]any{}
	failed := map[string]string{}
	seen := map[string]bridgeRuntimeAuth{}
	for _, w := range r.Workspaces {
		for _, agent := range w.Agents {
			if !agent.Jobs["wake"] || agent.Runtime == nil || runtimeAuthStatusArgv(*agent.Runtime) == nil {
				continue
			}
			key := agent.Runtime.Argv[0] + "\x00" + agent.Runtime.CWD + "\x00" + hostbridgeEnvKey(agent.Runtime.Env)
			result, ok := seen[key]
			if !ok {
				if result, ok = bridgeRuntimeAuthProbe(ctx, *agent.Runtime); !ok {
					continue
				}
				seen[key] = result
			}
			hint := runtimeAuthLoginHint(agent.Runtime.Adapter)
			check := map[string]any{"workspace_id": w.ID, "actor_id": agent.ActorID, "check": "runtime_auth", "adapter": agent.Runtime.Adapter,
				"ok": result.State == "ready" || result.State == "unknown", "state": result.State}
			if result.Detail != "" {
				check["detail"] = result.Detail
			}
			switch result.State {
			case "auth_failed":
				check["repair"] = "sign the runtime in as the bridge's user (" + hint + "), then rerun anx bridge doctor"
				failed[w.ID+"\x00"+agent.ActorID] = "auth_failed: " + agent.Runtime.Adapter + " is not signed in; run " + hint + " as the bridge's user"
			case "runtime_config_failed":
				check["repair"] = "fix the runtime setup in its working directory, then rerun anx bridge doctor"
			case "ready":
				// Signed in.
			default:
				check["repair"] = "sign the runtime in as the bridge's user (" + hint + "), then rerun anx bridge doctor"
			}
			checks = append(checks, check)
		}
	}
	return checks, failed
}

func hostbridgeEnvKey(env map[string]string) string {
	keys := make([]string, 0, len(env))
	for k, v := range env {
		keys = append(keys, k+"="+v)
	}
	sort.Strings(keys)
	return strings.Join(keys, "\x00")
}

// markBridgeAuthFailures turns agent rows whose runtime is signed out to not
// ready, so doctor never reports a wake runtime that cannot run as ready.
func markBridgeAuthFailures(rows []map[string]any, failed map[string]string) {
	for _, row := range rows {
		if reason, ok := failed[anyString(row["workspace_id"])+"\x00"+anyString(row["actor_id"])]; ok {
			row["ready"], row["reason"] = false, reason
		}
	}
}
