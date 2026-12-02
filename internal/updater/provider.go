// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !mas

package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
	wailsgithub "github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const (
	checksumsAssetName = "SHA256SUMS"
	manifestSigName    = "SHA256SUMS.sig"
	ed25519SigsName    = "SHA256SUMS.ed25519"

	maxManifestBytes  = 1 << 20 // 1 MiB cap for SHA256SUMS / SHA256SUMS.ed25519
	maxSignatureBytes = 128     // raw Ed25519 signature is exactly 64 bytes
	defaultCheckWait  = 30 * time.Second
)

// SignedProviderConfig configures SignedGitHubProvider.
type SignedProviderConfig struct {
	// Repository is "owner/repo". Defaults to Repository ("Technarion-Oy/thaw").
	Repository string
	// BaseURL optionally overrides https://api.github.com (used by unit tests).
	BaseURL string
	// Token is an optional GitHub token.
	Token string
	// PublicKey is the pinned Ed25519 public key (PKIX PEM or raw 32 bytes).
	// Required — NewSignedGitHubProvider fails closed if missing or invalid.
	PublicKey []byte
	// InstallMode selects the platform/packaging AssetMatcher.
	InstallMode InstallMode
	// AssetMatcher optionally overrides AssetMatcherFor(InstallMode).
	AssetMatcher wailsgithub.AssetMatcher
	// HTTPClient optionally overrides NewProxyHTTPClient().
	HTTPClient *http.Client
	// RequestTimeout bounds metadata & sidecar HTTP requests during Check.
	// Zero defaults to 30 seconds.
	RequestTimeout time.Duration
}

// SignedGitHubProvider wraps Wails v3's stock GitHub Releases provider with
// fail-closed Ed25519 manifest and per-artifact signature verification:
//  1. Verifies SHA256SUMS.sig against the exact SHA256SUMS bytes under the
//     pinned build-time Ed25519 public key BEFORE trusting any digest line
//     (binding versioned, platform/arch-qualified filenames to their digests).
//  2. Enforces that the selected artifact's filename belongs to the claimed
//     release version ("thaw-<version>-...") to block cross-version replay.
//  3. Cross-checks the verified SHA-256 digest against Wails's ChecksumAsset
//     digest and populates Release.Verification with both Digest ("sha256")
//     and Signature ("ed25519") from SHA256SUMS.ed25519 (pre-verified against
//     the pinned key) so Wails v3's streaming runVerification verifies the
//     downloaded bytes natively before installation.
type SignedGitHubProvider struct {
	mu             sync.Mutex
	inner          *wailsgithub.Provider
	client         *http.Client
	token          string
	pubKey         ed25519.PublicKey
	requestTimeout time.Duration

	// lastAssets captures the full asset slice seen by the AssetMatcher during
	// the currently executing Check call (guarded by mu).
	lastAssets []wailsgithub.ReleaseAsset
}

// NewDefaultSignedProvider constructs the production SignedGitHubProvider for
// Technarion-Oy/thaw with the build-time pinned Ed25519 public key and
// go-ieproxy HTTP fallback transport.
func NewDefaultSignedProvider(mode InstallMode) (wailsupdater.Provider, error) {
	return NewSignedGitHubProvider(SignedProviderConfig{
		Repository:  Repository,
		PublicKey:   PinnedPublicKeyPEMBytes(),
		InstallMode: mode,
	})
}

// NewSignedGitHubProvider constructs a SignedGitHubProvider, failing closed if
// PublicKey is missing or invalid.
func NewSignedGitHubProvider(cfg SignedProviderConfig) (*SignedGitHubProvider, error) {
	pubKey, err := ParseEd25519PublicKey(cfg.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("updater: pinned public key required: %w", err)
	}
	repo := strings.TrimSpace(cfg.Repository)
	if repo == "" {
		repo = Repository
	}
	client := cfg.HTTPClient
	if client == nil {
		client = NewProxyHTTPClient()
	}
	timeout := cfg.RequestTimeout
	if timeout <= 0 {
		timeout = defaultCheckWait
	}
	matcher := cfg.AssetMatcher
	if matcher == nil {
		matcher = AssetMatcherFor(cfg.InstallMode)
	}

	p := &SignedGitHubProvider{
		client:         client,
		token:          cfg.Token,
		pubKey:         pubKey,
		requestTimeout: timeout,
	}

	capturingMatcher := func(req wailsupdater.CheckRequest, assets []wailsgithub.ReleaseAsset) int {
		p.lastAssets = append([]wailsgithub.ReleaseAsset(nil), assets...)
		return matcher(req, assets)
	}

	inner, err := wailsgithub.New(wailsgithub.Config{
		Repository:    repo,
		Token:         cfg.Token,
		BaseURL:       cfg.BaseURL,
		AssetMatcher:  capturingMatcher,
		ChecksumAsset: checksumsAssetName,
		HTTPClient:    client,
	})
	if err != nil {
		return nil, err
	}
	p.inner = inner
	return p, nil
}

