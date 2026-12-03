# Critical gotchas

Non-obvious traps. Read this before debugging anything that "should just work."

## MCP SDK `AddTool` rejects non-object output schemas

The Go MCP SDK's generic `AddTool[In, Out]` infers an output JSON schema from `Out` and **panics at registration** if that schema's type isn't `"object"` — so tools returning `[]string`, `string`, or a slice of structs crash on startup. Fix (used throughout `internal/mcp/tools.go`): declare every handler's `Out` type as `any` (the SDK then omits the output schema) and return `nil` for the structured result, delivering the payload as indented-JSON text content via `jsonResult` / `textResult`. Never give an MCP tool a concrete non-struct `Out` type.

## gosnowflake driver logs errors before throwing

The gosnowflake driver logs ALL query errors at ERROR level via slog, even when the caller catches them. Do **not** call `GetObjectDDL` with a guessed object kind (TABLE vs VIEW) — always determine the kind first (from the objects store or a `ListObjects` call) to avoid noisy error logs from failed `GET_DDL` attempts.

## gosnowflake `sf.WithQueryIDChan`

The driver writes the query ID to the channel and **then closes it**. Never call `close(qidChan)` manually — that panics. Use `case qid := <-ch:` to drain, with `case <-ctx.Done():` as the cancellation fallback.

## WKWebView clipboard

`navigator.clipboard` is blocked in WKWebView. All clipboard operations use Wails' `ClipboardGetText` / `ClipboardSetText` native APIs. Clipboard routing is split by target:

- **Monaco's code buffer** — overridden per-editor via a `_commandService` patch + a capture-phase keydown listener (`utils/monacoClipboard.ts`, `patchMonacoClipboard`, called from every editor's `onMount`). The listener acts **only** when the editor's text input is focused, using Monaco's public `codeEditor.hasTextFocus()` (not an internal CSS class).
- **Every other native `<input>`/`<textarea>`** — including Monaco's find/replace/rename fields, which live inside `.monaco-editor` but are plain fields — handled by a single global Cmd/Ctrl+V/C/X listener in `App.tsx`. The code-buffer listener lets these events bubble to it (no `stopPropagation`); `App.tsx` skips the code buffer via `monaco.editor.getEditors().some(e => e.hasTextFocus())`.

The find-widget tooltip fix (`utils/monacoTooltipFix.ts`) is separate: a global `onDidCreateEditor` hook registered once from `ensureMonacoSetup`, so it's decoupled from the clipboard wiring.

## WKWebView drops the first keystroke typed over a selection (#575)

Two workarounds in `SqlEditor.tsx`'s `handleMount`, both load-bearing — don't "simplify" them away:

1. The `onDidChangeCursorSelection` handler defers its `setSelectedSql` store write via `setTimeout` (`0` ms for keyboard/click, `120` ms while mouse-dragging + `setTimeout(0)` flush on `mouseup`). Running it synchronously makes the Zustand re-render land mid-keystroke and the first character typed over a keyboard/double-click selection is dropped. `refreshOccurrences` is debounced while dragging (`120` ms, `80` ms for keyboard) and flushed immediately on `mouseup` so dragging stays 60 fps while occurrence highlights still appear live on pause and immediately on release.
2. A capture-phase `mouseup`/`keydown` pair (`onDragMouseUp`/`onDragKeyDown`) intercepts the first printable key after a **mouse drag-select** and re-issues it via `editor.trigger("keyboard", "type", …)`. WKWebView wedges Monaco's hidden-`<textarea>` input deduction after a drag — the model never sees the first input — so without this the character is silently lost until the second press. Using `trigger("type")` (not `executeEdits`) preserves auto-surround/auto-close and undo coalescing.

## Multi-statement execution

For multi-statement SQL, `Execute` uses an inner `execCtx` (fresh context), so the outer `qidChan` (single-statement async mode) never fires. Per-statement query IDs are tracked via per-statement goroutines + a `sync.WaitGroup` in `internal/app/query.go`'s `StartQuery`.

