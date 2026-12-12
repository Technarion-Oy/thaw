// SPDX-License-Identifier: GPL-3.0-or-later

package e2e_test

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// releaseWorkflowFiles are the CI workflows that build distributable or signed
// binaries. Each must exist and must never inject EXTRA_TAGS, DEV=true, or the
// Wails v3 `mcp` app-control build tag.
var releaseWorkflowFiles = []string{
	".github/workflows/build.yml",
	".github/workflows/manual-release.yml",
}

// allowedWailsMCPWorkflows is the sole allowlist of GitHub Actions workflows
// permitted to compile with Wails v3's `mcp` app-control tag. Every other
// workflow file under .github/workflows/ (including any future release/signing
// workflow) is checked and rejected if it enables `mcp`.
var allowedWailsMCPWorkflows = map[string]bool{
	"e2e-smoke.yml": true,
}

// platformTaskfiles are the OS build definitions invoked by release workflows.
var platformTaskfiles = []string{
	"build/darwin/Taskfile.yml",
	"build/linux/Taskfile.yml",
	"build/windows/Taskfile.yml",
}

// forbiddenMCPTagPattern matches attempts to enable Wails v3's `mcp` build tag
// or configure its runtime env vars in workflows / platform Taskfiles.
var forbiddenMCPTagPattern = regexp.MustCompile(
	`(?i)(` +
		`-tags(?:=|\s+)[^\n]*\bmcp\b` +
		`|EXTRA_TAGS\s*[:=][^\n]*\bmcp\b` +
		`|\bWAILS_MCP_[A-Z0-9_]+` +
		`)`,
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd: %v", err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate go.mod above %s", wd)
		}
		dir = parent
	}
}

func stripYAMLComments(src string) string {
	lines := strings.Split(src, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = line[:idx]
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// TestReleaseWorkflowsNeverEnableWailsMCPTag enforces the security invariant
// from issue #1053:
//   - No GitHub Actions workflow outside allowedWailsMCPWorkflows may enable
//     Wails v3's `mcp` app-control build tag or WAILS_MCP_* env vars (covers
//     both current release/signing workflows and any workflow added later).
//   - The known release/signing workflows must exist and must not pass
//     EXTRA_TAGS or DEV=true (ensuring they stay on `-tags production`).
//   - Every platform Taskfile's non-dev build must carry `-tags production`,
//     pairing with internal/app/wails_e2e_guard.go to refuse `production,mcp`
//     at compile time.
func TestReleaseWorkflowsNeverEnableWailsMCPTag(t *testing.T) {
	root := repoRoot(t)

	// 1. Scan every workflow under .github/workflows/ so a newly added release
	// or signing workflow cannot slip past a hardcoded list.
	wfDir := filepath.Join(root, ".github", "workflows")
	entries, err := os.ReadDir(wfDir)
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", wfDir, err)
	}
	scanned := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || (!strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml")) {
			continue
		}
		scanned++
		if allowedWailsMCPWorkflows[name] {
			continue
		}
		data, err := os.ReadFile(filepath.Join(wfDir, name))
		if err != nil {
			t.Fatalf("reading .github/workflows/%s: %v", name, err)
		}
		cleaned := stripYAMLComments(string(data))
		if match := forbiddenMCPTagPattern.FindString(cleaned); match != "" {
			t.Errorf(".github/workflows/%s must never enable the Wails `mcp` build tag or WAILS_MCP_* env vars (matched %q)", name, match)
		}
	}
	if scanned == 0 {
		t.Fatalf("expected to scan GitHub workflow files in %s, found none", wfDir)
	}

	// 2. Stricter invariants on the release/signing workflows themselves.
	for _, rel := range releaseWorkflowFiles {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("reading %s: %v", rel, err)
		}
		cleaned := stripYAMLComments(string(data))
		if strings.Contains(cleaned, "EXTRA_TAGS") {
			t.Errorf("%s references EXTRA_TAGS — release workflows must not inject arbitrary build tags", rel)
		}
		if strings.Contains(cleaned, "DEV=true") {
			t.Errorf("%s references DEV=true — release workflows must use production builds", rel)
		}
	}

	// 3. Every platform Taskfile must compile non-dev builds with `-tags production`
	// and never hardcode `mcp`.
	for _, rel := range platformTaskfiles {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("reading %s: %v", rel, err)
		}
		cleaned := stripYAMLComments(string(data))
		if match := forbiddenMCPTagPattern.FindString(cleaned); match != "" {
			t.Errorf("%s must not hardcode the Wails `mcp` build tag (matched %q)", rel, match)
		}
		if !strings.Contains(cleaned, "-tags production") {
			t.Errorf("%s must compile non-dev builds with `-tags production` so internal/app/wails_e2e_guard.go blocks `mcp` at compile time", rel)
		}
	}
}

