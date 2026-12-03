# Release Verification & Updater Key Management

Thaw publishes cryptographically signed SHA-256 verification manifests for every GitHub Release so both the Wails v3 in-app self-updater (issue #463) and end users can verify downloaded binaries before installation.

---

## Published verification artifacts

Every GitHub Release (published exclusively by `.github/workflows/manual-release.yml`) attaches two complementary verification sets:

| File | Scope | Signing scheme | Consumers |
|------|-------|----------------|-----------|
| `SHA256SUMS` | All 14 release assets across all 6 platform/arch targets | — | Wails v3 `providers/github` (`ChecksumAsset: "SHA256SUMS"`), `sha256sum -c`, `shasum -a 256 -c` |
| `SHA256SUMS.sig` | Exact bytes of `SHA256SUMS` | Raw 64-byte detached Ed25519 signature | Thaw's PR 2 signing-aware provider wrapper (verifies manifest authenticity before trusting any entry); manual verification via OpenSSL 3 `pkeyutl -verify -rawin` or `scripts/sign_release.go verify` |
| `SHA256SUMS.ed25519` | Each of the 14 assets individually (`<base64-sig>  <filename>`) | Raw Ed25519 over each asset's raw 32-byte SHA-256 digest | Thaw's PR 2 signing-aware provider wrapper (populates `Release.Verification.Signature` + `SignatureAlgo: "ed25519"` for Wails v3 `pkg/updater`'s fail-closed `ed25519Verifier` + pinned `updater.Config.PublicKey`) |
| `checksums.txt` + `checksums.txt.sig` | All 8 Linux assets (`amd64` + `arm64`) | Armored detached GPG (`releases@technarion.com`) | Preserved for backwards compatibility with existing Linux manual verification scripts |

### Covered release matrix (6 targets, 14 assets)

In `.github/workflows/manual-release.yml` (production releases), checksums are computed strictly **after** platform code signing, notarization/stapling, and packaging so every digest covers the exact shipped bytes (in `.github/workflows/build.yml` dry-run builds, macOS `.app` bundles are ad-hoc signed, Windows binaries are left unsigned, Linux checksums use an ephemeral GPG key, and artifacts are never published to GitHub Releases):

| Target | Runner | Assets in `SHA256SUMS` | Computed after (`manual-release.yml`) |
|--------|--------|------------------------|---------------------------------------|
| `darwin/arm64` | `macos-latest` | `thaw-<V>-darwin-arm64.zip` | Developer ID `codesign` + `notarytool` + `stapler` + `ditto` |
| `darwin/amd64` | `macos-15-large` | `thaw-<V>-darwin-amd64.zip` | Developer ID `codesign` + `notarytool` + `stapler` + `ditto` |
| `windows/amd64` | `windows-latest` | `thaw-<V>-windows-amd64-installer.exe`, `thaw-<V>-windows-amd64-portable.exe` | Azure Trusted Signing of `thaw.exe`, NSIS packaging, and Azure Trusted Signing of installer |
| `windows/arm64` | `windows-latest` | `thaw-<V>-windows-arm64-installer.exe`, `thaw-<V>-windows-arm64-portable.exe` | Azure Trusted Signing of `thaw.exe`, NSIS packaging, and Azure Trusted Signing of installer |
| `linux/amd64` | `ubuntu-24.04` | `thaw-<V>-linux-amd64`, `.AppImage`, `.deb`, `.rpm` | `wails3 task linux:package` + `.desktop` / `.deb` validation |
| `linux/arm64` | `ubuntu-24.04-arm` | `thaw-<V>-linux-arm64`, `.AppImage`, `.deb`, `.rpm` | `wails3 task linux:package` + `.desktop` / `.deb` validation |

All entries in `SHA256SUMS` and `SHA256SUMS.ed25519` are deterministically sorted by ASCII filename (`LC_ALL=C`) with LF line endings and two-space field separators (`<value>  <filename>`).

### Why both `SHA256SUMS.sig` and `SHA256SUMS.ed25519` exist (and how PR 2 consumes them)

1. **Stock `providers/github` limitation in Wails v3.1.0:** Wails v3.1.0's built-in `pkg/updater/providers/github` only populates `Release.Verification.Digest` from `ChecksumAsset` (`SHA256SUMS`); it does **not** fetch signatures or populate `Release.Verification.Signature`. When `updater.Config.PublicKey` is pinned, Wails's `runVerification` fails closed and rejects any release without a `Signature`.
2. **Thaw's signing-aware provider wrapper (PR 2):** `SHA256SUMS.ed25519` is Thaw's own compact sidecar format whose cryptographic primitive (`ed25519.Sign(priv, sha256Digest)`) directly matches Wails v3's `ed25519Verifier` (`ed25519.Verify(pub, computedSHA256Digest, sig)`), while keeping the GitHub Release asset list clean (and Wails's `github.DefaultAssetMatcher` automatically ignores all `SHA256SUMS.*` files). PR 2 must wrap `providers/github` so that during `Check`:
   - It fetches `SHA256SUMS` and `SHA256SUMS.sig` and **verifies `SHA256SUMS.sig` under the pinned public key before trusting any line in `SHA256SUMS`**. Because per-asset signatures cover only the raw 32-byte digest, verifying `SHA256SUMS.sig` first is essential to bind every versioned, platform/arch-qualified filename to its digest and prevent cross-architecture or older-release replay swaps.
   - It populates `Release.Verification` with the verified asset's `Digest` (`"sha256"`) and `Signature` (`"ed25519"`) from `SHA256SUMS.ed25519`, allowing Wails v3's own `runVerification` + fail-closed `updater.Config.PublicKey` to verify the streaming download bytes natively before installation.
3. **Domain separation:** `SHA256SUMS` is always a multi-line ASCII manifest (~1.3 KB), whereas per-asset digest signatures sign strictly 32-byte SHA-256 digests, preventing cross-context signature reuse.

---

## CI pipeline architecture & security invariants

### Single release publisher vs dry-run workflow

- **`.github/workflows/manual-release.yml` (sole release publisher):** runs `semantic-release`, builds and signs all 6 targets, uploads binaries to the GitHub Release, GPG-signs `checksums.txt` (`checksums` job), and runs `release-verification` to sign and attach `SHA256SUMS`, `SHA256SUMS.sig`, and `SHA256SUMS.ed25519`. All four jobs (`release`, `build`, `checksums`, `release-verification`) declare `environment: release` so every production signing credential (`APPLE_*`, `AZURE_*`, `GPG_*`, `UPDATER_SIGNING_KEY`) stays isolated inside the protected `release` environment rather than repository-wide secrets.
  - **Protected environment approval cadence:** Because `release`, `build`, `checksums`, and `release-verification` all run in `environment: release`, required reviewers approve each stage (`release` before tagging, the `build` matrix before signing binaries, and `checksums` + `release-verification` together once the build matrix finishes). Per-target checksum fragments are retained for **14 days** (`retention-days: 14`) so waiting for approval or re-running signing jobs never loses fragments.
- **`.github/workflows/build.yml` (dry-run only):** triggers exclusively on `workflow_dispatch`, uses read-only `permissions: contents: read`, never pushes to GitHub Releases, and never accesses any production signing secret (`UPDATER_SIGNING_KEY`, `AZURE_*`, `APPLE_*`, `GPG_*`). Windows dry-run binaries remain unsigned, macOS `.app` bundles are ad-hoc signed, Linux `checksums.txt` is signed with an ephemeral GPG key (`checksums.ephemeral.gpg.pub`), and `SHA256SUMS` is signed with an ephemeral Ed25519 key (`scripts/sign_release.go sign -ephemeral`, uploading `SHA256SUMS.ephemeral.pub`). Keeping `build.yml` dry-run only eliminates both unreviewed-branch secret exposure and any dual-publish race on GitHub Releases.

### Two-stage verification pipeline

1. **Per-target fragment upload (inside `build`):**
   - macOS legs upload `release-checksums-darwin-<arch>` (`checksums-darwin-<arch>.txt` via `shasum -a 256`).
   - Windows legs upload `release-checksums-windows-<arch>` (`checksums-windows-<arch>.txt` via PowerShell `Get-FileHash -Algorithm SHA256`, UTF-8 without BOM, pure LF).
   - Linux legs continue uploading `linux-checksums-<arch>` (`checksums-linux-<arch>.txt` via `sha256sum`).
2. **Post-matrix signing jobs:**
   - **`checksums` (Linux GPG):** runs with `if: ${{ !cancelled() }}` so an unrelated macOS/Windows failure never drops GPG-signed Linux checksums (`checksums.txt` + `checksums.txt.sig`). In `manual-release.yml`, it runs inside `environment: release` and receives only `GPG_PRIVATE_KEY` and `GPG_PASSPHRASE` (in `build.yml`, it signs with an ephemeral GPG key).
   - **`release-verification` (unified `SHA256SUMS` + Ed25519):**
     - **Strict completeness gate:** depends on `build` with **no** `!cancelled()` override — if any of the 6 platform/arch legs fails, no incomplete `SHA256SUMS` is ever signed or attached.
     - **Environment-scoped signing secret:** in `manual-release.yml`, `release-verification` declares `environment: release`, ensuring `UPDATER_SIGNING_KEY` is stored as a protected environment secret rather than a repository secret accessible from unreviewed branches.
     - **Least-privilege permissions:** `manual-release.yml` declares only `permissions: contents: write` on `release-verification` (and `build.yml` stays `contents: read` throughout); checkout sets `persist-credentials: false`.
     - **Zero third-party signing dependencies:** `scripts/sign_release.go` uses only the Go standard library (`crypto/ed25519`, `crypto/x509`, `crypto/sha256`, `encoding/pem`), and `actions/setup-go` sets `cache: false` so untrusted Go module caches are never restored into the signing job.
     - **Cross-target tamper resistance:** `scripts/sign_release.go` reads only the 6 named fragment files and asserts each fragment contributes **exactly** its own platform/arch assets (preventing one matrix runner from injecting or spoofing another runner's checksum) and that all 14 assets are present with valid lowercase 64-hex digests and zero duplicates.
     - **Dual verification before publish:** `scripts/sign_release.go sign` self-verifies all 3 output files from disk, followed by an independent `scripts/sign_release.go verify -pub-file ...` pass and an OpenSSL 3 cross-check (`openssl pkeyutl -verify -pubin -rawin`).

Guard tests in `e2e/release_verification_test.go` (run on every `go test ./...`) enforce these workflow invariants — including single-publisher isolation, zero production signing secrets in `build.yml` or any non-release workflow, and `environment: release` scoping on every signing job in `manual-release.yml` — and test `scripts/sign_release.go` against missing secrets, non-PEM keys, key mismatches, missing/spoofed fragments, and tampered manifests/signatures.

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

### 2. Configure GitHub Actions `release` environment secrets

In **Repository → Settings → Environments → `release`** (NOT repository-wide secrets — a repository secret can be read by any branch workflow in the repo):

| Scope | Kind | Name(s) | Purpose |
|-------|------|---------|---------|
| Environment `release` | Secret | `UPDATER_SIGNING_KEY` | Raw PKCS#8 PEM contents of `updater.key` (`-----BEGIN PRIVATE KEY-----...`). `manual-release.yml` cross-checks it against the committed `updater.key.pub` via `-expected-pub-file updater.key.pub` and fails closed if unset or mismatched. |
| Environment `release` | Secrets | `APPLE_CERTIFICATE_BASE64`, `APPLE_CERTIFICATE_PASSWORD`, `APPLE_ID`, `APPLE_APP_SPECIFIC_PASSWORD`, `APPLE_TEAM_ID` | macOS Developer ID code signing and Apple notarization (`build` job). |
| Environment `release` | Secrets | `AZURE_CLIENT_ID`, `AZURE_CLIENT_SECRET`, `AZURE_TENANT_ID` | Windows Azure Trusted Signing (`build` job). |
| Environment `release` | Secrets | `GPG_PRIVATE_KEY`, `GPG_PASSPHRASE` | Linux `checksums.txt` GPG signing as `releases@technarion.com` (`checksums` job). |

### 3. Protect signing access

- **Protected `release` environment:** Keep **Required reviewers** (repo admins) and **Deployment branches and tags** (restricted to `main` / `v*` tags) configured on the `release` environment so unreviewed branches can never obtain any production signing secret (`UPDATER_SIGNING_KEY`, `APPLE_*`, `AZURE_*`, `GPG_*`).
- **Never store production signing secrets at repository scope:** After migrating secrets into `release`, remove any legacy repository-wide copies so branch workflows cannot read them.
- **Never share keys across environments:** Use `build.yml` (`workflow_dispatch`, which uses only unsigned Windows builds, ad-hoc macOS bundles, and ephemeral GPG/Ed25519 keys) for branch dry-runs.

### 4. Key rotation & compromise response

Because shipped clients pin the public key at build time (`updater.Config.PublicKey`), rotating the signing key requires care:

- **Planned rotation:**
  1. Generate a new Ed25519 keypair (`updater-v2.key` / `updater-v2.key.pub`).
  2. Ship a transition release signed by the **old** key that embeds the **new** public key (or supports both keys in a transition window if needed) so existing users upgrade cleanly onto the new trust root.
  3. Update `UPDATER_SIGNING_KEY` and `UPDATER_PUBLIC_KEY` on the `release` environment once the transition release is published.
- **Suspected private key compromise:**
  1. Immediately revoke/replace `UPDATER_SIGNING_KEY` on the `release` environment and audit recent releases/tags.
  2. Replace the pinned public key in source (`main`), publish a security advisory instructing users to download the new release manually from GitHub Releases, and sign all subsequent releases with the new key.

---

## Manual verification

> **Public key availability:** Thaw's release Ed25519 public key is committed at repo root ([`updater.key.pub`](../../updater.key.pub)) and compiled directly into the application binary (`internal/updater.PinnedPublicKeyPEM`). `.github/workflows/manual-release.yml` pins `-expected-pub-file updater.key.pub` so CI refuses to sign if `UPDATER_SIGNING_KEY` does not match the committed key, and `TestPinnedUpdaterPublicKeyMatchesRepoFile` in `e2e/release_verification_test.go` guards against drift between the binary and `updater.key.pub`. Unified `SHA256SUMS*` assets are published starting with the first release after `v0.10.1`; earlier releases ship Linux GPG `checksums.txt` only.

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
  -pub-file updater.key.pub \
  -check-files
```

### Verify Linux artifacts with GPG (backwards compatibility)

```bash
gpg --verify checksums.txt.sig checksums.txt
sha256sum --ignore-missing -c checksums.txt
```
