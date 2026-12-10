// SPDX-License-Identifier: GPL-3.0-or-later

package keypair

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func setTestHome(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", dir)
	} else {
		t.Setenv("HOME", dir)
	}
}

func TestCheckAvailableKeyToolsAlwaysHasGo(t *testing.T) {
	tools := CheckAvailableKeyTools()
	if !slices.Contains(tools, "go") {
		t.Errorf("expected 'go' to always be available, got %v", tools)
	}
}

func TestExpandKeyPath(t *testing.T) {
	fakeHome := t.TempDir()
	setTestHome(t, fakeHome)

	got, err := ExpandKeyPath("~/keys/rsa_key.p8")
	if err != nil {
		t.Fatalf("ExpandKeyPath(~/keys/rsa_key.p8): %v", err)
	}
	want := filepath.Join(fakeHome, "keys", "rsa_key.p8")
	if got != want {
		t.Errorf("ExpandKeyPath(~/keys/rsa_key.p8) = %q, want %q", got, want)
	}

	gotBackslash, err := ExpandKeyPath(`~\keys\rsa_key.p8`)
	if err != nil {
		t.Fatalf("ExpandKeyPath(~\\keys\\rsa_key.p8): %v", err)
	}
	// On POSIX filepath.Join keeps literal backslashes inside a segment, so
	// just verify the home prefix was expanded instead of creating a literal ~.
	if !strings.HasPrefix(gotBackslash, fakeHome) {
		t.Errorf("ExpandKeyPath(~\\...) = %q, want prefix %q", gotBackslash, fakeHome)
	}

	// Relative path resolves to an absolute path.
	rel, err := ExpandKeyPath("relative/rsa_key.p8")
	if err != nil {
		t.Fatalf("ExpandKeyPath(relative): %v", err)
	}
	if !filepath.IsAbs(rel) {
		t.Errorf("ExpandKeyPath(relative) = %q, want absolute path", rel)
	}

	// ~otheruser is NOT expanded to current user's home.
	other, err := ExpandKeyPath("~otheruser/rsa_key.p8")
	if err != nil {
		t.Fatalf("ExpandKeyPath(~otheruser): %v", err)
	}
	if strings.HasPrefix(other, fakeHome) {
		t.Errorf("~otheruser should not expand to current user's home, got %q", other)
	}

	if _, err := ExpandKeyPath("   "); err == nil {
		t.Error("expected error for empty path")
	}
}

func TestGenerateKeyPairGo(t *testing.T) {
	dir := t.TempDir()
	privPath := filepath.Join(dir, "key.p8")

	res, err := GenerateKeyPair("go", privPath, "", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.PrivateKeyPath != privPath {
		t.Errorf("unexpected private key path %q", res.PrivateKeyPath)
	}
	wantPub := filepath.Join(dir, "key_pub.pem")
	if res.PublicKeyPath != wantPub {
		t.Errorf("got public key path %q, want %q", res.PublicKeyPath, wantPub)
	}

	priv, err := os.ReadFile(privPath)
	if err != nil {
		t.Fatalf("private key not written: %v", err)
	}
	if !strings.Contains(string(priv), "BEGIN PRIVATE KEY") {
		t.Errorf("private key not in PKCS#8 PEM form:\n%s", priv)
	}

	// PublicKey is the stripped base64 payload — no PEM headers or whitespace.
	if strings.Contains(res.PublicKey, "-----") || strings.ContainsAny(res.PublicKey, " \n\t") {
		t.Errorf("public key should be stripped of PEM headers/whitespace, got %q", res.PublicKey)
	}
	if res.PublicKey == "" {
		t.Error("expected non-empty stripped public key")
	}
}

func TestGenerateKeyPairTildeExpansion(t *testing.T) {
	fakeHome := t.TempDir()
	setTestHome(t, fakeHome)

	res, err := GenerateKeyPair("go", "~/snowflake_keys/rsa_key.p8", "", false)
	if err != nil {
		t.Fatalf("GenerateKeyPair with ~ failed: %v", err)
	}

	wantPriv := filepath.Join(fakeHome, "snowflake_keys", "rsa_key.p8")
	wantPub := filepath.Join(fakeHome, "snowflake_keys", "rsa_key_pub.pem")
	if res.PrivateKeyPath != wantPriv {
		t.Errorf("PrivateKeyPath = %q, want %q", res.PrivateKeyPath, wantPriv)
	}
	if res.PublicKeyPath != wantPub {
		t.Errorf("PublicKeyPath = %q, want %q", res.PublicKeyPath, wantPub)
	}
	if _, err := os.Stat(wantPriv); err != nil {
		t.Errorf("expected private key at expanded path %s: %v", wantPriv, err)
	}
	if _, err := os.Stat(wantPub); err != nil {
		t.Errorf("expected public key at expanded path %s: %v", wantPub, err)
	}

	// ExistingKeyFiles and overwrite=false must also expand "~" so the overwrite
	// check is never silently skipped for ~/... paths.
	existing := ExistingKeyFiles("go", "~/snowflake_keys/rsa_key.p8")
	if !slices.Equal(existing, []string{wantPriv, wantPub}) {
		t.Errorf("ExistingKeyFiles(~/...) = %v, want [%s %s]", existing, wantPriv, wantPub)
	}
	if _, err := GenerateKeyPair("go", "~/snowflake_keys/rsa_key.p8", "", false); !errors.Is(err, ErrKeyFilesExist) {
		t.Errorf("second GenerateKeyPair(~/..., overwrite=false) err = %v, want ErrKeyFilesExist", err)
	}
}

func TestGenerateKeyPairSSHKeygenShortPassphrase(t *testing.T) {
	dir := t.TempDir()
	privPath := filepath.Join(dir, "rsa_key.p8")
	_, err := GenerateKeyPair("ssh-keygen", privPath, "abc", false)
	if err == nil {
		t.Fatal("expected error for 3-character ssh-keygen passphrase, got nil")
	}
	if !strings.Contains(err.Error(), "at least 5 characters") {
		t.Errorf("unexpected error message: %v", err)
	}
	if _, statErr := os.Stat(privPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Error("no private key file should be created when passphrase validation fails")
	}
}

func TestGenerateKeyPairSSHKeygenRemovesIntermediatePub(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not found in PATH")
	}
	dir := t.TempDir()
	privPath := filepath.Join(dir, "rsa_key.p8")

	res, err := GenerateKeyPair("ssh-keygen", privPath, "", false)
	if err != nil {
		t.Fatalf("GenerateKeyPair(ssh-keygen): %v", err)
	}
	if _, err := os.Stat(privPath + ".pub"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("intermediate OpenSSH .pub file was left on disk at %s.pub", privPath)
	}
	priv, err := os.ReadFile(res.PrivateKeyPath)
	if err != nil {
		t.Fatalf("read private key: %v", err)
	}
	if strings.Contains(string(priv), "OPENSSH PRIVATE KEY") {
		t.Errorf("ssh-keygen produced OpenSSH-format private key instead of PKCS#8/PEM")
	}
}

