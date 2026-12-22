// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"

	"thaw/internal/filesystem"
	"thaw/internal/mcp"
	"thaw/internal/migration"
	"thaw/internal/querylog"
	"thaw/internal/snowpark"
	"thaw/internal/updater"
)

// init registers every custom Wails v3 event emitted between Go and the
// frontend with its concrete payload type. Wails uses these direct,
// constant-name calls for two things:
//  1. Binding generation (`wails3 generate bindings`) emits TypeScript
//     `CustomEvents` module augmentation (`eventdata.d.ts`) and event-name
//     constants (`bindings/events/`).
//  2. At runtime, `EventManager.Emit` and inbound frontend event decoding
//     validate payloads against the exact registered Go type.
//
// Do NOT wrap `application.RegisterEvent` in a helper or pass non-constant
// names — Wails's static analyzer only discovers direct calls with constant
// event names and concrete type arguments.
func init() {
	// ── Native menu bar events (menu.go) ─────────────────────────────────────
	application.RegisterEvent[application.Void]("menu:new-tab")
	application.RegisterEvent[application.Void]("menu:open")
	application.RegisterEvent[application.Void]("menu:open-any")
	application.RegisterEvent[application.Void]("menu:open-folder")
	application.RegisterEvent[application.Void]("menu:open-folder-new-window")
	application.RegisterEvent[application.Void]("menu:save")
	application.RegisterEvent[application.Void]("menu:save-as")
	application.RegisterEvent[string]("menu:theme")
	application.RegisterEvent[application.Void]("menu:customize-layout")
	application.RegisterEvent[application.Void]("menu:editor-preferences")
	application.RegisterEvent[application.Void]("menu:logging-preferences")
	application.RegisterEvent[application.Void]("menu:file-watching")
	application.RegisterEvent[application.Void]("menu:notifications")
	application.RegisterEvent[application.Void]("menu:system-tray")
	application.RegisterEvent[application.Void]("menu:feature-flags")
	application.RegisterEvent[application.Void]("menu:code-snippets")
	application.RegisterEvent[application.Void]("menu:tag-management")
	application.RegisterEvent[application.Void]("menu:export-ddl")
	application.RegisterEvent[application.Void]("menu:export-path-format")
	application.RegisterEvent[application.Void]("menu:migration")
	application.RegisterEvent[application.Void]("menu:dbt-create")
	application.RegisterEvent[application.Void]("menu:streamlit-template")
	application.RegisterEvent[application.Void]("menu:git-operations")
	application.RegisterEvent[application.Void]("menu:open-terminal")
	application.RegisterEvent[application.Void]("menu:configure-ai")
	application.RegisterEvent[application.Void]("menu:mcp-sessions")
	application.RegisterEvent[bool]("menu:query-log-toggle")
	application.RegisterEvent[string]("menu:query-log-filter")
	application.RegisterEvent[application.Void]("menu:session-management")
	application.RegisterEvent[application.Void]("menu:snowpark-check")
	application.RegisterEvent[application.Void]("menu:snowpark-setup")
	application.RegisterEvent[application.Void]("menu:snowpark-new-notebook")
	application.RegisterEvent[application.Void]("menu:snowpark-open-notebook")
	application.RegisterEvent[application.Void]("menu:notebook-preferences")
	application.RegisterEvent[string]("menu:container-services")
	application.RegisterEvent[application.Void]("menu:about")
	application.RegisterEvent[application.Void]("menu:check-for-update")
	application.RegisterEvent[application.Void]("menu:function-catalog")
	application.RegisterEvent[application.Void]("menu:keyboard-shortcuts")

	// ── Query execution & query log (query.go, querylog.go, app.go) ──────────
	application.RegisterEvent[QueryStatementStartPayload]("query:statement-start")
	application.RegisterEvent[QueryStatementQIDPayload]("query:statement-qid")
	application.RegisterEvent[querylog.Entry]("querylog:entry")
	application.RegisterEvent[querylog.UpdatePayload]("querylog:update")
	application.RegisterEvent[querylog.StatePayload]("querylog:state")
	application.RegisterEvent[application.Void]("querylog:cleared")

	// ── Connection lifecycle (connection.go) ─────────────────────────────────
	application.RegisterEvent[ConnectionChangedPayload]("connection:changed")
	application.RegisterEvent[application.Void]("session:no-warehouse-on-connect")

	// ── Multi-window detach / re-attach (detached.go) ────────────────────────
	application.RegisterEvent[WindowReattachPayload]("window:reattach")
	application.RegisterEvent[WindowOpenSQLPayload]("window:open-sql")

	// ── OS file associations, deep links & single-instance forwarding ────────
	application.RegisterEvent[OpenFilePayload]("app:open-file")
	application.RegisterEvent[DeepLinkAction]("app:deep-link")
	application.RegisterEvent[NotificationActivatePayload]("notification:activate")
	application.RegisterEvent[TrayOpenConnectPayload]("tray:open-connect")

	// ── MFA interactive re-auth & hints (app.go, mfaprompt.go) ───────────────
	application.RegisterEvent[application.Void]("mfa:enable-caching-hint")
	application.RegisterEvent[MFAPromptPayload]("mfa:prompt-code")
	application.RegisterEvent[string]("mfa:prompt-close")

	// ── Filesystem, DDL export, Git, Terminal, Updater ───────────────────────
	application.RegisterEvent[filesystem.FSChangeEvent]("fs:changed")
	application.RegisterEvent[DDLProgressPayload](ddlProgressEvent)
	application.RegisterEvent[string]("git:oauth-url")
	application.RegisterEvent[string]("terminal:data")
	application.RegisterEvent[application.Void]("terminal:exit")
	application.RegisterEvent[updater.CheckResult]("update:available")
	application.RegisterEvent[*wailsupdater.Release]("wails:updater:download-started")
	application.RegisterEvent[wailsupdater.Progress]("wails:updater:download-progress")
	application.RegisterEvent[*wailsupdater.Release]("wails:updater:download-complete")
	application.RegisterEvent[*wailsupdater.Release]("wails:updater:verifying")
	application.RegisterEvent[*wailsupdater.Release]("wails:updater:installing")
	application.RegisterEvent[*wailsupdater.Release]("wails:updater:update-ready")
	application.RegisterEvent[wailsupdater.ErrorInfo]("wails:updater:error")

	// ── Schema migration (internal/migration) ────────────────────────────────
	application.RegisterEvent[migration.MigrationAnalyzeProgress](migration.AnalyzeProgressEvent)
	application.RegisterEvent[migration.MigrationExecEvent](migration.ExecProgressEvent)

	// ── MCP server UI delivery (internal/mcp) ────────────────────────────────
	application.RegisterEvent[mcp.OpenSqlTabPayload]("mcp:open-sql-tab")
	application.RegisterEvent[mcp.OpenNotebookTabPayload]("mcp:open-notebook-tab")
	application.RegisterEvent[mcp.OpenTaskGraphPayload]("mcp:open-task-graph")
	application.RegisterEvent[mcp.OpenERDesignerPayload]("mcp:open-er-designer")
	application.RegisterEvent[mcp.ModifyERDesignerPayload]("mcp:modify-er-designer")
	application.RegisterEvent[mcp.FillOpenFormPayload]("mcp:fill-form")

	// ── Snowpark, Streamlit preview, Notebook & DAP (internal/snowpark) ──────
	application.RegisterEvent[string]("snowpark:install-output")
	application.RegisterEvent[string]("snowpark:package-output")
	application.RegisterEvent[string]("snowpark:streamlit-output")
	application.RegisterEvent[string]("snowpark:streamlit-ready")
	application.RegisterEvent[application.Void]("snowpark:streamlit-stopped")
	application.RegisterEvent[string]("snowpark:streamlit-error")
	application.RegisterEvent[string]("dap:client-to-backend")
	application.RegisterEvent[string]("dap:backend-to-client")
	application.RegisterEvent[string]("dap:disconnected")
	application.RegisterEvent[snowpark.DAPDebugReadyPayload]("dap:debug-ready")
	application.RegisterEvent[string]("dap:proxy-ready")
	application.RegisterEvent[string]("notebook:debug:output")
	application.RegisterEvent[snowpark.NotebookSessionContext]("notebook:session:context:changed")
}
