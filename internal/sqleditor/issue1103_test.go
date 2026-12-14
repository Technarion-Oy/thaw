package sqleditor

import (
	"strings"
	"testing"
)

// TestIssue1103_AccessManagementAutocomplete verifies that GrammarExpectedAt
// and GetAutocompleteContext surface the right Keywords and kind-aware Kinds
// across access-management commands, including mid-statement privilege
// narrowing when `ON <object_type>` appears after the cursor.
func TestIssue1103_AccessManagementAutocomplete(t *testing.T) {
	tests := []struct {
		name         string
		sql          string // `|` marks cursor position (or end of string if omitted)
		wantKeywords []string
		notKeywords  []string
		wantKinds    []string
		notKinds     []string
	}{
		{
			name:        "GRANT ROLE | expects role kind, no TO keyword",
			sql:         "GRANT ROLE |",
			notKeywords: []string{"TO", "USER", "WITH"},
			wantKinds:   []string{"role"},
			notKinds:    []string{"identifier"},
		},
		{
			name:         "GRANT ROLE SYSADMIN TO | expects ROLE and USER keywords",
			sql:          "GRANT ROLE SYSADMIN TO |",
			wantKeywords: []string{"ROLE", "USER"},
			notKeywords:  []string{"SHARE", "APPLICATION", "DATABASE", "WITH"},
			notKinds:     []string{"identifier", "role", "user"},
		},
		{
			name:        "GRANT ROLE SYSADMIN TO USER | expects user kind only",
			sql:         "GRANT ROLE SYSADMIN TO USER |",
			notKeywords: []string{"WITH", "ROLE", "USER"},
			wantKinds:   []string{"user"},
			notKinds:    []string{"identifier", "role"},
		},
		{
			name:         "REVOKE ROLE SYSADMIN FROM | expects ROLE and USER keywords",
			sql:          "REVOKE ROLE SYSADMIN FROM |",
			wantKeywords: []string{"ROLE", "USER"},
			notKeywords:  []string{"CASCADE", "RESTRICT", "SHARE"},
		},
		{
			name:        "REVOKE ROLE SYSADMIN FROM USER | expects user kind",
			sql:         "REVOKE ROLE SYSADMIN FROM USER |",
			notKeywords: []string{"CASCADE", "RESTRICT"},
			wantKinds:   []string{"user"},
		},
		{
			name:         "mid-statement GRANT | ON WAREHOUSE narrows privileges via GetAutocompleteContext",
			sql:          "GRANT | ON WAREHOUSE my_wh TO ROLE analyst",
			wantKeywords: []string{"USAGE", "OPERATE", "MODIFY", "MONITOR", "ALL", "OWNERSHIP"},
			notKeywords:  []string{"SELECT", "INSERT", "DELETE", "TRUNCATE"},
		},
		{
			name:         "mid-statement GRANT | ON DATABASE ... TO SHARE narrows to share privileges",
			sql:          "GRANT | ON DATABASE my_db TO SHARE my_share",
			wantKeywords: []string{"USAGE", "REFERENCE_USAGE"},
			notKeywords:  []string{"SELECT", "MODIFY", "ALL", "OWNERSHIP"},
		},
		{
			name:         "SHOW GRANTS TO | expects grantee keywords",
			sql:          "SHOW GRANTS TO |",
			wantKeywords: []string{"ROLE", "DATABASE", "USER", "APPLICATION", "SERVICE", "SHARE"},
			notKinds:     []string{"identifier"},
		},
		{
			name:      "SHOW GRANTS TO USER | expects user kind",
			sql:       "SHOW GRANTS TO USER |",
			wantKinds: []string{"user"},
			notKinds:  []string{"identifier"},
		},
		{
			name:      "ALTER USER alice SET DEFAULT_ROLE = | expects role kind",
			sql:       "ALTER USER alice SET DEFAULT_ROLE = |",
			wantKinds: []string{"role"},
			notKinds:  []string{"identifier"},
		},
		{
			name:         "USE SECONDARY ROLES | expects ALL, NONE, and role kind",
			sql:          "USE SECONDARY ROLES |",
			wantKeywords: []string{"ALL", "NONE"},
			wantKinds:    []string{"role"},
			notKinds:     []string{"identifier"},
		},
		{
			name:      "multi-statement SQL uses cursor statement",
			sql:       "SELECT 1;\nGRANT ROLE SYSADMIN TO USER |",
			wantKinds: []string{"user"},
			notKinds:  []string{"identifier"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sql := tt.sql
			offset := len([]rune(sql))
			if idx := strings.IndexByte(sql, '|'); idx >= 0 {
				offset = len([]rune(sql[:idx]))
				sql = sql[:idx] + sql[idx+1:]
			}
			ctx := GetAutocompleteContext(sql, offset)
			if ctx.GrammarExpected == nil {
				t.Fatalf("GetAutocompleteContext(%q, %d): expected non-nil GrammarExpected", sql, offset)
			}
			for _, kw := range tt.wantKeywords {
				if !grammarExpHas(ctx.GrammarExpected, kw) {
					t.Errorf("missing keyword %q in %+v", kw, ctx.GrammarExpected)
				}
			}
			for _, kw := range tt.notKeywords {
				if grammarExpHas(ctx.GrammarExpected, kw) {
					t.Errorf("unexpected keyword %q in %+v", kw, ctx.GrammarExpected)
				}
			}
			for _, k := range tt.wantKinds {
				if !grammarKindHas(ctx.GrammarExpected, k) {
					t.Errorf("missing kind %q in %+v", k, ctx.GrammarExpected)
				}
			}
			for _, k := range tt.notKinds {
				if grammarKindHas(ctx.GrammarExpected, k) {
					t.Errorf("unexpected kind %q in %+v", k, ctx.GrammarExpected)
				}
			}
		})
	}
}
