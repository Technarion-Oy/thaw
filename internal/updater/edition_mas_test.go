// SPDX-License-Identifier: GPL-3.0-or-later

//go:build mas

package updater

import (
	"errors"
	"testing"
)

func TestMASBuildCompilesOutUpdater(t *testing.T) {
	if Enabled {
		t.Fatal("updater.Enabled must be false in -tags mas builds")
	}
	if len(PinnedPublicKeyPEMBytes()) != 0 {
		t.Fatal("PinnedPublicKeyPEMBytes() must be empty in -tags mas builds")
	}
	info := DetectInstallInfo()
	if info.CanSelfUpdate || info.Mode != InstallModeManual {
		t.Fatalf("DetectInstallInfo() = %+v, want manual/non-self-updatable", info)
	}
	if _, err := NewDefaultSignedProvider(InstallModeMacAppBundle); !errors.Is(err, ErrUpdatesDisabled) {
		t.Fatalf("NewDefaultSignedProvider() err = %v, want ErrUpdatesDisabled", err)
	}
}
