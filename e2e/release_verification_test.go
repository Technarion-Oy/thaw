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
	"strings"
	"testing"
)

// TestReleaseVerificationWorkflowInvariants enforces the PR 1 security and
// completeness invariants for unified SHA256SUMS + Ed25519 signing in both
// build.yml and manual-release.yml (issue #463).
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
		assertOrdered(t, rel, wf, "Sign installer (Windows)", "Generate per-arch checksums (Windows)")
		assertOrdered(t, rel, wf, "Rename Windows binaries", "Generate per-arch checksums (Windows)")
		if strings.HasSuffix(rel, "manual-release.yml") {
			assertOrdered(t, rel, wf, "Notarize and staple (macOS)", "Generate per-arch checksums (macOS)")
		}

		// Inspect the release-verification job section in isolation.
		idx := strings.Index(wf, "\n  release-verification:\n")
		if idx < 0 {
			t.Fatalf("%s missing top-level release-verification job", rel)
		}
		jobBlock := wf[idx:]

		if strings.Contains(jobBlock, "cancelled()") { //nolint:misspell // GitHub Actions status function uses British spelling
			t.Errorf("%s release-verification job must NOT override status with !cancelled() — it must fail closed unless all 6 build targets succeed", rel) //nolint:misspell // GitHub Actions status function uses British spelling
		}
		if !strings.Contains(jobBlock, "persist-credentials: false") {
			t.Errorf("%s release-verification checkout must set persist-credentials: false", rel)
		}
		if !strings.Contains(jobBlock, "cache: false") {
			t.Errorf("%s release-verification setup-go must set cache: false to avoid Go cache poisoning in the signing job", rel)
		}
		if !strings.Contains(jobBlock, "contents: write") {
			t.Errorf("%s release-verification job must declare explicit contents: write permission", rel)
		}
		for _, forbidden := range []string{"issues: write", "pull-requests: write", "packages: write", "id-token: write", "write-all"} {
			if strings.Contains(jobBlock, forbidden) {
				t.Errorf("%s release-verification job must not request oversized permission %q", rel, forbidden)
			}
		}

		// In build.yml, production signing secret must only be wired on tag runs;
		// non-tag workflow_dispatch runs must use -ephemeral.
		if strings.HasSuffix(rel, "build.yml") {
			if !strings.Contains(jobBlock, "-ephemeral") {
				t.Errorf("%s release-verification must use -ephemeral on non-tag dry-run builds", rel)
			}
			// Verify UPDATER_SIGNING_KEY appears only in the tag-gated step.
			sigStepIdx := strings.Index(jobBlock, "Aggregate & Ed25519-sign SHA256SUMS (tag release)")
			dryStepIdx := strings.Index(jobBlock, "Aggregate & Ed25519-sign SHA256SUMS (dry-run ephemeral key)")
			if sigStepIdx < 0 || dryStepIdx < 0 || sigStepIdx >= dryStepIdx {
				t.Fatalf("%s release-verification missing distinct tag vs dry-run signing steps", rel)
			}
			tagStep := jobBlock[sigStepIdx:dryStepIdx]
			if !strings.Contains(tagStep, "if: github.ref_type == 'tag'") {
				t.Errorf("%s tag signing step must be gated by if: github.ref_type == 'tag'", rel)
			}
			if !strings.Contains(tagStep, "secrets.UPDATER_SIGNING_KEY") {
				t.Errorf("%s tag signing step must reference secrets.UPDATER_SIGNING_KEY", rel)
			}
			restAfterDry := jobBlock[dryStepIdx:]
			if strings.Contains(restAfterDry, "secrets.UPDATER_SIGNING_KEY") {
				t.Errorf("%s must not expose secrets.UPDATER_SIGNING_KEY outside the tag-gated signing step", rel)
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

// TestSignReleaseEndToEndAndWailsUpdaterCompat exercises scripts/sign_release.go
// across all supported key encodings (PKCS#8 PEM, base64 PEM, base64 raw 64B,
// base64 32B seed, and ephemeral dry-run), checks expected-public-key pinning,
// verifies against artifact files on disk, and confirms every generated
// signature matches Wails v3 pkg/updater's raw-digest Ed25519 verifier.
func TestSignReleaseEndToEndAndWailsUpdaterCompat(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go binary not found on PATH")
	}
	root := repoRoot(t)
	fix := buildReleaseFixture(t, "1.2.3")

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

	keyVariants := []struct {
		name  string
		value string
	}{
		{"pkcs8-pem", string(privPEM)},
		{"base64-pkcs8-pem", base64.StdEncoding.EncodeToString(privPEM)},
		{"base64-raw-64b", base64.StdEncoding.EncodeToString(priv)},
		{"base64-seed-32b", base64.StdEncoding.EncodeToString(priv.Seed())},
	}

	for _, kv := range keyVariants {
		t.Run(kv.name, func(t *testing.T) {
			outDir := t.TempDir()
			pubOut := filepath.Join(outDir, "derived.pub")

			out, err := runSignReleaseScript(
				t,
				root,
				[]string{
					"UPDATER_SIGNING_KEY=" + kv.value,
					"UPDATER_PUBLIC_KEY=" + base64.StdEncoding.EncodeToString(pub),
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
				t.Fatalf("sign (%s) failed: %v\n%s", kv.name, err, out)
			}

			// Verify with derived PEM public key.
			out, err = runSignReleaseScript(
				t, root, nil,
				"verify",
				"-version", fix.version,
				"-dir", outDir,
				"-pub", pubOut,
			)
			if err != nil {
				t.Fatalf("verify (%s) failed: %v\n%s", kv.name, err, out)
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
		// Copy signed verification files alongside the dummy artifacts and run -check-files.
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
			"-pub", pubPath,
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
			"-pub", pubOut,
		)
		if err != nil {
			t.Fatalf("ephemeral verify failed: %v\n%s", err, out)
		}
	})
}

// TestSignReleaseTamperResistanceAndFailClosed proves that missing secrets,
// mismatched public keys, missing/extra/spoofed matrix fragments, and tampered
// signatures or manifests all fail closed.
func TestSignReleaseTamperResistanceAndFailClosed(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go binary not found on PATH")
	}
	root := repoRoot(t)

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	privB64 := base64.StdEncoding.EncodeToString(priv)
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

	t.Run("mismatched-expected-public-key-fails-closed", func(t *testing.T) {
		fix := buildReleaseFixture(t, "1.2.3")
		out, err := runSignReleaseScript(
			t, root,
			[]string{
				"UPDATER_SIGNING_KEY=" + privB64,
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
		// Inject a darwin entry into linux-amd64 fragment.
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
			[]string{"UPDATER_SIGNING_KEY=" + privB64},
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
			t, root, nil,
			"verify", "-version", fix.version, "-dir", outDir, "-pub", otherPubB64,
		); err == nil {
			t.Fatalf("expected verify to fail with wrong public key, got success:\n%s", out)
		}

		// 2. Flip 1 byte in SHA256SUMS.ed25519 (swap first two signatures) must fail.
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
			"verify", "-version", fix.version, "-dir", outDir, "-pub", pubOut,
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
			"verify", "-version", fix.version, "-dir", outDir, "-pub", pubOut,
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
			"verify", "-version", fix.version, "-dir", outDir, "-pub", pubOut,
		); err == nil {
			t.Fatalf("expected verify to reject tampered SHA256SUMS, got success:\n%s", out)
		}
	})

	t.Run("missing-single-asset-fails-closed", func(t *testing.T) {
		fix := buildReleaseFixture(t, "1.2.3")
		linuxPath := filepath.Join(fix.fragmentsDir, "checksums-linux-arm64.txt")
		lines := strings.Split(strings.TrimSpace(readFileString(t, linuxPath)), "\n")
		// Drop the last asset (.rpm).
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
			[]string{"UPDATER_SIGNING_KEY=" + privB64},
			"sign",
			"-version", fix.version,
			"-fragments-dir", fix.fragmentsDir,
			"-out-dir", fix.artifactsDir,
			"-key-env", "UPDATER_SIGNING_KEY",
			"-out-pub", pubOut,
		); err != nil {
			t.Fatalf("sign failed: %v\n%s", err, out)
		}
		// Corrupt one release binary on disk.
		victim := filepath.Join(fix.artifactsDir, "thaw-1.2.3-darwin-arm64.zip")
		if err := os.WriteFile(victim, []byte("corrupted-payload"), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := runSignReleaseScript(
			t, root, nil,
			"verify",
			"-version", fix.version,
			"-dir", fix.artifactsDir,
			"-pub", pubOut,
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
