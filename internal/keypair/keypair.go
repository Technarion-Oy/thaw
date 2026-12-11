// SPDX-License-Identifier: GPL-3.0-or-later

package keypair

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	// opensslPassEnvVar is the environment variable used with OpenSSL's
	// -passout env: / -passin env: options so passphrases stay off argv.
	// #nosec G101 -- environment variable name for OpenSSL env: passphrase lookup, not a credential value.
	opensslPassEnvVar = "THAW_KEY_PASSPHRASE"

	// sshKeygenMinPassphraseLen is the minimum passphrase length enforced by
	// ssh-keygen when writing PKCS#8 private keys (-m PKCS8).
	sshKeygenMinPassphraseLen = 5
)

// KeyPairResult holds the paths and public key content produced by GenerateKeyPair.
type KeyPairResult struct {
	PrivateKeyPath string `json:"privateKeyPath"`
	PublicKeyPath  string `json:"publicKeyPath"`
	PublicKey      string `json:"publicKey"` // stripped of PEM headers, ready for ALTER USER
}

// CheckAvailableKeyTools returns the list of available key generation methods.
// "go" (Go built-in crypto) is always present. "openssl" and "ssh-keygen" are
// included only when their executables are found on PATH.
func CheckAvailableKeyTools() []string {
	tools := []string{"go"}
	if _, err := exec.LookPath("openssl"); err == nil {
		tools = append(tools, "openssl")
	}
	if _, err := exec.LookPath("ssh-keygen"); err == nil {
		tools = append(tools, "ssh-keygen")
	}
	return tools
}

// ErrKeyFilesExist is returned by GenerateKeyPair when one or more target key
// files already exist on disk and overwrite is false.
var ErrKeyFilesExist = errors.New("key file already exists")

// ExpandKeyPath expands a leading "~" (e.g. "~/rsa_key.p8" or "~\rsa_key.p8")
// to the user's home directory and resolves relative paths to an absolute path.
func ExpandKeyPath(path string) (string, error) {
	p := strings.TrimSpace(path)
	if p == "" {
		return "", fmt.Errorf("private key path is required")
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("cannot resolve home directory for %s: %w", path, err)
		}
		if p == "~" {
			p = home
		} else {
			p = filepath.Join(home, p[2:])
		}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", fmt.Errorf("cannot resolve absolute path for %s: %w", path, err)
	}
	return abs, nil
}

// publicKeyPathFor returns the Snowflake PEM public key path derived from
// privateKeyPath (e.g. rsa_key.p8 → rsa_key_pub.pem).
func publicKeyPathFor(privateKeyPath string) string {
	ext := filepath.Ext(privateKeyPath)
	return strings.TrimSuffix(privateKeyPath, ext) + "_pub.pem"
}

// keyPairCandidatePaths returns every file path that GenerateKeyPair will write
// for the given method and privateKeyPath after expanding leading "~" and
// resolving relative paths. Because ssh-keygen runs in a staging directory and
// its intermediate .pub file is discarded, all three methods write only the
// private key and its _pub.pem Snowflake public key.
func keyPairCandidatePaths(_ string, privateKeyPath string) []string {
	resolved, err := ExpandKeyPath(privateKeyPath)
	if err != nil {
		return nil
	}
	return []string{
		resolved,
		publicKeyPathFor(resolved),
	}
}

// ExistingKeyFiles returns the subset of target key files (private key and
// _pub.pem, after expanding leading "~" and relative paths) that already exist
// on disk. Always returns a non-nil slice so Wails IPC marshals an empty result
// as [] rather than null.
func ExistingKeyFiles(method, privateKeyPath string) []string {
	candidates := keyPairCandidatePaths(method, privateKeyPath)
	existing := make([]string, 0, len(candidates))
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			existing = append(existing, p)
		}
	}
	return existing
}