// Name implements wailsupdater.Provider.
func (p *SignedGitHubProvider) Name() string { return "github" }

// Check implements wailsupdater.Provider.
func (p *SignedGitHubProvider) Check(ctx context.Context, req wailsupdater.CheckRequest) (*wailsupdater.Release, error) {
	// Never treat dev or non-semver running builds as older than a release.
	// Stock Wails semver.IsNewer treats invalid semver as less than any valid
	// semver, so we enforce Thaw's dev-build invariant here first.
	if !IsValidSemver(req.CurrentVersion) {
		return nil, nil
	}

	checkCtx, cancel := context.WithTimeout(ctx, p.requestTimeout)
	defer cancel()

	p.mu.Lock()
	defer p.mu.Unlock()
	p.lastAssets = nil

	rel, err := p.inner.Check(checkCtx, req)
	if err != nil || rel == nil {
		return rel, err
	}

	// Second line of defense: verify strict Thaw semver comparison.
	if !IsNewer(rel.Version, req.CurrentVersion) {
		return nil, nil
	}

	// Bind the chosen asset filename to the claimed release version so a
	// validly signed SHA256SUMS from an older release cannot be replayed onto a
	// spoofed tag.
	expectedPrefix := "thaw-" + NormalizeVersion(rel.Version) + "-"
	if !strings.HasPrefix(rel.Artifact.Filename, expectedPrefix) {
		return nil, fmt.Errorf("updater: asset %q does not match release version %q", rel.Artifact.Filename, rel.Version)
	}

	sumsAsset, ok := findReleaseAsset(p.lastAssets, checksumsAssetName)
	if !ok {
		return nil, fmt.Errorf("updater: release %s is missing required %s manifest", rel.Version, checksumsAssetName)
	}
	sigAsset, ok := findReleaseAsset(p.lastAssets, manifestSigName)
	if !ok {
		return nil, fmt.Errorf("updater: release %s is missing required %s signature", rel.Version, manifestSigName)
	}
	edAsset, ok := findReleaseAsset(p.lastAssets, ed25519SigsName)
	if !ok {
		return nil, fmt.Errorf("updater: release %s is missing required %s signature sidecar", rel.Version, ed25519SigsName)
	}

	sumsBytes, err := p.fetchAssetBytes(checkCtx, sumsAsset.URL, maxManifestBytes)
	if err != nil {
		return nil, fmt.Errorf("updater: fetch %s: %w", checksumsAssetName, err)
	}
	sigBytes, err := p.fetchAssetBytes(checkCtx, sigAsset.URL, maxSignatureBytes)
	if err != nil {
		return nil, fmt.Errorf("updater: fetch %s: %w", manifestSigName, err)
	}
	if len(sigBytes) != ed25519.SignatureSize {
		return nil, fmt.Errorf("updater: %s has invalid signature length %d (want %d)", manifestSigName, len(sigBytes), ed25519.SignatureSize)
	}

	// CRITICAL SECURITY GATE: verify SHA256SUMS.sig under the pinned public key
	// BEFORE parsing or trusting any line in SHA256SUMS.
	if !ed25519.Verify(p.pubKey, sumsBytes, sigBytes) {
		return nil, errors.New("updater: SHA256SUMS.sig signature verification failed under pinned public key")
	}

	sumsMap, err := parseStrictSHA256SUMS(sumsBytes)
	if err != nil {
		return nil, fmt.Errorf("updater: parse verified %s: %w", checksumsAssetName, err)
	}
	digest, ok := sumsMap[rel.Artifact.Filename]
	if !ok {
		return nil, fmt.Errorf("updater: asset %q not found in verified %s", rel.Artifact.Filename, checksumsAssetName)
	}

	// Cross-check against the digest parsed by stock providers/github when present.
	if rel.Verification != nil && len(rel.Verification.Digest) > 0 {
		if subtle.ConstantTimeCompare(rel.Verification.Digest, digest) != 1 {
			return nil, fmt.Errorf("updater: %s digest mismatch between stock provider and verified manifest", rel.Artifact.Filename)
		}
	}

	edBytes, err := p.fetchAssetBytes(checkCtx, edAsset.URL, maxManifestBytes)
	if err != nil {
		return nil, fmt.Errorf("updater: fetch %s: %w", ed25519SigsName, err)
	}
	sigsMap, err := parseStrictEd25519Sidecar(edBytes)
	if err != nil {
		return nil, fmt.Errorf("updater: parse %s: %w", ed25519SigsName, err)
	}
	artifactSig, ok := sigsMap[rel.Artifact.Filename]
	if !ok {
		return nil, fmt.Errorf("updater: asset %q not found in %s", rel.Artifact.Filename, ed25519SigsName)
	}

	// Defense in depth: verify the per-artifact digest signature right now
	// before any download starts (Wails pkg/updater will verify it again over
	// the actual streaming SHA-256 digest of the downloaded bytes).
	if !ed25519.Verify(p.pubKey, digest, artifactSig) {
		return nil, fmt.Errorf("updater: per-artifact Ed25519 signature verification failed for %q", rel.Artifact.Filename)
	}

	rel.Verification = &wailsupdater.Verification{
		DigestAlgo:    "sha256",
		Digest:        digest,
		SignatureAlgo: "ed25519",
		Signature:     artifactSig,
	}
	return rel, nil
}

