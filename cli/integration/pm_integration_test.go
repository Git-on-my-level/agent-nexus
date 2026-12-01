//go:build integration

package integration

import (
	"os"
	"os/exec"
	"testing"
)

// Builtin PM commands were removed. Decision durability now lives on card
// notes and asks; these helpers remain for other live-core work tests.

func restartCoreForWorkTest(t *testing.T, h *liveCoreHarness, extraEnv ...string) {
	t.Helper()
	old := h.server
	if err := old.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_, _ = old.Process.Wait()
	cmd := exec.Command(old.Args[0], old.Args[1:]...)
	cmd.Env = append(append([]string{}, old.Env...), extraEnv...)
	cmd.Dir = old.Dir
	cmd.Stdout = h.logFile
	cmd.Stderr = h.logFile
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	h.server = cmd
	waitForHealthy(t, h.baseURL, h.logPath)
}

func readFileOrEmpty(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(raw)
}
