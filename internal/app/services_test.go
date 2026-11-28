// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"testing"

	"thaw/internal/config"
	"thaw/internal/mcp"
)

func TestNewAppInitializesDomainServices(t *testing.T) {
	a := NewApp("notices", "license")

	if a.filesystemSvc == nil || a.filesystemSvc.app != a {
		t.Fatalf("filesystemSvc not initialized with back-reference to App")
	}
	if a.gitSvc == nil || a.gitSvc.app != a {
		t.Fatalf("gitSvc not initialized with back-reference to App")
	}
	if a.settingsSvc == nil || a.settingsSvc.app != a {
		t.Fatalf("settingsSvc not initialized with back-reference to App")
	}
	if a.aiSvc == nil {
		t.Fatalf("aiSvc not initialized")
	}
	if a.mcpSvc == nil || a.mcpSvc.app != a {
		t.Fatalf("mcpSvc not initialized with back-reference to App")
	}
	if a.updaterSvc == nil || a.updaterSvc.app != a {
		t.Fatalf("updaterSvc not initialized with back-reference to App")
	}
}

func TestFilesystemServiceGetPlatformOS(t *testing.T) {
	s := NewFilesystemService(&App{})
	if got := s.GetPlatformOS(); got == "" {
		t.Error("GetPlatformOS() returned empty string")
	}
}

func TestSettingsServiceNilAppSafety(t *testing.T) {
	s := NewSettingsService(nil)
	if got := s.GetSessionInitMode(); got != "lazy" {
		t.Errorf("GetSessionInitMode() with nil app = %q, want lazy", got)
	}
	if got := s.GetDefaultSessionConfig(); got.MaxSessions <= 0 {
		t.Errorf("GetDefaultSessionConfig() = %+v, want positive MaxSessions", got)
	}
	if got := s.GetDefaultFileWatchConfig(); len(got.ExcludeGlobs) == 0 {
		t.Errorf("GetDefaultFileWatchConfig() = %+v, want non-empty ExcludeGlobs", got)
	}
}

func TestMCPServiceNilManagerSafety(t *testing.T) {
	for _, s := range []*MCPService{NewMCPService(nil), NewMCPService(&App{})} {
		s.UpdateEditorContext("tab1", "SELECT 1")
		s.UpdateEditorTabSQL("tab1", "SELECT 2")
		s.UpdateQueryResult("tab1", []string{"A"}, 1, false, [][]any{{1}}, "qid-1")
		s.ClearQueryResult("tab1")
		s.RemoveEditorTab("tab1")
		s.UpdateOpenFormState(mcp.OpenFormState{Form: "create-stage"})
		s.ClearOpenFormState()
	}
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

	got, err := a.gitSvc.GetGitConfig()
	if err != nil {
		t.Fatalf("GetGitConfig: %v", err)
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
