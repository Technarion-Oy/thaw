// SPDX-License-Identifier: GPL-3.0-or-later

package managedaccount

import (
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

func TestBuildCreateAndDropSQL(t *testing.T) {
	sql, err := BuildCreateSQL(CreateParams{
		Name:          "partner_reader",
		AdminName:     "reader_admin",
		AdminPassword: "Str0ng!Password'1",
		Comment:       "External partner access",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	for _, want := range []string{
		"CREATE MANAGED ACCOUNT partner_reader",
		"ADMIN_NAME = 'reader_admin'",
		"ADMIN_PASSWORD = 'Str0ng!Password''1'",
		"TYPE = READER",
		"COMMENT = 'External partner access'",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("expected %q in SQL:\n%s", want, sql)
		}
	}
	assertValidSQL(t, sql)

	if _, err := BuildCreateSQL(CreateParams{AdminName: "a", AdminPassword: "p"}); err == nil {
		t.Error("expected error for missing name")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "r", AdminPassword: "p"}); err == nil {
		t.Error("expected error for missing admin name")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "r", AdminName: "a"}); err == nil {
		t.Error("expected error for missing password")
	}

	dropSQL, err := BuildDropSQL("PARTNER_READER")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dropSQL != `DROP MANAGED ACCOUNT "PARTNER_READER"` {
		t.Errorf("got %q", dropSQL)
	}
	assertValidSQL(t, dropSQL)
}

func TestParseShowResult(t *testing.T) {
	if rows := ParseShowResult(nil); rows == nil || len(rows) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", rows)
	}
	rows := ParseShowResult(&snowflake.QueryResult{
		Columns: []string{
			"account_name", "cloud", "region", "account_locator",
			"created_on", "account_url", "account_locator_url", "comment", "is_reader",
		},
		Rows: [][]any{{
			"READER_1", "AWS", "US_WEST_2", "XY99999",
			"2026-01-01", "https://myorg-reader_1.snowflakecomputing.com",
			"https://xy99999.us-west-2.snowflakecomputing.com", "demo reader", true,
		}},
	})
	if len(rows) != 1 || rows[0].AccountName != "READER_1" || rows[0].AccountLocator != "XY99999" || !rows[0].IsReader {
		t.Fatalf("unexpected rows: %+v", rows)
	}

	// Legacy column names
	legacy := ParseShowResult(&snowflake.QueryResult{
		Columns: []string{"name", "cloud", "region", "locator", "created_on", "url", "comment"},
		Rows:    [][]any{{"LEGACY_R", "AZURE", "EASTUS2", "AZ123", "2025-01-01", "https://az123.snowflakecomputing.com", "old"}},
	})
	if len(legacy) != 1 || legacy[0].AccountName != "LEGACY_R" || legacy[0].AccountURL != "https://az123.snowflakecomputing.com" {
		t.Fatalf("unexpected legacy rows: %+v", legacy)
	}
}
