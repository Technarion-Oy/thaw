// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"errors"
	"testing"

	"thaw/internal/apperrors"
	"thaw/internal/config"
	"thaw/internal/erdesigner"
	"thaw/internal/mcp"
	"thaw/internal/migration"
	"thaw/internal/queryhistory"
	"thaw/internal/snowflake"
)

func TestFilesystemServiceGetPlatformOS(t *testing.T) {
	s := NewFilesystemService(&App{})
	if got := s.GetPlatformOS(); got == "" {
		t.Error("GetPlatformOS() returned empty string")
	}
}

func TestMCPServiceNilManagerSafety(t *testing.T) {
	s := NewMCPService(&App{})
	s.UpdateEditorContext("tab1", "SELECT 1")
	s.UpdateEditorTabSQL("tab1", "SELECT 2")
	s.UpdateQueryResult("tab1", []string{"A"}, 1, false, [][]any{{1}}, "qid-1")
	s.ClearQueryResult("tab1")
	s.RemoveEditorTab("tab1")
	s.UpdateOpenFormState(mcp.OpenFormState{Form: "create-stage"})
	s.ClearOpenFormState()
}

func TestGitServiceWorkdirOverrideBlanksRepoFields(t *testing.T) {
	isolateConfig(t)
	if err := config.Update(func(cfg *config.AppConfig) error {
		cfg.Git.ExportDir = "/global/dir"
		cfg.Git.RemoteURL = "https://github.com/org/repo.git"
		cfg.Git.Branch = "main"
		cfg.Git.AuthorName = "Alice"
		return nil
	}); err != nil {
		t.Fatalf("config.Update: %v", err)
	}

	a := NewApp("", "")
	a.workdirOverridden = true
	a.setExportDir("/override/dir")

	got, err := a.gitSvc.GetGitConfigForWindow(MainWindowID)
	if err != nil {
		t.Fatalf("GetGitConfigForWindow: %v", err)
	}
	if got.ExportDir != "/override/dir" {
		t.Errorf("ExportDir = %q, want /override/dir", got.ExportDir)
	}
	if got.RemoteURL != "" || got.Branch != "" {
		t.Errorf("override window should blank RemoteURL/Branch, got (%q, %q)", got.RemoteURL, got.Branch)
	}
	if got.AuthorName != "Alice" {
		t.Errorf("AuthorName = %q, want Alice (shared field preserved)", got.AuthorName)
	}
}

func TestConnectionServiceDisconnectedDefaults(t *testing.T) {
	a := NewApp("", "")
	s := a.connectionSvc

	if s.IsConnected() {
		t.Error("IsConnected() = true on disconnected app, want false")
	}
	if err := s.Disconnect(); err != nil {
		t.Errorf("Disconnect() when already disconnected: %v", err)
	}
	s.CancelConnect()
	s.CloseTabSession("missing-tab")
	s.SubmitMFACode("unknown-req", "123456")

	if _, err := s.GetSessionContext("tab1"); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("GetSessionContext err = %v, want ErrNotConnected", err)
	}
	if _, err := s.ListRoles(); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ListRoles err = %v, want ErrNotConnected", err)
	}
	if sid, err := s.GetTabSessionID("tab1"); err != nil || sid != "" {
		t.Errorf("GetTabSessionID(missing) = (%q, %v), want (\"\", nil)", sid, err)
	}
}

func TestQueryServiceLogToggleAndDisconnectedGuards(t *testing.T) {
	a := NewApp("", "")
	s := a.querySvc

	if s.IsQueryLogEnabled() {
		t.Error("query log should start disabled")
	}
	var menuChecked bool
	a.setQueryLogMenuCheck = func(v bool) { menuChecked = v }

	s.SetQueryLogEnabled(true)
	if !s.IsQueryLogEnabled() || !menuChecked {
		t.Errorf("SetQueryLogEnabled(true): enabled=%v menuChecked=%v, want both true", s.IsQueryLogEnabled(), menuChecked)
	}
	if entries := s.GetQueryLogEntries(); len(entries) != 0 {
		t.Errorf("GetQueryLogEntries() = %d entries, want 0", len(entries))
	}
	s.ClearQueryLog()
	s.CancelQuery("missing-tab")

	if _, err := s.ExecuteQuery("SELECT 1"); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ExecuteQuery err = %v, want ErrNotConnected", err)
	}
	if _, err := s.GetQueryHistory("all", "", "", "", "", "", 10, false, queryhistory.QueryHistoryFilters{}); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("GetQueryHistory err = %v, want ErrNotConnected", err)
	}
}

func TestSnowparkServiceDisconnectedAndStateless(t *testing.T) {
	a := NewApp("", "")
	s := a.snowparkSvc

	_ = s.IsAppleSilicon()
	s.StopStreamlitPreview() // nil backend safe

	if _, err := s.ExecuteNotebook("DB", "SCH", "NB", nil); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ExecuteNotebook err = %v, want ErrNotConnected", err)
	}
	if _, err := s.FetchNotebookContent("DB", "SCH", "NB"); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("FetchNotebookContent err = %v, want ErrNotConnected", err)
	}
}

func TestMigrationServiceDisconnectedAndScriptGen(t *testing.T) {
	a := NewApp("", "")
	s := a.migrationSvc

	if _, err := s.AnalyzeMigration(nil, "DB"); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("AnalyzeMigration err = %v, want ErrNotConnected", err)
	}
	script := s.GenerateMigrationScript(nil, "DB", migration.StrategyInPlace)
	if script == "" {
		t.Error("GenerateMigrationScript returned empty string")
	}
}

