// SPDX-License-Identifier: GPL-3.0-or-later

//go:build ignore

// sign_release aggregates per-target release SHA-256 checksum fragments into a
// unified SHA256SUMS manifest and signs it with the release Ed25519 key for
// Wails v3 in-app updater verification (issue #463).
//
// Outputs written by `sign`:
//   - SHA256SUMS: unified sha256sum-format manifest across all 6 build targets
//     (14 release assets), deterministically sorted by filename.
//   - SHA256SUMS.sig: raw 64-byte detached Ed25519 signature over SHA256SUMS
//     bytes (authenticates the manifest and filename-to-digest bindings; also
//     verifiable with `openssl pkeyutl -verify -pubin -rawin`).
//   - SHA256SUMS.ed25519: per-artifact Ed25519 signatures over each asset's raw
//     32-byte SHA-256 digest (`<base64-sig>  <filename>`), matching Wails v3
//     pkg/updater's `ed25519` verifier (`ed25519.Verify(pub, sha256Digest, sig)`).
//
// Zero third-party dependencies: uses only the Go standard library so the CI
// signing job runs without downloading external modules or actions.
//
// Usage:
//
//	go run scripts/sign_release.go sign \
//	  -version 1.2.3 \
//	  -fragments-dir checksum-fragments \
//	  -out-dir release-verification \
//	  -key-env UPDATER_SIGNING_KEY \
//	  -expected-pub-env UPDATER_PUBLIC_KEY \
//	  -out-pub /tmp/updater.key.pub
//
//	go run scripts/sign_release.go verify \
//	  -version 1.2.3 \
//	  -dir release-verification \
//	  -pub-file /tmp/updater.key.pub
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	sumsFilename    = "SHA256SUMS"
	sumsSigFilename = "SHA256SUMS.sig"
	ed25519Filename = "SHA256SUMS.ed25519"
)

type fragmentSpec struct {
	file    string
	targets func(version string) []string
}

// targetSpecs defines the authoritative 6-target / 14-asset release matrix.
// Each matrix leg's checksum fragment may ONLY contribute its own expected
// assets, preventing cross-runner spoofing or silent asset omissions.
var targetSpecs = []fragmentSpec{
	{
		file: "checksums-darwin-amd64.txt",
		targets: func(ver string) []string {
			return []string{fmt.Sprintf("thaw-%s-darwin-amd64.zip", ver)}
		},
	},
	{
		file: "checksums-darwin-arm64.txt",
		targets: func(ver string) []string {
			return []string{fmt.Sprintf("thaw-%s-darwin-arm64.zip", ver)}
		},
	},
	{
		file: "checksums-windows-amd64.txt",
		targets: func(ver string) []string {
			return []string{
				fmt.Sprintf("thaw-%s-windows-amd64-installer.exe", ver),
				fmt.Sprintf("thaw-%s-windows-amd64-portable.exe", ver),
			}
		},
	},
	{
		file: "checksums-windows-arm64.txt",
		targets: func(ver string) []string {
			return []string{
				fmt.Sprintf("thaw-%s-windows-arm64-installer.exe", ver),
				fmt.Sprintf("thaw-%s-windows-arm64-portable.exe", ver),
			}
		},
	},
	{
		file: "checksums-linux-amd64.txt",
		targets: func(ver string) []string {
			return []string{
				fmt.Sprintf("thaw-%s-linux-amd64", ver),
				fmt.Sprintf("thaw-%s-linux-amd64.AppImage", ver),
				fmt.Sprintf("thaw-%s-linux-amd64.deb", ver),
				fmt.Sprintf("thaw-%s-linux-amd64.rpm", ver),
			}
		},
	},
	{
		file: "checksums-linux-arm64.txt",
		targets: func(ver string) []string {
			return []string{
				fmt.Sprintf("thaw-%s-linux-arm64", ver),
				fmt.Sprintf("thaw-%s-linux-arm64.AppImage", ver),
				fmt.Sprintf("thaw-%s-linux-arm64.deb", ver),
				fmt.Sprintf("thaw-%s-linux-arm64.rpm", ver),
			}
		},
	},
}

