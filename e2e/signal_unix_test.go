// SPDX-License-Identifier: GPL-3.0-or-later

//go:build wails_e2e && unix

package e2e_test

import (
	"os"
	"syscall"
)

func sendQuitSignal(p *os.Process) bool {
	if p == nil {
		return false
	}
	return p.Signal(syscall.SIGQUIT) == nil
}
