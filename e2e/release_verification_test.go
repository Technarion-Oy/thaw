// SPDX-License-Identifier: GPL-3.0-or-later

package e2e_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"thaw/internal/updater"
)

// TestReleaseVerificationWorkflowInvariants enforces the PR 1 security and
// completeness invariants for unified SHA256SUMS + Ed25519 signing across
// build.yml (dry-run only) and manual-release.yml (sole release publisher)
// (issue #463).
func TestReleaseVerificationWorkflowInvariants(t *testing.T) {
	root := repoRoot(t)

	for _, rel := range []string{
		".github/workflows/build.yml",
		".github/workflows/manual-release.yml",
	} {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("reading %s: %v", rel, err)
		}
		wf := stripYAMLComments(string(data))

		for _, want := range []string{
			"release-checksums-darwin-${{ matrix.arch }}",
			"release-checksums-windows-${{ matrix.arch }}",
			"linux-checksums-${{ matrix.arch }}",
			"checksums-darwin-${TARGET_ARCH}.txt",
			"checksums-windows-$arch.txt",
			"release-verification:",
			"pattern: release-checksums-*",
			"pattern: linux-checksums-*",
			"go run scripts/sign_release.go sign",
			"go run scripts/sign_release.go verify",
			"-pub-file \"$RUNNER_TEMP/updater.key.pub\"",
			"openssl pkeyutl -verify -pubin",
			"release-verification/SHA256SUMS",
			"release-verification/SHA256SUMS.sig",
			"release-verification/SHA256SUMS.ed25519",
		} {
			if !strings.Contains(wf, want) {
				t.Errorf("%s missing required release verification step %q", rel, want)
			}
		}

		// Checksums MUST be computed AFTER signing/packaging on macOS and Windows.
		assertOrdered(t, rel, wf, "Package macOS app bundle", "Generate per-arch checksums (macOS)")
		assertOrdered(t, rel, wf, "Rename Windows binaries", "Generate per-arch checksums (Windows)")
		if strings.HasSuffix(rel, "manual-release.yml") {
			assertOrdered(t, rel, wf, "Notarize and staple (macOS)", "Generate per-arch checksums (macOS)")
			assertOrdered(t, rel, wf, "Sign installer (Windows)", "Generate per-arch checksums (Windows)")
		} else {
			assertOrdered(t, rel, wf, "Package installer (Windows)", "Generate per-arch checksums (Windows)")
		}

		// Inspect the release-verification job section in isolation (bounded by
		// the next top-level job key so future jobs added below cannot skew checks).
		jobBlock, ok := extractYAMLJobBlock(wf, "release-verification")
		if !ok {
			t.Fatalf("%s missing top-level release-verification job", rel)
		}

		if strings.Contains(jobBlock, "cancelled()") { //nolint:misspell // GitHub Actions status function uses British spelling
			t.Errorf("%s release-verification job must NOT override status with !cancelled() — it must fail closed unless all 6 build targets succeed", rel) //nolint:misspell // GitHub Actions status function uses British spelling
		}
		if !strings.Contains(jobBlock, "persist-credentials: false") {
			t.Errorf("%s release-verification checkout must set persist-credentials: false", rel)
		}
		if !strings.Contains(jobBlock, "cache: false") {
			t.Errorf("%s release-verification setup-go must set cache: false to avoid Go cache poisoning in the signing job", rel)
		}
		for _, forbidden := range []string{"issues: write", "pull-requests: write", "packages: write", "id-token: write", "write-all"} {
			if strings.Contains(jobBlock, forbidden) {
				t.Errorf("%s release-verification job must not request oversized permission %q", rel, forbidden)
			}
		}

		if strings.HasSuffix(rel, "build.yml") {
			// build.yml must stay dry-run only so it can never race with
			// manual-release.yml on the same GitHub Release or touch production
			// signing secrets.
			for _, forbidden := range []string{
				"tags:",
				"softprops/action-gh-release",
				"contents: write",
				"secrets.UPDATER_SIGNING_KEY",
				"azure/login",
				"azure/trusted-signing-action",
				"crazy-max/ghaction-import-gpg",
				"releases@technarion.com",
			} {
				if strings.Contains(wf, forbidden) {
					t.Errorf("%s must remain dry-run only and must not contain %q", rel, forbidden)
				}
			}
			if !strings.Contains(jobBlock, "-ephemeral") {
				t.Errorf("%s release-verification must use -ephemeral for dry-run builds", rel)
			}
		} else {
			// manual-release.yml is the sole release publisher; its signing job
			// must be gated by the protected `release` environment so
			// UPDATER_SIGNING_KEY is stored as an environment secret (not a
			// repository secret readable by arbitrary branches).
			if !strings.Contains(jobBlock, "environment: release") {
				t.Errorf("%s release-verification job must declare `environment: release`", rel)
			}
			if !strings.Contains(jobBlock, "contents: write") {
				t.Errorf("%s release-verification job must declare explicit contents: write permission", rel)
			}
			if !strings.Contains(jobBlock, "secrets.UPDATER_SIGNING_KEY") {
				t.Errorf("%s release-verification job must reference secrets.UPDATER_SIGNING_KEY", rel)
			}
			// Checksum fragments must outlive the manual approval pause on
			// `environment: release` (never expire after 1 day).
			if strings.Contains(wf, "retention-days: 1\n") {
				t.Errorf("%s must retain checksum fragments longer than 1 day so manual approval on `environment: release` cannot expire them", rel)
			}
			if strings.Count(wf, "retention-days: 14") < 3 {
				t.Errorf("%s expected all 3 checksum fragment upload steps (macOS, Windows, Linux) to set retention-days: 14", rel)
			}
		}
	}
}

