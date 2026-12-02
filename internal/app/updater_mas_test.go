// SPDX-License-Identifier: GPL-3.0-or-later

//go:build mas

package app

import (
	"errors"
	"slices"
	"testing"

	"thaw/internal/updater"
)

func TestMASBuildHidesUpdaterMenuAndDisablesIPC(t *testing.T) {
	a := NewApp("", "")
	m := buildMenu(a)
	disabled, enabled := collectDisabled(m)
	if slices.Contains(disabled, "Check for Updates…") || slices.Contains(enabled, "Check for Updates…") {
		t.Fatalf("Help -> Check for Updates… must be omitted in -tags mas builds")
	}

	if st := a.updaterSvc.GetUpdaterStatus(); st.UpdatesEnabled || st.CanSelfUpdate {
		t.Fatalf("GetUpdaterStatus(mas) = %+v, want UpdatesEnabled=false CanSelfUpdate=false", st)
	}
	if _, err := a.updaterSvc.CheckForUpdate(); !errors.Is(err, updater.ErrUpdatesDisabled) {
		t.Fatalf("CheckForUpdate(mas) err = %v, want ErrUpdatesDisabled", err)
	}
	if err := a.updaterSvc.DownloadAndInstall(); !errors.Is(err, updater.ErrUpdatesDisabled) {
		t.Fatalf("DownloadAndInstall(mas) err = %v, want ErrUpdatesDisabled", err)
	}
	if err := a.updaterSvc.SkipVersion("1.2.3"); !errors.Is(err, updater.ErrUpdatesDisabled) {
		t.Fatalf("SkipVersion(mas) err = %v, want ErrUpdatesDisabled", err)
	}
	if _, err := a.updaterSvc.RestartToUpdate(); !errors.Is(err, updater.ErrUpdatesDisabled) {
		t.Fatalf("RestartToUpdate(mas) err = %v, want ErrUpdatesDisabled", err)
	}
}
