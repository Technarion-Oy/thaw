// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !darwin || !cgo

package app

// newNativeDarwinSystemTray is a no-op outside darwin/cgo builds; Windows,
// Linux, and purego builds use Wails's SystemTray directly.
func newNativeDarwinSystemTray(_ TrayIcons) (osSystemTray, bool) {
	return nil, false
}