## `frontend/bindings/` is auto-generated

Never edit files under `frontend/bindings/` by hand — they are overwritten by `wails3 generate bindings -ts -i -clean=true`.

## `frontend/dist/.gitkeep` must stay committed

`//go:embed all:frontend/dist` in `main.go` is evaluated during `wails3 generate bindings` and Go builds, which can run **before** the frontend build. If `frontend/dist` is empty or missing, Go fails with "contains no embeddable files". The committed `.gitkeep` satisfies the embed on clean checkouts — never delete it.

## Never render untrusted or external content in an `<iframe>` (Wails v3)

In Wails v3, child frames (`<iframe>`) are **not** blocked from issuing bound-method HTTP calls to `/wails/runtime` on any platform, and same-origin child frames on Linux WebKitGTK can reach the native message handler directly. Never embed untrusted, user-supplied, or remote web pages in an `<iframe>` inside Thaw's webview; always open external URLs in the user's system browser via `BrowserOpenURL` from `frontend/src/utils/wailsRuntime.ts`.

## `internal/architecture/semantic_map.go` is generated

Do not edit it by hand. Annotate source files (`// thaw:domain:`, `// thaw:file-domain:`, `// @thaw-domain:`) and run `go generate ./internal/architecture/`. The CI test `TestSemanticMapAccuracy` fails if any annotated path no longer exists on disk.

## A nil Go slice arrives in the frontend as `null`, not `[]`