// extractYAMLJobBlock returns the lines of a single top-level job under `jobs:`
// (2-space indented key), stopping at the next 2-space indented sibling key or
// 0-space indented top-level key.
func extractYAMLJobBlock(wf, jobName string) (string, bool) {
	lines := strings.Split(wf, "\n")
	header := "  " + jobName + ":"
	start := -1
	for i, line := range lines {
		if strings.TrimRight(line, " \t") == header {
			start = i
			break
		}
	}
	if start < 0 {
		return "", false
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		// Any 0-space top-level key or another 2-space job key ends the job block.
		if !strings.HasPrefix(line, " ") {
			end = i
			break
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") && strings.HasSuffix(trimmed, ":") {
			end = i
			break
		}
	}
	return strings.Join(lines[start:end], "\n"), true
}

// extractYAMLJobNames lists every top-level job key declared under `jobs:`
// (2-space indented keys).
func extractYAMLJobNames(wf string) []string {
	lines := strings.Split(wf, "\n")
	inJobs := false
	var names []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(line, " ") {
			inJobs = strings.TrimRight(line, " \t") == "jobs:"
			continue
		}
		if inJobs && strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") && strings.HasSuffix(trimmed, ":") {
			names = append(names, strings.TrimSuffix(trimmed, ":"))
		}
	}
	return names
}

// productionSigningSecrets enumerates every signing credential used to sign
// shipped release binaries or verification manifests (issue #1077).
var productionSigningSecrets = []string{
	"UPDATER_SIGNING_KEY",
	"AZURE_CLIENT_ID",
	"AZURE_CLIENT_SECRET",
	"AZURE_TENANT_ID",
	"APPLE_CERTIFICATE_BASE64",
	"APPLE_CERTIFICATE_PASSWORD",
	"APPLE_ID",
	"APPLE_APP_SPECIFIC_PASSWORD",
	"APPLE_TEAM_ID",
	"GPG_PRIVATE_KEY",
	"GPG_PASSPHRASE",
}

// secretReferencePattern matches GitHub Actions expressions reading a named
// secret via either dot syntax (`secrets.NAME`) or bracket syntax
// (`secrets['NAME']` / `secrets["NAME"]`).
func secretReferencePattern(name string) *regexp.Regexp {
	q := regexp.QuoteMeta(name)
	return regexp.MustCompile(`(?i)\bsecrets\s*(?:\.\s*` + q + `\b|\[\s*['"]` + q + `['"]\s*\])`)
}

