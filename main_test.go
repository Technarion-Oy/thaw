// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestThirdPartyNoticesUpToDate guards against THIRD_PARTY_NOTICES.md drifting
// out of sync with the actual dependency tree (go.mod / frontend/package.json).
// The file is embedded via //go:embed and presented to users as an authoritative
// license list, so a stale copy is a legal-accuracy risk that is otherwise easy
// to introduce silently — bump a dependency, forget to re-run the generator.
//
// It re-runs scripts/gen_third_party_notices.go into a temp file and diffs it
// against the committed copy. The generator needs `go`, `npm`, and an installed
// frontend/node_modules; when any is unavailable, the test skips rather than
// failing, so CI environments without a full toolchain stay green. Once those
// prerequisites are present, any generator failure (such as a missing go.sum
// entry for another target OS) fails the test instead of silently skipping.
//
// The comparison is host-agnostic: the generator collects Go modules once per
// shipped platform and merges them (see goPlatforms in the generator), so it
// emits the same bytes on macOS, Windows, and Linux. Regenerating locally on any
// of them keeps this test green here and in CI.
//
// CI wiring: this runs in build-check.yml's Wails-build job (after the build,
// which provides go + npm + frontend/node_modules + frontend/dist), not in
// unit-tests.yml's pure-Go container, which lacks npm and would only skip.
//
// Regenerate with: scripts/regen_third_party_notices.sh
func TestThirdPartyNoticesUpToDate(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping generator run in -short mode")
	}
	for _, bin := range []string{"go", "npm"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not found on PATH; skipping freshness check", bin)
		}
	}
	if _, err := os.Stat(filepath.Join("frontend", "node_modules")); err != nil {
		t.Skip("frontend/node_modules not installed; skipping freshness check")
	}

	committed, err := os.ReadFile("THIRD_PARTY_NOTICES.md")
	if err != nil {
		t.Fatalf("reading committed notices: %v", err)
	}

	tmp := filepath.Join(t.TempDir(), "THIRD_PARTY_NOTICES.md")
	cmd := exec.Command("go", "run", "scripts/gen_third_party_notices.go", "-o", tmp)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("notices generator failed: %v\n%s", err, out)
	}

	regenerated, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatalf("reading regenerated notices: %v", err)
	}

	if string(committed) != string(regenerated) {
		t.Errorf("THIRD_PARTY_NOTICES.md is out of date with the dependency tree.\n" +
			"Regenerate it with: go run scripts/gen_third_party_notices.go")
	}
}
