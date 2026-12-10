// SPDX-License-Identifier: GPL-3.0-or-later

package snowflake

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/youmark/pkcs8"

	"thaw/internal/keypair"
)

func writePEM(t *testing.T, dir, name, blockType string, der []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der})
	if err := os.WriteFile(path, pemBytes, 0600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// TestLoadPrivateKey covers the key formats loadPrivateKey must accept and the
// actionable diagnostics it must return for common mistakes (issue #1088).
func TestLoadPrivateKey(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	pkcs8DER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal pkcs8: %v", err)
	}
	const pass = "s3cr3t-pass"
	encDER, err := pkcs8.MarshalPrivateKey(key, []byte(pass), nil)
	if err != nil {
		t.Fatalf("marshal encrypted pkcs8: %v", err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("marshal pub: %v", err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ec key: %v", err)
	}
	ecDER, err := x509.MarshalECPrivateKey(ecKey)
	if err != nil {
		t.Fatalf("marshal ec key: %v", err)
	}
	ecPKCS8DER, err := x509.MarshalPKCS8PrivateKey(ecKey)
	if err != nil {
		t.Fatalf("marshal ec pkcs8: %v", err)
	}

	dir := t.TempDir()
	unencPKCS8 := writePEM(t, dir, "unenc_pkcs8.pem", "PRIVATE KEY", pkcs8DER)
	pkcs1 := writePEM(t, dir, "pkcs1.pem", "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key))
	encPKCS8 := writePEM(t, dir, "enc_pkcs8.pem", "ENCRYPTED PRIVATE KEY", encDER)

	// Legacy DEK-Info encrypted PKCS#1 PEM.
	legacyBlock, err := x509.EncryptPEMBlock(rand.Reader, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key), []byte(pass), x509.PEMCipherAES256) //nolint:staticcheck
	if err != nil {
		t.Fatalf("encrypt legacy pkcs1: %v", err)
	}
	legacyEncPKCS1 := filepath.Join(dir, "legacy_enc_pkcs1.pem")
	if err := os.WriteFile(legacyEncPKCS1, pem.EncodeToMemory(legacyBlock), 0600); err != nil {
		t.Fatal(err)
	}

	// OpenSSH private key payload (starts with "openssh-key-v1\0").
	opensshKey := writePEM(t, dir, "openssh.key", "OPENSSH PRIVATE KEY", []byte("openssh-key-v1\x00dummy"))
	pubKey := writePEM(t, dir, "rsa_key_pub.pem", "PUBLIC KEY", pubDER)
	rsaPubKey := writePEM(t, dir, "rsa_pub.pem", "RSA PUBLIC KEY", pubDER)
	ecPrivKey := writePEM(t, dir, "ec_priv.pem", "EC PRIVATE KEY", ecDER)
	ecPKCS8Key := writePEM(t, dir, "ec_pkcs8.pem", "PRIVATE KEY", ecPKCS8DER)

	// UTF-8 BOM prefixed PEM.
	utf8BOMKey := filepath.Join(dir, "utf8_bom.pem")
	bomData := append([]byte{0xEF, 0xBB, 0xBF}, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8DER})...)
	if err := os.WriteFile(utf8BOMKey, bomData, 0600); err != nil {
		t.Fatal(err)
	}

	// UTF-16 BOM file.
	utf16Key := filepath.Join(dir, "utf16.pem")
	if err := os.WriteFile(utf16Key, []byte{0xFF, 0xFE, '-', 0, '-', 0}, 0600); err != nil {
		t.Fatal(err)
	}

	// Raw DER-encoded key (not PEM).
	derKey := filepath.Join(dir, "key.der")
	if err := os.WriteFile(derKey, pkcs8DER, 0600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name           string
		path           string
		passphrase     string
		wantErr        bool
		wantErrContain string
	}{
		{"unencrypted PKCS#8 (Thaw \"go\" method)", unencPKCS8, "", false, ""},
		{"unencrypted PKCS#8, spurious passphrase ignored", unencPKCS8, "unused", false, ""},
		{"unencrypted PKCS#8 with UTF-8 BOM", utf8BOMKey, "", false, ""},
		{"PKCS#1", pkcs1, "", false, ""},
		{"legacy encrypted PKCS#1 with passphrase", legacyEncPKCS1, pass, false, ""},
		{"legacy encrypted PKCS#1 without passphrase", legacyEncPKCS1, "", true, "passphrase is required"},
		{"legacy encrypted PKCS#1 wrong passphrase", legacyEncPKCS1, "wrong", true, "wrong passphrase"},
		{"encrypted PKCS#8 (Thaw openssl/ssh-keygen)", encPKCS8, pass, false, ""},
		{"encrypted PKCS#8, wrong passphrase", encPKCS8, "wrong", true, "wrong passphrase"},
		{"encrypted PKCS#8, missing passphrase", encPKCS8, "", true, "passphrase is required"},
		{"OpenSSH private key gives convert hint", opensshKey, "", true, "ssh-keygen -p -m PKCS8"},
		{"PUBLIC KEY picked by mistake", pubKey, "", true, "public key"},
		{"RSA PUBLIC KEY picked by mistake", rsaPubKey, "", true, "public key"},
		{"EC PRIVATE KEY rejected cleanly", ecPrivKey, "", true, "RSA key"},
		{"EC PKCS#8 key rejected cleanly", ecPKCS8Key, "", true, "RSA key"},
		{"UTF-16 encoded key gives encoding hint", utf16Key, "", true, "UTF-16"},
		{"DER encoded key gives PEM hint", derKey, "", true, "no PEM block found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := loadPrivateKey(tt.path, tt.passphrase)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tt.wantErrContain)
				}
				if tt.wantErrContain != "" && !strings.Contains(err.Error(), tt.wantErrContain) {
					t.Fatalf("error = %q, want substring %q", err.Error(), tt.wantErrContain)
				}
				return
			}
			if err != nil {
				t.Fatalf("loadPrivateKey: %v", err)
			}
			if !got.Equal(key) {
				t.Fatalf("loaded key does not match original")
			}
		})
	}
}

