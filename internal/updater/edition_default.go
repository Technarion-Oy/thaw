// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !mas

package updater

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
)

// Enabled reports whether in-app update checks and self-updating are compiled
// into this binary. False in Mac App Store (-tags mas) builds (#845).
const Enabled = true

// PinnedPublicKeyPEM is Thaw's release Ed25519 verification public key (PKIX
// PEM), matching repo-root updater.key.pub. It is compiled into the binary as
// the sole trust anchor for SHA256SUMS.sig and SHA256SUMS.ed25519 verification
// (fail-closed in both SignedGitHubProvider and Wails v3 pkg/updater).
//
// Guarded against drift from repo-root updater.key.pub by
// TestPinnedUpdaterPublicKeyMatchesRepoFile in e2e/release_verification_test.go.
const PinnedPublicKeyPEM = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEADqYR5ufkICt0DQ5FhWEiRfgu6S/qsJUQA1kfAeztGcs=
-----END PUBLIC KEY-----
`

// PinnedPublicKeyPEMBytes returns a fresh copy of the pinned PKIX PEM public
// key bytes suitable for passing to wails updater.Config.PublicKey.
func PinnedPublicKeyPEMBytes() []byte {
	return []byte(PinnedPublicKeyPEM)
}

// PinnedPublicKey parses and returns the pinned 32-byte Ed25519 public key.
func PinnedPublicKey() (ed25519.PublicKey, error) {
	return ParseEd25519PublicKey([]byte(PinnedPublicKeyPEM))
}

// ParseEd25519PublicKey parses either a raw 32-byte Ed25519 public key or a
// PKIX PEM-encoded Ed25519 public key (the format produced by
// `wails3 updater genkey`).
func ParseEd25519PublicKey(raw []byte) (ed25519.PublicKey, error) {
	if len(raw) == 0 {
		return nil, errors.New("updater: public key is empty")
	}
	if len(raw) == ed25519.PublicKeySize {
		out := make(ed25519.PublicKey, ed25519.PublicKeySize)
		copy(out, raw)
		return out, nil
	}
	der := raw
	if block, _ := pem.Decode(raw); block != nil {
		if block.Type != "PUBLIC KEY" {
			return nil, fmt.Errorf("updater: unexpected PEM block type %q (want PUBLIC KEY)", block.Type)
		}
		der = block.Bytes
	}
	pubAny, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("updater: parse Ed25519 public key: %w", err)
	}
	pub, ok := pubAny.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("updater: expected Ed25519 public key, got %T", pubAny)
	}
	if len(pub) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("updater: invalid Ed25519 public key length %d", len(pub))
	}
	return pub, nil
}