// GenerateKeyPair generates an RSA-2048 key pair using the specified method.
//
//   - "go"         — pure Go crypto (unencrypted PKCS#8 PEM; no passphrase support)
//   - "openssl"    — openssl CLI (PKCS#8 PEM; PBES2/AES-256-CBC when encrypted)
//   - "ssh-keygen" — ssh-keygen CLI (PKCS#8 PEM via -m PKCS8, falling back to
//     -m PEM on older OpenSSH; passphrase requires ≥5 chars; public key saved
//     as PKCS#8 PEM and intermediate .pub file discarded)
//
// Leading "~" and relative paths are expanded to absolute paths, which are
// returned in KeyPairResult. When overwrite is false and any target file
// already exists, ErrKeyFilesExist is returned without modifying disk.
// Generation always runs inside a temporary staging directory in the target's
// parent directory and renames completed files into place only after all steps
// succeed, so a failed call never leaves partial files behind, never destroys
// an existing key, and ssh-keygen never stalls on an interactive overwrite prompt.
func GenerateKeyPair(method, privateKeyPath, passphrase string, overwrite bool) (KeyPairResult, error) {
	switch method {
	case "go", "openssl", "ssh-keygen":
	default:
		return KeyPairResult{}, fmt.Errorf("unknown key generation method %q", method)
	}
	resolvedPath, err := ExpandKeyPath(privateKeyPath)
	if err != nil {
		return KeyPairResult{}, err
	}
	if !overwrite {
		if existing := ExistingKeyFiles(method, resolvedPath); len(existing) > 0 {
			return KeyPairResult{}, fmt.Errorf("%w: %s", ErrKeyFilesExist, existing[0])
		}
	}
	parentDir := filepath.Dir(resolvedPath)
	if err := os.MkdirAll(parentDir, 0700); err != nil {
		return KeyPairResult{}, fmt.Errorf("cannot create directory: %w", err)
	}

	tmpDir, err := os.MkdirTemp(parentDir, ".thaw-keypair-*")
	if err != nil {
		return KeyPairResult{}, fmt.Errorf("cannot create staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	stagedPriv := filepath.Join(tmpDir, filepath.Base(resolvedPath))
	var res KeyPairResult
	switch method {
	case "go":
		res, err = generateKeyPairGo(stagedPriv)
	case "openssl":
		res, err = generateKeyPairOpenSSL(stagedPriv, passphrase)
	case "ssh-keygen":
		res, err = generateKeyPairSSHKeygen(stagedPriv, passphrase)
	}
	if err != nil {
		return KeyPairResult{}, err
	}

	finalPub := publicKeyPathFor(resolvedPath)
	if err := os.Rename(res.PrivateKeyPath, resolvedPath); err != nil {
		return KeyPairResult{}, fmt.Errorf("cannot move private key into place: %w", err)
	}
	if err := os.Rename(res.PublicKeyPath, finalPub); err != nil {
		return KeyPairResult{}, fmt.Errorf("cannot move public key into place: %w", err)
	}

	res.PrivateKeyPath = resolvedPath
	res.PublicKeyPath = finalPub
	return res, nil
}

// generateKeyPairGo uses the Go standard library to produce an unencrypted
// RSA-2048 PKCS#8 private key and a PKIX public key. Passphrase is not supported.
func generateKeyPairGo(privateKeyPath string) (KeyPairResult, error) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return KeyPairResult{}, fmt.Errorf("key generation failed: %w", err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(privKey)
	if err != nil {
		return KeyPairResult{}, fmt.Errorf("PKCS8 marshal failed: %w", err)
	}
	var privBuf bytes.Buffer
	if err = pem.Encode(&privBuf, &pem.Block{Type: "PRIVATE KEY", Bytes: privDER}); err != nil {
		return KeyPairResult{}, err
	}
	if err = os.WriteFile(privateKeyPath, privBuf.Bytes(), 0600); err != nil {
		return KeyPairResult{}, fmt.Errorf("cannot write private key: %w", err)
	}

	pubDER, err := x509.MarshalPKIXPublicKey(&privKey.PublicKey)
	if err != nil {
		return KeyPairResult{}, fmt.Errorf("public key marshal failed: %w", err)
	}
	pubKeyPath := publicKeyPathFor(privateKeyPath)
	var pubBuf bytes.Buffer
	if err = pem.Encode(&pubBuf, &pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}); err != nil {
		return KeyPairResult{}, err
	}
	if err = os.WriteFile(pubKeyPath, pubBuf.Bytes(), 0644); err != nil {
		return KeyPairResult{}, fmt.Errorf("cannot write public key: %w", err)
	}
	return KeyPairResult{
		PrivateKeyPath: privateKeyPath,
		PublicKeyPath:  pubKeyPath,
		PublicKey:      stripPEMContent(pubBuf.String()),
	}, nil
}

// generateKeyPairOpenSSL uses the openssl CLI to produce a PKCS#8 private key
// (encrypted with PBES2/AES-256-CBC if passphrase is non-empty) and a PKIX
// public key. The passphrase is passed via environment variable so it does not
// appear in process argument listings.
func generateKeyPairOpenSSL(privateKeyPath, passphrase string) (KeyPairResult, error) {
	tool, err := exec.LookPath("openssl")
	if err != nil {
		return KeyPairResult{}, fmt.Errorf("openssl not found in PATH")
	}

	// Step 1: generate raw RSA-2048 key (piped, never saved to disk).
	rawPEM, err := exec.Command(tool, "genrsa", "2048").Output()
	if err != nil {
		return KeyPairResult{}, fmt.Errorf("openssl genrsa failed: %w", err)
	}

	// Step 2: convert to PKCS#8 and write to privateKeyPath.
	// -v2 aes-256-cbc forces PBES2/PBKDF2/AES-256-CBC so LibreSSL (macOS
	// /usr/bin/openssl) does not default to legacy PBES1 pbeWithMD5AndDES-CBC,
	// which youmark/pkcs8 rejects and which uses weak single-DES + MD5.
	pkcs8Args := []string{"pkcs8", "-topk8", "-inform", "PEM", "-outform", "PEM", "-out", privateKeyPath}
	if passphrase != "" {
		pkcs8Args = append(pkcs8Args, "-v2", "aes-256-cbc", "-passout", "env:"+opensslPassEnvVar)
	} else {
		pkcs8Args = append(pkcs8Args, "-nocrypt")
	}
	pkcs8Cmd := exec.Command(tool, pkcs8Args...)
	pkcs8Cmd.Stdin = bytes.NewReader(rawPEM)
	if passphrase != "" {
		pkcs8Cmd.Env = append(os.Environ(), opensslPassEnvVar+"="+passphrase)
	}
	if out, err2 := pkcs8Cmd.CombinedOutput(); err2 != nil {
		return KeyPairResult{}, fmt.Errorf("openssl pkcs8 failed: %s", strings.TrimSpace(string(out)))
	}
	_ = os.Chmod(privateKeyPath, 0600)

	// Step 3: extract public key.
	pubKeyPath := publicKeyPathFor(privateKeyPath)
	rsaArgs := []string{"rsa", "-in", privateKeyPath, "-pubout", "-out", pubKeyPath}
	if passphrase != "" {
		rsaArgs = append(rsaArgs, "-passin", "env:"+opensslPassEnvVar)
	}
	rsaCmd := exec.Command(tool, rsaArgs...)
	if passphrase != "" {
		rsaCmd.Env = append(os.Environ(), opensslPassEnvVar+"="+passphrase)
	}
	if out, err2 := rsaCmd.CombinedOutput(); err2 != nil {
		return KeyPairResult{}, fmt.Errorf("openssl rsa pubout failed: %s", strings.TrimSpace(string(out)))
	}

	pubPEM, err := os.ReadFile(pubKeyPath)
	if err != nil {
		return KeyPairResult{}, fmt.Errorf("cannot read public key: %w", err)
	}
	return KeyPairResult{
		PrivateKeyPath: privateKeyPath,
		PublicKeyPath:  pubKeyPath,
		PublicKey:      stripPEMContent(string(pubPEM)),
	}, nil
}

// generateKeyPairSSHKeygen uses ssh-keygen to produce an RSA-2048 private key
// in PKCS#8 PEM format (-m PKCS8, falling back to -m PEM on older OpenSSH
// builds that predate -m PKCS8) and converts the public key to PKCS#8 PEM
// format suitable for Snowflake. Because callers invoke this in a private
// staging directory, the intermediate OpenSSH .pub file never lands in the
// user's target directory and is cleaned up automatically.
//
// Note: unlike OpenSSL (which reads the passphrase from env:), ssh-keygen has
// no non-interactive env/fd passphrase option, so -N passes the passphrase via
// argv and it may briefly appear in local process listings while running.
func generateKeyPairSSHKeygen(privateKeyPath, passphrase string) (KeyPairResult, error) {
	if passphrase != "" && len(passphrase) < sshKeygenMinPassphraseLen {
		return KeyPairResult{}, fmt.Errorf("ssh-keygen requires a passphrase of at least %d characters (or leave blank for no passphrase)", sshKeygenMinPassphraseLen)
	}
	tool, err := exec.LookPath("ssh-keygen")
	if err != nil {
		return KeyPairResult{}, fmt.Errorf("ssh-keygen not found in PATH")
	}

	sshPubPath := privateKeyPath + ".pub"

	// Generate RSA-2048 key pair in PKCS#8 PEM format so it loads in Snowflake
	// and Thaw (OpenSSH >= 7.8 defaults to "BEGIN OPENSSH PRIVATE KEY" without -m).
	genArgs := []string{"-t", "rsa", "-b", "2048", "-m", "PKCS8", "-f", privateKeyPath, "-N", passphrase}
	if out, err2 := exec.Command(tool, genArgs...).CombinedOutput(); err2 != nil {
		lowerOut := strings.ToLower(string(out))
		if strings.Contains(lowerOut, "invalid format") || strings.Contains(lowerOut, "unknown key format") {
			// Older OpenSSH builds (e.g. legacy Windows 10) lack -m PKCS8; fall
			// back to -m PEM (PKCS#1), which Snowflake and loadPrivateKey accept.
			_ = os.Remove(privateKeyPath)
			_ = os.Remove(sshPubPath)
			fallbackArgs := []string{"-t", "rsa", "-b", "2048", "-m", "PEM", "-f", privateKeyPath, "-N", passphrase}
			if out2, err3 := exec.Command(tool, fallbackArgs...).CombinedOutput(); err3 != nil {
				return KeyPairResult{}, fmt.Errorf("ssh-keygen failed: %s", strings.TrimSpace(string(out2)))
			}
		} else {
			return KeyPairResult{}, fmt.Errorf("ssh-keygen failed: %s", strings.TrimSpace(string(out)))
		}
	}
	_ = os.Chmod(privateKeyPath, 0600)

	// Convert the OpenSSH public key to PKCS#8 PEM format for Snowflake.
	pubPEMBytes, err := exec.Command(tool, "-e", "-m", "pkcs8", "-f", sshPubPath).Output()
	if err != nil {
		return KeyPairResult{}, fmt.Errorf("ssh-keygen public key export failed: %w", err)
	}
	pubKeyPath := publicKeyPathFor(privateKeyPath)
	if err = os.WriteFile(pubKeyPath, pubPEMBytes, 0644); err != nil {
		return KeyPairResult{}, fmt.Errorf("cannot write public key: %w", err)
	}
	return KeyPairResult{
		PrivateKeyPath: privateKeyPath,
		PublicKeyPath:  pubKeyPath,
		PublicKey:      stripPEMContent(string(pubPEMBytes)),
	}, nil
}

// stripPEMContent returns the base64 payload of a PEM block with all header,
// footer, and blank lines removed — the format expected by ALTER USER SET RSA_PUBLIC_KEY.
func stripPEMContent(pemStr string) string {
	var lines []string
	for _, line := range strings.Split(pemStr, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "-----") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}