func TestLoadPrivateKeyPBES1NoMisleadingWrongPassphraseHint(t *testing.T) {
	// Construct a minimal PBES1 (pbeWithMD5AndDES-CBC, OID 1.2.840.113549.1.5.3)
	// EncryptedPrivateKeyInfo DER block (what stock macOS LibreSSL emits when
	// -v2 is omitted) so this test runs deterministically on every OS/CI runner.
	type encPrivKeyInfo struct {
		Algo pkix.AlgorithmIdentifier
		Data []byte
	}
	der, err := asn1.Marshal(encPrivKeyInfo{
		Algo: pkix.AlgorithmIdentifier{
			Algorithm: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 5, 3},
		},
		Data: []byte("dummy-ciphertext"),
	})
	if err != nil {
		t.Fatalf("marshal PBES1 fixture: %v", err)
	}
	pbes1Path := writePEM(t, t.TempDir(), "pbes1.p8", "ENCRYPTED PRIVATE KEY", der)

	_, err = loadPrivateKey(pbes1Path, "s3cr3t-pass")
	if err == nil {
		t.Fatal("expected PBES1 error, got nil")
	}
	if strings.Contains(err.Error(), "wrong passphrase?") {
		t.Errorf("PBES1 error must not include misleading '(wrong passphrase?)' hint: %v", err)
	}
	if !strings.Contains(err.Error(), "PBES1") || !strings.Contains(err.Error(), "-v2 aes-256-cbc") {
		t.Errorf("expected actionable PBES1 re-encryption hint, got: %v", err)
	}
}