type checksumEntry struct {
	name      string
	digestHex string
	digest    []byte
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: sign_release.go <sign|verify> [flags]")
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "sign":
		err = runSign(os.Args[2:])
	case "verify":
		err = runVerify(os.Args[2:])
	default:
		err = fmt.Errorf("unknown subcommand %q (want sign or verify)", os.Args[1])
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runSign(args []string) error {
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)
	version := fs.String("version", "", "release version string (e.g. 1.2.3)")
	fragmentsDir := fs.String("fragments-dir", "", "directory containing per-target checksum fragments")
	outDir := fs.String("out-dir", ".", "output directory for SHA256SUMS, SHA256SUMS.sig, and SHA256SUMS.ed25519")
	keyEnv := fs.String("key-env", "UPDATER_SIGNING_KEY", "environment variable holding the PKCS#8 PEM Ed25519 private key")
	keyFile := fs.String("key-file", "", "path to a PKCS#8 PEM Ed25519 private key file (overrides -key-env)")
	ephemeral := fs.Bool("ephemeral", false, "generate an ephemeral in-memory Ed25519 keypair (dry-run only)")
	expectedPubFile := fs.String("expected-pub-file", "", "optional path to expected Ed25519 public key file (PKIX PEM or base64)")
	expectedPubEnv := fs.String("expected-pub-env", "", "optional env var holding expected Ed25519 public key value (PKIX PEM or base64)")
	outPub := fs.String("out-pub", "", "optional path to write the derived PKIX PEM public key")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := validateVersion(*version); err != nil {
		return err
	}
	if strings.TrimSpace(*fragmentsDir) == "" {
		return errors.New("-fragments-dir is required")
	}
	if *ephemeral && *keyFile != "" {
		return errors.New("-ephemeral and -key-file are mutually exclusive")
	}
	if strings.TrimSpace(*expectedPubFile) != "" && strings.TrimSpace(*expectedPubEnv) != "" {
		return errors.New("-expected-pub-file and -expected-pub-env are mutually exclusive")
	}

	entries, err := loadAndValidateFragments(*fragmentsDir, *version)
	if err != nil {
		return err
	}

	priv, err := resolvePrivateKey(*ephemeral, *keyFile, *keyEnv)
	if err != nil {
		return err
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok {
		return errors.New("derived public key is not ed25519.PublicKey")
	}

	if !*ephemeral {
		expPub, hasExpected, err := resolveOptionalPublicKey(*expectedPubFile, *expectedPubEnv)
		if err != nil {
			return fmt.Errorf("parse expected public key: %w", err)
		}
		if hasExpected && !bytes.Equal(pub, expPub) {
			return errors.New("signing private key does not match expected public key")
		}
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	var sumsBuf bytes.Buffer
	var sigsBuf bytes.Buffer
	for _, e := range entries {
		fmt.Fprintf(&sumsBuf, "%s  %s\n", e.digestHex, e.name)
		// Wails v3 pkg/updater `ed25519` verifier verifies over the raw 32-byte SHA-256 digest.
		artifactSig := ed25519.Sign(priv, e.digest)
		fmt.Fprintf(&sigsBuf, "%s  %s\n", base64.StdEncoding.EncodeToString(artifactSig), e.name)
	}

	sumsBytes := sumsBuf.Bytes()
	manifestSig := ed25519.Sign(priv, sumsBytes)

	if err := os.WriteFile(filepath.Join(*outDir, sumsFilename), sumsBytes, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", sumsFilename, err)
	}
	if err := os.WriteFile(filepath.Join(*outDir, sumsSigFilename), manifestSig, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", sumsSigFilename, err)
	}
	if err := os.WriteFile(filepath.Join(*outDir, ed25519Filename), sigsBuf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", ed25519Filename, err)
	}

	if strings.TrimSpace(*outPub) != "" {
		pubDER, err := x509.MarshalPKIXPublicKey(pub)
		if err != nil {
			return fmt.Errorf("marshal public key: %w", err)
		}
		pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
		if err := os.MkdirAll(filepath.Dir(*outPub), 0o755); err != nil {
			return fmt.Errorf("create public key dir: %w", err)
		}
		if err := os.WriteFile(*outPub, pubPEM, 0o644); err != nil {
			return fmt.Errorf("write public key: %w", err)
		}
	}

	// Immediately self-verify every generated file from disk before succeeding.
	if err := verifyBundle(*outDir, pub, *version, false); err != nil {
		return fmt.Errorf("post-sign self-verification failed: %w", err)
	}

	mode := "release key"
	if *ephemeral {
		mode = "ephemeral dry-run key"
	}
	fmt.Printf("Signed and verified %d release assets for %s (%s)\n", len(entries), *version, mode)
	return nil
}

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	dir := fs.String("dir", ".", "directory containing SHA256SUMS, SHA256SUMS.sig, and SHA256SUMS.ed25519")
	pubFile := fs.String("pub-file", "", "path to an Ed25519 public key file (PKIX PEM or base64)")
	pubEnv := fs.String("pub-env", "", "environment variable holding the Ed25519 public key value (PKIX PEM or base64)")
	version := fs.String("version", "", "optional release version to enforce full 14-asset completeness")
	checkFiles := fs.Bool("check-files", false, "also hash and verify all listed release artifact files in -dir")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if strings.TrimSpace(*pubFile) != "" && strings.TrimSpace(*pubEnv) != "" {
		return errors.New("-pub-file and -pub-env are mutually exclusive")
	}
	pub, hasPub, err := resolveOptionalPublicKey(*pubFile, *pubEnv)
	if err != nil {
		return err
	}
	if !hasPub {
		return errors.New("public key is required via -pub-file or -pub-env")
	}
	if *version != "" {
		if err := validateVersion(*version); err != nil {
			return err
		}
	}
	if err := verifyBundle(*dir, pub, *version, *checkFiles); err != nil {
		return err
	}
	fmt.Printf("Verified %s, %s, and %s successfully\n", sumsFilename, sumsSigFilename, ed25519Filename)
	return nil
}

func validateVersion(ver string) error {
	if ver == "" {
		return errors.New("-version is required")
	}
	if strings.Contains(ver, "..") || strings.ContainsAny(ver, "/\\ \t\r\n\x00") {
		return fmt.Errorf("invalid -version %q", ver)
	}
	for _, r := range ver {
		if r < 0x21 || r > 0x7e {
			return fmt.Errorf("invalid character in -version %q", ver)
		}
	}
	return nil
}

func expectedAssetsForVersion(version string) []string {
	var all []string
	for _, spec := range targetSpecs {
		all = append(all, spec.targets(version)...)
	}
	sort.Strings(all)
	return all
}

func loadAndValidateFragments(dir, version string) ([]checksumEntry, error) {
	seenGlobal := make(map[string]bool)
	var all []checksumEntry

	for _, spec := range targetSpecs {
		fragPath := filepath.Join(dir, spec.file)
		raw, err := os.ReadFile(fragPath)
		if err != nil {
			return nil, fmt.Errorf("read fragment %s: %w", spec.file, err)
		}
		if len(bytes.TrimSpace(raw)) == 0 {
			return nil, fmt.Errorf("fragment %s is empty", spec.file)
		}
		entries, err := parseSHA256Lines(raw, spec.file)
		if err != nil {
			return nil, err
		}

		expected := spec.targets(version)
		expectedSet := make(map[string]bool, len(expected))
		for _, name := range expected {
			expectedSet[name] = true
		}

		foundInFrag := make(map[string]bool, len(entries))
		for _, e := range entries {
			if !expectedSet[e.name] {
				return nil, fmt.Errorf("fragment %s contains unexpected asset %q", spec.file, e.name)
			}
			if foundInFrag[e.name] || seenGlobal[e.name] {
				return nil, fmt.Errorf("duplicate checksum entry for %q in %s", e.name, spec.file)
			}
			foundInFrag[e.name] = true
			seenGlobal[e.name] = true
			all = append(all, e)
		}
		for _, name := range expected {
			if !foundInFrag[name] {
				return nil, fmt.Errorf("fragment %s missing required asset %q", spec.file, name)
			}
		}
	}

	sort.Slice(all, func(i, j int) bool {
		return all[i].name < all[j].name
	})

	expectedAll := expectedAssetsForVersion(version)
	if len(all) != len(expectedAll) {
		return nil, fmt.Errorf("expected %d total assets, got %d", len(expectedAll), len(all))
	}
	return all, nil
}

func parseSHA256Lines(raw []byte, label string) ([]checksumEntry, error) {
	if bytes.ContainsRune(raw, '\r') {
		return nil, fmt.Errorf("%s contains CR characters; expected LF line endings", label)
	}
	lines := strings.Split(string(raw), "\n")
	var out []checksumEntry
	seen := make(map[string]bool)

	for i, line := range lines {
		if line == "" {
			// Allow trailing newline at EOF only.
			if i == len(lines)-1 {
				continue
			}
			return nil, fmt.Errorf("%s:%d: unexpected blank line", label, i+1)
		}
		// Standard sha256sum format: "<64-lowercase-hex>  <filename>".
		digestHex, name, ok := strings.Cut(line, "  ")
		if !ok {
			return nil, fmt.Errorf("%s:%d: expected two-space separator between digest and filename", label, i+1)
		}
		if len(digestHex) != 64 || !isLowerHex(digestHex) {
			return nil, fmt.Errorf("%s:%d: invalid SHA-256 hex digest %q", label, i+1, digestHex)
		}
		if err := validateAssetFilename(name); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", label, i+1, err)
		}
		if seen[name] {
			return nil, fmt.Errorf("%s:%d: duplicate entry for %q", label, i+1, name)
		}
		digest, err := hex.DecodeString(digestHex)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: decode hex digest: %w", label, i+1, err)
		}
		seen[name] = true
		out = append(out, checksumEntry{
			name:      name,
			digestHex: digestHex,
			digest:    digest,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s contains no checksum entries", label)
	}
	return out, nil
}

func parseEd25519SigLines(raw []byte, label string) ([]struct {
	name string
	sig  []byte
}, error) {
	if bytes.ContainsRune(raw, '\r') {
		return nil, fmt.Errorf("%s contains CR characters; expected LF line endings", label)
	}
	lines := strings.Split(string(raw), "\n")
	var out []struct {
		name string
		sig  []byte
	}
	seen := make(map[string]bool)

	for i, line := range lines {
		if line == "" {
			if i == len(lines)-1 {
				continue
			}
			return nil, fmt.Errorf("%s:%d: unexpected blank line", label, i+1)
		}
		sigB64, name, ok := strings.Cut(line, "  ")
		if !ok {
			return nil, fmt.Errorf("%s:%d: expected two-space separator between signature and filename", label, i+1)
		}
		if err := validateAssetFilename(name); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", label, i+1, err)
		}
		if seen[name] {
			return nil, fmt.Errorf("%s:%d: duplicate signature entry for %q", label, i+1, name)
		}
		sig, err := base64.StdEncoding.DecodeString(sigB64)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: decode base64 signature: %w", label, i+1, err)
		}
		if len(sig) != ed25519.SignatureSize {
			return nil, fmt.Errorf("%s:%d: invalid Ed25519 signature length %d (want %d)", label, i+1, len(sig), ed25519.SignatureSize)
		}
		seen[name] = true
		out = append(out, struct {
			name string
			sig  []byte
		}{name: name, sig: sig})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s contains no signature entries", label)
	}
	return out, nil
}

