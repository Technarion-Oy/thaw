# Contributing to Thaw

Thanks for contributing! Thaw is a native desktop Snowflake manager built with **Wails v3** (Go backend + React/TypeScript frontend embedded as a single binary).

This guide covers **how to branch, commit, open a PR, and write code & docs**. For the conceptual map of the codebase, read the [`docs/concepts/`](docs/concepts/) guides and the per-module `README.md` in each `internal/<pkg>/` and `frontend/src/<dir>/` folder.

**New to the project?** Start with [`COLLABORATION.md`](COLLABORATION.md) for how to get involved and what the review process looks like. All participation is governed by our [Code of Conduct](CODE_OF_CONDUCT.md). Thaw is licensed under the [GNU GPL v3](LICENSE); by contributing you agree to the [Contributor License Agreement](CLA.md) (the CLA bot prompts you on your first PR). To report a security issue, follow [`SECURITY.md`](SECURITY.md) — never open a public issue for a vulnerability.

---

## Prerequisites

| Tool | Version | Install |
|------|---------|---------|
| Go | ≥ 1.26 | `brew install go` |
| Node.js | ≥ 20 | `brew install node` |
| Wails CLI | v3.1+ | `go install github.com/wailsapp/wails/v3/cmd/wails3@latest` |

Verify with `wails3 doctor`. First-time setup:

```bash
go mod tidy
cd frontend && npm install && cd ..
wails3 dev          # hot-reload backend + frontend
```

---

## Branching

All changes go on a feature branch — never commit directly to `main`. Use a conventional prefix that matches the change:

| Prefix | Use for |
|--------|---------|
| `feat/` | new user-facing feature |
| `fix/` | bug fix |
| `perf/` | performance improvement |
| `refactor/` | internal restructure, no behavior change |
| `chore/`, `docs/`, `style/`, `test/`, `build/`, `ci/` | non-release maintenance |

```bash
git checkout -b feat/my-new-feature
```

### Git history rules

**Never alter branch history.** Do not use `git commit --amend`, `git rebase`, or `git push --force`. Always create new commits for updates. When a pre-commit hook fails the commit did **not** happen, so fix, re-stage, and create a **new** commit (never `--amend`).

---

## Commits

