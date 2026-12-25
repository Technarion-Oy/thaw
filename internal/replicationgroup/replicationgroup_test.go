// SPDX-License-Identifier: GPL-3.0-or-later

package replicationgroup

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

func TestBuildCreateSQL_PrimaryAndReplica(t *testing.T) {
	sql, err := BuildCreateSQL(CreateParams{
		Name:                    "analytics_rg",
		IfNotExists:             true,
		ObjectTypes:             []string{"DATABASES", "ROLES", "NETWORK POLICIES", "INTEGRATIONS"},
		AllowedDatabases:        []string{"BI_DB"},
		AllowedIntegrationTypes: []string{"API INTEGRATIONS", "NOTIFICATION INTEGRATIONS"},
		AllowedAccounts:         []string{"MYORG.READ_ACCT"},
		IgnoreEditionCheck:      true,
		ReplicationSchedule:     "30 MINUTE",
		ErrorIntegration:        "ALERT_INT",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	for _, want := range []string{
		"CREATE REPLICATION GROUP IF NOT EXISTS analytics_rg",
		"OBJECT_TYPES = DATABASES, ROLES, NETWORK POLICIES, INTEGRATIONS",
		"ALLOWED_DATABASES = \"BI_DB\"",
		"ALLOWED_INTEGRATION_TYPES = API INTEGRATIONS, NOTIFICATION INTEGRATIONS",
		"ALLOWED_ACCOUNTS = MYORG.READ_ACCT",
		"IGNORE EDITION CHECK",
		"REPLICATION_SCHEDULE = '30 MINUTE'",
		"ERROR_INTEGRATION = \"ALERT_INT\"",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("expected %q in SQL:\n%s", want, sql)
		}
	}
	assertValidSQL(t, sql)

	repSQL, err := BuildCreateSQL(CreateParams{
		Name:      "analytics_rg_sec",
		AsReplica: true,
		ReplicaOf: "MYORG.PROD.ANALYTICS_RG",
	})
	if err != nil {
		t.Fatalf("unexpected replica err: %v", err)
	}
	if repSQL != "CREATE REPLICATION GROUP analytics_rg_sec\n  AS REPLICA OF MYORG.PROD.ANALYTICS_RG" {
		t.Errorf("unexpected replica SQL: %q", repSQL)
	}
	assertValidSQL(t, repSQL)

	if _, err := BuildCreateSQL(CreateParams{}); err == nil {
		t.Error("expected error for missing name")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "rg", AsReplica: true, ReplicaOf: "bad"}); err == nil {
		t.Error("expected error for malformed replica source")
	}
}

