# Release Verification & Updater Key Management

Thaw publishes cryptographically signed SHA-256 verification manifests for every GitHub Release so both the Wails v3 in-app self-updater (issue #463) and end users can verify downloaded binaries before installation.

---

## Published verification artifacts

Every release attaches two complementary verification sets:

| File | Scope | Signing scheme | Consumers |
|------|-------|----------------|-----------|
| `SHA256SUMS` | All 14 release assets across all 6 platform/arch targets | — | Wails v3 `providers/github` (`ChecksumAsset: "SHA256SUMS"`), `sha256sum -c`, `shasum -a 256 -c` |
| `SHA256SUMS.sig` | Exact bytes of `SHA256SUMS` | Raw 64-byte detached Ed25519 signature | Authenticates the manifest and filename-to-digest bindings (`crypto/ed25519`, OpenSSL 3 `pkeyutl -verify -rawin`) |
| `SHA256SUMS.ed25519` | Each of the 14 assets individually (`<base64-sig>  <filename>`) | Raw Ed25519 over each asset's raw 32-byte SHA-256 digest | Wails v3 `pkg/updater` fail-closed `ed25519Verifier` with build-time pinned `updater.Config.PublicKey` |
| `checksums.txt` + `checksums.txt.sig` | All 8 Linux assets (`amd64` + `arm64`) | Armored detached GPG (`releases@technarion.com`) | Preserved for backwards compatibility with existing Linux manual verification scripts |

### Covered release matrix (6 targets, 14 assets)

Checksums are computed strictly **after** platform code signing, notarization/stapling, and packaging so every digest covers the exact shipped bytes:

| Target | Runner | Assets in `SHA256SUMS` | Computed after |
|--------|--------|------------------------|----------------|
| `darwin/arm64` | `macos-latest` | `thaw-<V>-darwin-arm64.zip` | Developer ID `codesign` + `notarytool` + `stapler` + `ditto` |
| `darwin/amd64` | `macos-15-large` | `thaw-<V>-darwin-amd64.zip` | Developer ID `codesign` + `notarytool` + `stapler` + `ditto` |
| `windows/amd64` | `windows-latest` | `thaw-<V>-windows-amd64-installer.exe`, `thaw-<V>-windows-amd64-portable.exe` | Azure Trusted Signing of `thaw.exe`, NSIS packaging, and Azure Trusted Signing of installer |
| `windows/arm64` | `windows-latest` | `thaw-<V>-windows-arm64-installer.exe`, `thaw-<V>-windows-arm64-portable.exe` | Azure Trusted Signing of `thaw.exe`, NSIS packaging, and Azure Trusted Signing of installer |
| `linux/amd64` | `ubuntu-24.04` | `thaw-<V>-linux-amd64`, `.AppImage`, `.deb`, `.rpm` | `wails3 task linux:package` + `.desktop` / `.deb` validation |
| `linux/arm64` | `ubuntu-24.04-arm` | `thaw-<V>-linux-arm64`, `.AppImage`, `.deb`, `.rpm` | `wails3 task linux:package` + `.desktop` / `.deb` validation |

All entries in `SHA256SUMS` and `SHA256SUMS.ed25519` are deterministically sorted by ASCII filename (`LC_ALL=C`) with LF line endings and two-space field separators (`<value>  <filename>`).

### Why both `SHA256SUMS.sig` and `SHA256SUMS.ed25519` exist

1. **Native Wails v3 fail-closed enforcement:** When `updater.Config.PublicKey` is pinned in the application binary, Wails v3's `pkg/updater/verify.go` (`ed25519Verifier`) enforces fail-closed verification of `ed25519.Verify(pub, computedSHA256Digest, rel.Verification.Signature)`. `SHA256SUMS.ed25519` provides the exact per-asset signature over each asset's raw 32-byte SHA-256 digest without cluttering the GitHub Release page with 14 separate `.sig` files (and Wails's `github.DefaultAssetMatcher` automatically skips any `SHA256SUMS.*` sidecar).
2. **Manifest & filename-binding authenticity:** Signing only raw binary digests cannot by itself prevent a compromised release host from swapping a legitimately signed artifact across architectures or versions. `SHA256SUMS.sig` signs the full `SHA256SUMS` manifest (which embeds the versioned, platform/arch-qualified filename next to every digest). Verifying `SHA256SUMS.sig` before trusting any line in `SHA256SUMS` binds each filename to its exact digest.
3. **Domain separation:** `SHA256SUMS` is always a multi-line ASCII manifest (~1.3 KB), whereas per-asset digest signatures sign strictly 32-byte SHA-256 digests, preventing cross-context signature reuse.

---

## CI pipeline architecture & security invariants

Both `.github/workflows/build.yml` and `.github/workflows/manual-release.yml` follow the same two-stage pipeline:

1. **Per-target fragment upload (inside `build`):**
   - macOS legs upload `release-checksums-darwin-<arch>` (`checksums-darwin-<arch>.txt` via `shasum -a 256`).
   - Windows legs upload `release-checksums-windows-<arch>` (`checksums-windows-<arch>.txt` via PowerShell `Get-FileHash -Algorithm SHA256`, UTF-8 without BOM, pure LF).
   - Linux legs continue uploading `linux-checksums-<arch>` (`checksums-linux-<arch>.txt` via `sha256sum`).
2. **Post-matrix signing jobs:**
   - **`checksums` (Linux GPG, unchanged):** runs with `if: ${{ !cancelled() }}` so an unrelated macOS/Windows failure never drops GPG-signed Linux checksums (`checksums.txt` + `checksums.txt.sig`). Only receives `GPG_PRIVATE_KEY` and `GPG_PASSPHRASE`.
   - **`release-verification` (unified `SHA256SUMS` + Ed25519):**
     - **Strict completeness gate:** depends on `build` with **no** `!cancelled()` override — if any of the 6 platform/arch legs fails, no incomplete `SHA256SUMS` is ever signed or attached.
     - **Least-privilege permissions:** declares only `permissions: contents: write` and sets `persist-credentials: false` on checkout.
     - **Zero third-party signing dependencies:** `scripts/sign_release.go` uses only the Go standard library (`crypto/ed25519`, `crypto/x509`, `crypto/sha256`, `encoding/pem`), and `actions/setup-go` sets `cache: false` so untrusted Go module caches are never restored into the signing job.
     - **Cross-target tamper resistance:** `scripts/sign_release.go` reads only the 6 named fragment files and asserts each fragment contributes **exactly** its own platform/arch assets (preventing one matrix runner from injecting or spoofing another runner's checksum) and that all 14 assets are present with valid lowercase 64-hex digests and zero duplicates.
     - **Dual verification before publish:** `scripts/sign_release.go sign` self-verifies all 3 output files from disk, followed by an independent `scripts/sign_release.go verify` pass and an OpenSSL 3 cross-check (`openssl pkeyutl -verify -pubin -rawin`).
     - **Dry-run secret isolation:** on non-tag `workflow_dispatch` runs of `build.yml`, `secrets.UPDATER_SIGNING_KEY` is never referenced or injected; the job runs `scripts/sign_release.go sign -ephemeral` with an in-memory throwaway keypair and attaches `SHA256SUMS.ephemeral.pub` alongside the workflow artifact so dry-run builds exercise the full pipeline without risking production signatures over unreviewed branch code.

Guard tests in `e2e/release_verification_test.go` (run on every `go test ./...`) enforce these workflow invariants and test `scripts/sign_release.go` against missing secrets, key mismatches, missing/spoofed fragments, and tampered manifests/signatures.

---

## Key generation & GitHub Actions secret management

### 1. Generate the release Ed25519 keypair (one-time)

Generate the keypair offline on a trusted maintainer workstation using Wails v3's CLI (which writes standard PKCS#8 PEM private / PKIX PEM public files):

```bash
wails3 updater genkey -out updater.key
```

This creates:
- `updater.key` (`0600`, PKCS#8 PEM) — **private signing key**. Never commit this file to git. Back it up immediately in the organization's hardware-backed password manager / secret vault (losing it prevents shipped apps from auto-updating).
- `updater.key.pub` (PKIX PEM) — **public verification key**. Safe to publish and pin inside Thaw's binary (`updater.Config.PublicKey`).

### 2. Configure GitHub Actions secrets & variables

In **Repository → Settings → Secrets and variables → Actions**:

| Kind | Name | Value | Required |
|------|------|-------|----------|
| Secret | `UPDATER_SIGNING_KEY` | Contents of `updater.key` (PKCS#8 PEM, or base64-encoded PKCS#8 PEM / raw 64-byte Ed25519 private key / 32-byte seed) | **Yes** for tag / release builds (job fails closed if unset) |
| Variable | `UPDATER_PUBLIC_KEY` | Contents of `updater.key.pub` (PKIX PEM) or raw 32-byte base64 public key | Recommended — when set, `scripts/sign_release.go` refuses to sign unless `UPDATER_SIGNING_KEY` derives this exact public key |

### 3. Protect signing access

- **Release environment approval:** Keep `Required reviewers` (repo admins) enabled on the `release` environment in `manual-release.yml` so every release dispatch requires explicit approval.
- **Tag protection ruleset:** Configure a GitHub repository tag ruleset protecting `v*` tags so only maintainers and the release GitHub App (`manual-release.yml`) can create or push `v*` tags. Because `build.yml` gates `secrets.UPDATER_SIGNING_KEY` behind `if: github.ref_type == 'tag'`, protecting `v*` tags prevents unreviewed branches from ever invoking the production signing key.
- **Never share keys across environments:** Use `build.yml` `workflow_dispatch` (which automatically uses `-ephemeral`) for branch dry-runs.

### 4. Key rotation & compromise response

Because shipped clients pin the public key at build time (`updater.Config.PublicKey`), rotating the signing key requires care:

- **Planned rotation:**
  1. Generate a new Ed25519 keypair (`updater-v2.key` / `updater-v2.key.pub`).
  2. Ship a transition release signed by the **old** key that embeds the **new** public key (or supports both keys in a transition window if needed) so existing users upgrade cleanly onto the new trust root.
  3. Update `UPDATER_SIGNING_KEY` and `UPDATER_PUBLIC_KEY` in GitHub Actions once the transition release is published.
- **Suspected private key compromise:**
  1. Immediately revoke/replace `UPDATER_SIGNING_KEY` in GitHub Actions and audit recent releases/tags.
  2. Replace the pinned public key in source (`main`), publish a security advisory instructing users to download the new release manually from GitHub Releases, and sign all subsequent releases with the new key.

---

## Manual verification

### Verify `SHA256SUMS` with OpenSSL 3 + `sha256sum` / `shasum`

Download the release asset, `SHA256SUMS`, `SHA256SUMS.sig`, and Thaw's Ed25519 public key (`updater.key.pub`):

```bash
# 1. Verify the detached Ed25519 signature over SHA256SUMS (OpenSSL 3+)
openssl pkeyutl -verify -pubin \
  -inkey updater.key.pub \
  -rawin \
  -in SHA256SUMS \
  -sigfile SHA256SUMS.sig

# 2. Verify the downloaded binary's SHA-256 digest
# Linux:
sha256sum --ignore-missing -c SHA256SUMS
# macOS:
shasum -a 256 --ignore-missing -c SHA256SUMS
```

### Verify all files from a checkout using Go

```bash
go run scripts/sign_release.go verify \
  -version <version> \
  -dir <download-dir> \
  -pub updater.key.pub \
  -check-files
```

### Verify Linux artifacts with GPG (backwards compatibility)

```bash
gpg --verify checksums.txt.sig checksums.txt
sha256sum --ignore-missing -c checksums.txt
```
