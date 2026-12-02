// SPDX-License-Identifier: GPL-3.0-or-later

// thaw:domain: Core IPC & App Lifecycle

// Package updater implements Thaw's Wails v3 in-app self-updater plumbing:
//   - Pinned Ed25519 trust anchor (matching repo-root updater.key.pub) with
//     fail-closed manifest (SHA256SUMS.sig) and per-artifact digest signature
//     (SHA256SUMS.ed25519) verification wrapping Wails v3's GitHub Releases
//     provider.
//   - Proxy-aware HTTP transport using go-ieproxy (OS/system proxy + PAC on
//     Windows & macOS, environment variables on Linux) with direct-connection
//     fallback for corporate desktop environments.
//   - Installation-mode detection and custom AssetMatcher covering macOS .app
//     bundles, Windows portable & per-user NSIS installs, Linux AppImages &
//     standalone binaries, and graceful manual-download fallback for
//     package-managed or non-writable installs (.deb, .rpm, Homebrew, Flatpak,
//     Snap, App Translocation, Program Files).
//   - Mac App Store build-tag exclusion (`//go:build mas`), which compiles out
//     update checking and binary self-replacement completely.
package updater
