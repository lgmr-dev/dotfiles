//go:build !windows

package installer

import (
	"errors"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func enableNativeControllerInterrupt() error { return nil }

func startInOwnProcessGroup(command *exec.Cmd) error {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return command.Start()
}

func killProcessGroup(command *exec.Cmd, exited <-chan error) (childResult, groupErr error) {
	if err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		groupErr = err
	}
	childResult = <-exited
	for deadline := time.Now().Add(10 * time.Second); !errors.Is(syscall.Kill(-command.Process.Pid, 0), syscall.ESRCH); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			return childResult, errors.Join(groupErr, errors.New("a descendant survived the process group kill"))
		}
	}
	return childResult, groupErr
}

func TestNativeWorkerRetainsLockAfterTerminalInterrupt(t *testing.T) {
	testNativeControllerLoss(t, func(command *exec.Cmd) {
		command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}, func(command *exec.Cmd) error {
		return syscall.Kill(-command.Process.Pid, syscall.SIGINT)
	})
}
