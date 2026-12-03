// SPDX-License-Identifier: GPL-3.0-or-later

//go:build wails_e2e && !unix

package e2e_test

import (
	"os"
	"os/exec"
)

func configureProcessGroup(_ *exec.Cmd) {}

func killProcessGroup(_ int) {}

func sendQuitSignal(_ *os.Process) bool {
	return false
}
