// SPDX-License-Identifier: GPL-3.0-or-later

package keypair

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCheckAvailableKeyToolsAlwaysHasGo(t *testing.T) {
	tools := CheckAvailableKeyTools()
	if !slices.Contains(tools, "go") {
		t.Errorf("expected 'go' to always be available, got %v", tools)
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

	got := ExistingKeyFiles(privPath)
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
	got = ExistingKeyFiles(privPath)
	if !slices.Equal(got, []string{pubPem, sshPub}) {
		t.Errorf("ExistingKeyFiles = %v, want [%s %s]", got, pubPem, sshPub)
	}

	if err := os.WriteFile(privPath, []byte("priv"), 0600); err != nil {
		t.Fatal(err)
	}
	got = ExistingKeyFiles(privPath)
	if !slices.Equal(got, []string{privPath, pubPem, sshPub}) {
		t.Errorf("ExistingKeyFiles = %v, want [%s %s %s]", got, privPath, pubPem, sshPub)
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
