// SPDX-License-Identifier: GPL-3.0-or-later

package networkpolicy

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

func TestBuildCreateSQL(t *testing.T) {
	sql, err := BuildCreateSQL(CreateParams{
		Name:                "corp_net_policy",
		OrReplace:           true,
		AllowedNetworkRules: []string{"SEC.NET.OFFICE_RULE", "SEC.NET.VPN_RULE"},
		BlockedNetworkRules: []string{"SEC.NET.DENY_RULE"},
		AllowedIPList:       []string{"192.168.1.0/24", "10.0.0.1"},
		BlockedIPList:       []string{"192.168.1.99"},
		Comment:             "corporate ingress",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	for _, want := range []string{
		"CREATE OR REPLACE NETWORK POLICY corp_net_policy",
		"ALLOWED_NETWORK_RULE_LIST = ('SEC.NET.OFFICE_RULE', 'SEC.NET.VPN_RULE')",
		"BLOCKED_NETWORK_RULE_LIST = ('SEC.NET.DENY_RULE')",
		"ALLOWED_IP_LIST = ('192.168.1.0/24', '10.0.0.1')",
		"BLOCKED_IP_LIST = ('192.168.1.99')",
		"COMMENT = 'corporate ingress'",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("expected %q in SQL:\n%s", want, sql)
		}
	}
	assertValidSQL(t, sql)

	if _, err := BuildCreateSQL(CreateParams{}); err == nil {
		t.Error("expected error for missing name")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "p", OrReplace: true, IfNotExists: true}); err == nil {
		t.Error("expected error for mutually exclusive options")
	}
}

func TestBuildAlterRenameDropSQL(t *testing.T) {
	sql, err := BuildAlterListSQL("NP1", "ALLOWED_NETWORK_RULE_LIST", []string{"DB.SCH.R1"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if sql != `ALTER NETWORK POLICY "NP1" SET ALLOWED_NETWORK_RULE_LIST = ('DB.SCH.R1')` {
		t.Errorf("got %q", sql)
	}
	assertValidSQL(t, sql)

	// Clearing list
	clearSQL, err := BuildAlterListSQL("NP1", "ALLOWED_IP_LIST", nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if clearSQL != `ALTER NETWORK POLICY "NP1" SET ALLOWED_IP_LIST = ()` {
		t.Errorf("got %q", clearSQL)
	}
	assertValidSQL(t, clearSQL)

	if _, err := BuildAlterListSQL("NP1", "BOGUS_LIST", nil); err == nil {
		t.Error("expected error for unknown list property")
	}

	setComment, err := BuildAlterCommentSQL("NP1", "updated")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if setComment != `ALTER NETWORK POLICY "NP1" SET COMMENT = 'updated'` {
		t.Errorf("got %q", setComment)
	}
	assertValidSQL(t, setComment)

	unsetComment, err := BuildAlterCommentSQL("NP1", "")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if unsetComment != `ALTER NETWORK POLICY "NP1" UNSET COMMENT` {
		t.Errorf("got %q", unsetComment)
	}
	assertValidSQL(t, unsetComment)

	renSQL, err := BuildRenameSQL("NP1", "NP2", false)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if renSQL != `ALTER NETWORK POLICY "NP1" RENAME TO NP2` {
		t.Errorf("got %q", renSQL)
	}
	assertValidSQL(t, renSQL)

	dropSQL, err := BuildDropSQL("NP1")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dropSQL != `DROP NETWORK POLICY "NP1"` {
		t.Errorf("got %q", dropSQL)
	}
	assertValidSQL(t, dropSQL)
}

func TestParseShowRulesDescribe(t *testing.T) {
	if rows := ParseShowResult(nil); len(rows) != 0 || rows == nil {
		t.Fatalf("expected non-nil empty slice, got %#v", rows)
	}
	showRows := ParseShowResult(&snowflake.QueryResult{
		Columns: []string{
			"created_on", "name", "comment",
			"entries_in_allowed_ip_list", "entries_in_blocked_ip_list",
			"entries_in_allowed_network_rules", "entries_in_blocked_network_rules",
		},
		Rows: [][]any{{"2026-01-01", "CORP_NP", "prod", "2", "1", "3", "0"}},
	})
	if len(showRows) != 1 || showRows[0].Name != "CORP_NP" || showRows[0].EntriesInAllowedNetworkRules != "3" {
		t.Fatalf("unexpected show rows: %+v", showRows)
	}

	rules := ParseNetworkRulesResult(&snowflake.QueryResult{
		Columns: []string{"name", "database_name", "schema_name", "type", "mode", "comment"},
		Rows: [][]any{
			{"OFFICE_IP", "SEC", "NET", "IPV4", "INGRESS", "office"},
			{"my-rule", "SEC", "NET", "IPV4", "INGRESS", ""},
		},
	})
	if len(rules) != 2 || rules[0].FQN != "SEC.NET.OFFICE_IP" || rules[1].FQN != `SEC.NET."my-rule"` {
		t.Fatalf("unexpected rules: %+v", rules)
	}

	desc := ParseDescribeResult(&snowflake.QueryResult{
		Columns: []string{"name", "value"},
		Rows: [][]any{
			{"ALLOWED_NETWORK_RULE_LIST", `[{"fullyQualifiedRuleName":"SEC.NET.OFFICE_IP"},{"fullyQualifiedRuleName":"SEC.NET.VPN_IP"}]`},
			{"BLOCKED_NETWORK_RULE_LIST", "SEC.NET.DENY_1, SEC.NET.DENY_2"},
			{"ALLOWED_IP_LIST", "10.0.0.1,10.0.0.2"},
			{"BLOCKED_IP_LIST", ""},
		},
	})
	if len(desc.AllowedNetworkRuleList) != 2 || desc.AllowedNetworkRuleList[0] != "SEC.NET.OFFICE_IP" {
		t.Fatalf("unexpected allowed rules: %+v", desc.AllowedNetworkRuleList)
	}
	if len(desc.BlockedNetworkRuleList) != 2 || desc.BlockedNetworkRuleList[1] != "SEC.NET.DENY_2" {
		t.Fatalf("unexpected blocked rules: %+v", desc.BlockedNetworkRuleList)
	}
	if len(desc.AllowedIPList) != 2 || len(desc.BlockedIPList) != 0 {
		t.Fatalf("unexpected IP lists: allowed=%+v blocked=%+v", desc.AllowedIPList, desc.BlockedIPList)
	}
}