func verifyBundle(dir string, pub ed25519.PublicKey, version string, checkFiles bool) error {
	sumsBytes, err := os.ReadFile(filepath.Join(dir, sumsFilename))
	if err != nil {
		return fmt.Errorf("read %s: %w", sumsFilename, err)
	}
	sigBytes, err := os.ReadFile(filepath.Join(dir, sumsSigFilename))
	if err != nil {
		return fmt.Errorf("read %s: %w", sumsSigFilename, err)
	}
	edSigsBytes, err := os.ReadFile(filepath.Join(dir, ed25519Filename))
	if err != nil {
		return fmt.Errorf("read %s: %w", ed25519Filename, err)
	}

	if len(sigBytes) != ed25519.SignatureSize {
		return fmt.Errorf("%s has length %d (want %d raw Ed25519 signature bytes)", sumsSigFilename, len(sigBytes), ed25519.SignatureSize)
	}
	if !ed25519.Verify(pub, sumsBytes, sigBytes) {
		return fmt.Errorf("%s signature verification failed for %s", sumsSigFilename, sumsFilename)
	}

	entries, err := parseSHA256Lines(sumsBytes, sumsFilename)
	if err != nil {
		return err
	}
	for i := 1; i < len(entries); i++ {
		if entries[i-1].name >= entries[i].name {
			return fmt.Errorf("%s is not strictly sorted at %q", sumsFilename, entries[i].name)
		}
	}

	if version != "" {
		expected := expectedAssetsForVersion(version)
		if len(entries) != len(expected) {
			return fmt.Errorf("%s has %d entries; want %d for version %s", sumsFilename, len(entries), len(expected), version)
		}
		for i, want := range expected {
			if entries[i].name != want {
				return fmt.Errorf("%s entry %d is %q; want %q", sumsFilename, i+1, entries[i].name, want)
			}
		}
	}

	sigEntries, err := parseEd25519SigLines(edSigsBytes, ed25519Filename)
	if err != nil {
		return err
	}
	if len(sigEntries) != len(entries) {
		return fmt.Errorf("%s has %d entries; %s has %d", ed25519Filename, len(sigEntries), sumsFilename, len(entries))
	}

	for i, e := range entries {
		if sigEntries[i].name != e.name {
			return fmt.Errorf("%s entry %d is %q; %s has %q", ed25519Filename, i+1, sigEntries[i].name, sumsFilename, e.name)
		}
		if !ed25519.Verify(pub, e.digest, sigEntries[i].sig) {
			return fmt.Errorf("%s signature verification failed for asset %q", ed25519Filename, e.name)
		}
		if checkFiles {
			fileDigest, err := sha256File(filepath.Join(dir, e.name))
			if err != nil {
				return fmt.Errorf("hash %s: %w", e.name, err)
			}
			if !bytes.Equal(fileDigest, e.digest) {
				return fmt.Errorf("SHA-256 mismatch for file %q", e.name)
			}
			if !ed25519.Verify(pub, fileDigest, sigEntries[i].sig) {
				return fmt.Errorf("Ed25519 signature failed against file digest for %q", e.name)
			}
		}
	}
	return nil
}

