//go:build windows

package app

import (
	"fmt"
	"os"
	"os/exec"
)

func lockAskBridge(path string) (func(), error) {
	return nil, fmt.Errorf("answer bridge requires macOS or Linux")
}

func askBridgeLockState(path string) answerBridgeProbe { return answerBridgeUnknown }

func lockAskBridgeReady(path string) (func(), error) {
	return lockAskBridge(path)
}

func configureAnswerCommand(cmd *exec.Cmd) {}

// bridgeProcessAlive opens the process; failure means it no longer exists.
func bridgeProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	_ = p.Release()
	return true
}

// Windows has no process groups here; reconcile checks the runtime PID.
func bridgeRuntimeGroup(pid int) int { return 0 }

func bridgeProcessGroupAlive(pgid int) bool { return false }

// terminateRuntimeCommand kills a started runtime process.
func terminateRuntimeCommand(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
