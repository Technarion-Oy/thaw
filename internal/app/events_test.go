// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"

	"thaw/internal/ddl"
	"thaw/internal/filesystem"
	"thaw/internal/mcp"
	"thaw/internal/migration"
	"thaw/internal/querylog"
	"thaw/internal/snowpark"
	"thaw/internal/updater"
)

// registeredEventSamples pairs every custom Wails event registered in events.go
// with a representative Go value of its exact registered type (nil for
// application.Void). Used both to exercise Wails v3's runtime validator and to
// ensure the coverage test stays in sync with events.go.
var registeredEventSamples = map[string]any{
	// Native menu bar events
	"menu:new-tab":                 nil,
	"menu:open":                    nil,
	"menu:open-any":                nil,
	"menu:open-folder":             nil,
	"menu:open-folder-new-window":  nil,
	"menu:save":                    nil,
	"menu:save-as":                 nil,
	"menu:theme":                   "dark",
	"menu:customize-layout":        nil,
	"menu:editor-preferences":      nil,
	"menu:logging-preferences":     nil,
	"menu:file-watching":           nil,
	"menu:notifications":           nil,
	"menu:system-tray":             nil,
	"menu:feature-flags":           nil,
	"menu:code-snippets":           nil,
	"menu:tag-management":          nil,
	"menu:export-ddl":              nil,
	"menu:export-path-format":      nil,
	"menu:migration":               nil,
	"menu:dbt-create":              nil,
	"menu:streamlit-template":      nil,
	"menu:git-operations":          nil,
	"menu:open-terminal":           nil,
	"menu:configure-ai":            nil,
	"menu:mcp-sessions":            nil,
	"menu:query-log-toggle":        true,
	"menu:query-log-filter":        "all",
	"menu:session-management":      nil,
	"menu:snowpark-check":          nil,
	"menu:snowpark-setup":          nil,
	"menu:snowpark-new-notebook":   nil,
	"menu:snowpark-open-notebook":  nil,
	"menu:notebook-preferences":    nil,
	"menu:container-services":      "pools",
	"menu:about":                   nil,
	"menu:check-for-update":        nil,
	"menu:function-catalog":        nil,
	"menu:keyboard-shortcuts":      nil,

	// Query & query log events
	"query:statement-start": QueryStatementStartPayload{Index: 0, Total: 2},
	"query:statement-qid":   QueryStatementQIDPayload{Index: 0, QueryID: "01ab-cd"},
	"querylog:entry":        querylog.Entry{ID: 1, SQL: "SELECT 1", Status: querylog.StatusSuccess},
	"querylog:update":       querylog.UpdatePayload{ID: 1, Status: querylog.StatusSuccess, DurationMs: 12},
	"querylog:state":        querylog.StatePayload{Enabled: true},
	"querylog:cleared":      nil,

	// Connection lifecycle events
	"connection:changed":              ConnectionChangedPayload{Connected: true},
	"session:no-warehouse-on-connect": nil,

	// Multi-window detach / re-attach events
	"window:reattach": WindowReattachPayload{HandoffID: "abc", Kind: "tab", Title: "SQL 1", TabID: "t1"},
	"window:open-sql": WindowOpenSQLPayload{SQL: "SELECT 1"},

	// OS file associations, deep links & single-instance forwarding
	"app:open-file":         OpenFilePayload{Path: "/tmp/query.sql"},
	"app:deep-link":         DeepLinkAction{Route: DeepLinkRouteObject, Kind: "TABLE", Database: "DB", Schema: "PUBLIC", Name: "ORDERS"},
	"notification:activate": NotificationActivatePayload{Kind: string(WorkKindQuery), TabID: "tab-1"},
	"tray:open-connect":     TrayOpenConnectPayload{ProfileName: "dev"},

	// MFA events
	"mfa:enable-caching-hint": nil,
	"mfa:prompt-code":         MFAPromptPayload{RequestID: "1", User: "alice", Account: "acme"},
	"mfa:prompt-close":        "1",

	// Filesystem, DDL export, Git, Terminal, Updater
	"fs:changed":       filesystem.FSChangeEvent{Dir: "/tmp"},
	ddlProgressEvent:   DDLProgressPayload{Done: 1, Total: 2, Result: ddl.ExportResult{Database: "DB"}},
	"git:oauth-url":    "https://github.com/login/oauth/authorize",
	"terminal:data":    "aGVsbG8=",
	"terminal:exit":    nil,
	"update:available":                updater.CheckResult{Available: true, CurrentVersion: "0.10.0", LatestVersion: "0.11.0"},
	"wails:updater:download-started":  &wailsupdater.Release{Version: "0.11.0"},
	"wails:updater:download-progress": wailsupdater.Progress{Written: 1024, Total: 4096, Rate: 512, Provider: "github"},
	"wails:updater:download-complete": &wailsupdater.Release{Version: "0.11.0"},
	"wails:updater:verifying":         &wailsupdater.Release{Version: "0.11.0"},
	"wails:updater:installing":        &wailsupdater.Release{Version: "0.11.0"},
	"wails:updater:update-ready":      &wailsupdater.Release{Version: "0.11.0"},
	"wails:updater:error":             wailsupdater.ErrorInfo{Stage: wailsupdater.StageVerify, Message: "signature mismatch", Provider: "github"},

	// Migration events
	migration.AnalyzeProgressEvent: migration.MigrationAnalyzeProgress{Done: 1, Total: 5},
	migration.ExecProgressEvent:    migration.MigrationExecEvent{Done: 1, Total: 5, Status: "success"},

	// MCP UI delivery events
	"mcp:open-sql-tab":       mcp.OpenSqlTabPayload{Title: "Query", SQL: "SELECT 1"},
	"mcp:open-notebook-tab":  mcp.OpenNotebookTabPayload{Title: "NB", Content: "{}"},
	"mcp:open-task-graph":    mcp.OpenTaskGraphPayload{Database: "DB", Schema: "S", Task: "T"},
	"mcp:open-er-designer":   mcp.OpenERDesignerPayload{Database: "DB"},
	"mcp:modify-er-designer": mcp.ModifyERDesignerPayload{Tables: []mcp.ERDesignerTableIn{}},
	"mcp:fill-form":          mcp.FillOpenFormPayload{Form: "create-stage", Fields: map[string]any{"name": "S"}},

	// Snowpark, Streamlit preview, Notebook & DAP events
	"snowpark:install-output":          "installing...",
	"snowpark:package-output":          "pip install...",
	"snowpark:streamlit-output":        "You can now view your Streamlit app",
	"snowpark:streamlit-ready":         "http://localhost:8501",
	"snowpark:streamlit-stopped":       nil,
	"snowpark:streamlit-error":         "port failed",
	"dap:client-to-backend":            "Content-Length: 2\r\n\r\n{}",
	"dap:backend-to-client":            "e30=",
	"dap:disconnected":                 "EOF",
	"dap:debug-ready":                  snowpark.DAPDebugReadyPayload{Filepath: "/tmp/cell.py"},
	"dap:proxy-ready":                  "",
	"notebook:debug:output":            "hello",
	"notebook:session:context:changed": snowpark.NotebookSessionContext{Database: "DB"},
}

