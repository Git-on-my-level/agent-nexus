//go:build windows

package app

import (
	"fmt"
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

// Without a portable liveness probe, any recorded PID is treated as running.
func bridgeProcessAlive(pid int) bool { return pid > 0 }