func TestGenerateKeyPairUnknownMethod(t *testing.T) {
	if _, err := GenerateKeyPair("bogus", filepath.Join(t.TempDir(), "k.p8"), "", false); err == nil {
		t.Error("expected error for unknown method")
	}
}

func TestExistingKeyFiles(t *testing.T) {
	dir := t.TempDir()
	privPath := filepath.Join(dir, "rsa_key.p8")
	pubPem := filepath.Join(dir, "rsa_key_pub.pem")
	sshPub := privPath + ".pub"

	got := ExistingKeyFiles("go", privPath)
	if got == nil {
		t.Fatal("ExistingKeyFiles returned nil slice; want non-nil empty slice for Wails IPC")
	}
	if len(got) != 0 {
		t.Fatalf("ExistingKeyFiles = %v, want empty", got)
	}

	if err := os.WriteFile(pubPem, []byte("pub"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sshPub, []byte("ssh-rsa"), 0600); err != nil {
		t.Fatal(err)
	}

	// Unrelated .pub must NOT be reported for any method (ssh-keygen discards
	// its intermediate .pub inside the staging dir and never writes it to target).
	for _, method := range []string{"go", "openssl", "ssh-keygen"} {
		if gotM := ExistingKeyFiles(method, privPath); !slices.Equal(gotM, []string{pubPem}) {
			t.Errorf("ExistingKeyFiles(%s) = %v, want [%s]", method, gotM, pubPem)
		}
	}

	if err := os.WriteFile(privPath, []byte("priv"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"go", "openssl", "ssh-keygen"} {
		if gotM := ExistingKeyFiles(method, privPath); !slices.Equal(gotM, []string{privPath, pubPem}) {
			t.Errorf("ExistingKeyFiles(%s) = %v, want [%s %s]", method, gotM, privPath, pubPem)
		}
	}
}

func TestGenerateKeyPairOverwrite(t *testing.T) {
	methods := []struct {
		name string
		tool string
	}{
		{name: "go"},
		{name: "openssl", tool: "openssl"},
		{name: "ssh-keygen", tool: "ssh-keygen"},
	}

	for _, tc := range methods {
		t.Run(tc.name, func(t *testing.T) {
			if tc.tool != "" {
				if _, err := exec.LookPath(tc.tool); err != nil {
					t.Skipf("%s not found in PATH", tc.tool)
				}
			}

			dir := t.TempDir()
			privPath := filepath.Join(dir, "rsa_key.p8")

			// First generation succeeds with overwrite=false.
			first, err := GenerateKeyPair(tc.name, privPath, "", false)
			if err != nil {
				t.Fatalf("initial GenerateKeyPair(%s) failed: %v", tc.name, err)
			}
			origPriv, err := os.ReadFile(privPath)
			if err != nil {
				t.Fatalf("read initial private key: %v", err)
			}
			origPub, err := os.ReadFile(first.PublicKeyPath)
			if err != nil {
				t.Fatalf("read initial public key: %v", err)
			}

			// Second generation with overwrite=false must refuse without touching files
			// and never leak ssh-keygen's raw interactive prompt.
			_, err = GenerateKeyPair(tc.name, privPath, "", false)
			if !errors.Is(err, ErrKeyFilesExist) {
				t.Fatalf("second GenerateKeyPair(%s, overwrite=false) err = %v, want ErrKeyFilesExist", tc.name, err)
			}
			if strings.Contains(err.Error(), "(y/n)") {
				t.Errorf("error leaked raw interactive prompt: %q", err.Error())
			}
			afterRefusalPriv, _ := os.ReadFile(privPath)
			afterRefusalPub, _ := os.ReadFile(first.PublicKeyPath)
			if !bytes.Equal(origPriv, afterRefusalPriv) || !bytes.Equal(origPub, afterRefusalPub) {
				t.Error("existing files were modified when overwrite=false")
			}

			// Third generation with overwrite=true replaces the key pair cleanly.
			second, err := GenerateKeyPair(tc.name, privPath, "", true)
			if err != nil {
				t.Fatalf("GenerateKeyPair(%s, overwrite=true) failed: %v", tc.name, err)
			}
			newPriv, err := os.ReadFile(privPath)
			if err != nil {
				t.Fatalf("read overwritten private key: %v", err)
			}
			if bytes.Equal(origPriv, newPriv) {
				t.Error("overwritten private key matches original; expected freshly generated key")
			}
			if second.PublicKey == first.PublicKey {
				t.Error("overwritten public key matches original; expected freshly generated key")
			}
		})
	}
}

func TestGenerateKeyPairOverwriteSiblingOnly(t *testing.T) {
	dir := t.TempDir()
	privPath := filepath.Join(dir, "rsa_key.p8")
	pubPem := filepath.Join(dir, "rsa_key_pub.pem")
	if err := os.WriteFile(pubPem, []byte("stale public key"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := GenerateKeyPair("go", privPath, "", false); !errors.Is(err, ErrKeyFilesExist) {
		t.Fatalf("expected ErrKeyFilesExist when only _pub.pem exists, got %v", err)
	}
	if _, err := os.Stat(privPath); !errors.Is(err, os.ErrNotExist) {
		t.Error("private key should not have been created when overwrite=false")
	}

	if _, err := GenerateKeyPair("go", privPath, "", true); err != nil {
		t.Fatalf("GenerateKeyPair(overwrite=true) with existing _pub.pem failed: %v", err)
	}
}

// TestGenerateKeyPairOverwritePreservesExistingOnFailure ensures that when
// overwrite=true and generation fails mid-way (short passphrase, or simulated
// ssh-keygen/openssl errors), existing private, _pub.pem, and .pub files are
// never deleted or corrupted and no staging directory is left behind.
func TestGenerateKeyPairOverwritePreservesExistingOnFailure(t *testing.T) {
	dir := t.TempDir()
	privPath := filepath.Join(dir, "rsa_key.p8")
	pubPath := filepath.Join(dir, "rsa_key_pub.pem")
	sshPubPath := privPath + ".pub"

	origPriv := []byte("ORIGINAL-PRIVATE-KEY")
	origPub := []byte("ORIGINAL-PUBLIC-KEY")
	origSSHPub := []byte("ORIGINAL-SSH-PUB")
	if err := os.WriteFile(privPath, origPriv, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pubPath, origPub, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sshPubPath, origSSHPub, 0644); err != nil {
		t.Fatal(err)
	}

	assertUnchanged := func(t *testing.T) {
		t.Helper()
		for _, tc := range []struct {
			path string
			want []byte
		}{
			{privPath, origPriv},
			{pubPath, origPub},
			{sshPubPath, origSSHPub},
		} {
			got, err := os.ReadFile(tc.path)
			if err != nil || !bytes.Equal(got, tc.want) {
				t.Errorf("%s altered or deleted on failed generate: got %q, err=%v", tc.path, got, err)
			}
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".thaw-keypair-") {
				t.Errorf("leftover staging directory found: %s", e.Name())
			}
		}
	}

	// Short passphrase failure must leave existing keys intact even with overwrite=true.
	if _, err := GenerateKeyPair("ssh-keygen", privPath, "abc", true); err == nil {
		t.Fatal("expected error for short ssh-keygen passphrase")
	}
	assertUnchanged(t)

	if runtime.GOOS == "windows" {
		return
	}

	for _, tool := range []string{"openssl", "ssh-keygen"} {
		t.Run(tool, func(t *testing.T) {
			binDir := t.TempDir()
			shim := filepath.Join(binDir, tool)
			if err := os.WriteFile(shim, []byte("#!/bin/sh\necho 'simulated failure' >&2\nexit 1\n"), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", binDir)

			if _, err := GenerateKeyPair(tool, privPath, "valid-pass", true); err == nil {
				t.Fatalf("expected simulated %s failure, got nil", tool)
			}
			assertUnchanged(t)
		})
	}
}