func TestBuildAlterAndLifecycleSQL(t *testing.T) {
	setSQL, err := BuildAlterSetObjectsSQL(AlterSetParams{
		Name:                   "RG1",
		UpdateObjectTypes:      true,
		ObjectTypes:            []string{"DATABASES", "USERS"},
		UpdateAllowedDatabases: true,
		AllowedDatabases:       []string{"DB1"},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	assertValidSQL(t, setSQL)

	cases := []struct {
		name string
		fn   func() (string, error)
		want string
	}{
		{"add account", func() (string, error) {
			return BuildAlterListMemberSQL("RG1", "ADD", "ALLOWED_ACCOUNTS", []string{"ORG.A1"}, true)
		}, `ALTER REPLICATION GROUP "RG1" ADD ORG.A1 TO ALLOWED_ACCOUNTS IGNORE EDITION CHECK`},
		{"remove share", func() (string, error) {
			return BuildAlterListMemberSQL("RG1", "REMOVE", "ALLOWED_SHARES", []string{"S1"}, false)
		}, `ALTER REPLICATION GROUP "RG1" REMOVE "S1" FROM ALLOWED_SHARES`},
		{"set schedule", func() (string, error) { return BuildAlterScheduleSQL("RG1", "15 MINUTE") },
			`ALTER REPLICATION GROUP "RG1" SET REPLICATION_SCHEDULE = '15 MINUTE'`},
		{"unset schedule", func() (string, error) { return BuildAlterScheduleSQL("RG1", "") },
			`ALTER REPLICATION GROUP "RG1" UNSET REPLICATION_SCHEDULE`},
		{"set err int", func() (string, error) { return BuildAlterErrorIntegrationSQL("RG1", "ERR_1") },
			`ALTER REPLICATION GROUP "RG1" SET ERROR_INTEGRATION = "ERR_1"`},
		{"unset err int", func() (string, error) { return BuildAlterErrorIntegrationSQL("RG1", "") },
			`ALTER REPLICATION GROUP "RG1" UNSET ERROR_INTEGRATION`},
		{"set comment", func() (string, error) { return BuildAlterCommentSQL("RG1", "bi repl") },
			`ALTER REPLICATION GROUP "RG1" SET COMMENT = 'bi repl'`},
		{"unset comment", func() (string, error) { return BuildAlterCommentSQL("RG1", "") },
			`ALTER REPLICATION GROUP "RG1" UNSET COMMENT`},
		{"rename", func() (string, error) { return BuildRenameSQL("RG1", "RG2", false) },
			`ALTER REPLICATION GROUP "RG1" RENAME TO RG2`},
		{"refresh", func() (string, error) { return BuildRefreshSQL("RG1") },
			`ALTER REPLICATION GROUP "RG1" REFRESH`},
		{"suspend", func() (string, error) { return BuildSuspendSQL("RG1", false) },
			`ALTER REPLICATION GROUP "RG1" SUSPEND`},
		{"suspend immediate", func() (string, error) { return BuildSuspendSQL("RG1", true) },
			`ALTER REPLICATION GROUP "RG1" SUSPEND IMMEDIATE`},
		{"resume", func() (string, error) { return BuildResumeSQL("RG1") },
			`ALTER REPLICATION GROUP "RG1" RESUME`},
		{"drop", func() (string, error) { return BuildDropSQL("RG1") },
			`DROP REPLICATION GROUP "RG1"`},
		{"show dbs", func() (string, error) { return BuildShowDatabasesSQL("RG1") },
			`SHOW DATABASES IN REPLICATION GROUP "RG1"`},
		{"show shares", func() (string, error) { return BuildShowSharesSQL("RG1") },
			`SHOW SHARES IN REPLICATION GROUP "RG1"`},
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

func TestParseShowFiltersFailoverGroups(t *testing.T) {
	if rows := ParseShowResult(nil); rows == nil || len(rows) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", rows)
	}
	rows := ParseShowResult(&snowflake.QueryResult{
		Columns: []string{"name", "type", "is_primary", "object_types", "allowed_accounts", "replication_schedule"},
		Rows: [][]any{
			{"RG_ONLY", "REPLICATION", true, "[DATABASES]", "[ORG.B]", "60 MINUTE"},
			{"FG_SKIP", "FAILOVER", true, "[DATABASES]", "[ORG.B]", "10 MINUTE"},
		},
	})
	if len(rows) != 1 || rows[0].Name != "RG_ONLY" || !rows[0].IsPrimary {
		t.Fatalf("expected only REPLICATION row, got %+v", rows)
	}

	marked := MarkLocalRows(
		[]ReplicationGroupRow{
			{Name: "RG1", OrganizationName: "ORG", AccountName: "PRIMARY", AccountLocator: "AA111"},
			{Name: "RG1", OrganizationName: "ORG", AccountName: "SEC", AccountLocator: "BB222"},
		},
		snowflake.AccountIdentity{OrganizationName: "ORG", AccountName: "PRIMARY", AccountLocator: "AA111"},
	)
	if !marked[0].IsLocal || marked[1].IsLocal {
		t.Fatalf("unexpected local flags: %+v", marked)
	}
}

func TestCanonicalLowercaseIdentifiersAreQuoted(t *testing.T) {
	alterSetSQL, err := BuildAlterSetObjectsSQL(AlterSetParams{
		Name:                   "RG",
		UpdateAllowedDatabases: true,
		AllowedDatabases:       []string{"sales_db", `"quoted_db"`, "MY DB"},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !strings.Contains(alterSetSQL, `ALLOWED_DATABASES = "sales_db", "quoted_db", "MY DB"`) {
		t.Errorf("lowercase canonical db was not quoted:\n%s", alterSetSQL)
	}
	assertValidSQL(t, alterSetSQL)

	addSQL, err := BuildAlterListMemberSQL("RG", "ADD", "ALLOWED_DATABASES", []string{"sales_db"}, false)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if addSQL != `ALTER REPLICATION GROUP "RG" ADD "sales_db" TO ALLOWED_DATABASES` {
		t.Errorf("got %q", addSQL)
	}
	assertValidSQL(t, addSQL)
}