// Download implements wailsupdater.Provider by delegating streaming asset
// downloads to the wrapped Wails GitHub provider.
func (p *SignedGitHubProvider) Download(ctx context.Context, r *wailsupdater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	return p.inner.Download(ctx, r, dst, onProgress)
}

func (p *SignedGitHubProvider) fetchAssetBytes(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	if rawURL == "" {
		return nil, errors.New("empty asset URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if p.token != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}

	// Mirror providers/github.followAndStrip: strip Authorization on cross-host
	// redirects (e.g. api.github.com -> objects.githubusercontent.com).
	client := *p.client
	prev := client.CheckRedirect
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) > 0 && !strings.EqualFold(via[len(via)-1].URL.Host, r.URL.Host) {
			r.Header.Del("Authorization")
		}
		if prev != nil {
			return prev(r, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("sidecar exceeds maximum allowed size (%d bytes)", maxBytes)
	}
	return data, nil
}

func findReleaseAsset(assets []wailsgithub.ReleaseAsset, name string) (wailsgithub.ReleaseAsset, bool) {
	for _, a := range assets {
		if a.Name == name {
			return a, true
		}
	}
	return wailsgithub.ReleaseAsset{}, false
}

// parseStrictSHA256SUMS parses Thaw's LF-delimited `<64-hex>  <filename>`
// manifest, rejecting CRLF, malformed lines, invalid digests, and duplicates.
func parseStrictSHA256SUMS(data []byte) (map[string][]byte, error) {
	text := string(data)
	if strings.Contains(text, "\r") {
		return nil, errors.New("manifest contains unexpected CR bytes")
	}
	out := make(map[string][]byte)
	for i, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		hexDigest, name, ok := strings.Cut(line, "  ")
		if !ok || name == "" || strings.ContainsAny(name, "/\\ \t") {
			return nil, fmt.Errorf("line %d: malformed entry", i+1)
		}
		if len(hexDigest) != 64 {
			return nil, fmt.Errorf("line %d: invalid SHA-256 hex length %d", i+1, len(hexDigest))
		}
		digest, err := hex.DecodeString(hexDigest)
		if err != nil || len(digest) != 32 {
			return nil, fmt.Errorf("line %d: invalid SHA-256 hex", i+1)
		}
		if _, dup := out[name]; dup {
			return nil, fmt.Errorf("line %d: duplicate asset %q", i+1, name)
		}
		out[name] = digest
	}
	if len(out) == 0 {
		return nil, errors.New("manifest is empty")
	}
	return out, nil
}

// parseStrictEd25519Sidecar parses Thaw's LF-delimited
// `<base64-ed25519-sig>  <filename>` sidecar, rejecting CRLF, malformed lines,
// wrong signature sizes, and duplicates.
func parseStrictEd25519Sidecar(data []byte) (map[string][]byte, error) {
	text := string(data)
	if strings.Contains(text, "\r") {
		return nil, errors.New("signature sidecar contains unexpected CR bytes")
	}
	out := make(map[string][]byte)
	for i, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		sigB64, name, ok := strings.Cut(line, "  ")
		if !ok || name == "" || strings.ContainsAny(name, "/\\ \t") {
			return nil, fmt.Errorf("line %d: malformed entry", i+1)
		}
		sig, err := base64.StdEncoding.DecodeString(sigB64)
		if err != nil || len(sig) != ed25519.SignatureSize {
			return nil, fmt.Errorf("line %d: invalid Ed25519 signature for %q", i+1, name)
		}
		if _, dup := out[name]; dup {
			return nil, fmt.Errorf("line %d: duplicate asset %q", i+1, name)
		}
		out[name] = sig
	}
	if len(out) == 0 {
		return nil, errors.New("signature sidecar is empty")
	}
	return out, nil
}