// TestRegisteredEventsValidatePayloads exercises Wails v3's real EventProcessor
// type validator against every registered event and verifies that mismatched
// payload types (wrong struct, map[string]any, non-nil on Void, nil on non-Void)
// are rejected.
func TestRegisteredEventsValidatePayloads(t *testing.T) {
	proc := application.NewWailsEventProcessor(func(*application.CustomEvent) {})

	for name, payload := range registeredEventSamples {
		ev := &application.CustomEvent{Name: name, Data: payload}
		if err := proc.Emit(ev); err != nil {
			t.Errorf("Emit(%q, %T) failed validation: %v", name, payload, err)
		}
	}

	mismatches := []struct {
		name string
		data any
	}{
		{"menu:about", "unexpected"},
		{"snowpark:streamlit-stopped", ""},
		{"menu:theme", nil},
		{"menu:query-log-toggle", "true"},
		{"query:statement-start", map[string]int{"index": 0, "total": 1}},
		{"query:statement-start", &QueryStatementStartPayload{}},
		{"querylog:update", map[string]any{"id": 1}},
		{"mfa:prompt-code", map[string]string{"requestId": "1"}},
		{"dap:debug-ready", map[string]string{"filepath": "/tmp/x.py"}},
	}
	for _, tc := range mismatches {
		ev := &application.CustomEvent{Name: tc.name, Data: tc.data}
		if err := proc.Emit(ev); err == nil {
			t.Errorf("Emit(%q, %T) succeeded, want validation error", tc.name, tc.data)
		}
	}
}

