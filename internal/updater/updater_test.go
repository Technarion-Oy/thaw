// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v1.2.3", "1.2.2", true},
		{"1.2.3", "1.2.3", false},
		{"1.2.3", "1.2.4", false},
		{"v2.0.0", "v1.9.9", true},
		{"1.10.0", "1.9.0", true}, // numeric, not lexical, comparison
		{"v1.2.0", "1.2.0", false},
		{"1.2.3", "dev", false}, // dev never counts as older
		{"not-a-version", "1.0.0", false},
		{"1.0.0", "also-bad", false},
		{"", "1.0.0", false},
		{"v1.2.3-rc1", "1.2.3", false}, // prerelease precedes the release
		{"v1.2.3", "1.2.3-rc1", true},  // release supersedes its prerelease
	}
	for _, c := range cases {
		if got := IsNewer(c.latest, c.current); got != c.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestIsValidSemver(t *testing.T) {
	valid := []string{"1.2.3", "v1.2.3", "V0.11.0", "1.0.0-rc.1"}
	for _, v := range valid {
		if !IsValidSemver(v) {
			t.Errorf("IsValidSemver(%q) = false, want true", v)
		}
	}
	invalid := []string{"", "dev", "main", "not-semver", "1.2.3.4"}
	for _, v := range invalid {
		if IsValidSemver(v) {
			t.Errorf("IsValidSemver(%q) = true, want false", v)
		}
	}
}

func TestNormalizeVersion(t *testing.T) {
	cases := map[string]string{
		"1.2.3":   "1.2.3",
		"v1.2.3":  "1.2.3",
		"V1.2.3":  "1.2.3",
		" v1.2.3": "1.2.3",
		"":        "",
	}
	for in, want := range cases {
		if got := NormalizeVersion(in); got != want {
			t.Errorf("NormalizeVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeSemver(t *testing.T) {
	cases := map[string]string{
		"1.2.3":  "v1.2.3",
		"v1.2.3": "v1.2.3",
		"V1.2.3": "v1.2.3",
		" 1.2.3": "v1.2.3",
		"":       "",
	}
	for in, want := range cases {
		if got := normalizeSemver(in); got != want {
			t.Errorf("normalizeSemver(%q) = %q, want %q", in, got, want)
		}
	}
}
