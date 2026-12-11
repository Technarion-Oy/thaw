# internal/keypair

> RSA-2048 key-pair generation (Go crypto, openssl, or ssh-keygen) for Snowflake key-pair authentication.

## Responsibility

Local key *generation* only. Generates an RSA-2048 key pair using one of three
selectable methods, writes the private and public key files to disk, and returns
a `KeyPairResult` containing the file paths plus the public key payload stripped
of PEM headers — the exact format required by Snowflake's
`ALTER USER ... SET RSA_PUBLIC_KEY = '...'`.

Also provides `CheckAvailableKeyTools` to discover which generation methods are
available on the current system.

Registration SQL lives elsewhere: the `ALTER USER ... SET/UNSET RSA_PUBLIC_KEY[_2]`
statement is built by `internal/users.BuildAlterUserPropertySQL` (properties
`rsaPublicKey` / `rsaPublicKey2`), so there is exactly one SQL builder for it and
this package keeps a single responsibility.

## Key files

| File | Purpose |
|------|---------|
| `doc.go` | Package doc + `thaw:domain` annotation (Object Browser & Administration) |
| `keypair.go` | `KeyPairResult`, `ErrKeyFilesExist`, `CheckAvailableKeyTools`, `ExpandKeyPath`, `ExistingKeyFiles`, `GenerateKeyPair`, three private generators, `stripPEMContent` |
| `keypair_test.go` | Unit tests for key generation |

## Key types & functions

### `KeyPairResult`
```go
type KeyPairResult struct {
    PrivateKeyPath string `json:"privateKeyPath"`
    PublicKeyPath  string `json:"publicKeyPath"`
    PublicKey      string `json:"publicKey"` // base64 only, no PEM headers
}
```
`PublicKey` is ready to paste into `ALTER USER ... SET RSA_PUBLIC_KEY = '...'`
or copy from the UI.

### `CheckAvailableKeyTools() []string`
Returns `["go"]` always, plus `"openssl"` and/or `"ssh-keygen"` when those
executables are found on `PATH` via `exec.LookPath`. Called on startup to populate
the key-generation method selector in the UI.

### `ExpandKeyPath(path string) (string, error)`
Expands a leading `~` (`~/...` or `~\...`) to the user's home directory and
resolves relative paths to an absolute path. Shared with `internal/snowflake.loadPrivateKey`.

### `ExistingKeyFiles(method, privateKeyPath string) []string`
Expands `privateKeyPath` via `ExpandKeyPath` and returns any target files
(`resolvedPath`, `<stem>_pub.pem`) that already exist on disk as a non-nil slice
so the UI can prompt for confirmation before overwriting.

### `GenerateKeyPair(method, privateKeyPath, passphrase string, overwrite bool) (KeyPairResult, error)`
Expands a leading `~` and resolves `privateKeyPath` to an absolute path via `ExpandKeyPath` (returning the resolved absolute paths in `KeyPairResult`), checks for existing target files when `overwrite` is `false` (returning `ErrKeyFilesExist` without modifying disk), and dispatches to one of three generators:

| `method` | Implementation | Passphrase support | Private key format |
|----------|---------------|-------------------|--------------------|
| `"go"` | `crypto/rsa` + `x509.MarshalPKCS8PrivateKey` | No | PKCS#8 PEM |
| `"openssl"` | `openssl genrsa` piped to `openssl pkcs8 -topk8 -v2 aes-256-cbc` | Yes (PBES2 / AES-256-CBC) | PKCS#8 PEM |
| `"ssh-keygen"` | `ssh-keygen -t rsa -b 2048 -m PKCS8` (fallback `-m PEM`) + PEM export | Yes (min 5 chars) | PKCS#8 PEM |

All generators:
- Create the parent directory with `0700` permissions if absent.
- Write the private key with `0600` permissions (on Unix/macOS; Windows `os.Chmod` does not enforce ACL restrictions).
- Write the public key as `<privateKeyPath_without_ext>_pub.pem` with `0644`.
- Stage generation in a temporary directory inside `filepath.Dir(resolvedPath)` and rename the completed files into place only after all steps succeed, so failed runs leave no orphan files, never destroy any pre-existing key on disk, and `ssh-keygen` never blocks on an interactive `(y/n)?` prompt.

### `stripPEMContent(pemStr string) string`
Removes `-----BEGIN/END ...-----` header/footer lines and blank lines from a PEM
string, returning the concatenated base64 payload as a single string.

## Patterns & integration (thin-delegator)

```go
// internal/app/users.go (illustrative)
func (s *AccountService) CheckKeyPairFilesExist(method, path string) []string {
    return keypair.ExistingKeyFiles(method, path)
}

func (s *AccountService) GenerateKeyPair(method, path, passphrase string, overwrite bool) (keypair.KeyPairResult, error) {
    return keypair.GenerateKeyPair(method, path, passphrase, overwrite)
}
```

Registering the generated (or pasted) public key with a user is not a keypair
IPC — the frontend calls `AlterUserProperty(name, "rsaPublicKey"|"rsaPublicKey2",
value)`, which routes to `internal/users.BuildAlterUserPropertySQL`.

`GenerateKeyPair` does not require a live Snowflake connection. It only touches
the local filesystem and (for `openssl`/`ssh-keygen`) spawns subprocess. The
`*AccountService` delegator does not nil-check `client` before calling it.

## Gotchas

- The `"go"` method does not support passphrases — the passphrase parameter is
  silently ignored. Callers should communicate this limitation to the user in the
  UI (the method selector should hide the passphrase field when `"go"` is selected).
- The `"openssl"` method generates a raw RSA key with `openssl genrsa` and pipes
  it in-memory to `openssl pkcs8 -topk8 -v2 aes-256-cbc`. The explicit `-v2 aes-256-cbc`
  cipher flag is required so stock macOS LibreSSL emits PBES2/AES-256-CBC instead of
  legacy PBES1 (`pbeWithMD5AndDES-CBC`), which `youmark/pkcs8` rejects. Passphrases are
  passed via `-passout env:THAW_KEY_PASSPHRASE` / `-passin env:THAW_KEY_PASSPHRASE`
  rather than `argv` so they do not appear in process listings.
- The `"ssh-keygen"` method passes `-m PKCS8` (falling back to `-m PEM` on older
  OpenSSH builds that predate `-m PKCS8`) so the private key is Snowflake-compatible
  PKCS#8 PEM rather than OpenSSH's default `BEGIN OPENSSH PRIVATE KEY` format. With
  `-m PKCS8`, `ssh-keygen` enforces a minimum passphrase length of 5 characters (or
  empty for unencrypted). Because generation runs in a temporary staging directory,
  the intermediate OpenSSH `<path>.pub` file is discarded automatically and never
  touches the target directory. Unlike `openssl` (`env:THAW_KEY_PASSPHRASE`),
  `ssh-keygen` has no non-interactive env/fd passphrase option, so `-N` still passes
  the passphrase via `argv` (briefly visible in local process listings while running).
- `os.Chmod(0600)` restricts file permissions on Unix/macOS only; on Windows, access
  follows the parent folder's ACLs.
- `stripPEMContent` joins all non-header lines without any separator, producing
  a single unbroken base64 string. Snowflake's `RSA_PUBLIC_KEY` parameter accepts
  this format, but some PEM validators expect 64-character line breaks.
