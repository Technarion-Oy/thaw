// SPDX-License-Identifier: GPL-3.0-or-later

//go:build wails_e2e && unix

package e2e_test

import (
	"os"
	"os/exec"
	"syscall"
)

func configureProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessGroup(pid int) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}

func sendQuitSignal(p *os.Process) bool {
	if p == nil {
		return false
	}
	return p.Signal(syscall.SIGQUIT) == nil
}
