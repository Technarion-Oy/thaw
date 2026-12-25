// SPDX-License-Identifier: GPL-3.0-or-later

package snowflake

import "testing"

func TestAccountIdentityMatchesRow(t *testing.T) {
	id := AccountIdentity{
		OrganizationName: "MYORG",
		AccountName:      "PROD_ACCT",
		AccountLocator:   "XY12345",
	}

	cases := []struct {
		name              string
		id                AccountIdentity
		org, acct, loc    string
		want              bool
	}{
		{"exact match", id, "MYORG", "PROD_ACCT", "XY12345", true},
		{"case-insensitive match", id, "myorg", "prod_acct", "xy12345", true},
		{"different locator same org", id, "MYORG", "DR_ACCT", "AB99999", false},
		{"different org same locator", id, "OTHERORG", "PROD_ACCT", "XY12345", false},
		{"fallback to account name when locator missing", id, "MYORG", "PROD_ACCT", "", true},
		{"fallback mismatch on account name", id, "MYORG", "DR_ACCT", "", false},
		{"empty identity fails closed", AccountIdentity{}, "MYORG", "PROD_ACCT", "XY12345", false},
		{"empty row fails closed", id, "", "", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.id.MatchesRow(tc.org, tc.acct, tc.loc); got != tc.want {
				t.Errorf("MatchesRow(%q, %q, %q) = %v, want %v", tc.org, tc.acct, tc.loc, got, tc.want)
			}
		})
	}
}
