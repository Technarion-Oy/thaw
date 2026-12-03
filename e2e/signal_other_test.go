// SPDX-License-Identifier: GPL-3.0-or-later

//go:build wails_e2e && !unix

package e2e_test

import "os"

func sendQuitSignal(_ *os.Process) bool {
	return false
}