// TestProductionAndMCPTagsFailToCompile proves that combining the `production`
// and `mcp` build tags fails at compile time via internal/app/wails_e2e_guard.go.
func TestProductionAndMCPTagsFailToCompile(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go binary not found on PATH")
	}
	root := repoRoot(t)
	cmd := exec.Command("go", "build", "-tags", "production,mcp", "./internal/app")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected `go build -tags production,mcp ./internal/app` to fail at compile time, but it succeeded")
	}
	if !strings.Contains(string(out), "productionBuildsMustNotEnableWailsAppControlDriver") {
		t.Errorf("expected compile failure from wails_e2e_guard.go, got unexpected error:\n%s", string(out))
	}
}

// TestE2ENoOverlapWithSnowflakeMCP verifies that the Wails v3 E2E harness under
// e2e/ is strictly decoupled from Thaw's own Snowflake MCP server under
// internal/mcp/ (zero shared imports or build tags).
func TestE2ENoOverlapWithSnowflakeMCP(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()

	// 1. No file in e2e/ may import thaw/internal/mcp.
	e2eEntries, err := os.ReadDir(filepath.Join(root, "e2e"))
	if err != nil {
		t.Fatalf("ReadDir(e2e): %v", err)
	}
	for _, entry := range e2eEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		path := filepath.Join(root, "e2e", entry.Name())
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("ParseFile(%s): %v", path, err)
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			if p == "thaw/internal/mcp" || strings.HasPrefix(p, "thaw/internal/mcp/") {
				t.Errorf("e2e/%s imports Snowflake MCP package %q — keep Wails E2E completely separate from internal/mcp", entry.Name(), p)
			}
		}
	}

	// 2. No file in internal/mcp/ may use Wails's `mcp` or `wails_e2e` build tag
	// or reference WAILS_MCP_* env vars.
	mcpEntries, err := os.ReadDir(filepath.Join(root, "internal", "mcp"))
	if err != nil {
		t.Fatalf("ReadDir(internal/mcp): %v", err)
	}
	buildTagRe := regexp.MustCompile(`(?m)^//go:build\s+.*\b(mcp|wails_e2e)\b`)
	for _, entry := range mcpEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		path := filepath.Join(root, "internal", "mcp", entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", path, err)
		}
		text := string(data)
		if buildTagRe.MatchString(text) {
			t.Errorf("internal/mcp/%s carries a Wails E2E/app-control build tag — internal/mcp must stay unrelated to Wails's mcp tag", entry.Name())
		}
		if strings.Contains(text, "WAILS_MCP_") {
			t.Errorf("internal/mcp/%s references WAILS_MCP_* — keep Snowflake MCP separate from Wails app-control driver", entry.Name())
		}
	}
}

