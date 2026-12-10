//go:build !windows

package installer

import (
	"os/exec"
	"syscall"
)

func configureNativeProcess(command *exec.Cmd, worker bool) {
	if worker {
		command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
}