// TestProductionSigningSecretsScopedToProtectedEnvironments enforces issue #1077:
//   - No workflow outside manual-release.yml (including build.yml and any future
//     workflow) may reference any production signing secret.
//   - Temporary .github/workflows/macos-sign-test.yml stays deleted.
//   - Every job in manual-release.yml that signs binaries/checksums (and any job
//     referencing a production signing secret) runs inside the protected
//     `release` environment.
func TestProductionSigningSecretsScopedToProtectedEnvironments(t *testing.T) {
	root := repoRoot(t)
	wfDir := filepath.Join(root, ".github", "workflows")

	// 1. Temporary macos-sign-test.yml must stay deleted.
	if _, err := os.Stat(filepath.Join(wfDir, "macos-sign-test.yml")); !os.IsNotExist(err) {
		t.Errorf(".github/workflows/macos-sign-test.yml must be deleted so no temporary workflow references Apple signing secrets")
	}

	secretPatterns := make(map[string]*regexp.Regexp, len(productionSigningSecrets))
	for _, secret := range productionSigningSecrets {
		secretPatterns[secret] = secretReferencePattern(secret)
	}

	// 2. Scan every workflow under .github/workflows/ so dry-run or newly added
	// workflows can never reference production signing secrets.
	entries, err := os.ReadDir(wfDir)
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", wfDir, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || (!strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml")) {
			continue
		}
		if name == "manual-release.yml" {
			continue
		}
		cleaned := stripYAMLComments(readFileString(t, filepath.Join(wfDir, name)))
		for _, secret := range productionSigningSecrets {
			if secretPatterns[secret].MatchString(cleaned) {
				t.Errorf(".github/workflows/%s must never reference production signing secret %q (only manual-release.yml inside `environment: release` may use it)", name, secret)
			}
		}
	}

	// 3. Every signing job in manual-release.yml (and any job touching a
	// production signing secret) must declare `environment: release`.
	manualWF := stripYAMLComments(readFileString(t, filepath.Join(wfDir, "manual-release.yml")))
	for _, requiredJob := range []string{"release", "build", "checksums", "release-verification"} {
		jobBlock, ok := extractYAMLJobBlock(manualWF, requiredJob)
		if !ok {
			t.Fatalf("manual-release.yml missing expected job %q", requiredJob)
		}
		if !strings.Contains(jobBlock, "environment: release") {
			t.Errorf("manual-release.yml job %q must declare `environment: release`", requiredJob)
		}
	}

	jobNames := extractYAMLJobNames(manualWF)
	if len(jobNames) == 0 {
		t.Fatalf("manual-release.yml: failed to extract any top-level jobs")
	}
	for _, jobName := range jobNames {
		jobBlock, ok := extractYAMLJobBlock(manualWF, jobName)
		if !ok {
			continue
		}
		for _, secret := range productionSigningSecrets {
			if secretPatterns[secret].MatchString(jobBlock) && !strings.Contains(jobBlock, "environment: release") {
				t.Errorf("manual-release.yml job %q references production signing secret %q without declaring `environment: release`", jobName, secret)
			}
		}
	}
}

func assertOrdered(t *testing.T, label, content, first, second string) {
	t.Helper()
	i := strings.Index(content, first)
	j := strings.Index(content, second)
	if i < 0 || j < 0 {
		t.Errorf("%s missing %q or %q", label, first, second)
		return
	}
	if i >= j {
		t.Errorf("%s: %q must appear before %q", label, first, second)
	}
}

type testReleaseFixture struct {
	version      string
	fragmentsDir string
	artifactsDir string
	assetHashes  map[string][]byte
}

