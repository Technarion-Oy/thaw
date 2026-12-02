# Thaw — Claude Code Guide

Thaw is a native desktop Snowflake manager built with **Wails v3** (Go backend + React/TypeScript frontend embedded as a single binary).

This file is a concise index. Detailed documentation lives in dedicated files — **read the relevant one before working in an area**:

| Doc | Use it for |
|-----|-----------|
| [`CONTRIBUTING.md`](CONTRIBUTING.md) | Branching, commits, PRs, the docs-with-code rule, build/test/lint commands |
| [`docs/concepts/architecture.md`](docs/concepts/architecture.md) | The Wails IPC bridge, backend package map, frontend layout, data flow |
| [`docs/concepts/onboarding.md`](docs/concepts/onboarding.md) | Getting started, navigating the codebase, where to add things |
| [`docs/concepts/patterns.md`](docs/concepts/patterns.md) | Thin delegators, IPC methods, feature flags, stores, sidebar keys, the SQL editor |
| [`docs/concepts/gotchas.md`](docs/concepts/gotchas.md) | **Critical traps — read before debugging** |
| [`docs/concepts/testing.md`](docs/concepts/testing.md) | Unit, race, frontend, integration tests |
| [`docs/concepts/release-verification.md`](docs/concepts/release-verification.md) | Unified `SHA256SUMS`, Ed25519 signing, key management, manual verification |
| `internal/<pkg>/README.md` | What a backend package does, its types, builders, parsers, gotchas |
| `frontend/src/<dir>/README.md` | What a frontend folder's components/stores do |
| `FEATURES.md` | The full user-facing feature list |

---

## Codebase Navigation & Architecture

Before proposing new features, refactoring, or writing new files, you MUST consult the codebase semantic map.

1. Open and read `internal/architecture/semantic_map.go`.
2. Locate the target domain for the request inside `GetCodebaseSemanticMap()`.
3. Restrict your file creation and modification to the directories that domain specifies.
4. Do not invent new architectural folders unless explicitly instructed.
5. Then read the `README.md` of the specific `internal/<pkg>/` or `frontend/src/<dir>/` you'll touch.

### Maintaining the semantic map

The map in `internal/architecture/semantic_map.go` is **generated** — do not edit it by hand.

- **Go packages** (`internal/*/`): add `// thaw:domain: <Domain Name>` anywhere in a `.go` file (canonical place: `doc.go`) → generator outputs the package dir path.
- **Root-level Go files** (`main.go`): add `// thaw:file-domain: <Domain Name>` → generator outputs the file path.
- **TypeScript / TSX**: add `// @thaw-domain: <Domain Name>` → generator outputs the file path.
- **Regenerate**: `go generate ./internal/architecture/` (or `go run scripts/gen_semantic_map.go`). CI's `TestSemanticMapAccuracy` fails if an annotated path no longer exists.

## Build & test commands

```bash
# Frontend
cd frontend && npx tsc --noEmit      # type-check (fast)
cd frontend && npm run build         # full frontend build
cd frontend && npm test              # vitest

# App
wails3 task build                               # frontend + Go binary → build/bin/
wails3 task package                             # full OS package (.app / NSIS / AppImage + deb + rpm)
wails3 generate bindings -ts -i -clean=true     # regenerate frontend/bindings/ after changing internal/app/ signatures
go mod tidy

# Go tests
go test ./...                        # all unit tests + release/artifact guards
go test -race ./...                  # race detector
go test -tags wails_e2e -v ./e2e/... # real-app Wails v3 E2E smoke suite (needs frontend/dist)
go test -tags integration ./internal/integration/...   # live Snowflake required

# Docs
make docs                            # regenerate TypeDoc + gomarkdoc reference
make docs-serve                      # serve docs/ at http://localhost:4000

# Generated frontend artifacts (committed; CI fails if stale)
go generate ./internal/objectkind/   # → frontend/src/generated/objectKinds.ts (after adding an object kind)
go generate ./internal/snowflake/    # → frontend/src/generated/snowflakeDataTypes.ts

# Third-party license notices (About → Acknowledgements)
bash scripts/regen_third_party_notices.sh   # regenerate THIRD_PARTY_NOTICES.md after dependency changes
                                            # (installs frontend/node_modules first; output is host-independent —
                                            #  Go modules are unioned across darwin/linux/windows)
```

