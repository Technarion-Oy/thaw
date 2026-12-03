# Wails v3 Real-App E2E Smoke Suite (`e2e/`)

End-to-end smoke tests that launch the **real compiled Thaw desktop application** (Go backend + embedded React/TypeScript frontend + native Wails v3 webview/menu runtime) and drive it over Wails v3's built-in app-control driver (`-tags mcp`).

> **Naming note:** Wails v3's upstream app-control driver uses the Go build tag `mcp` (`WAILS_MCP_*` environment variables). It is **completely unrelated** to Thaw's own Snowflake MCP server (`internal/mcp/`). This directory and its test tag (`wails_e2e`) are named distinctly so the two are never confused, and `release_guard_test.go` enforces zero overlap between them.

## Files

| File | Build tag | Purpose |
|------|-----------|---------|
| `release_guard_test.go` | *(none — runs in `go test ./...`)* | Security guards asserting release/signing workflows never enable Wails's `mcp` tag, `go build -tags production,mcp ./internal/app` fails at compile time, and `e2e/` has zero overlap with `internal/mcp/`. |
| `linux_packaging_test.go` | *(none — runs in `go test ./...`)* | Guards verifying `build/linux/thaw.desktop` (including MIME types and `x-scheme-handler/thaw;`), `hicolor` icons, `.sql`/`.ipynb` file associations and `thaw://` protocol registration across `build/config.yml`, macOS `Info*.plist`, and Windows `project.nsi`, `scripts/resolve-linux-version.sh`, pinned `linuxdeploy` SHA-256s, `build/linux/nfpm/nfpm.yaml` deps/scripts, `build.yml`/`manual-release.yml` `linux/arm64` + unified GPG checksums (ephemeral key on dry runs), and end-to-end `.deb`/`.rpm` packaging. |
| `release_verification_test.go` | *(none — runs in `go test ./...`)* | Guards verifying unified cross-platform `SHA256SUMS` + Ed25519 signing invariants across `build.yml` (dry-run only, read-only, ephemeral keys, no tag trigger/release upload/production signing secrets) and `manual-release.yml` (sole publisher, `environment: release` on all signing jobs, completeness, least-privilege permissions), repo-wide scanning to ensure production signing secrets never leak outside `manual-release.yml`, plus end-to-end `scripts/sign_release.go` signing, Wails v3 verification compatibility, and tamper-resistance tests. |
| `driver_test.go`, `signal_*_test.go` | `//go:build wails_e2e` | Process launcher (isolated `HOME` / `XDG_*` / `APPDATA` state dir, per-run bearer token, isolated `THAW_E2E_SINGLE_INSTANCE_ID`, ephemeral loopback port, process-group cleanup and `WaitDelay` for lingering WebKitGTK helpers), second-instance helper, JSON-RPC HTTP client for Wails v3's app-control driver, and Unix `SIGQUIT` stack-dump capture on test failure before `SIGKILL`. |
| `smoke_test.go` | `//go:build wails_e2e` | Smoke checks: app startup & license gate, live IPC round-trips (`App` + `sqleditor.Service`), native menu event delivery to the frontend, detach/re-attach tabs, warm single-instance `.sql` file handoff, warm single-instance `thaw://` deep-link handoff (fail-closed route rejection + disconnected connect prompt), cold-launch `.sql` file argument (queued across the license gate), and window state persistence/restore across relaunch. |

## Running locally

1. Build the frontend bundle once (fast mode is fine for E2E):
   ```bash
   cd frontend && THAW_FAST_BUILD=1 npm run build && cd ..
   ```
2. Run the smoke suite (auto-builds a temporary `-tags mcp` binary and cleans it up):
   ```bash
   go test -tags wails_e2e -v -count=1 ./e2e/...
   ```

To reuse a prebuilt `-tags mcp` binary (as CI does), set `THAW_E2E_BINARY`:
```bash
go build -tags mcp -buildvcs=false -o build/bin/thaw-wails-e2e .
THAW_E2E_BINARY=$PWD/build/bin/thaw-wails-e2e go test -tags wails_e2e -v -count=1 ./e2e/...
```

> **Security warning:** Never run a `-tags mcp` binary (`build/bin/thaw-wails-e2e`) manually outside the E2E harness against your real profile. Upstream Wails v3 allows unauthenticated loopback requests on `127.0.0.1:9099` unless `WAILS_MCP_TOKEN` is set, exposing JS evaluation and bound Go methods to any local process. The harness always launches against a temp profile directory with an ephemeral port and a per-run random `WAILS_MCP_TOKEN`.

On headless Linux (CI), wrap the test command with `dbus-run-session` and `xvfb-run` plus a lightweight window manager (see `.github/workflows/e2e-smoke.yml`).

## How native menu triggering works

Because Wails v3's `MenuItem.handleClick` is unexported, `internal/app/menu.go` shares each item's `OnClick` closure with `recordWailsE2EMenuAction` (a no-op outside `mcp && !production`). When the E2E suite emits `wails-e2e:trigger-menu`, `internal/app/wails_e2e_driver.go` checks `wailsApp.Menu.GetApplicationMenu().FindByLabel(label)` and `item.Enabled()` on the live menu tree before invoking the shared closure.

## Security boundary

Wails v3's `-tags mcp` app-control server exposes arbitrary JavaScript evaluation, DOM inspection, and bound-method invocation over localhost HTTP. Three independent layers protect release builds:

1. **Compile-time refusal (`internal/app/wails_e2e_guard.go`):** `//go:build production && mcp` intentionally fails compilation if both tags are ever combined.
2. **Taskfile enforcement (`build/*/Taskfile.yml`):** all non-dev builds pass `-tags production`.
3. **CI & unit-test guard (`e2e/release_guard_test.go`):** scans every `.github/workflows/*.yml` (only `e2e-smoke.yml` is allowlisted for Wails's `mcp` tag), forbids `EXTRA_TAGS` and `DEV=true` in release/signing workflows, proves `go build -tags production,mcp ./internal/app` fails at compile time, and enforces zero overlap with `internal/mcp/`. Runs in `go test ./...` and `e2e-smoke.yml`.

## Gotcha (Wails v3.1.0 `call_bound_method` & Vite bundles)

Wails v3's `call_bound_method` tool runs `await import('/wails/runtime.js')` inside the page. Because Thaw bundles `@wailsio/runtime` with Vite, that dynamic import evaluates a second copy of `@wailsio/runtime` which overwrites `window._wails.dispatchWailsEvent` with a fresh empty listener map. Keep event-delivery assertions (`NativeMenuEvents`) before `call_bound_method` assertions (`LiveIPCRoundTrip`) within the same window session.
