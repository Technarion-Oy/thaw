# internal/updater

> Wails v3 in-app self-updater plumbing: pinned Ed25519 trust anchor,
> signing-aware GitHub Releases provider, OS-proxy-with-direct-fallback HTTP
> transport, installation-mode detection & custom `AssetMatcher`, and Mac App
> Store (`-tags mas`) build-tag exclusion.

## Responsibility

Provides all domain types, cryptographic verification, transport, and install
classification behind Thaw's Wails v3 self-update flow (issue #463):

- **Fail-closed Ed25519 verification:** wraps Wails v3's `providers/github`
  (`ChecksumAsset: "SHA256SUMS"`) in `SignedGitHubProvider`, verifying
  `SHA256SUMS.sig` against the raw `SHA256SUMS` bytes under the build-time
  pinned Ed25519 public key (`PinnedPublicKeyPEM`, matching repo-root
  `updater.key.pub`) **before** trusting any digest entry, binding the asset
  filename to the release version (`thaw-<V>-...`), and populating
  `Release.Verification` (`sha256` + `ed25519` from `SHA256SUMS.ed25519`) so
  Wails v3's streaming `runVerification` verifies downloaded bytes natively.
- **Corporate proxy resilience:** `NewProxyHTTPClient()` injects a
  `proxyFallbackTransport` (`go-ieproxy` OS/PAC proxy → direct connection →
  explicit env-var proxy) with dial/TLS/response-header timeouts (and no short
  total timeout that would kill streaming downloads).
- **Install-mode detection & `AssetMatcherFor`:** detects macOS `.app` bundle
  (vs unbundled binary, App Translocation, `/Volumes/`, Homebrew Caskroom,
  non-writable dir), Windows portable vs per-user NSIS (`uninstall.exe`) vs
  read-only/WindowsApps, and Linux AppImage (`$APPIMAGE`/`$APPDIR`) vs
  standalone binary vs package-managed (`.deb`/`.rpm` under `/usr/bin`,
  Flatpak, Snap, Linuxbrew). Selects the matching signed release asset across
  all 6 targets (never `-installer.exe`, `.deb`, or `.rpm`) and falls back to
  manual browser download when in-place replacement is unsafe or non-writable.
- **Mac App Store exclusion (`-tags mas`):** `edition_mas.go` sets
  `Enabled = false` and compiles out the GitHub provider, proxy transport, and
  install-mode prober completely (#845).

## Key files

| File | Build tag | Purpose |
|------|-----------|---------|
| `doc.go` | all | Package doc + `// thaw:domain: Core IPC & App Lifecycle`. |
| `updater.go` | all | IPC domain types (`InstallMode`, `InstallInfo`, `CheckResult`, `StatusSnapshot`, `RestartResult`), sentinel errors, and semver helpers (`IsNewer`, `IsValidSemver`, `NormalizeVersion`). |
| `edition_default.go` | `!mas` | `Enabled = true`, `PinnedPublicKeyPEM` (matches repo-root `updater.key.pub`), `ParseEd25519PublicKey`. |
| `edition_mas.go` | `mas` | `Enabled = false` + fail-closed stubs compiling out updater logic for Mac App Store builds. |
| `proxy.go` | `!mas` | `proxyFallbackTransport` (`http.RoundTripper`) + `NewProxyHTTPClient()` using `go-ieproxy` with direct fallback and default `User-Agent`. |
| `installmode.go` | `!mas` | `DetectInstallInfo()` + pure testable `detectInstallInfo(...)` classifying packaging and target-dir writability across macOS, Windows, and Linux. |
| `matcher.go` | `!mas` | `AssetMatcherFor(mode)` matching Thaw's 6-target / 14-asset release matrix. |
| `provider.go` | `!mas` | `SignedGitHubProvider` wrapping `pkg/updater/providers/github` with fail-closed `SHA256SUMS.sig` + `SHA256SUMS.ed25519` verification and cross-version replay protection. |
| `updater_test.go`, `provider_test.go`, `edition_mas_test.go` | all / `!mas` / `mas` | Unit tests for semver, key parsing, all install modes, all 6 target asset matches, proxy fallback, end-to-end Wails v3 `Updater` verification (including tamper/replay/corruption fail-closed tests), and MAS compilation. |

## Consumers

- `internal/app/run.go` — calls `wailsupdater.HandleHelperMode()` when `updater.Enabled` before single-instance locking (#1050).
- `internal/app/runtime.go` — initializes `wailsApp.Updater` with `NewDefaultSignedProvider` and `PinnedPublicKeyPEMBytes()`.
- `internal/app/updater.go` — `UpdaterService` IPC (`CheckForUpdate`, `DownloadAndInstall`, `SkipVersion`, `RestartToUpdate`, `GetUpdaterStatus`) and throttled startup check.
- `frontend/src/components/help/UpdateNotification.tsx` — update banner, progress modal, Skip Version, error/rollback UI, and guarded Restart to update.

## Gotchas

- `golang.org/x/mod/semver` (and Wails's internal `semver.IsNewer`) treat
  invalid semver strings like `"dev"` as less than any valid semver. Both
  `SignedGitHubProvider.Check` and `UpdaterService` guard with
  `IsValidSemver(current)` so local `dev` builds never report an available
  update or hit GitHub.
- `PinnedPublicKeyPEM` in `edition_default.go` must stay byte-for-byte
  identical to repo-root `updater.key.pub` (enforced by
  `TestPinnedUpdaterPublicKeyMatchesRepoFile` in
  `e2e/release_verification_test.go`).
- Never set a short whole-request `http.Client.Timeout` on `NewProxyHTTPClient`:
  Wails's `providers/github.Download` streams multi-tens-of-MB artifacts through
  the same client. Use `DialContext`/`TLSHandshakeTimeout`/`ResponseHeaderTimeout`
  and per-check context deadlines instead.