See [`docs/concepts/testing.md`](docs/concepts/testing.md) for lint/security gates and [`CONTRIBUTING.md`](CONTRIBUTING.md) for the full workflow.

---

## Architecture at a glance

```
thaw/
├── main.go              # //go:embed all:frontend/dist + app.Run(assets)
├── internal/
│   ├── app/             # Wails-bound services (package app) — thin delegators.
│   │                    #   app.go=App shell+lifecycle, run.go=application.New wiring, menu.go=native menu,
│   │                    #   runtime.go=Wails v3 helpers, events.go=typed events; 16 domain services
│   │                    #   (FilesystemService, GitService, SettingsService, AIService, MCPService,
│   │                    #   UpdaterService, ConnectionService, QueryService, SnowparkService,
│   │                    #   MigrationService, ERDesignerService, ObjectsService, DDLService,
│   │                    #   AccountService, PolicyService, ContainerService). See internal/app/README.md.
│   ├── snowflake/       # gosnowflake driver wrapper, pool, object-cache, result helpers
│   ├── objectkind/      # canonical object-kind registry (KIND, SHOW plural, label, order,
│   │                    #   GET_DDL type) — every consumer derives from it; generates
│   │                    #   frontend/src/generated/objectKinds.ts. See its README.
│   ├── sqltok/          # single-pass Snowflake SQL tokenizer & splitter (leaf pkg)
│   ├── sqlgrammar/      # recursive-descent Snowflake SQL grammar engine (imports only sqltok)
│   ├── sqleditor/       # SQL diagnostics & JOIN engine (its own Wails-bound Service)
│   ├── <domain>/        # SQL builders + parsers per object type (backup, table, column, pipe,
│   │                    #   stage, secret, warehouse, tasks, objects, queryhistory, dbtproject, …)
│   ├── migration/, snowpark/, mcp/   # larger features (Service pattern / MCP servers)
│   └── ai, config, secrets, gitrepo, filesystem, sfconfig, logger, crashreport, updater, …  # infrastructure
└── frontend/
    ├── bindings/        # Wails v3 auto-generated TS interface bindings (DO NOT EDIT)
    └── src/
        ├── pages/       # top-level pages (QueryPage)
        ├── components/  # feature UI by domain (editor/, results/, layout/, notebook/, …)
        └── store/       # ~17 Zustand stores
```

**IPC flow**: component → `bindings/thaw/internal/app/<service>.ts` (`app`, `filesystemservice`, `gitservice`, `settingsservice`, `aiservice`, `mcpservice`, `updaterservice`, `connectionservice`, `queryservice`, `snowparkservice`, `migrationservice`, `erdesignerservice`, `objectsservice`, `ddlservice`, `accountservice`, `policyservice`, `containerservice`) or `bindings/thaw/internal/sqleditor/service.ts` → `@wailsio/runtime` → Go methods on bound services → `internal/` domain packages. Full detail: [`docs/concepts/architecture.md`](docs/concepts/architecture.md). Every package/folder has a `README.md`.

---

## Documentation is part of every change

When you add, remove, or modify a user-facing feature, internal package, frontend component/store, or architectural pattern, update the relevant docs **in the same commit/PR**: `README.md`, `FEATURES.md`, `CLAUDE.md`, `GEMINI.md`, `.agents/` (if an Antigravity rule or skill changed), the affected `internal/<pkg>/README.md` or `frontend/src/<dir>/README.md`, and any `docs/concepts/*.md` it touches. The generated reference under `docs/backend/` and `docs/frontend/` is produced by `make docs` — never hand-edit it. Do not defer docs to a follow-up PR.

## Tech stack

Wails v3.1 · Go 1.26 (toolchain 1.27) · gosnowflake v2.4 · React 19 + TypeScript 7 · Vite 8 · Ant Design 6 · Monaco · TanStack Table v9 · Zustand 5 · xterm.js 6.
