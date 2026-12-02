// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"errors"
	"strings"

	"golang.org/x/mod/semver"
)

// Repository is Thaw's canonical GitHub repository slug consumed by the Wails
// v3 GitHub Releases provider.
const Repository = "Technarion-Oy/thaw"

// Sentinel errors returned by UpdaterService / provider helpers.
var (
	// ErrUpdatesDisabled is returned in Mac App Store (-tags mas) builds where
	// in-app update checks and binary self-replacement are compiled out.
	ErrUpdatesDisabled = errors.New("in-app updates are disabled in this build")
	// ErrDevBuild is returned when a self-update install is attempted on an
	// unversioned local/development build.
	ErrDevBuild = errors.New("automatic updates are not available for development builds")
	// ErrManualUpdateRequired is returned when DownloadAndInstall is invoked on
	// an installation that cannot be atomically replaced in place (e.g. .deb,
	// .rpm, Homebrew, or a read-only install directory).
	ErrManualUpdateRequired = errors.New("automatic update is not supported for this installation")
)

// InstallMode classifies how the running Thaw binary was installed and whether
// Wails v3 atomic binary replacement is safe to use.
type InstallMode string

const (
	InstallModeMacAppBundle    InstallMode = "darwin-app"
	InstallModeWindowsPortable InstallMode = "windows-portable"
	InstallModeWindowsNSIS     InstallMode = "windows-nsis"
	InstallModeLinuxAppImage   InstallMode = "linux-appimage"
	InstallModeLinuxBinary     InstallMode = "linux-binary"
	InstallModeManual          InstallMode = "manual"
)

// InstallInfo describes the detected installation mode of the running binary.
type InstallInfo struct {
	Mode          InstallMode `json:"mode"`
	CanSelfUpdate bool        `json:"canSelfUpdate"`
	TargetPath    string      `json:"targetPath,omitempty"`
	ManualReason  string      `json:"manualReason,omitempty"`
}

// CheckResult is the outcome of an update check, returned to the frontend by
// UpdaterService.CheckForUpdate and emitted on the "update:available" event.
type CheckResult struct {
	// Available is true when LatestVersion is a strictly newer semantic version
	// than the running build.
	Available bool `json:"available"`
	// CurrentVersion is the running build's version (internal/version.Version).
	CurrentVersion string `json:"currentVersion"`
	// LatestVersion is the latest release's version, with any leading "v"
	// stripped for display.
	LatestVersion string `json:"latestVersion"`
	// ReleaseNotes is the release body (Markdown) shown in the update modal.
	ReleaseNotes string `json:"releaseNotes"`
	// ReleasePageURL is the GitHub release page, opened in the default browser
	// for manual downloads or fallback on verification/install errors.
	ReleasePageURL string `json:"releasePageURL"`
	// CanSelfUpdate reports whether this installation supports in-app download,
	// cryptographic verification, and atomic restart-to-update.
	CanSelfUpdate bool `json:"canSelfUpdate"`
	// InstallMode describes the detected installation packaging.
	InstallMode InstallMode `json:"installMode"`
	// ManualReason explains why CanSelfUpdate is false (empty when self-update
	// is available).
	ManualReason string `json:"manualReason,omitempty"`
	// AssetName is the selected platform/arch release asset filename.
	AssetName string `json:"assetName,omitempty"`
	// AssetSize is the selected release asset size in bytes.
	AssetSize int64 `json:"assetSize,omitempty"`
	// Ready is true when this version is already downloaded, verified, and
	// staged for RestartToUpdate.
	Ready bool `json:"ready,omitempty"`
	// SkippedVersion is the currently persisted skipped version (without "v"),
	// if any.
	SkippedVersion string `json:"skippedVersion,omitempty"`
}

// StatusSnapshot describes the current updater lifecycle state for the frontend.
type StatusSnapshot struct {
	UpdatesEnabled bool         `json:"updatesEnabled"`
	DevBuild       bool         `json:"devBuild"`
	State          string       `json:"state"`
	CurrentVersion string       `json:"currentVersion"`
	SkippedVersion string       `json:"skippedVersion,omitempty"`
	CanSelfUpdate  bool         `json:"canSelfUpdate"`
	InstallMode    InstallMode  `json:"installMode"`
	ManualReason   string       `json:"manualReason,omitempty"`
	Pending        *CheckResult `json:"pending,omitempty"`
	LastError      string       `json:"lastError,omitempty"`
	LastErrorStage string       `json:"lastErrorStage,omitempty"`
}

// RestartResult reports the outcome of UpdaterService.RestartToUpdate.
type RestartResult struct {
	Restarting bool `json:"restarting"`
	// Cancelled is true when the user declined the running-query or unsaved
	// detached-tab confirmation prompt before the swap helper was spawned.
	Cancelled bool `json:"cancelled"`
}

// IsNewer reports whether latest is a strictly newer semantic version than
// current. Both accept an optional leading "v". A "dev" (or otherwise
// non-semver) current version never counts as older, so IsNewer returns false —
// this keeps local/dev builds from being nagged to "update". An unparseable
// latest tag also yields false.
func IsNewer(latest, current string) bool {
	lv := normalizeSemver(latest)
	cv := normalizeSemver(current)
	if !semver.IsValid(lv) || !semver.IsValid(cv) {
		return false
	}
	return semver.Compare(lv, cv) > 0
}

// IsValidSemver reports whether v (with or without a leading "v") is a valid
// semantic version. Returns false for "dev", empty strings, and branch labels.
func IsValidSemver(v string) bool {
	return semver.IsValid(normalizeSemver(v))
}

// NormalizeVersion trims whitespace and any leading "v"/"V" prefix.
func NormalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return v
}

// normalizeSemver ensures a leading "v" so the string is acceptable to
// golang.org/x/mod/semver, which requires it.
func normalizeSemver(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return v
	}
	if strings.HasPrefix(v, "V") {
		return "v" + v[1:]
	}
	if !strings.HasPrefix(v, "v") {
		return "v" + v
	}
	return v
}