func TestERDesignerServicePureAndNilManagerSafety(t *testing.T) {
	a := NewApp("", "")
	s := a.erDesignerSvc

	s.UpdateERDesignerState("DB", []mcp.ERDesignerTableOut{})
	s.ClearERDesignerState()

	if _, err := s.GetERDiagramData("DB"); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("GetERDiagramData err = %v, want ErrNotConnected", err)
	}
	paths := s.FindJoinPaths(
		[]erdesigner.TableRef{
			{Schema: "PUBLIC", Name: "ORDERS"},
			{Schema: "PUBLIC", Name: "CUSTOMERS"},
		},
		[]snowflake.ERForeignKey{
			{
				FromSchema: "PUBLIC", FromTable: "ORDERS", FromCol: "CUSTOMER_ID",
				ToSchema: "PUBLIC", ToTable: "CUSTOMERS", ToCol: "ID",
			},
		},
	)
	if len(paths) != 1 {
		t.Fatalf("FindJoinPaths returned %d paths, want 1", len(paths))
	}
	state := s.BuildJoinState(paths[0], []erdesigner.TableRef{
		{Schema: "PUBLIC", Name: "ORDERS"},
		{Schema: "PUBLIC", Name: "CUSTOMERS"},
	}, "DB")
	if sql := s.BuildJoinSQL(state); sql == "" {
		t.Error("BuildJoinSQL returned empty string")
	}
}

func TestObjectsServiceCommitFiltersAndDisconnectedGuards(t *testing.T) {
	a := NewApp("", "")
	s := a.objectsSvc

	if got := s.GetGitCommitFilter("DB", "SCH", "REPO"); got != "" {
		t.Errorf("initial GetGitCommitFilter = %q, want empty", got)
	}
	s.SetGitCommitFilter("DB", "SCH", "REPO", "abc123")
	if got := s.GetGitCommitFilter("DB", "SCH", "REPO"); got != "abc123" {
		t.Errorf("GetGitCommitFilter = %q, want abc123", got)
	}
	s.SetGitCommitFilter("DB", "SCH", "REPO", "")
	if got := s.GetGitCommitFilter("DB", "SCH", "REPO"); got != "" {
		t.Errorf("cleared GetGitCommitFilter = %q, want empty", got)
	}

	if fns, err := s.GetFunctionSuggestions("SUM"); err != nil || fns != nil {
		t.Errorf("GetFunctionSuggestions(nil fnStore) = (%v, %v), want (nil, nil)", fns, err)
	}
	if _, err := s.ListDatabases(); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ListDatabases err = %v, want ErrNotConnected", err)
	}
	if err := s.AlterTable("DB", "SCH", "T", "SET COMMENT = 'x'"); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("AlterTable err = %v, want ErrNotConnected", err)
	}
}

func TestDDLServicePureHelpersAndCancelSafety(t *testing.T) {
	a := NewApp("", "")
	s := a.ddlSvc

	// Safe no-op when no export is active.
	s.CancelExport()

	if got := s.QuoteSqlText("it's"); got != "'it''s'" {
		t.Errorf("QuoteSqlText = %q, want 'it''s'", got)
	}
	if !s.NeedsQuotes("my table") {
		t.Error("NeedsQuotes(\"my table\") = false, want true")
	}
	if _, err := s.ListExportableDatabases(); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ListExportableDatabases err = %v, want ErrNotConnected", err)
	}
}

func TestAccountServiceDisconnectedAndKeyTools(t *testing.T) {
	a := NewApp("", "")
	s := a.accountSvc

	_ = s.CheckAvailableKeyTools()
	if _, err := s.ListUsers(); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ListUsers err = %v, want ErrNotConnected", err)
	}
	if _, err := s.ListShares(); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ListShares err = %v, want ErrNotConnected", err)
	}
	if _, err := s.ListBackupPolicies(); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ListBackupPolicies err = %v, want ErrNotConnected", err)
	}
	if _, err := s.ListIntegrations("STORAGE"); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ListIntegrations err = %v, want ErrNotConnected", err)
	}
}

func TestPolicyServicePureHelpersAndDisconnectedGuards(t *testing.T) {
	a := NewApp("", "")
	s := a.policySvc

	if len(s.AuthenticationPolicyListParams()) == 0 {
		t.Error("AuthenticationPolicyListParams returned empty slice")
	}
	if got := s.FormatAuthPolicyList([]string{"PASSWORD", "OAUTH"}); got != "('PASSWORD', 'OAUTH')" {
		t.Errorf("FormatAuthPolicyList = %q, want ('PASSWORD', 'OAUTH')", got)
	}
	if _, err := s.ListAccountTags(); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ListAccountTags err = %v, want ErrNotConnected", err)
	}
	if err := s.AlterMaskingPolicy("DB", "SCH", "MP", "SET COMMENT = 'x'"); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("AlterMaskingPolicy err = %v, want ErrNotConnected", err)
	}
}

func TestContainerServiceDisconnectedGuards(t *testing.T) {
	a := NewApp("", "")
	s := a.containerSvc

	if _, err := s.ListComputePoolsDetailed(); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ListComputePoolsDetailed err = %v, want ErrNotConnected", err)
	}
	if _, err := s.ListServicesInAccount(); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ListServicesInAccount err = %v, want ErrNotConnected", err)
	}
	if _, err := s.ListSnapshots(); !errors.Is(err, apperrors.ErrNotConnected) {
		t.Errorf("ListSnapshots err = %v, want ErrNotConnected", err)
	}
}
