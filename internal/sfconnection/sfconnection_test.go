// SPDX-License-Identifier: GPL-3.0-or-later

package sfconnection

import (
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

func TestBuildCreateAndAlterSQL(t *testing.T) {
	primSQL, err := BuildCreateSQL(CreateParams{
		Name:        "prod_redirect",
		IfNotExists: true,
		Comment:     "main endpoint",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	wantPrim := "CREATE CONNECTION IF NOT EXISTS prod_redirect\n  COMMENT = 'main endpoint'"
	if primSQL != wantPrim {
		t.Errorf("got %q, want %q", primSQL, wantPrim)
	}
	assertValidSQL(t, primSQL)

	repSQL, err := BuildCreateSQL(CreateParams{
		Name:      "prod_redirect",
		AsReplica: true,
		ReplicaOf: "MYORG.PROD_ACCT.PROD_REDIRECT",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	wantRep := "CREATE CONNECTION prod_redirect\n  AS REPLICA OF MYORG.PROD_ACCT.PROD_REDIRECT"
	if repSQL != wantRep {
		t.Errorf("got %q, want %q", repSQL, wantRep)
	}
	assertValidSQL(t, repSQL)

	if _, err := BuildCreateSQL(CreateParams{}); err == nil {
		t.Error("expected error for missing name")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "c", AsReplica: true, ReplicaOf: "org.acct"}); err == nil {
		t.Error("expected error for 2-part replica source")
	}

	cases := []struct {
		name string
		fn   func() (string, error)
		want string
	}{
		{"enable failover", func() (string, error) {
			return BuildEnableFailoverSQL("C1", []string{"ORG.DR1", "ORG.DR2"}, true)
		}, `ALTER CONNECTION "C1" ENABLE FAILOVER TO ACCOUNTS ORG.DR1, ORG.DR2 IGNORE EDITION CHECK`},
		{"disable failover all", func() (string, error) {
			return BuildDisableFailoverSQL("C1", nil)
		}, `ALTER CONNECTION "C1" DISABLE FAILOVER`},
		{"disable failover subset", func() (string, error) {
			return BuildDisableFailoverSQL("C1", []string{"ORG.DR1"})
		}, `ALTER CONNECTION "C1" DISABLE FAILOVER TO ACCOUNTS ORG.DR1`},
		{"promote primary", func() (string, error) { return BuildPromotePrimarySQL("C1") },
			`ALTER CONNECTION "C1" PRIMARY`},
		{"set comment", func() (string, error) { return BuildAlterCommentSQL("C1", "failover") },
			`ALTER CONNECTION "C1" SET COMMENT = 'failover'`},
		{"unset comment", func() (string, error) { return BuildAlterCommentSQL("C1", "") },
			`ALTER CONNECTION "C1" UNSET COMMENT`},
		{"drop", func() (string, error) { return BuildDropSQL("C1") },
			`DROP CONNECTION "C1"`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.fn()
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			assertValidSQL(t, got)
		})
	}
}

func TestParseShowResult(t *testing.T) {
	if rows := ParseShowResult(nil); rows == nil || len(rows) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", rows)
	}
	rows := ParseShowResult(&snowflake.QueryResult{
		Columns: []string{
			"region_group", "snowflake_region", "created_on", "account_name", "name",
			"connection_url", "is_primary", "primary", "failover_allowed_to_accounts",
			"organization_name", "account_locator", "comment",
		},
		Rows: [][]any{{
			"PUBLIC", "AWS_US_EAST_1", "2026-01-01", "PROD", "GLOBAL_CONN",
			"https://myorg-global_conn.snowflakecomputing.com", true, "MYORG.PROD.GLOBAL_CONN",
			"[MYORG.DR_WEST, MYORG.DR_EU]", "MYORG", "AB12345", "client redirect",
		}},
	})
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	r := rows[0]
	if r.Name != "GLOBAL_CONN" || !r.IsPrimary || r.ConnectionURL == "" {
		t.Fatalf("unexpected row: %+v", r)
	}
	if len(r.FailoverAllowedToAccounts) != 2 || r.FailoverAllowedToAccounts[1] != "MYORG.DR_EU" {
		t.Errorf("unexpected failover accounts: %+v", r.FailoverAllowedToAccounts)
	}

	marked := MarkLocalRows(
		[]ConnectionRow{
			{Name: "GLOBAL_CONN", OrganizationName: "MYORG", AccountName: "PROD", AccountLocator: "AB12345"},
			{Name: "GLOBAL_CONN", OrganizationName: "MYORG", AccountName: "DR", AccountLocator: "CD67890"},
		},
		snowflake.AccountIdentity{OrganizationName: "MYORG", AccountName: "DR", AccountLocator: "CD67890"},
	)
	if marked[0].IsLocal || !marked[1].IsLocal {
		t.Fatalf("unexpected local flags: %+v", marked)
	}
}
