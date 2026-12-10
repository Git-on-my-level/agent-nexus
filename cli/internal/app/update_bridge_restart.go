package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	hostbridge "agent-nexus-cli/internal/bridge"
)

// updateRestartBridge restarts a running host service after anx update
// replaced the binary, so bridges never keep running an old build. Tests
// replace it.
var updateRestartBridge = func(ctx context.Context, a *App, path string) map[string]any {
	return a.restartBridgeAfterUpdate(ctx, path)
}

// restartBridgeAfterUpdate restarts the host service in place when it is
// running. It never starts a stopped service, skips a restart from inside a
// bridge wake, and defers when any wake runtime receipt is currently executing
// so an in-flight wake is never interrupted.
func (a *App) restartBridgeAfterUpdate(ctx context.Context, path string) map[string]any {
	root, err := a.hostBridgeRoot()
	if err != nil || askBridgeLockState(filepath.Join(root, "service.lock")) != answerBridgeRunning {
		return map[string]any{"state": "not_running"}
	}
	if a.Getenv != nil && a.Getenv(bridgeChildEnv) != "" {
		return map[string]any{"state": "skipped", "reason": "this anx runs inside a bridge wake; restarting would stop it", "next": bridgeRestartCommand}
	}
	if reason := bridgeInFlightWakeReason(root); reason != "" {
		return map[string]any{"state": "deferred", "reason": reason, "next": bridgeRestartCommand}
	}
	home, err := a.bridgeHome()
	if err != nil {
		return map[string]any{"state": "failed", "detail": err.Error(), "next": bridgeRestartCommand}
	}
	unit, err := hostbridge.UnitFor(bridgePlatform, home, path, os.Getuid())
	if err == nil {
		err = bridgeServiceRestart(ctx, unit)
	}
	if err != nil {
		return map[string]any{"state": "failed", "detail": truncateHook(err.Error(), 256), "next": bridgeRestartCommand}
	}
	return map[string]any{"state": "restarted", "service": unit.Label}
}

func bridgeInFlightWakeReason(root string) string {
	reg, err := hostbridge.Load(root)
	if err != nil {
		return "could not inspect bridge registry for in-flight wakes"
	}
	for _, w := range reg.Workspaces {
		for _, agent := range w.Agents {
			if !agent.Jobs["wake"] {
				continue
			}
			for _, dir := range agent.RegistryDirs {
				inProgress, err := inspectRuntimeReceipts(dir, true, false)
				if err != nil {
					return "could not verify runtime wake receipts are idle"
				}
				if inProgress {
					return "a bridge wake is currently executing; restarting would interrupt it"
				}
			}
		}
	}
	return ""
}

// bridgeServiceRestart restarts a loaded unit in place: launchctl kickstart -k
// or systemctl --user restart.
func bridgeServiceRestart(ctx context.Context, unit hostbridge.UnitPlan) error {
	argv := []string{"systemctl", "--user", "restart", unit.Label}
	if unit.Kind == "launchd" {
		argv = []string{"launchctl", "kickstart", "-k", "gui/" + strconv.Itoa(os.Getuid()) + "/" + unit.Label}
	}
	out, stderr, err := bridgeCommandRun(ctx, argv[0], argv[1:]...)
	if err != nil {
		return fmt.Errorf("%s: %w: %s", argv[0], err, strings.TrimSpace(out+stderr))
	}
	return nil
}

// finishUpdateBridge restarts a running bridge onto the new binary and tells
// the operator what happened, or what to run when it could not.
func (a *App) finishUpdateBridge(ctx context.Context, path string, result *commandResult) {
	restart := updateRestartBridge(ctx, a, path)
	if data, ok := result.Data.(map[string]any); ok {
		data["bridge_restart"] = restart
	}
	switch restart["state"] {
	case "restarted":
		result.Text = strings.TrimSuffix(result.Text, "\n") + "\nBridge: restarted the host service on the new binary."
	case "not_running":
		appendUpdateBridgeReminderText(&result.Text)
	default:
		result.Text = strings.TrimSuffix(result.Text, "\n") + "\nBridge: still running the old binary (" + anyString(restart["state"]) + "); run `" + bridgeRestartCommand + "`."
	}
}