Wails marshals a nil slice to JSON `null`. Any IPC method that can return an empty collection must therefore return an initialized slice (`make([]T, 0, n)` / `[]T{}`), and every consumer should still defend with `?? []` — the pattern already used for `SearchFiles` matches, `recentDirs`, and `gitStore.branches`. `filesystem.ListDir` violated this for empty directories and white-screened the app (issue #875, see below).

## Never build state inside a React state updater

A `setState(prev => …)` callback runs during React's **render phase**, not synchronously at the call site. An exception thrown inside it is not caught by the `try`/`catch` (or `.catch()`) around the `setState` call — React rethrows it during render, which unmounts the root and leaves a blank window with nothing in the logs. In issue #875, `setTreeData(prev => updateNode(prev, path, entriesToNodes(entries)))` in `FileBrowser` threw on `null.map` when an empty folder was expanded, and the "crash" looked like a dead app rather than an error.

Compute the new value **before** the updater and pass only the pure merge into it:

```ts
const children = entriesToNodes(entries);          // may throw — caught by the surrounding try
setTreeData((prev) => updateNode(prev, path, children));
```

`AppErrorBoundary` (wrapped around `<App />` in `main.tsx`) is the backstop: it turns any remaining render-phase throw into a recoverable message with Try again / Reload instead of a blank window. It uses plain DOM and CSS variables, no Ant Design, so it still renders if the failure came from inside the theme provider.

## Never call the static `Modal.confirm` / `Modal.info` — use `App.useApp()`

Ant Design's static modal helpers (`Modal.confirm`, `Modal.info`, `Modal.warning`, …) render into a **detached React root** created on demand, outside the `<ConfigProvider>` in `App.tsx`. They therefore see none of the app's theme tokens and always come up in the default light palette — a white confirmation dialog on top of the dark UI (issue #884, "Delete venv folder…" in the Snowpark setup modal).

Use the hook-based instance instead, which renders inside the provider tree via `<AntApp>` (already wrapped around the app in `App.tsx`):

```tsx
import { App as AntApp } from "antd";

const { modal } = AntApp.useApp();          // top of the component, before any early return
modal.confirm({ title: "Delete venv folder?", … });
```

The `<Modal>` **component** is fine — it renders in the normal tree and inherits the theme. Only the static helpers are broken. `useApp()` is a hook, so a confirm fired from a non-component helper needs the `modal` instance threaded in from the calling component (or the action lifted into one). If a `modal.confirm` call lives inside a `useCallback`, add `modal` to the dependency array.

## `runDiagnostics` must stay race-safe and exception-safe

`runDiagnostics` in `SqlEditor.tsx` is async with three IPC `await` points. Two invariants must hold:

1. **Race safety** — capture `model.getVersionId()` **and** a monotonic run token (`myRun = ++diagRunRef.current`) before any async work, and check both after each `await` (and in `finally`); `return` early if either advanced. versionId only detects **text** edits — the run token supersedes an in-flight run triggered *without* a text change (session switch, `thaw:refresh-diagnostics`, mid-run refetch callbacks), where both runs would otherwise share one versionId and the last to *finish* would win, re-applying stale markers (#718). The `return` still runs `finally`, but the guard inside `finally` prevents overwriting a newer run's markers.
2. **Exception safety** — wrap the whole body in `try/catch/finally`. If any IPC call rejects, `catch` logs and `finally` guarantees `setModelMarkers` is called with whatever was collected, so stale markers never stick.

Also use `editor.onDidChangeModelContent` (not `editor.getModel()?.onDidChangeContent`) — the latter silently skips registration if the model is null at mount.

## `gridStore` is a singleton

Formatting, search state, selection range, conditional-formatting rules, and the `tableRows` reference are **shared across tabs** and reset when switching tabs or running a query in another tab. During tab switches there's a brief window where stale state is visible. Notebook SQL cells use `ResultGrid` with the `standalone` prop to suppress `setTableRows()`/`resetGrid()`/`resetNavigation()` and avoid contaminating the main tab. In side-by-side compare mode both `ResultGrid` instances call `setTableRows()` — the last to render wins. The `reset()` on column-schema change mitigates most cases.

## Frontend bundle obfuscation

The production build runs `javascript-obfuscator` after Terser (`vite.config.ts`); vendor and Monaco chunks are skipped. The build passes `--max-old-space-size=6144` to Node to avoid V8 OOM. `controlFlowFlattening` and `deadCodeInjection` are disabled to keep peak memory in budget; RC4 string-array encoding is the primary IP protection.

The vendor-skip test runs against the chunk's **basename**, not `chunk.fileName` — the latter is `assets/vendor-….js`, so a `/^vendor/` test silently never matches and every vendor chunk gets obfuscated anyway (each inflates ~5× in the binary). `manualChunks` names every `node_modules` output `vendor-*` so the skip catches it by prefix; a Monaco `moduleIds` fallback is the belt-and-suspenders for Monaco specifically.

## Monaco: import the slim editor API, never the `monaco-editor` barrel

`import … from "monaco-editor"` resolves to `editor.main.js`, which eagerly pulls every language service (TS/HTML/CSS/JSON) **and ~80 basic-language grammars**, each referencing a web worker — embedding ~9 MB of worker bundles (`ts.worker` alone is 6.9 MB) that are never executed (the `getWorker` switch in `monacoSetup.ts` only ever returns the YAML or base editor worker). Always import the slim API instead:

```ts
import * as monacoLib from "monaco-editor/esm/vs/editor/editor.api.js"; // namespace, no languages
import "monaco-editor/esm/vs/editor/editor.all.js";                     // all editor features, no languages
```

`editor.all.js` is exactly `editor.main` minus the language contributions (find, folding, comment, suggest, multicursor, … all present). We register SQL (custom Monarch), Python (inline Monarch), and YAML (via monaco-yaml's own worker) ourselves, so no built-in language service is needed. The `.js` extension is **required** for TS `bundler` resolution to find the sibling `.d.ts` (monaco's `exports` map is `"./*": "./*"`). All three Monaco value-importers (`monacoSetup.ts`, `SqlEditor.tsx`, `NotebookTab.tsx`) must use this path or Vite re-resolves the full barrel. Type-only importers that get the slim value passed in (e.g. `snowflakeSnippets.ts`) must also type against `editor.api.js`, else the full-barrel type is not assignable.

**Critical:** dropping the basic-language contributions also drops their `languages.register({ id })` calls, so `ensureMonacoSetup` must register `sql` and `python` itself **before** calling `setMonarchTokensProvider` / `setLanguageConfiguration` — otherwise Monaco throws `Cannot set configuration for unknown language sql`, which crashes the editor (white screen in dev; a swallowed unhandled-rejection in the obfuscated prod build, where the editor silently loses SQL config). `yaml` is registered by monaco-yaml's `configureMonacoYaml`, so it is not registered manually.

## Lazy-load heavy panels/modals to protect cold start

`manualChunks` previously lumped **all** of `node_modules` into one eager `vendor` chunk, forcing on-demand-only libraries (xlsx, recharts + d3, xterm, @xyflow/@dagrejs) to load at boot. They are now split into `vendor-xlsx`/`vendor-xterm`/`vendor-viz` and reached only through `React.lazy` boundaries (terminal, notebook, and the chart / ER / task-graph / migration / dbt / function-catalog modals), plus a dynamic `import("xlsx")` for Excel export. When adding a feature that pulls a heavy dependency used only by a modal/panel, `React.lazy` it (wrap the render site in `<Suspense>`) and, if the dep is new, add it to `VIZ_DEPS` or its own `vendor-*` chunk so it stays out of the boot bundle.

## macOS TCC blocks reads of key files in protected folders

Thaw is **not** App-Sandboxed (no `.entitlements`, no sandbox keys in `build/darwin/Info.plist`), so on macOS a plain `os.ReadFile` of a path under a TCC-protected folder — `~/Documents`, `~/Desktop`, `~/Downloads`, iCloud Drive — is denied with **`EPERM` ("operation not permitted"), not `ENOENT`**, and *no* permission prompt appears. This bit key-pair auth: `loadPrivateKey` (`internal/snowflake/client.go`) read a hand-typed key path directly and failed silently.

The fix, and the rule for any future direct-read feature:

- **Prefer a native open panel.** A user selection through `a.openFileDialog` (wrapping Wails v3's `OpenFileDialog` → `NSOpenPanel`, with `AllowsOtherFileTypes` enabled when no extension filters are set) confers implicit, path-scoped consent that the OS **persists across launches** via the `com.apple.macl` xattr on the file. That is why the key field's **Browse** button (`App.PickPrivateKeyFile`) makes reconnects keep working with no bookmark machinery. Security-scoped bookmarks are **not** an option — they need App-Sandbox and Wails doesn't expose them.
- **Give an actionable error when a read is denied anyway** (saved connections, imported profiles, post-hoc TCC revocations all bypass the picker). `keyReadHint(runtime.GOOS, path, err)` wraps a darwin `os.ErrPermission` with a message pointing at Browse / System Settings → Privacy & Security → Files & Folders / moving the key to `~/.thaw` or `~/.snowflake`. It takes `goos` as an argument so the branch is unit-testable on any platform.
- **Declare usage strings.** `Info.plist` carries `NSDocumentsFolderUsageDescription` / `NSDesktopFolderUsageDescription` / `NSDownloadsFolderUsageDescription` so if a programmatic read *does* trigger a TCC prompt, the user sees a rationale instead of a silent denial. Do **not** reach for Full Disk Access (wildly oversized) or silently copy key material into the config dir.

## `wails3 dev` blank white window: asset requests must stay concurrency-capped (never `/wails/`)

Under `wails3 dev` the WKWebView requests Vite's whole unbundled module graph (300+ files) at once, and Wails' dev asset proxy forwards each over its own TCP connection. That burst overflows Vite's listen backlog (`kern.ipc.somaxconn` = 128 on macOS): the proxy logs `Proxy error: dial tcp [::1]:5173: connect: connection reset by peer`, the failed modules make `/src/main.tsx` fail to import, and `#root` stays empty — a white window with no error boundary. `limitAssetConcurrency(32)` in `internal/app/run.go` (wired as `Assets.Middleware`) caps in-flight asset requests to prevent it; do not remove it. **Critical for Wails v3**: `Assets.Middleware` wraps `/wails/runtime` IPC POSTs too (which stay open until the Go method returns), so `limitAssetConcurrency` **must bypass `/wails/` paths** — otherwise long-running IPC calls (`WaitForQueryResult`, migration, pip install) can exhaust the semaphore and starve cancel calls and assets.

## Wails v2 → v3 `localStorage` origin change on macOS & Linux

Wails v3 changed the custom-scheme webview origin on macOS and Linux from `wails://wails` (v2) to `wails://localhost` (v3). Because `localStorage` is scoped per origin, upgrading from a Wails v2 build to a Wails v3 build starts with fresh `localStorage` on macOS and Linux (`thaw-query-store`, `thaw-connection`, `thaw-theme`, `thaw-panel-layout`, `thaw-editor-tab-prefs`, ER layouts) — Windows is unaffected (`http://wails.localhost` and the WebView2 data path are unchanged). Users upgrading from v2 on macOS/Linux should save any unsaved scratch tabs to disk before upgrading; backend-persisted files (`config.json`, `session.json`, `~/.snowflake/config.toml`, OS keychain secrets) are unaffected.

## Linux packaging: GTK4 / WebKitGTK 6.0 deps vs bundled AppImage & unified checksums

- **Runtime stack:** Wails v3 defaults to GTK4 + WebKitGTK 6.0 (the legacy `-tags gtk3` path is deprecated upstream). `.deb` packages declare `libgtk-4-1`, `libwebkitgtk-6.0-4`, and `libx11-6` (Ubuntu 24.04+ / Debian 13+); `.rpm` packages declare `gtk4`, `webkitgtk6.0`, and `libX11` (Fedora / RHEL). Users on older distributions (e.g. Ubuntu 22.04 / Debian 12) should use the **AppImage**, which bundles GTK4 + WebKitGTK 6.0 and relocates WebKit helper paths via `wails3 generate appimage` + a pinned, SHA-256-verified `linuxdeploy` binary.
- **Desktop entry, icons & strict versioning:** `build/linux/thaw.desktop` and `build/linux/icons/{128x128,256x256,512x512}/thaw.png` are committed directly. `scripts/resolve-linux-version.sh` enforces strict `X.Y.Z` validation on tag/release builds (`STRICT_VERSION=true`) so malformed or prerelease tags fail loudly rather than silently packaging a stale version, while falling back to `info.version` in `build/config.yml` for local or branch `workflow_dispatch` builds (Debian and RPM reject non-numeric versions).
- **No per-arch `checksums.txt` or `SHA256SUMS` uploads:** Because builds run as six parallel matrix jobs (macOS `arm64`/`amd64`, Windows `amd64`/`arm64`, Linux `amd64`/`arm64`), each matrix leg uploads its own per-target checksum fragment (`release-checksums-darwin-<arch>`, `release-checksums-windows-<arch>`, `linux-checksums-<arch>`). Two follow-up jobs aggregate and sign them: `checksums` (gated on `!cancelled()` so an unrelated macOS/Windows failure does not drop Linux checksums) merges the 8 Linux artifacts and GPG-signs `checksums.txt` → `checksums.txt.sig`; `release-verification` (strict `needs: build`, no `!cancelled()`) merges all 14 cross-platform assets into `SHA256SUMS`, signs `SHA256SUMS.sig` and `SHA256SUMS.ed25519` via `scripts/sign_release.go`, and verifies them with both Go and OpenSSL. Never upload `checksums.txt` or `SHA256SUMS` directly from a matrix job. See [`release-verification.md`](release-verification.md).
