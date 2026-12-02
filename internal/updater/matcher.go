// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !mas

package updater

import (
	"strings"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
	wailsgithub "github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

// AssetMatcherFor returns a Wails v3 GitHub AssetMatcher tailored to Thaw's
// 6-target / 14-asset release matrix and the detected InstallMode:
//   - darwin/{amd64,arm64}:   thaw-<V>-darwin-<arch>.zip (.app bundle archive)
//   - windows/{amd64,arm64}:  thaw-<V>-windows-<arch>-portable.exe (never -installer.exe)
//   - linux/{amd64,arm64}:
//     - InstallModeLinuxAppImage: thaw-<V>-linux-<arch>.AppImage
//     - InstallModeLinuxBinary:   thaw-<V>-linux-<arch> (exact raw binary)
//     - InstallModeManual:        prefers .AppImage, falls back to raw binary so
//       Check still cryptographically verifies the release for manual-download
//       notifications while DownloadAndInstall remains blocked.
func AssetMatcherFor(mode InstallMode) wailsgithub.AssetMatcher {
	return func(req wailsupdater.CheckRequest, assets []wailsgithub.ReleaseAsset) int {
		plat := strings.ToLower(strings.TrimSpace(req.Platform))
		arch := strings.ToLower(strings.TrimSpace(req.Arch))
		if plat == "" || arch == "" {
			return -1
		}

		switch plat {
		case "darwin":
			return matchDarwinAsset(arch, assets)
		case "windows":
			return matchWindowsAsset(arch, assets)
		case "linux":
			return matchLinuxAsset(arch, mode, assets)
		default:
			return -1
		}
	}
}

func isSidecarAsset(lowerName string) bool {
	for _, suffix := range []string{".sig", ".asc", ".ed25519", ".sha256", ".sha512", ".pub", ".txt"} {
		if strings.HasSuffix(lowerName, suffix) {
			return true
		}
	}
	for _, token := range []string{"sha256sums", "sha512sums", "checksums"} {
		if lowerName == token || strings.HasPrefix(lowerName, token+".") {
			return true
		}
	}
	return false
}

func matchDarwinAsset(arch string, assets []wailsgithub.ReleaseAsset) int {
	wantSuffix := "-darwin-" + arch + ".zip"
	for i, a := range assets {
		lower := strings.ToLower(a.Name)
		if isSidecarAsset(lower) {
			continue
		}
		if strings.HasPrefix(lower, "thaw-") && strings.HasSuffix(lower, wantSuffix) {
			return i
		}
	}
	return -1
}

func matchWindowsAsset(arch string, assets []wailsgithub.ReleaseAsset) int {
	// Wails v3 swaps the running executable directly; NEVER match -installer.exe.
	wantSuffix := "-windows-" + arch + "-portable.exe"
	for i, a := range assets {
		lower := strings.ToLower(a.Name)
		if isSidecarAsset(lower) {
			continue
		}
		if strings.HasPrefix(lower, "thaw-") && strings.HasSuffix(lower, wantSuffix) {
			return i
		}
	}
	return -1
}

func matchLinuxAsset(arch string, mode InstallMode, assets []wailsgithub.ReleaseAsset) int {
	appImageSuffix := "-linux-" + arch + ".appimage"
	rawSuffix := "-linux-" + arch

	findAppImage := func() int {
		for i, a := range assets {
			lower := strings.ToLower(a.Name)
			if isSidecarAsset(lower) {
				continue
			}
			if strings.HasPrefix(lower, "thaw-") && strings.HasSuffix(lower, appImageSuffix) {
				return i
			}
		}
		return -1
	}

	findRawBinary := func() int {
		for i, a := range assets {
			lower := strings.ToLower(a.Name)
			if isSidecarAsset(lower) {
				continue
			}
			// Exact suffix "-linux-<arch>" excludes .AppImage, .deb, .rpm, .zip, etc.
			if strings.HasPrefix(lower, "thaw-") && strings.HasSuffix(lower, rawSuffix) {
				return i
			}
		}
		return -1
	}

	switch mode {
	case InstallModeLinuxAppImage:
		return findAppImage()
	case InstallModeLinuxBinary:
		return findRawBinary()
	default:
		// Manual / package-managed Linux installs (.deb, .rpm, Flatpak, Snap,
		// read-only dirs): pick a signed artifact so Check verifies the release
		// manifest while UpdaterService blocks self-update and surfaces manual
		// download.
		if idx := findAppImage(); idx >= 0 {
			return idx
		}
		return findRawBinary()
	}
}