Use [Conventional Commits](https://www.conventionalcommits.org/). The type determines whether a release is cut and which version component bumps:

| Commit type | Release | Version bump |
|-------------|---------|--------------|
| `feat` | ✅ | **minor** (0.X.0) |
| `feat!` / `BREAKING CHANGE` footer | ✅ | **major** (X.0.0) |
| `fix`, `perf` | ✅ | **patch** (0.0.X) |
| `refactor`, `chore`, `docs`, `style`, `test`, `build`, `ci` | ❌ | no release |

Write the subject in the imperative ("add column context menu", not "added"). Use `add` for a wholly new feature, `update` for an enhancement, `fix` for a bug fix. Focus the body on the **why**, not the what.

---

## Pull requests

Create PRs with the GitHub CLI, targeting the upstream repo:

```bash
git push -u origin feat/my-new-feature
gh pr create --repo Technarion-Oy/thaw --base main \
  --title "feat: my new feature" --body "Description…"
```

Keep PR titles short (< 70 chars); put detail in the body. Review the full diff since the branch diverged from `main`, not just the latest commit.

---

## Documentation is part of the change

**Every change that adds, removes, or modifies a user-facing feature, internal package, frontend component/store, or architectural pattern MUST update the relevant docs in the same commit or PR.** Do not defer docs to a follow-up — outdated docs mislead both humans and LLM agents.

| File | Update when you change… |
|------|--------------------------|
| `README.md` | feature descriptions, project-structure tree, SQL validation list, keyboard shortcuts |
| `FEATURES.md` | the feature list; if toggleable, also "Feasible Optional Features" |
| `CLAUDE.md` | Claude Code guide: architecture tree, build/test commands, key references |
| `GEMINI.md` | Google Antigravity & Gemini guide (keep under 24 KB rule cap): architecture tree, invariants, commands |
| `.agents/` | Google Antigravity glob-scoped workspace rules (`.agents/rules/`) and on-demand skills (`.agents/skills/`) |
| `internal/<pkg>/README.md` | a backend package's responsibility, types, or gotchas |
| `frontend/src/<dir>/README.md` | a frontend folder's components/state |
| `docs/concepts/*.md` | a cross-cutting pattern, the architecture, or onboarding flow |

The generated API reference under `docs/backend/` and `docs/frontend/` is produced by `make docs` (TypeDoc + gomarkdoc) — do not hand-edit it.

---

## Codebase navigation & the semantic map

Before proposing new features, refactoring, or writing new files, consult the codebase semantic map in [`internal/architecture/semantic_map.go`](internal/architecture/README.md):

1. Read `GetCodebaseSemanticMap()` and locate the target domain for your change.
2. Restrict new files and modifications to the directories that domain owns.
3. Do not invent new architectural folders unless explicitly asked.

The map is **generated** — do not edit it by hand. To change it, annotate the relevant files and regenerate:

- Go packages (`internal/*/`): `// thaw:domain: <Domain Name>` (canonical place: `doc.go`)
- Root-level Go files (`main.go`): `// thaw:file-domain: <Domain Name>`
- TypeScript/TSX: `// @thaw-domain: <Domain Name>`
- Regenerate: `go generate ./internal/architecture/` — CI's `TestSemanticMapAccuracy` fails if an annotated path no longer exists.

---

## Key engineering patterns

These are summarized here; full detail lives in [`docs/concepts/patterns.md`](docs/concepts/patterns.md) and [`docs/concepts/gotchas.md`](docs/concepts/gotchas.md).

### Adding a Go → frontend IPC method

1. Add a public method on the bound service struct in `internal/app/<domain>.go` matching its domain: `*FilesystemService` (`filesystem.go`), `*GitService` (`git.go`), `*SettingsService` (`config.go`, `logprefs.go`, `secrets.go`), `*AIService` (`ai.go`), `*MCPService` (`mcp.go`, `editorcontext.go`, `openform.go`), `*UpdaterService` (`updater.go`), `*ConnectionService` (`connection.go`, `profiles.go`, `session.go`, `mfaprompt.go`), `*QueryService` (`query.go`, `querylog.go`), `*SnowparkService` (`snowpark.go`, `notebook_native.go`), `*MigrationService` (`migration.go`), `*ERDesignerService` (`erdesigner.go`), `*ObjectsService` (`objects.go`, `parameters.go`, `fnmeta.go`, `table.go`, `stage.go`, `tasks.go`, …), `*DDLService` (`ddlexport.go`, `builders.go`, `sqlformat.go`), `*AccountService` (`users.go`, `warehouse.go`, `integrations.go`, `backup.go`), `*PolicyService` (`tag.go`, `*policy.go`), `*ContainerService` (`computepool.go`, `service.go`, `imagerepository.go`, `gateway.go`, `snapshot.go`), or `*App` for desktop-shell methods (`app.go`, `license.go`, `shell.go`).
2. Run `wails3 generate bindings -ts -i -clean=true` to regenerate `frontend/bindings/`.
3. Import from `"../../../bindings/thaw/internal/app/<service>"` in the component (e.g. `objectsservice`, `ddlservice`, `accountservice`, `policyservice`, `containerservice`, `connectionservice`, `queryservice`, `filesystemservice`, `gitservice`, `settingsservice`, `aiservice`, `mcpservice`, `updaterservice`, `snowparkservice`, `migrationservice`, `erdesignerservice`, or `app`).

### Thin-delegator pattern

Bound IPC methods in `internal/app/` should be **thin delegators**: a nil-check (`apperrors.ErrNotConnected`), a single call into a domain package, and a return. All real logic — SQL string building, `snowflake.QueryResult` parsing, validation, key generation — lives in `internal/<domain>` packages so it is unit-testable without a live connection.

```go
// internal/app/warehouse.go — thin delegator
func (s *AccountService) GetWarehouseMeteringHistory(wh, start, end string) ([]warehouse.WarehouseMeteringRow, error) {
    client := s.app.currentClient()
    if client == nil { return nil, apperrors.ErrNotConnected }
    return warehouse.GetMeteringHistory(s.app.fctx(FeatureWarehouses), client, wh, start, end)
}
```

Domain packages expose `Build*Sql(...) (string, error)` builders and `Parse*(res *snowflake.QueryResult)` parsers; shared parsing helpers live in `internal/snowflake/result.go`.

### Adding a feature flag

Feature flags live in `internal/config/config.go` (`FeatureFlags`) and surface via **View → Enabled Features…**. All flags default to enabled (an `Initialized` sentinel prevents Go's zero-value `false` from disabling features on fresh installs). Steps: add the bool field + set it in `DefaultFeatureFlags()`, bump `flagsVersion`, add `MigrateFlags()` logic, run `wails3 generate bindings -ts -i -clean=true`, add a `<FlagRow>` in `FeatureFlagsModal.tsx`, then gate the feature in its component. See [`internal/config/README.md`](internal/config/README.md).

---

## Building, testing & quality gates

```bash
# Type-check frontend (fast, no emit)
cd frontend && npx tsc --noEmit

# Full builds
cd frontend && npm run build                  # frontend only
wails3 task build                             # frontend + Go binary → build/bin/
wails3 task package                           # full OS package (.app / NSIS / binary) → build/bin/

# Regenerate Wails bindings after changing internal/app/ signatures
wails3 generate bindings -ts -i -clean=true

# Tests
go test ./...                     # all Go unit tests + release/artifact guards
go test -race ./...               # with race detector
cd frontend && npm test           # frontend (vitest)
go test -tags wails_e2e -v ./e2e/...  # real-app Wails v3 E2E smoke suite (requires built frontend/dist)

# Docs
make docs                         # regenerate TypeDoc + gomarkdoc reference
```

Integration tests live in `internal/integration/` and require a live Snowflake connection (gated behind the `integration` build tag). Real-app Wails v3 E2E smoke tests live in `e2e/` (gated behind the `wails_e2e` build tag; see [`docs/concepts/testing.md`](docs/concepts/testing.md) and [`e2e/README.md`](e2e/README.md)).

### Lint & security (run before pushing)

```bash
golangci-lint run ./...
govulncheck ./...
gosec -exclude=G104,G115,G122,G201,G204,G301,G304,G306,G703 \
      -exclude-dir=frontend -exclude-dir=internal/integration ./...
```

These also run in CI on every pull request and on pushes to `main` (plus a weekly cron). A Wails build check (`build-check.yml`) verifies the app compiles, links, and bundles on each PR and `main` push (`linux/amd64` with `THAW_FAST_BUILD=1`, plus `windows/amd64` and `windows/arm64` cross-compilation checks), and the real-app E2E smoke workflow (`e2e-smoke.yml`) launches the compiled binary under Xvfb/openbox to verify startup, native menu event delivery, live IPC round-trips, and window state restore on PRs and Wails bumps (plus a guard asserting release/signing workflows never compile with Wails's `mcp` tag). The Snowflake integration tests run weekly or on manual dispatch only. See `.github/workflows/`.

### Dependency updates (Renovate)

Dependency PRs are opened by Renovate, run self-hosted from [`.github/workflows/renovate.yml`](.github/workflows/renovate.yml) on our own runners (twice daily, plus manual dispatch with a dry-run option). Behaviour is configured in [`.github/renovate.json`](.github/renovate.json); the open/queued list lives on the **Dependency Dashboard** issue. Updates arrive batched (Go modules, frontend dev tooling, GitHub Actions, …) on Mondays, titled `chore: …` so they do not trigger a release. Security fixes are exempt from the schedule and are titled `fix:` so the patched build actually ships. Framework-level bumps wait for approval on the dashboard instead of opening a PR: the `go` directive, the CI Node/Python versions, and **major** updates of React and Ant Design (their minor/patch updates are grouped and open a PR like anything else). Review a Renovate PR like any other: CI must be green, and a Wails bump additionally needs `wails3 generate bindings -ts -i -clean=true` plus a check that `frontend/bindings/` is unchanged or committed. A Wails PR groups `github.com/wailsapp/wails/v3`, `@wailsio/runtime`, and the four pinned `go install …/cmd/wails3@vX.Y.Z` steps in the build workflows so the CLI, Go library, and JS runtime move in lockstep (gated behind Dependency Dashboard approval so weekly minors can be reviewed before merging). `THIRD_PARTY_NOTICES.md` is regenerated inside the update branch automatically — Renovate runs `scripts/regen_third_party_notices.sh` as a post-upgrade task — so `TestThirdPartyNoticesUpToDate` stays green without a manual commit. Use that same script locally after changing dependencies; it installs `frontend/node_modules` before generating. Its output is host-independent — the Go half is collected once per shipped platform (macOS, Linux, Windows) and merged — so regenerating on a Mac or a Windows box produces exactly the file CI expects.

A PR touching `.github/renovate.json` or the workflow runs `renovate-config-validator --strict` automatically; locally, `npx --package renovate@44.252.7 renovate-config-validator --strict` from the repo root does the same. Use that exact version — `--strict` schema rules differ between releases, so `@latest` can pass locally and still fail CI. It is the version pinned in the workflow, and Renovate updates this line together with the workflow's pins. The bot authenticates as the release GitHub App (`APP_ID` / `APP_PRIVATE_KEY`) — see the permission list in the workflow header before enabling it. Renovate itself runs on Node 24 (its own requirement) but pins **npm 10** to match the Node 20 the app builds with: npm majors resolve nested dependencies differently, so a lockfile written by npm 11 fails `npm ci` on every build job. If the build workflows move to Node 24, drop that pin.

---

## Security

Never introduce command injection, XSS, SQL injection, or other OWASP-top-10 issues. Build all SQL through the domain-package `Build*Sql` builders (which quote identifiers via `internal/snowflake` helpers) — never concatenate user input into SQL inline in the frontend. Git tokens are never written to disk; the AI API key is written `0600`.