func buildReleaseFixture(t *testing.T, version string) testReleaseFixture {
	t.Helper()
	base := t.TempDir()
	fragDir := filepath.Join(base, "fragments")
	artDir := filepath.Join(base, "artifacts")
	if err := os.MkdirAll(fragDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(artDir, 0o755); err != nil {
		t.Fatal(err)
	}

	perFragment := map[string][]string{
		"checksums-darwin-amd64.txt": {
			fmt.Sprintf("thaw-%s-darwin-amd64.zip", version),
		},
		"checksums-darwin-arm64.txt": {
			fmt.Sprintf("thaw-%s-darwin-arm64.zip", version),
		},
		"checksums-windows-amd64.txt": {
			fmt.Sprintf("thaw-%s-windows-amd64-installer.exe", version),
			fmt.Sprintf("thaw-%s-windows-amd64-portable.exe", version),
		},
		"checksums-windows-arm64.txt": {
			fmt.Sprintf("thaw-%s-windows-arm64-installer.exe", version),
			fmt.Sprintf("thaw-%s-windows-arm64-portable.exe", version),
		},
		"checksums-linux-amd64.txt": {
			fmt.Sprintf("thaw-%s-linux-amd64", version),
			fmt.Sprintf("thaw-%s-linux-amd64.AppImage", version),
			fmt.Sprintf("thaw-%s-linux-amd64.deb", version),
			fmt.Sprintf("thaw-%s-linux-amd64.rpm", version),
		},
		"checksums-linux-arm64.txt": {
			fmt.Sprintf("thaw-%s-linux-arm64", version),
			fmt.Sprintf("thaw-%s-linux-arm64.AppImage", version),
			fmt.Sprintf("thaw-%s-linux-arm64.deb", version),
			fmt.Sprintf("thaw-%s-linux-arm64.rpm", version),
		},
	}

	hashes := make(map[string][]byte)
	for fragName, assets := range perFragment {
		var sb strings.Builder
		for _, asset := range assets {
			payload := []byte("thaw-release-fixture:" + asset)
			if err := os.WriteFile(filepath.Join(artDir, asset), payload, 0o644); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(payload)
			hashes[asset] = sum[:]
			fmt.Fprintf(&sb, "%s  %s\n", hex.EncodeToString(sum[:]), asset)
		}
		if err := os.WriteFile(filepath.Join(fragDir, fragName), []byte(sb.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return testReleaseFixture{
		version:      version,
		fragmentsDir: fragDir,
		artifactsDir: artDir,
		assetHashes:  hashes,
	}
}

func runSignReleaseScript(t *testing.T, root string, extraEnv []string, args ...string) (string, error) {
	t.Helper()
	cmdArgs := append([]string{"run", filepath.Join(root, "scripts", "sign_release.go")}, args...)
	cmd := exec.Command("go", cmdArgs...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), extraEnv...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func generateTestEd25519PEM(t *testing.T) (ed25519.PublicKey, []byte, []byte) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	return pub, privPEM, pubPEM
}

// TestSignReleaseEndToEndAndWailsUpdaterCompat exercises scripts/sign_release.go
// with PKCS#8 PEM keys (as generated by `wails3 updater genkey`), expected
// public-key pinning (both PKIX PEM and raw 32-byte base64), `-check-files`,
// `-ephemeral` dry-run mode, and confirms every generated signature matches
// Wails v3 pkg/updater's raw-digest Ed25519 verifier.
func TestSignReleaseEndToEndAndWailsUpdaterCompat(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go binary not found on PATH")
	}
	root := repoRoot(t)
	fix := buildReleaseFixture(t, "1.2.3")
	pub, privPEM, pubPEM := generateTestEd25519PEM(t)

	for _, expPub := range []struct {
		name  string
		value string
	}{
		{"pkix-pem", string(pubPEM)},
		{"raw-base64", base64.StdEncoding.EncodeToString(pub)},
	} {
		t.Run("sign-and-verify-"+expPub.name, func(t *testing.T) {
			outDir := t.TempDir()
			pubOut := filepath.Join(outDir, "derived.pub")

			out, err := runSignReleaseScript(
				t,
				root,
				[]string{
					"UPDATER_SIGNING_KEY=" + string(privPEM),
					"UPDATER_PUBLIC_KEY=" + expPub.value,
				},
				"sign",
				"-version", fix.version,
				"-fragments-dir", fix.fragmentsDir,
				"-out-dir", outDir,
				"-key-env", "UPDATER_SIGNING_KEY",
				"-expected-pub-env", "UPDATER_PUBLIC_KEY",
				"-out-pub", pubOut,
			)
			if err != nil {
				t.Fatalf("sign (%s) failed: %v\n%s", expPub.name, err, out)
			}

			// Verify via -pub-file and via -pub-env.
			if out, err := runSignReleaseScript(
				t, root, nil,
				"verify",
				"-version", fix.version,
				"-dir", outDir,
				"-pub-file", pubOut,
			); err != nil {
				t.Fatalf("verify -pub-file (%s) failed: %v\n%s", expPub.name, err, out)
			}
			if out, err := runSignReleaseScript(
				t, root,
				[]string{"VERIFY_PUB=" + expPub.value},
				"verify",
				"-version", fix.version,
				"-dir", outDir,
				"-pub-env", "VERIFY_PUB",
			); err != nil {
				t.Fatalf("verify -pub-env (%s) failed: %v\n%s", expPub.name, err, out)
			}

			// Verify SHA256SUMS + SHA256SUMS.sig + SHA256SUMS.ed25519 directly
			// with Go stdlib crypto/ed25519 using the exact Wails v3 scheme:
			//   - SHA256SUMS.sig verifies SHA256SUMS bytes
			//   - each SHA256SUMS.ed25519 entry verifies raw 32-byte SHA-256 digest
			sumsBytes, err := os.ReadFile(filepath.Join(outDir, "SHA256SUMS"))
			if err != nil {
				t.Fatal(err)
			}
			sigBytes, err := os.ReadFile(filepath.Join(outDir, "SHA256SUMS.sig"))
			if err != nil {
				t.Fatal(err)
			}
			if !ed25519.Verify(pub, sumsBytes, sigBytes) {
				t.Fatalf("SHA256SUMS.sig did not verify under pinned public key")
			}

			edLines := strings.Split(strings.TrimSpace(readFileString(t, filepath.Join(outDir, "SHA256SUMS.ed25519"))), "\n")
			if len(edLines) != 14 {
				t.Fatalf("expected 14 lines in SHA256SUMS.ed25519, got %d", len(edLines))
			}
			for _, line := range edLines {
				sigB64, name, ok := strings.Cut(line, "  ")
				if !ok {
					t.Fatalf("malformed SHA256SUMS.ed25519 line %q", line)
				}
				sig, err := base64.StdEncoding.DecodeString(sigB64)
				if err != nil {
					t.Fatalf("base64 decode for %s: %v", name, err)
				}
				digest, ok := fix.assetHashes[name]
				if !ok {
					t.Fatalf("unexpected asset %q in SHA256SUMS.ed25519", name)
				}
				if !ed25519.Verify(pub, digest, sig) {
					t.Fatalf("Wails v3 ed25519 digest verification failed for %s", name)
				}
			}
		})
	}

	t.Run("check-files-on-disk", func(t *testing.T) {
		pubPath := filepath.Join(t.TempDir(), "updater.key.pub")
		if err := os.WriteFile(pubPath, pubPEM, 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSignReleaseScript(
			t, root,
			[]string{"UPDATER_SIGNING_KEY=" + string(privPEM)},
			"sign",
			"-version", fix.version,
			"-fragments-dir", fix.fragmentsDir,
			"-out-dir", fix.artifactsDir,
			"-key-env", "UPDATER_SIGNING_KEY",
		)
		if err != nil {
			t.Fatalf("sign into artifacts dir failed: %v\n%s", err, out)
		}
		out, err = runSignReleaseScript(
			t, root, nil,
			"verify",
			"-version", fix.version,
			"-dir", fix.artifactsDir,
			"-pub-file", pubPath,
			"-check-files",
		)
		if err != nil {
			t.Fatalf("verify -check-files failed: %v\n%s", err, out)
		}
	})

	t.Run("ephemeral-dry-run", func(t *testing.T) {
		dryFix := buildReleaseFixture(t, "ci-updater-release-verification")
		outDir := t.TempDir()
		pubOut := filepath.Join(outDir, "ephemeral.pub")
		out, err := runSignReleaseScript(
			t, root, nil,
			"sign",
			"-version", dryFix.version,
			"-fragments-dir", dryFix.fragmentsDir,
			"-out-dir", outDir,
			"-ephemeral",
			"-out-pub", pubOut,
		)
		if err != nil {
			t.Fatalf("ephemeral sign failed: %v\n%s", err, out)
		}
		out, err = runSignReleaseScript(
			t, root, nil,
			"verify",
			"-version", dryFix.version,
			"-dir", outDir,
			"-pub-file", pubOut,
		)
		if err != nil {
			t.Fatalf("ephemeral verify failed: %v\n%s", err, out)
		}
	})
}

// TestSignReleaseTamperResistanceAndFailClosed proves that missing secrets,
// non-PEM keys, mismatched public keys, missing/extra/spoofed matrix fragments,
// and tampered signatures or manifests all fail closed.
func TestSignReleaseTamperResistanceAndFailClosed(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go binary not found on PATH")
	}
	root := repoRoot(t)

	_, privPEM, _ := generateTestEd25519PEM(t)
	otherPub, _, _ := generateTestEd25519PEM(t)
	otherPubB64 := base64.StdEncoding.EncodeToString(otherPub)

	t.Run("empty-signing-key-fails-closed", func(t *testing.T) {
		fix := buildReleaseFixture(t, "1.2.3")
		out, err := runSignReleaseScript(
			t, root,
			[]string{"UPDATER_SIGNING_KEY="},
			"sign",
			"-version", fix.version,
			"-fragments-dir", fix.fragmentsDir,
			"-out-dir", t.TempDir(),
			"-key-env", "UPDATER_SIGNING_KEY",
		)
		if err == nil {
			t.Fatalf("expected failure with empty UPDATER_SIGNING_KEY, got success:\n%s", out)
		}
	})

	t.Run("non-pem-signing-key-fails-closed", func(t *testing.T) {
		fix := buildReleaseFixture(t, "1.2.3")
		out, err := runSignReleaseScript(
			t, root,
			[]string{"UPDATER_SIGNING_KEY=not-a-pem-key"},
			"sign",
			"-version", fix.version,
			"-fragments-dir", fix.fragmentsDir,
			"-out-dir", t.TempDir(),
			"-key-env", "UPDATER_SIGNING_KEY",
		)
		if err == nil {
			t.Fatalf("expected failure with non-PEM UPDATER_SIGNING_KEY, got success:\n%s", out)
		}
	})

	t.Run("mismatched-expected-public-key-fails-closed", func(t *testing.T) {
		fix := buildReleaseFixture(t, "1.2.3")
		out, err := runSignReleaseScript(
			t, root,
			[]string{
				"UPDATER_SIGNING_KEY=" + string(privPEM),
				"UPDATER_PUBLIC_KEY=" + otherPubB64,
			},
			"sign",
			"-version", fix.version,
			"-fragments-dir", fix.fragmentsDir,
			"-out-dir", t.TempDir(),
			"-key-env", "UPDATER_SIGNING_KEY",
			"-expected-pub-env", "UPDATER_PUBLIC_KEY",
		)
		if err == nil {
			t.Fatalf("expected failure with mismatched expected public key, got success:\n%s", out)
		}
	})

	t.Run("missing-fragment-fails-closed", func(t *testing.T) {
		fix := buildReleaseFixture(t, "1.2.3")
		if err := os.Remove(filepath.Join(fix.fragmentsDir, "checksums-darwin-arm64.txt")); err != nil {
			t.Fatal(err)
		}
		out, err := runSignReleaseScript(
			t, root, nil,
			"sign",
			"-version", fix.version,
			"-fragments-dir", fix.fragmentsDir,
			"-out-dir", t.TempDir(),
			"-ephemeral",
		)
		if err == nil {
			t.Fatalf("expected failure when darwin-arm64 fragment is missing, got success:\n%s", out)
		}
	})

	t.Run("cross-target-spoof-fails-closed", func(t *testing.T) {
		fix := buildReleaseFixture(t, "1.2.3")
		linuxPath := filepath.Join(fix.fragmentsDir, "checksums-linux-amd64.txt")
		orig := readFileString(t, linuxPath)
		spoofed := orig + strings.Repeat("0", 64) + "  thaw-1.2.3-darwin-arm64.zip\n"
		if err := os.WriteFile(linuxPath, []byte(spoofed), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSignReleaseScript(
			t, root, nil,
			"sign",
			"-version", fix.version,
			"-fragments-dir", fix.fragmentsDir,
			"-out-dir", t.TempDir(),
			"-ephemeral",
		)
		if err == nil {
			t.Fatalf("expected failure on cross-target spoofed fragment, got success:\n%s", out)
		}
	})

	t.Run("tampered-manifest-and-signatures-rejected", func(t *testing.T) {
		fix := buildReleaseFixture(t, "1.2.3")
		outDir := t.TempDir()
		pubOut := filepath.Join(outDir, "pub.pem")
		if out, err := runSignReleaseScript(
			t, root,
			[]string{"UPDATER_SIGNING_KEY=" + string(privPEM)},
			"sign",
			"-version", fix.version,
			"-fragments-dir", fix.fragmentsDir,
			"-out-dir", outDir,
			"-key-env", "UPDATER_SIGNING_KEY",
			"-out-pub", pubOut,
		); err != nil {
			t.Fatalf("initial sign failed: %v\n%s", err, out)
		}

		// 1. Wrong public key must fail verify.
		if out, err := runSignReleaseScript(
			t, root,
			[]string{"WRONG_PUB=" + otherPubB64},
			"verify", "-version", fix.version, "-dir", outDir, "-pub-env", "WRONG_PUB",
		); err == nil {
			t.Fatalf("expected verify to fail with wrong public key, got success:\n%s", out)
		}

		// 2. Swapping two per-artifact signatures in SHA256SUMS.ed25519 must fail.
		edPath := filepath.Join(outDir, "SHA256SUMS.ed25519")
		origEd := readFileString(t, edPath)
		lines := strings.Split(strings.TrimSpace(origEd), "\n")
		sig0, name0, _ := strings.Cut(lines[0], "  ")
		sig1, name1, _ := strings.Cut(lines[1], "  ")
		lines[0] = sig1 + "  " + name0
		lines[1] = sig0 + "  " + name1
		if err := os.WriteFile(edPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := runSignReleaseScript(
			t, root, nil,
			"verify", "-version", fix.version, "-dir", outDir, "-pub-file", pubOut,
		); err == nil {
			t.Fatalf("expected verify to reject swapped per-artifact Ed25519 signatures, got success:\n%s", out)
		}
		if err := os.WriteFile(edPath, []byte(origEd), 0o644); err != nil {
			t.Fatal(err)
		}

		// 3. Flip 1 byte in SHA256SUMS.sig must fail verify.
		sigPath := filepath.Join(outDir, "SHA256SUMS.sig")
		origSig, err := os.ReadFile(sigPath)
		if err != nil {
			t.Fatal(err)
		}
		badSig := append([]byte(nil), origSig...)
		badSig[0] ^= 0xff
		if err := os.WriteFile(sigPath, badSig, 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := runSignReleaseScript(
			t, root, nil,
			"verify", "-version", fix.version, "-dir", outDir, "-pub-file", pubOut,
		); err == nil {
			t.Fatalf("expected verify to reject tampered SHA256SUMS.sig, got success:\n%s", out)
		}
		if err := os.WriteFile(sigPath, origSig, 0o644); err != nil {
			t.Fatal(err)
		}

		// 4. Tamper 1 byte in SHA256SUMS must fail verify.
		sumsPath := filepath.Join(outDir, "SHA256SUMS")
		origSums := readFileString(t, sumsPath)
		tampered := strings.Replace(origSums, "0", "1", 1)
		if tampered == origSums {
			tampered = strings.Replace(origSums, "1", "0", 1)
		}
		if err := os.WriteFile(sumsPath, []byte(tampered), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := runSignReleaseScript(
			t, root, nil,
			"verify", "-version", fix.version, "-dir", outDir, "-pub-file", pubOut,
		); err == nil {
			t.Fatalf("expected verify to reject tampered SHA256SUMS, got success:\n%s", out)
		}
	})

	t.Run("missing-single-asset-fails-closed", func(t *testing.T) {
		fix := buildReleaseFixture(t, "1.2.3")
		linuxPath := filepath.Join(fix.fragmentsDir, "checksums-linux-arm64.txt")
		lines := strings.Split(strings.TrimSpace(readFileString(t, linuxPath)), "\n")
		if err := os.WriteFile(linuxPath, []byte(strings.Join(lines[:len(lines)-1], "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSignReleaseScript(
			t, root, nil,
			"sign",
			"-version", fix.version,
			"-fragments-dir", fix.fragmentsDir,
			"-out-dir", t.TempDir(),
			"-ephemeral",
		)
		if err == nil {
			t.Fatalf("expected failure when single Linux asset is omitted, got success:\n%s", out)
		}
	})

	t.Run("crlf-fragment-fails-closed", func(t *testing.T) {
		fix := buildReleaseFixture(t, "1.2.3")
		winPath := filepath.Join(fix.fragmentsDir, "checksums-windows-amd64.txt")
		orig := readFileString(t, winPath)
		if err := os.WriteFile(winPath, []byte(strings.ReplaceAll(orig, "\n", "\r\n")), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSignReleaseScript(
			t, root, nil,
			"sign",
			"-version", fix.version,
			"-fragments-dir", fix.fragmentsDir,
			"-out-dir", t.TempDir(),
			"-ephemeral",
		)
		if err == nil {
			t.Fatalf("expected failure on CRLF fragment, got success:\n%s", out)
		}
	})

	t.Run("tampered-artifact-file-rejected-by-check-files", func(t *testing.T) {
		fix := buildReleaseFixture(t, "1.2.3")
		pubOut := filepath.Join(t.TempDir(), "pub.pem")
		if out, err := runSignReleaseScript(
			t, root,
			[]string{"UPDATER_SIGNING_KEY=" + string(privPEM)},
			"sign",
			"-version", fix.version,
			"-fragments-dir", fix.fragmentsDir,
			"-out-dir", fix.artifactsDir,
			"-key-env", "UPDATER_SIGNING_KEY",
			"-out-pub", pubOut,
		); err != nil {
			t.Fatalf("sign failed: %v\n%s", err, out)
		}
		victim := filepath.Join(fix.artifactsDir, "thaw-1.2.3-darwin-arm64.zip")
		if err := os.WriteFile(victim, []byte("corrupted-payload"), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := runSignReleaseScript(
			t, root, nil,
			"verify",
			"-version", fix.version,
			"-dir", fix.artifactsDir,
			"-pub-file", pubOut,
			"-check-files",
		); err == nil {
			t.Fatalf("expected verify -check-files to reject corrupted artifact, got success:\n%s", out)
		}
	})
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

// TestPinnedUpdaterPublicKeyMatchesRepoFile enforces the PR 2 trust-anchor
// invariants for issue #463:
//   - Repo-root updater.key.pub exists and is a valid PKIX PEM Ed25519 public key.
//   - internal/updater.PinnedPublicKeyPEM matches updater.key.pub byte-for-byte
//     (ignoring trailing whitespace) so shipped binaries and manual verification
//     instructions never drift.
//   - manual-release.yml pins -expected-pub-file updater.key.pub so CI fails
//     closed if secrets.UPDATER_SIGNING_KEY ever mismatches the binary key.
//   - .gitignore excludes /updater.key so the private signing key is never committed.
func TestPinnedUpdaterPublicKeyMatchesRepoFile(t *testing.T) {
	if !updater.Enabled {
		t.Skip("updater is compiled out in -tags mas builds")
	}
	root := repoRoot(t)

	repoPub := strings.TrimSpace(readFileString(t, filepath.Join(root, "updater.key.pub")))
	pinned := strings.TrimSpace(string(updater.PinnedPublicKeyPEMBytes()))
	if repoPub == "" {
		t.Fatal("updater.key.pub is empty")
	}
	if repoPub != pinned {
		t.Fatalf("internal/updater pinned public key drifted from repo-root updater.key.pub")
	}
	block, _ := pem.Decode([]byte(repoPub))
	if block == nil || block.Type != "PUBLIC KEY" {
		t.Fatalf("updater.key.pub is not a valid PKIX PEM PUBLIC KEY block")
	}
	pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatalf("updater.key.pub failed PKIX parse: %v", err)
	}
	pub, ok := pubAny.(ed25519.PublicKey)
	if !ok || len(pub) != ed25519.PublicKeySize {
		t.Fatalf("updater.key.pub is not a 32-byte Ed25519 public key (got %T)", pubAny)
	}

	manualWF := stripYAMLComments(readFileString(t, filepath.Join(root, ".github", "workflows", "manual-release.yml")))
	for _, want := range []string{
		"-expected-pub-file updater.key.pub",
		"-pub-file updater.key.pub",
	} {
		if !strings.Contains(manualWF, want) {
			t.Errorf("manual-release.yml missing %q to pin CI signing to repo updater.key.pub", want)
		}
	}

	gitignore := readFileString(t, filepath.Join(root, ".gitignore"))
	if !strings.Contains(gitignore, "/updater.key") {
		t.Errorf(".gitignore must ignore /updater.key so private signing keys are never committed")
	}
}

// TestMASBuildExcludesUpdater proves that Mac App Store builds (-tags mas)
// compile cleanly with update checking, native Help -> Check for Updates…, and
// binary self-replacement compiled out (#845, #463).
func TestMASBuildExcludesUpdater(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go binary not found on PATH")
	}
	root := repoRoot(t)
	cmd := exec.Command("go", "test", "-tags", "mas", "./internal/updater", "./internal/app")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go test -tags mas failed: %v\n%s", err, string(out))
	}
}
