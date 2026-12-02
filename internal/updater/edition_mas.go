// SPDX-License-Identifier: GPL-3.0-or-later

//go:build mas

package updater

import (
	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
)

// Enabled reports whether in-app update checks and self-updating are compiled
// into this binary. Mac App Store builds (-tags mas) compile out all update
// checking, GitHub Releases polling, and binary self-replacement (#845).
const Enabled = false

// PinnedPublicKeyPEMBytes returns nil in MAS builds (self-update is disabled).
func PinnedPublicKeyPEMBytes() []byte { return nil }

// DetectInstallInfo reports a non-updatable Mac App Store installation.
func DetectInstallInfo() InstallInfo {
	return InstallInfo{
		Mode:          InstallModeManual,
		CanSelfUpdate: false,
		ManualReason:  "Updates are managed by the Mac App Store.",
	}
}

// NewDefaultSignedProvider fails closed in MAS builds so no GitHub release
// provider is ever instantiated.
func NewDefaultSignedProvider(_ InstallMode) (wailsupdater.Provider, error) {
	return nil, ErrUpdatesDisabled
}
