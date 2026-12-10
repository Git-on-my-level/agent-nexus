package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	hostbridge "agent-nexus-cli/internal/bridge"
	"agent-nexus-cli/internal/errnorm"
)

// updateRestartBridge restarts a running host service after anx update
// replaced the binary, so bridges never keep running an old build. Tests
// replace it.
var updateRestartBridge = func(ctx context.Context, a *App, path string) map[string]any {
	return a.restartBridgeAfterUpdate(ctx, path)
}

// restartBridgeAfterUpdate restarts the host service in place when it is
// running. It never starts a stopped service, and it skips a restart from
// inside a bridge wake, which would stop the very run asking for it.
func (a *App) restartBridgeAfterUpdate(ctx context.Context, path string) map[string]any {
	root, err := a.hostBridgeRoot()
	if err != nil || askBridgeLockState(filepath.Join(root, "service.lock")) != answerBridgeRunning {
		return map[string]any{"state": "not_running"}
	}
	if a.Getenv != nil && a.Getenv(bridgeChildEnv) != "" {
		return map[string]any{"state": "skipped", "reason": "this anx runs inside a bridge wake; restarting would stop it", "next": bridgeRestartCommand}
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

// updateSkillsFailure keeps the skills error after the binary is replaced and
// attaches the bridge restart finishUpdateBridge recorded, so a skills failure
// does not leave a running service on the old build without saying so.
func updateSkillsFailure(result *commandResult, cause error) error {
	msg := "binary updated; retry anx skills sync"
	if result != nil {
		if i := strings.LastIndex(result.Text, "\nBridge:"); i >= 0 {
			if note := strings.TrimSpace(result.Text[i+1:]); note != "" {
				msg += "; " + note
			}
		}
	}
	err := errnorm.Wrap(errnorm.KindLocal, "update_skills_failed", msg, cause)
	if result != nil {
		if data, ok := result.Data.(map[string]any); ok && data["bridge_restart"] != nil {
			return errnorm.WithDetails(err, map[string]any{"bridge_restart": data["bridge_restart"]})
		}
	}
	return err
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
