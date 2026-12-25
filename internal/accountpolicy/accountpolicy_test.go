// SPDX-License-Identifier: GPL-3.0-or-later

package accountpolicy

import (
	"errors"
	"strings"
	"testing"

	"thaw/internal/snowflake"
	"thaw/internal/sqlgrammar"
)

func assertValidSQL(t *testing.T, sql string) {
	t.Helper()
	v := sqlgrammar.New(sql)
	if !v.ParseTopLevel() {
		t.Fatalf("generated SQL failed sqlgrammar validation:\n%s", sql)
	}
}

func TestBuildSetAndUnsetAccountPolicySQL(t *testing.T) {
	setCases := []struct {
		params SetPolicyParams
		want   string
	}{
		{
			params: SetPolicyParams{Kind: "NETWORK", PolicyName: "CORP_NP"},
			want:   "ALTER ACCOUNT SET NETWORK_POLICY = CORP_NP",
		},
		{
			params: SetPolicyParams{Kind: "AUTHENTICATION", PolicyName: "GOV.SEC.AUTH_POL", Force: true},
			want:   "ALTER ACCOUNT SET AUTHENTICATION POLICY GOV.SEC.AUTH_POL FORCE",
		},
		{
			params: SetPolicyParams{Kind: "AUTHENTICATION", PolicyName: "GOV.SEC.AUTH_POL", UserScope: "PERSON"},
			want:   "ALTER ACCOUNT SET AUTHENTICATION POLICY GOV.SEC.AUTH_POL FOR ALL PERSON USERS",
		},
		{
			params: SetPolicyParams{Kind: "SESSION", PolicyName: "GOV.SEC.SESS_POL", UserScope: "SERVICE", Force: true},
			want:   "ALTER ACCOUNT SET SESSION POLICY GOV.SEC.SESS_POL FOR ALL SERVICE USERS FORCE",
		},
		{
			params: SetPolicyParams{Kind: "PASSWORD", PolicyName: "GOV.SEC.PWD_POL", Force: true},
			want:   "ALTER ACCOUNT SET PASSWORD POLICY GOV.SEC.PWD_POL FORCE",
		},
		{
			params: SetPolicyParams{Kind: "PACKAGES", PolicyName: "GOV.SEC.PKG_POL"},
			want:   "ALTER ACCOUNT SET PACKAGES POLICY GOV.SEC.PKG_POL",
		},
		{
			params: SetPolicyParams{Kind: "FEATURE", PolicyName: "GOV.SEC.FEAT_POL", Force: true},
			want:   "ALTER ACCOUNT SET FEATURE POLICY GOV.SEC.FEAT_POL FOR ALL APPLICATIONS FORCE",
		},
		{
			params: SetPolicyParams{Kind: "MAINTENANCE", PolicyName: "GOV.SEC.MAINT_POL", Force: true},
			want:   "ALTER ACCOUNT SET MAINTENANCE POLICY GOV.SEC.MAINT_POL FORCE FOR ALL APPLICATIONS",
		},
	}

	for _, tc := range setCases {
		sql, err := BuildSetAccountPolicySQL(tc.params)
		if err != nil {
			t.Fatalf("unexpected err for %+v: %v", tc.params, err)
		}
		if sql != tc.want {
			t.Errorf("got %q, want %q", sql, tc.want)
		}
		assertValidSQL(t, sql)
	}

	unsetCases := []struct {
		params UnsetPolicyParams
		want   string
	}{
		{UnsetPolicyParams{Kind: "NETWORK"}, "ALTER ACCOUNT UNSET NETWORK_POLICY"},
		{UnsetPolicyParams{Kind: "AUTHENTICATION"}, "ALTER ACCOUNT UNSET AUTHENTICATION POLICY"},
		{UnsetPolicyParams{Kind: "AUTHENTICATION", UserScope: "PERSON"}, "ALTER ACCOUNT UNSET AUTHENTICATION POLICY FOR ALL PERSON USERS"},
		{UnsetPolicyParams{Kind: "SESSION", UserScope: "SERVICE"}, "ALTER ACCOUNT UNSET SESSION POLICY FOR ALL SERVICE USERS"},
		{UnsetPolicyParams{Kind: "PASSWORD"}, "ALTER ACCOUNT UNSET PASSWORD POLICY"},
		{UnsetPolicyParams{Kind: "PACKAGES"}, "ALTER ACCOUNT UNSET PACKAGES POLICY"},
		{UnsetPolicyParams{Kind: "FEATURE"}, "ALTER ACCOUNT UNSET FEATURE POLICY FOR ALL APPLICATIONS"},
		{UnsetPolicyParams{Kind: "MAINTENANCE"}, "ALTER ACCOUNT UNSET MAINTENANCE POLICY FOR ALL APPLICATIONS"},
	}

	for _, tc := range unsetCases {
		sql, err := BuildUnsetAccountPolicySQL(tc.params)
		if err != nil {
			t.Fatalf("unexpected err for %+v: %v", tc.params, err)
		}
		if sql != tc.want {
			t.Errorf("got %q, want %q", sql, tc.want)
		}
		assertValidSQL(t, sql)
	}
}