func sha256File(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

func validateAssetFilename(name string) error {
	if name == "" {
		return errors.New("empty asset filename")
	}
	if strings.HasPrefix(name, "*") || strings.HasPrefix(name, ".") || strings.Contains(name, "..") || strings.ContainsAny(name, "/\\ \t\r\n\x00") {
		return fmt.Errorf("invalid asset filename %q", name)
	}
	if filepath.Base(name) != name {
		return fmt.Errorf("asset filename %q must be a base name", name)
	}
	return nil
}

func isLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func resolvePrivateKey(ephemeral bool, keyFile, keyEnv string) (ed25519.PrivateKey, error) {
	if ephemeral {
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, fmt.Errorf("generate ephemeral Ed25519 key: %w", err)
		}
		return priv, nil
	}

	var raw []byte
	if strings.TrimSpace(keyFile) != "" {
		b, err := os.ReadFile(keyFile)
		if err != nil {
			return nil, fmt.Errorf("read private key file: %w", err)
		}
		raw = b
	} else {
		envName := strings.TrimSpace(keyEnv)
		if envName == "" {
			return nil, errors.New("private key requires -key-env, -key-file, or -ephemeral")
		}
		val := os.Getenv(envName)
		if strings.TrimSpace(val) == "" {
			return nil, fmt.Errorf("signing private key environment variable %s is empty (refusing to publish unsigned release)", envName)
		}
		raw = []byte(val)
	}

	return parseEd25519PrivateKey(raw)
}

