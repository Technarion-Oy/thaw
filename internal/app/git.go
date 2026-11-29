// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"path/filepath"
	"sync"

	"thaw/internal/config"
	"thaw/internal/gitrepo"
)

// GitService exposes local Git repository operations, git/export configuration,
// recent directories, and OAuth authentication as a Wails-bound service.
type GitService struct {
	app *App

	// oauthCancel cancels the in-flight GitHub OAuth loopback flow (frees port 3456
	// and its goroutine when the user dismisses the auth dialog). Guarded by oauthMu.
	oauthMu     sync.Mutex
	oauthCancel context.CancelFunc
}

// NewGitService creates a GitService backed by app.
func NewGitService(app *App) *GitService {
	return &GitService{app: app}
}

func (s *GitService) windowOverrideState(windowID string) (dir string, overridden bool) {
	windowID = normalizeWindowID(windowID)
	if s.app.windowMgr != nil {
		if d, ov, ok := s.app.windowMgr.workdirFor(windowID); ok {
			dir = d
			overridden = ov
		}
	}
	if windowID == MainWindowID && s.app.workdirOverridden {
		overridden = true
		if dir == "" {
			s.app.exportDirMu.RLock()
			dir = s.app.cachedExportDir
			s.app.exportDirMu.RUnlock()
		}
	}
	return dir, overridden
}

// GetGitConfig returns the persisted git / export settings for the currently
// focused window. Multi-window callers should prefer GetGitConfigForWindow.
func (s *GitService) GetGitConfig() (config.GitConfig, error) {
	return s.GetGitConfigForWindow(s.app.activeWindowID())
}

// GetGitConfigForWindow returns the persisted git / export settings scoped to
// windowID.
//
// In an "Open Folder in New Window" window (or a --workdir override main
// window), the per-repository fields are corrected so the window operates on
// its own folder, not the shared config's project: ExportDir is that window's
// folder, and RemoteURL/Branch are blanked so git operations fall back to the
// live status of the actual repo at that folder. Author/export prefs/RecentDirs
// are genuinely shared and pass through unchanged.
func (s *GitService) GetGitConfigForWindow(windowID string) (config.GitConfig, error) {
	cfg, err := config.Load()
	if err != nil {
		return config.GitConfig{}, err
	}
	if dir, overridden := s.windowOverrideState(windowID); overridden {
		cfg.Git.ExportDir = dir
		cfg.Git.RemoteURL = ""
		cfg.Git.Branch = ""
	}
	return cfg.Git, nil
}

// SaveGitConfig persists the per-repo/instance git fields for the active window.
// Multi-window callers should prefer SaveGitConfigForWindow.
func (s *GitService) SaveGitConfig(gitCfg config.GitConfig) error {
	return s.SaveGitConfigForWindow(s.app.activeWindowID(), gitCfg)
}

// SaveGitConfigForWindow persists only the per-repo/instance git fields —
// ExportDir, RemoteURL, Branch — for windowID. The genuinely-shared fields
// (AuthorName, AuthorEmail, ExportPathTemplate, ExportOverloadNaming,
// RecentDirs) are each owned by a dedicated atomic method and preserved from
// disk here so a whole-struct call can never revert another window's edit.
func (s *GitService) SaveGitConfigForWindow(windowID string, gitCfg config.GitConfig) error {
	windowID = normalizeWindowID(windowID)
	if _, overridden := s.windowOverrideState(windowID); overridden {
		// An override / secondary folder window owns none of the persisted
		// per-repo fields: track the folder in memory and retitle the window.
		s.app.setWindowExportDir(windowID, gitCfg.ExportDir)
		if gitCfg.ExportDir != "" && s.app.windowMgr != nil {
			s.app.windowMgr.setTitle(windowID, "Thaw — "+filepath.Base(gitCfg.ExportDir))
		}
		return nil
	}
	return config.Update(func(cfg *config.AppConfig) error {
		cfg.Git.ExportDir = gitCfg.ExportDir
		cfg.Git.RemoteURL = gitCfg.RemoteURL
		cfg.Git.Branch = gitCfg.Branch
		s.app.setWindowExportDir(windowID, gitCfg.ExportDir)
		return nil
	})
}

// SaveGitAuthor persists the shared commit-author identity with an atomic,
// field-scoped write, so it can't be clobbered by a stale whole-struct snapshot
// from another window (and works identically in override windows).
func (s *GitService) SaveGitAuthor(name, email string) error {
	return config.Update(func(cfg *config.AppConfig) error {
		cfg.Git.AuthorName = name
		cfg.Git.AuthorEmail = email
		return nil
	})
}

// SaveGitExportPathTemplate persists the shared export-path template (atomic,
// field-scoped — see SaveGitAuthor).
func (s *GitService) SaveGitExportPathTemplate(tmpl string) error {
	return config.Update(func(cfg *config.AppConfig) error {
		cfg.Git.ExportPathTemplate = tmpl
		return nil
	})
}