// TestAllEmittedEventsAreRegistered scans Go source files across internal/app,
// internal/mcp, internal/migration, and internal/snowpark and asserts that:
//  1. Every event emitted or listened to in production code is registered via
//     application.RegisterEvent in internal/app/events.go.
//  2. Every event registered in internal/app/events.go is exercised by
//     TestRegisteredEventsValidatePayloads and referenced in production code.
func TestAllEmittedEventsAreRegistered(t *testing.T) {
	// Parse string constants in each scanned package so const references like
	// ddlProgressEvent or migration.AnalyzeProgressEvent resolve cleanly.
	pkgDirs := map[string]string{
		"app":       ".",
		"mcp":       "../mcp",
		"migration": "../migration",
		"snowpark":  "../snowpark",
	}

	pkgConsts := make(map[string]map[string]string, len(pkgDirs))
	fset := token.NewFileSet()
	for pkg, dir := range pkgDirs {
		pkgConsts[pkg] = collectStringConsts(t, fset, dir)
	}

	resolveStr := func(pkg string, expr ast.Expr) (string, bool) {
		switch e := expr.(type) {
		case *ast.BasicLit:
			if e.Kind == token.STRING {
				s, err := strconv.Unquote(e.Value)
				return s, err == nil
			}
		case *ast.Ident:
			v, ok := pkgConsts[pkg][e.Name]
			return v, ok
		case *ast.SelectorExpr:
			if x, ok := e.X.(*ast.Ident); ok {
				if m, ok := pkgConsts[x.Name]; ok {
					v, ok := m[e.Sel.Name]
					return v, ok
				}
			}
		}
		return "", false
	}

	// 1. Collect all registered event names from events.go.
	registered := make(map[string]bool)
	eventsFile, err := parser.ParseFile(fset, "events.go", nil, 0)
	if err != nil {
		t.Fatalf("ParseFile(events.go): %v", err)
	}
	ast.Inspect(eventsFile, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		idx, ok := call.Fun.(*ast.IndexExpr)
		if !ok {
			return true
		}
		sel, ok := idx.X.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "RegisterEvent" {
			return true
		}
		name, ok := resolveStr("app", call.Args[0])
		if !ok {
			t.Errorf("events.go:%d: RegisterEvent called with unresolvable event name", fset.Position(call.Pos()).Line)
			return true
		}
		if registered[name] {
			t.Errorf("events.go: duplicate RegisterEvent(%q)", name)
		}
		registered[name] = true
		return true
	})

	if len(registered) == 0 {
		t.Fatal("found 0 RegisterEvent calls in events.go")
	}

	// 2. Collect all emitted / listened event names in production Go files.
	used := make(map[string]string) // eventName -> file:line
	for pkg, dir := range pkgDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("ReadDir(%s): %v", dir, err)
		}
		for _, entry := range entries {
			fname := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(fname, ".go") || strings.HasSuffix(fname, "_test.go") {
				continue
			}
			// wails_e2e_driver.go is build-tagged (mcp && !production) and uses
			// test-harness-only events not exposed to production bindings.
			if fname == "wails_e2e_driver.go" || fname == "events.go" {
				continue
			}
			fullPath := filepath.Join(dir, fname)
			f, err := parser.ParseFile(fset, fullPath, nil, 0)
			if err != nil {
				t.Fatalf("ParseFile(%s): %v", fullPath, err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				var fnName string
				switch fun := call.Fun.(type) {
				case *ast.Ident:
					fnName = fun.Name
				case *ast.SelectorExpr:
					fnName = fun.Sel.Name
				default:
					return true
				}

				var argIdx int
				switch fnName {
				case "emit", "emitToActiveWindow", "emitToWorkspaceWindow", "onEvent", "emitPreview":
					argIdx = 0
				case "emitToWindow", "streamCommandTo", "streamCombined", "streamAndCapture":
					argIdx = 1
				case "addConnectionItem":
					argIdx = 3
				default:
					return true
				}
				if len(call.Args) <= argIdx {
					return true
				}
				if name, ok := resolveStr(pkg, call.Args[argIdx]); ok {
					used[name] = fullPath + ":" + strconv.Itoa(fset.Position(call.Pos()).Line)
				}
				return true
			})
		}
	}

	// Every emitted/listened event must be registered in events.go.
	for name, loc := range used {
		if !registered[name] {
			t.Errorf("event %q (at %s) is not registered in internal/app/events.go", name, loc)
		}
	}

	// Every registered event must be used in production Go code and tested in
	// registeredEventSamples.
	for name := range registered {
		if _, ok := used[name]; !ok {
			t.Errorf("event %q is registered in events.go but never emitted or listened to in Go", name)
		}
		if _, ok := registeredEventSamples[name]; !ok {
			t.Errorf("event %q is registered in events.go but missing from registeredEventSamples in events_test.go", name)
		}
	}
	for name := range registeredEventSamples {
		if !registered[name] {
			t.Errorf("event %q is in registeredEventSamples but not registered in events.go", name)
		}
	}
}

func collectStringConsts(t *testing.T, fset *token.FileSet, dir string) map[string]string {
	t.Helper()
	out := make(map[string]string)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", dir, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatalf("ParseFile(%s): %v", name, err)
		}
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, ident := range vs.Names {
					if i < len(vs.Values) {
						if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							if s, err := strconv.Unquote(lit.Value); err == nil {
								out[ident.Name] = s
							}
						}
					}
				}
			}
		}
	}
	return out
}