// TestReleaseSemanticReleaseConfigAndVersionScript guards the semantic-release
// pipeline against regressions like semantic-release#4351 (where default
// plugins silently overrode ./release/release.config.js and skipped release
// commits, CHANGELOG updates, and scripts/update-version.js):
//   - manual-release.yml runs scripts/verify-semantic-release-config.mjs before
//     semantic-release and asserts the release commit + updated build/config.yml.
//   - release/release.config.js keeps the required plugins and non-deprecated
//     @semantic-release/github options.
//   - build/config.yml, build/darwin/Info.plist, and build/darwin/Info.dev.plist
//     agree on the same X.Y.Z version.
//   - scripts/update-version.js successfully updates a temp copy of all three
//     versioned files without clobbering build/config.yml's top-level schema version.
func TestReleaseSemanticReleaseConfigAndVersionScript(t *testing.T) {
	root := repoRoot(t)

	// 1. manual-release.yml must pre-flight verify config resolution and
	// post-verify the release commit + version file before running builds.
	manualData, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "manual-release.yml"))
	if err != nil {
		t.Fatalf("reading manual-release.yml: %v", err)
	}
	manualWF := stripYAMLComments(string(manualData))
	for _, want := range []string{
		"node scripts/verify-semantic-release-config.mjs",
		"semantic-release --extends ./release/release.config.js",
		"chore(release): ${NEW_VERSION} ",
		"git show \"${NEW_TAG}:build/config.yml\"",
	} {
		if !strings.Contains(manualWF, want) {
			t.Errorf(".github/workflows/manual-release.yml missing release guard %q", want)
		}
	}

	// 2. release/release.config.js must configure the expected plugins and
	// avoid deprecated @semantic-release/github boolean options.
	cfgData, err := os.ReadFile(filepath.Join(root, "release", "release.config.js"))
	if err != nil {
		t.Fatalf("reading release/release.config.js: %v", err)
	}
	cfgText := string(cfgData)
	for _, want := range []string{
		`"@semantic-release/commit-analyzer"`,
		`"@semantic-release/release-notes-generator"`,
		`"@semantic-release/changelog"`,
		`"@semantic-release/exec"`,
		`"@semantic-release/git"`,
		`"@semantic-release/github"`,
		`scripts/update-version.js`,
		`successCommentCondition: false`,
		`failCommentCondition: false`,
	} {
		if !strings.Contains(cfgText, want) {
			t.Errorf("release/release.config.js missing %q", want)
		}
	}
	for _, deprecated := range []string{
		`successComment: false`,
		`failComment: false`,
		`failTitle: false`,
	} {
		if strings.Contains(cfgText, deprecated) {
			t.Errorf("release/release.config.js must not use deprecated option %q", deprecated)
		}
	}

	// 3. Versioned build files must all carry the same X.Y.Z version.
	configVersionRe := regexp.MustCompile(`(?m)^[ \t]+version:\s*["'](\d+\.\d+\.\d+)["']$`)
	bundleVersionRe := regexp.MustCompile(`<key>CFBundleVersion</key>\s*<string>(\d+\.\d+\.\d+)</string>`)
	shortVersionRe := regexp.MustCompile(`<key>CFBundleShortVersionString</key>\s*<string>(\d+\.\d+\.\d+)</string>`)

	extractVersion := func(rel string, re *regexp.Regexp) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("reading %s: %v", rel, err)
		}
		m := re.FindSubmatch(raw)
		if len(m) < 2 {
			t.Fatalf("%s did not match expected version pattern %s", rel, re.String())
		}
		return string(m[1])
	}

	cfgVer := extractVersion("build/config.yml", configVersionRe)
	for _, plist := range []string{"build/darwin/Info.plist", "build/darwin/Info.dev.plist"} {
		if got := extractVersion(plist, bundleVersionRe); got != cfgVer {
			t.Errorf("%s CFBundleVersion = %q, want %q (matching build/config.yml)", plist, got, cfgVer)
		}
		if got := extractVersion(plist, shortVersionRe); got != cfgVer {
			t.Errorf("%s CFBundleShortVersionString = %q, want %q (matching build/config.yml)", plist, got, cfgVer)
		}
	}

	// 4. Smoke-test scripts/update-version.js against an isolated temp copy.
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node binary not found on PATH; skipping scripts/update-version.js smoke test")
	}

	tmpDir := t.TempDir()
	copyIntoTmp := func(rel string) {
		t.Helper()
		src := filepath.Join(root, rel)
		dst := filepath.Join(tmpDir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			t.Fatalf("MkdirAll(%s): %v", dst, err)
		}
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", src, err)
		}
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			t.Fatalf("WriteFile(%s): %v", dst, err)
		}
	}
	copyIntoTmp("package.json")
	copyIntoTmp("scripts/update-version.js")
	copyIntoTmp("build/config.yml")
	copyIntoTmp("build/darwin/Info.plist")
	copyIntoTmp("build/darwin/Info.dev.plist")

	cmd := exec.Command(nodeBin, filepath.Join(tmpDir, "scripts", "update-version.js"), "9.8.7")
	cmd.Dir = tmpDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("scripts/update-version.js failed: %v\n%s", err, string(out))
	}

	updatedConfig, err := os.ReadFile(filepath.Join(tmpDir, "build", "config.yml"))
	if err != nil {
		t.Fatalf("reading updated build/config.yml: %v", err)
	}
	if !strings.Contains(string(updatedConfig), "version: '3'") {
		t.Errorf("scripts/update-version.js altered top-level Wails schema version in build/config.yml")
	}
	if m := configVersionRe.FindSubmatch(updatedConfig); len(m) < 2 || string(m[1]) != "9.8.7" {
		t.Errorf("updated build/config.yml info.version = %q, want 9.8.7", m)
	}

	for _, plist := range []string{"build/darwin/Info.plist", "build/darwin/Info.dev.plist"} {
		raw, err := os.ReadFile(filepath.Join(tmpDir, plist))
		if err != nil {
			t.Fatalf("reading updated %s: %v", plist, err)
		}
		if m := bundleVersionRe.FindSubmatch(raw); len(m) < 2 || string(m[1]) != "9.8.7" {
			t.Errorf("updated %s CFBundleVersion = %q, want 9.8.7", plist, m)
		}
		if m := shortVersionRe.FindSubmatch(raw); len(m) < 2 || string(m[1]) != "9.8.7" {
			t.Errorf("updated %s CFBundleShortVersionString = %q, want 9.8.7", plist, m)
		}
	}
}