// SaveGitExportOverloadNaming persists the shared overloaded-function file
// naming strategy — a ddl.OverloadNaming value; an unknown or empty string
// falls back to the default at export time (atomic, field-scoped — see
// SaveGitAuthor).
func (s *GitService) SaveGitExportOverloadNaming(naming string) error {
	return config.Update(func(cfg *config.AppConfig) error {
		cfg.Git.ExportOverloadNaming = naming
		return nil
	})
}

// AddRecentDir prepends dir to the shared recent-folders list (newest first,
// deduped, capped) with an atomic read-modify-write, so a concurrent update from
// another window in this process isn't lost to a stale snapshot. Returns the list.
func (s *GitService) AddRecentDir(dir string) ([]string, error) {
	var out []string
	err := config.Update(func(cfg *config.AppConfig) error {
		cfg.Git.RecentDirs = unionRecentDirs([]string{dir}, cfg.Git.RecentDirs)
		out = cfg.Git.RecentDirs
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ClearRecentDirs empties the shared recent-folders list.
func (s *GitService) ClearRecentDirs() error {
	return config.Update(func(cfg *config.AppConfig) error {
		cfg.Git.RecentDirs = nil
		return nil
	})
}

// unionRecentDirs concatenates primary then extra, dropping empties and
// duplicates (first occurrence wins) and capping the result. primary carries the
// caller's newest entry at the front; extra backfills anything only on disk so a
// concurrent write from another window isn't silently dropped.
func unionRecentDirs(primary, extra []string) []string {
	const maxRecent = 8
	seen := make(map[string]bool, len(primary)+len(extra))
	out := make([]string, 0, maxRecent)
	for _, list := range [][]string{primary, extra} {
		for _, d := range list {
			if d == "" || seen[d] {
				continue
			}
			seen[d] = true
			if out = append(out, d); len(out) == maxRecent {
				return out
			}
		}
	}
	return out
}

// GitStatus returns the git status for the given directory.
// Safe to call on any directory — non-repos return IsRepo=false without error.
func (s *GitService) GitStatus(dir string) (gitrepo.RepoStatus, error) {
	return gitrepo.GetStatus(dir)
}

// GitCommitAndPush stages all changes, commits, and pushes to the remote.
// The Token field is used only in-memory for the push URL and is never persisted.
func (s *GitService) GitCommitAndPush(params gitrepo.PushParams) error {
	return gitrepo.CommitAndPush(s.app.ctx, params)
}

// GitStageFile stages a single file in the working tree (git add <file>).
func (s *GitService) GitStageFile(dir string, file string) error {
	return gitrepo.StageFile(dir, file)
}

// GitUnstageFile removes a file from the index, restoring it to HEAD (git reset HEAD -- <file>).
func (s *GitService) GitUnstageFile(dir string, file string) error {
	return gitrepo.UnstageFile(dir, file)
}

// GitStageAll stages every working-tree change (git add -A), skipping OS junk files.
func (s *GitService) GitStageAll(dir string) error {
	return gitrepo.StageAll(dir)
}

// GitUnstageAll resets the whole index to HEAD, leaving the working tree untouched.
func (s *GitService) GitUnstageAll(dir string) error {
	return gitrepo.UnstageAll(dir)
}

// GitDiscardFile reverts a file to its HEAD state (tracked) or deletes it (untracked). Cannot be undone.
func (s *GitService) GitDiscardFile(dir string, file string) error {
	return gitrepo.DiscardFile(dir, file)
}

// GitPull fetches and merges changes from the remote branch.
// The Token field is used only in-memory for the pull URL and is never persisted.
func (s *GitService) GitPull(params gitrepo.PullParams) error {
	return gitrepo.Pull(s.app.ctx, params)
}

// GitClone clones a remote repository into the given local path.
// The Token field is used only in-memory and is never persisted.
func (s *GitService) GitClone(params gitrepo.CloneParams) error {
	return gitrepo.Clone(s.app.ctx, params)
}

// GitInitWithRemote initializes a git repository at dir (creating it if
// necessary), sets origin to remoteURL, and configures the default branch.
// The repo is left empty — ready for the user's first commit and push.
func (s *GitService) GitInitWithRemote(dir string, remoteURL string, branch string) error {
	return gitrepo.InitWithRemote(dir, remoteURL, branch)
}

// GitListBranches returns all local and remote branches for the repository at dir.
func (s *GitService) GitListBranches(dir string) ([]gitrepo.BranchInfo, error) {
	return gitrepo.ListBranches(dir)
}

// GitCheckoutBranch checks out an existing local branch in the repository at dir.
func (s *GitService) GitCheckoutBranch(dir string, branchName string) error {
	return gitrepo.CheckoutBranch(dir, branchName)
}

// GitCreateBranch creates and checks out a new branch in the repository at dir.
func (s *GitService) GitCreateBranch(dir string, branchName string) error {
	return gitrepo.CreateBranch(dir, branchName)
}

// GitGetHeadFileContent returns filePath's content as stored in the HEAD commit,
// plus whether a HEAD revision exists to diff against (HasHead). Content is empty
// for a genuinely new-but-tracked file (HasHead true) and also when there is no
// HEAD at all (HasHead false) — file outside any repo, or a repo with no commits.
// The frontend suppresses the git gutter when HasHead is false rather than
// flagging every line as newly added. (#530)
func (s *GitService) GitGetHeadFileContent(filePath string) (gitrepo.HeadFileContent, error) {
	return gitrepo.GetHeadFileContent(filePath)
}

// GitLookupCredentials probes OS credential stores (keychain, credential manager,
// ~/.git-credentials, ~/.netrc) for the given remote URL.
// The result never contains the secret — only discovery metadata safe for the UI.
func (s *GitService) GitLookupCredentials(remoteURL string) (gitrepo.CredentialResult, error) {
	return gitrepo.LookupCredentials(remoteURL), nil
}

// GitFetch updates all remote-tracking refs from "origin".
// Pass the OAuth token so private repos are accessible; empty token tries stored credentials.
func (s *GitService) GitFetch(dir string, token string) error {
	return gitrepo.Fetch(s.app.ctx, dir, token)
}

// GitDeleteRemoteBranch deletes a branch on the "origin" remote (git push origin --delete <branch>).
// branch is the short name without the "origin/" prefix.
func (s *GitService) GitDeleteRemoteBranch(dir string, branch string, token string) error {
	return gitrepo.DeleteRemoteBranch(s.app.ctx, dir, branch, token)
}

// GitCheckoutRemoteBranch creates a local branch from a remote-tracking ref and checks it out.
// remoteName must be in "origin/<branch>" form (as returned by GitListBranches).
func (s *GitService) GitCheckoutRemoteBranch(dir string, remoteName string) error {
	return gitrepo.CheckoutRemoteBranch(dir, remoteName)
}

// GitDeleteBranch deletes a local branch. Returns an error if the branch is currently checked out.
func (s *GitService) GitDeleteBranch(dir string, branchName string) error {
	return gitrepo.DeleteBranch(dir, branchName)
}

// GitMergeBranch merges sourceBranch into the current branch in the repository at dir.
func (s *GitService) GitMergeBranch(dir string, sourceBranch string) error {
	return gitrepo.MergeBranch(dir, sourceBranch)
}

// GitResetHard discards all uncommitted changes, resetting the worktree to HEAD.
func (s *GitService) GitResetHard(dir string) error {
	return gitrepo.ResetHard(dir)
}

// GitUpdateRemoteURL sets or replaces the "origin" remote URL for the repository at dir.
func (s *GitService) GitUpdateRemoteURL(dir string, remoteURL string) error {
	return gitrepo.UpdateRemoteURL(dir, remoteURL)
}

// GitPushBranch pushes the given branch to "origin" without staging or committing.
func (s *GitService) GitPushBranch(dir string, branch string, token string) error {
	return gitrepo.PushBranch(s.app.ctx, dir, branch, token)
}

// GitLoginWithOAuth starts the local loopback OAuth flow for the specified provider
// ("github", "gitlab", etc.) and returns the obtained access token.
//
// Rather than opening a browser, it emits the authorization URL via the
// "git:oauth-url" event so the frontend can let the user open it in their chosen
// browser or copy it (useful when the default browser is signed into a different
// account). The loopback callback still completes the flow.
func (s *GitService) GitLoginWithOAuth(provider string) (string, error) {
	// Per-flow cancelable context so GitCancelOAuth (dialog dismiss) can unblock the
	// loopback wait and trigger the deferred server shutdown — otherwise the
	// goroutine + port 3456 leak until app quit. Abort any prior in-flight flow
	// first so reopening the dialog can't double-bind the port.
	s.oauthMu.Lock()
	if s.oauthCancel != nil {
		s.oauthCancel()
	}
	ctx, cancel := context.WithCancel(s.app.ctx)
	s.oauthCancel = cancel
	s.oauthMu.Unlock()
	defer cancel() // free our flow's server/goroutine on return (idempotent)

	targetWin := s.app.activeWindowID()
	return gitrepo.PerformOAuthFlow(ctx, provider, func(authURL string) {
		s.app.emitToWindow(targetWin, "git:oauth-url", authURL)
	})
}

// GitCancelOAuth aborts an in-flight OAuth flow (called when the user closes the
// auth dialog without completing it), freeing the loopback server + port 3456.
func (s *GitService) GitCancelOAuth() {
	s.oauthMu.Lock()
	defer s.oauthMu.Unlock()
	if s.oauthCancel != nil {
		s.oauthCancel()
		s.oauthCancel = nil
	}
}