func TestBuildAccountPolicySQL_Errors(t *testing.T) {
	if _, err := BuildSetAccountPolicySQL(SetPolicyParams{Kind: "UNKNOWN", PolicyName: "P"}); err == nil {
		t.Fatal("expected error for unknown kind")
	}
	if _, err := BuildSetAccountPolicySQL(SetPolicyParams{Kind: "PASSWORD", PolicyName: "P", UserScope: "PERSON"}); err == nil {
		t.Fatal("expected error for user scope on PASSWORD policy")
	}
	if _, err := BuildUnsetAccountPolicySQL(UnsetPolicyParams{Kind: "NETWORK", UserScope: "PERSON"}); err == nil {
		t.Fatal("expected error for user scope on NETWORK unset")
	}
}

func TestParsePolicyReferencesAndParam(t *testing.T) {
	res := &snowflake.QueryResult{
		Columns: []string{"POLICY_DB", "POLICY_SCHEMA", "POLICY_NAME", "POLICY_KIND", "POLICY_STATUS"},
		Rows: [][]interface{}{
			{"GOV", "SEC", "AUTH_POL", "AUTHENTICATION_POLICY", "ACTIVE"},
			{"GOV", "SEC", "FEAT_POL", "FEATURE_POLICY", "ACTIVE"},
			{"GOV", "SEC", "MASK_POL", "MASKING_POLICY", "ACTIVE"},
		},
	}
	got := ParsePolicyReferencesResult(res)
	if len(got) != 2 {
		t.Fatalf("expected 2 account policies, got %d: %+v", len(got), got)
	}
	if got[0].Kind != "AUTHENTICATION" || got[0].PolicyName != "GOV.SEC.AUTH_POL" {
		t.Fatalf("unexpected first policy: %+v", got[0])
	}
	if got[1].Kind != "FEATURE" || got[1].Scope != "FOR ALL APPLICATIONS" {
		t.Fatalf("unexpected second policy: %+v", got[1])
	}

	paramRes := &snowflake.QueryResult{
		Columns: []string{"key", "value"},
		Rows:    [][]interface{}{{"NETWORK_POLICY", "CORP_NP"}},
	}
	if np := ParseNetworkPolicyParamResult(paramRes); np != "CORP_NP" {
		t.Fatalf("got %q, want CORP_NP", np)
	}
}

func TestMergeAttachedResults(t *testing.T) {
	paramOK := &snowflake.QueryResult{
		Columns: []string{"key", "value"},
		Rows:    [][]interface{}{{"NETWORK_POLICY", "CORP_NP"}},
	}
	refOK := &snowflake.QueryResult{
		Columns: []string{"POLICY_DB", "POLICY_SCHEMA", "POLICY_NAME", "POLICY_KIND", "POLICY_STATUS"},
		Rows: [][]interface{}{
			{"", "", "CORP_NP", "NETWORK_POLICY", "ACTIVE"},
			{"GOV", "SEC", "PWD_POL", "PASSWORD_POLICY", "ACTIVE"},
		},
	}

	t.Run("merges both sources and deduplicates NETWORK", func(t *testing.T) {
		res, err := MergeAttachedResults(paramOK, nil, "MYDB", nil, refOK, nil)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(res.Warnings) != 0 {
			t.Fatalf("expected no warnings, got %v", res.Warnings)
		}
		if len(res.Policies) != 2 || res.Policies[0].Kind != "NETWORK" || res.Policies[1].Kind != "PASSWORD" {
			t.Fatalf("unexpected policies: %+v", res.Policies)
		}
	})

	t.Run("surfaces warning when POLICY_REFERENCES fails even if NETWORK_POLICY succeeds", func(t *testing.T) {
		res, err := MergeAttachedResults(paramOK, nil, "MYDB", nil, nil, errors.New("insufficient privileges"))
		if err != nil {
			t.Fatalf("expected partial success, got err: %v", err)
		}
		if len(res.Policies) != 1 || res.Policies[0].PolicyName != "CORP_NP" {
			t.Fatalf("expected network policy preserved: %+v", res.Policies)
		}
		if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "POLICY_REFERENCES") {
			t.Fatalf("expected POLICY_REFERENCES warning, got %v", res.Warnings)
		}
	})

	t.Run("surfaces warning when no accessible host database", func(t *testing.T) {
		res, err := MergeAttachedResults(&snowflake.QueryResult{}, nil, "", errors.New("no accessible database"), nil, nil)
		if err != nil {
			t.Fatalf("expected partial success, got err: %v", err)
		}
		if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "host database") {
			t.Fatalf("expected host database warning, got %v", res.Warnings)
		}
	})

	t.Run("surfaces warning when NETWORK_POLICY probe fails but POLICY_REFERENCES succeeds", func(t *testing.T) {
		res, err := MergeAttachedResults(nil, errors.New("denied"), "MYDB", nil, refOK, nil)
		if err != nil {
			t.Fatalf("expected partial success, got err: %v", err)
		}
		if len(res.Policies) != 2 || len(res.Warnings) != 1 {
			t.Fatalf("unexpected partial result: %+v", res)
		}
	})

	t.Run("returns error when both probes fail", func(t *testing.T) {
		_, err := MergeAttachedResults(nil, errors.New("param denied"), "MYDB", nil, nil, errors.New("ref denied"))
		if err == nil {
			t.Fatal("expected error when both probes fail")
		}
	})
}