func TestLoadPrivateKeyTildeExpansion(t *testing.T) {
	fakeHome := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", fakeHome)
	} else {
		t.Setenv("HOME", fakeHome)
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keysDir := filepath.Join(fakeHome, ".snowflake", "keys")
	if err := os.MkdirAll(keysDir, 0700); err != nil {
		t.Fatal(err)
	}
	writePEM(t, keysDir, "rsa_key.p8", "PRIVATE KEY", der)

	got, err := loadPrivateKey("~/.snowflake/keys/rsa_key.p8", "")
	if err != nil {
		t.Fatalf("loadPrivateKey(~/...) failed: %v", err)
	}
	if !got.Equal(key) {
		t.Error("loaded key via ~ path does not match original")
	}
}

// TestGenerateAndLoadPrivateKeyRoundTrip verifies end-to-end that every
// available keypair.GenerateKeyPair method produces private keys that
// loadPrivateKey loads cleanly (both unencrypted and passphrase-encrypted).
func TestGenerateAndLoadPrivateKeyRoundTrip(t *testing.T) {
	cases := []struct {
		name       string
		method     string
		tool       string
		passphrase string
		forcePATH  string
	}{
		{name: "go/unencrypted", method: "go"},
		{name: "openssl/unencrypted", method: "openssl", tool: "openssl"},
		{name: "openssl/encrypted", method: "openssl", tool: "openssl", passphrase: "s3cr3t-pass"},
		{name: "ssh-keygen/unencrypted", method: "ssh-keygen", tool: "ssh-keygen"},
		{name: "ssh-keygen/encrypted", method: "ssh-keygen", tool: "ssh-keygen", passphrase: "s3cr3t-pass"},
	}
	// On macOS, Finder-launched apps see PATH=/usr/bin:/bin:/usr/sbin:/sbin,
	// which resolves /usr/bin/openssl (LibreSSL). Verify that path explicitly.
	if runtime.GOOS == "darwin" {
		if _, err := os.Stat("/usr/bin/openssl"); err == nil {
			cases = append(cases, struct {
				name       string
				method     string
				tool       string
				passphrase string
				forcePATH  string
			}{
				name:       "darwin-system-libressl/encrypted",
				method:     "openssl",
				tool:       "openssl",
				passphrase: "s3cr3t-pass",
				forcePATH:  "/usr/bin:/bin:/usr/sbin:/sbin",
			})
		}
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.forcePATH != "" {
				t.Setenv("PATH", tc.forcePATH)
			}
			if tc.tool != "" {
				if _, err := exec.LookPath(tc.tool); err != nil {
					t.Skipf("%s not found in PATH", tc.tool)
				}
			}

			dir := t.TempDir()
			privPath := filepath.Join(dir, "rsa_key.p8")
			res, err := keypair.GenerateKeyPair(tc.method, privPath, tc.passphrase, false)
			if err != nil {
				t.Fatalf("GenerateKeyPair(%s) failed: %v", tc.method, err)
			}

			loaded, err := loadPrivateKey(res.PrivateKeyPath, tc.passphrase)
			if err != nil {
				t.Fatalf("loadPrivateKey(%s) failed: %v", res.PrivateKeyPath, err)
			}
			if loaded == nil {
				t.Fatal("loaded key is nil")
			}

			// Verify the public key file matches the loaded private key.
			pubPEM, err := os.ReadFile(res.PublicKeyPath)
			if err != nil {
				t.Fatalf("read public key: %v", err)
			}
			pubBlock, _ := pem.Decode(pubPEM)
			if pubBlock == nil {
				t.Fatalf("no PEM block in %s", res.PublicKeyPath)
			}
			pubIface, err := x509.ParsePKIXPublicKey(pubBlock.Bytes)
			if err != nil {
				t.Fatalf("parse generated public key: %v", err)
			}
			rsaPub, ok := pubIface.(*rsa.PublicKey)
			if !ok || !loaded.PublicKey.Equal(rsaPub) {
				t.Error("loaded private key does not match generated public key")
			}
		})
	}
}