func parseEd25519PrivateKey(raw []byte) (ed25519.PrivateKey, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("signing private key must be a PKCS#8 PEM block (generate one with `wails3 updater genkey`)")
	}
	keyAny, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse PKCS#8 private key: %w", err)
	}
	priv, ok := keyAny.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("PEM private key holds %T; expected Ed25519", keyAny)
	}
	return priv, nil
}

func resolveOptionalPublicKey(pubFile, pubEnv string) (ed25519.PublicKey, bool, error) {
	if path := strings.TrimSpace(pubFile); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, false, fmt.Errorf("read public key file: %w", err)
		}
		pub, err := parseEd25519PublicKeyBytes(raw)
		if err != nil {
			return nil, false, err
		}
		return pub, true, nil
	}
	if envName := strings.TrimSpace(pubEnv); envName != "" {
		val := strings.TrimSpace(os.Getenv(envName))
		if val == "" {
			return nil, false, nil
		}
		pub, err := parseEd25519PublicKeyBytes([]byte(val))
		if err != nil {
			return nil, false, err
		}
		return pub, true, nil
	}
	return nil, false, nil
}

// parseEd25519PublicKeyBytes parses a PKIX PEM public key or raw 32-byte base64
// public key (the two formats printed by `wails3 updater genkey`), never probing
// the filesystem.
func parseEd25519PublicKeyBytes(raw []byte) (ed25519.PublicKey, error) {
	if block, _ := pem.Decode(raw); block != nil {
		pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse PKIX public key: %w", err)
		}
		pub, ok := pubAny.(ed25519.PublicKey)
		if !ok {
			return nil, fmt.Errorf("PEM public key holds %T; expected Ed25519", pubAny)
		}
		return pub, nil
	}
	if decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw))); err == nil {
		if len(decoded) == ed25519.PublicKeySize {
			return ed25519.PublicKey(decoded), nil
		}
	}
	return nil, errors.New("unrecognized Ed25519 public key format (expected PKIX PEM or base64 raw 32-byte key)")
}
