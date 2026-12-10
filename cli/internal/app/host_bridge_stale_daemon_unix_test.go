//go:build !windows

package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	hostbridge "agent-nexus-cli/internal/bridge"
	"agent-nexus-cli/internal/buildinfo"
	"agent-nexus-cli/internal/integrations"
)

// holdBridgeService marks the host service running (its singleton lock held)
// with a status.json recorded by version.
func holdBridgeService(t *testing.T, home, version string) {
	t.Helper()
	root := hostbridge.Root(home)
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockAskBridgeReady(filepath.Join(root, "service.lock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
	state := localBridgeState{At: time.Now().UTC(), Ready: map[string]bool{}, Reports: map[string]bridgeReportState{}, Version: version}
	if err := integrations.PrivateWrite(filepath.Join(root, "status.json"), integrations.JSON(state)); err != nil {
		t.Fatal(err)
	}
}

func TestBridgeStatusAndDoctorFlagStaleDaemon(t *testing.T) {
	f := newHookFixture(t)
	holdBridgeService(t, f.home, "v0.0.1")
	status := f.run(t, "bridge", "status")
	want := "stale_daemon: running v0.0.1, binary on disk is " + buildinfo.Current + "; restart bridge: anx bridge stop && anx bridge start"
	if status["running"] != true || status["stale_daemon"] != want {
		t.Fatalf("status %v", status)
	}
	var version map[string]any
	for _, raw := range asSlice(f.run(t, "bridge", "doctor")["checks"]) {
		if c := asMap(raw); c["check"] == "daemon_version" {
			version = c
		}
	}
	if version == nil || version["ok"] != false || version["running_version"] != "v0.0.1" || version["binary_version"] != buildinfo.Current {
		t.Fatalf("daemon_version check %v", version)
	}
}

func TestBridgeStatusCurrentDaemonIsNotStale(t *testing.T) {
	f := newHookFixture(t)
	holdBridgeService(t, f.home, buildinfo.Current)
	if status := f.run(t, "bridge", "status"); status["stale_daemon"] != nil {
		t.Fatalf("current service flagged stale: %v", status)
	}
}

func TestUpdateRestartsRunningBridge(t *testing.T) {
	originalRun, originalPlatform := bridgeCommandRun, bridgePlatform
	t.Cleanup(func() { bridgeCommandRun, bridgePlatform = originalRun, originalPlatform })
	var calls [][]string
	bridgeCommandRun = func(_ context.Context, name string, args ...string) (string, string, error) {
		calls = append(calls, append([]string{name}, args...))
		return "", "", nil
	}
	a := newTestApp(t)
	home, _ := a.UserHomeDir()
	if got := a.restartBridgeAfterUpdate(context.Background(), "/opt/anx/bin/anx"); got["state"] != "not_running" || len(calls) != 0 {
		t.Fatalf("stopped service restarted: %v %v", got, calls)
	}
	holdBridgeService(t, home, "v0.0.1")
	for platform, want := range map[string]string{"darwin": "launchctl kickstart -k gui/", "linux": "systemctl --user restart "} {
		calls, bridgePlatform = nil, platform
		got := a.restartBridgeAfterUpdate(context.Background(), "/opt/anx/bin/anx")
		if got["state"] != "restarted" || len(calls) != 1 || !strings.HasPrefix(strings.Join(calls[0], " "), want) {
			t.Fatalf("%s: %v %v", platform, got, calls)
		}
	}
	env := map[string]string{"HOME": home, bridgeChildEnv: "1"}
	a.Getenv = func(k string) string { return env[k] }
	calls = nil
	if got := a.restartBridgeAfterUpdate(context.Background(), "/opt/anx/bin/anx"); got["state"] != "skipped" || got["next"] != bridgeRestartCommand || len(calls) != 0 {
		t.Fatalf("bridge child restarted its own service: %v %v", got, calls)
	}
	result := renderUpdatePlan(updatePlan{CurrentVersion: "v0.0.1", TargetVersion: "v0.0.2"}, true)
	a.finishUpdateBridge(context.Background(), "/opt/anx/bin/anx", result)
	if restart := asMap(asMap(result.Data)["bridge_restart"]); restart["state"] != "skipped" || !strings.Contains(result.Text, "run `anx bridge stop && anx bridge start`") {
		t.Fatalf("update result %v %q", result.Data, result.Text)
	}

	// F1: defer restart when a wake runtime receipt is currently executing.
	a.Getenv = func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}
	root := hostbridge.Root(home)
	regDir := filepath.Join(t.TempDir(), "ns")
	if err := os.MkdirAll(filepath.Join(regDir, "runtime-receipts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := integrations.PrivateWrite(filepath.Join(regDir, "runtime-receipts", "wake-1.json"), []byte(`{"wake":"wake-1","state":"executing"}`)); err != nil {
		t.Fatal(err)
	}
	reg := hostbridge.Registry{
		Version: 1,
		Workspaces: []hostbridge.Workspace{{
			ID: "ws-1", BaseURL: "https://anx.invalid", HostID: "host-1", ConfigDir: t.TempDir(),
			Agents: []hostbridge.Agent{{
				Name: "worker", ActorID: "actor:worker",
				Jobs: map[string]bool{"wake": true}, RegistryDirs: []string{regDir},
				Policy: hostbridge.Policy{MaxAttempts: 3, Timeout: time.Minute},
			}},
		}},
	}
	if err := integrations.PrivateWrite(filepath.Join(root, "registry.json"), integrations.JSON(reg)); err != nil {
		t.Fatal(err)
	}
	calls = nil
	if got := a.restartBridgeAfterUpdate(context.Background(), "/opt/anx/bin/anx"); got["state"] != "deferred" || got["next"] != bridgeRestartCommand || len(calls) != 0 {
		t.Fatalf("in-flight wake was interrupted by restart: %v %v", got, calls)
	}
}
