// SPDX-License-Identifier: GPL-3.0-or-later

package failovergroup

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
		Name:                    "dr_fg",
		IfNotExists:             true,
		ObjectTypes:             []string{"DATABASES", "ROLES", "ACCOUNT PARAMETERS", "INTEGRATIONS", "EXTERNAL VOLUMES", "SHARES"},
		AllowedDatabases:        []string{"PROD_DB", "ANALYTICS"},
		AllowedExternalVolumes:  []string{"EV_PROD"},
		AllowedShares:           []string{"SHARE_1"},
		AllowedIntegrationTypes: []string{"SECURITY INTEGRATIONS", "EXTERNAL ACCESS INTEGRATIONS"},
		AllowedAccounts:         []string{"MYORG.DR_ACCT", "MYORG.BACKUP_ACCT"},
		IgnoreEditionCheck:      true,
		ReplicationSchedule:     "10 MINUTE",
		OptimizedRefresh:        "TRUE",
		ErrorIntegration:        "ERR_NOTIF_INT",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	for _, want := range []string{
		"CREATE FAILOVER GROUP IF NOT EXISTS dr_fg",
		"OBJECT_TYPES = DATABASES, ROLES, ACCOUNT PARAMETERS, INTEGRATIONS, EXTERNAL VOLUMES, SHARES",
		"ALLOWED_DATABASES = \"PROD_DB\", \"ANALYTICS\"",
		"ALLOWED_EXTERNAL_VOLUMES = \"EV_PROD\"",
		"ALLOWED_SHARES = \"SHARE_1\"",
		"ALLOWED_INTEGRATION_TYPES = SECURITY INTEGRATIONS, EXTERNAL ACCESS INTEGRATIONS",
		"ALLOWED_ACCOUNTS = MYORG.DR_ACCT, MYORG.BACKUP_ACCT",
		"IGNORE EDITION CHECK",
		"REPLICATION_SCHEDULE = '10 MINUTE'",
		"OPTIMIZED_REFRESH = TRUE",
		"ERROR_INTEGRATION = \"ERR_NOTIF_INT\"",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("expected %q in SQL:\n%s", want, sql)
		}
	}
	assertValidSQL(t, sql)

	repSQL, err := BuildCreateSQL(CreateParams{
		Name:        "dr_fg_replica",
		IfNotExists: true,
		AsReplica:   true,
		ReplicaOf:   "MYORG.PROD_ACCT.DR_FG",
	})
	if err != nil {
		t.Fatalf("unexpected replica err: %v", err)
	}
	if repSQL != "CREATE FAILOVER GROUP IF NOT EXISTS dr_fg_replica\n  AS REPLICA OF MYORG.PROD_ACCT.DR_FG" {
		t.Errorf("unexpected replica SQL: %q", repSQL)
	}
	assertValidSQL(t, repSQL)

	// Error cases
	if _, err := BuildCreateSQL(CreateParams{}); err == nil {
		t.Error("expected error for missing name")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "fg", AsReplica: true, ReplicaOf: "org.onlytwo"}); err == nil {
		t.Error("expected error for 2-part replica source")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "fg", AllowedAccounts: []string{"org.a"}}); err == nil {
		t.Error("expected error for missing object types")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "fg", ObjectTypes: []string{"BOGUS"}, AllowedAccounts: []string{"org.a"}}); err == nil {
		t.Error("expected error for invalid object type")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "fg", ObjectTypes: []string{"DATABASES"}}); err == nil {
		t.Error("expected error for missing allowed accounts")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "fg", ObjectTypes: []string{"DATABASES"}, AllowedAccounts: []string{"org.a"}, OptimizedRefresh: "MAYBE"}); err == nil {
		t.Error("expected error for invalid optimized refresh")
	}
}

func TestBuildAlterAndLifecycleSQL(t *testing.T) {
	setSQL, err := BuildAlterSetObjectsSQL(AlterSetParams{
		Name:                          "DR_FG",
		UpdateObjectTypes:             true,
		ObjectTypes:                   []string{"DATABASES", "INTEGRATIONS", "RESOURCE MONITORS"},
		UpdateAllowedDatabases:        true,
		AllowedDatabases:              []string{"DB1", "DB2"},
		UpdateAllowedExternalVolumes:  true,
		AllowedExternalVolumes:        []string{"ALL"},
		UpdateAllowedIntegrationTypes: true,
		AllowedIntegrationTypes:       []string{"STORAGE INTEGRATIONS"},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	assertValidSQL(t, setSQL)

	if _, err := BuildAlterSetObjectsSQL(AlterSetParams{Name: "DR_FG"}); err == nil {
		t.Error("expected error when no fields selected")
	}

	cases := []struct {
		name string
		fn   func() (string, error)
		want string
	}{
		{"add accounts", func() (string, error) {
			return BuildAlterListMemberSQL("DR_FG", "ADD", "ALLOWED_ACCOUNTS", []string{"ORG.A1", "ORG.A2"}, true)
		}, `ALTER FAILOVER GROUP "DR_FG" ADD ORG.A1, ORG.A2 TO ALLOWED_ACCOUNTS IGNORE EDITION CHECK`},
		{"remove db", func() (string, error) {
			return BuildAlterListMemberSQL("DR_FG", "REMOVE", "ALLOWED_DATABASES", []string{"DB1"}, false)
		}, `ALTER FAILOVER GROUP "DR_FG" REMOVE "DB1" FROM ALLOWED_DATABASES`},
		{"set schedule", func() (string, error) { return BuildAlterScheduleSQL("DR_FG", "USING CRON 0 2 * * * UTC") },
			`ALTER FAILOVER GROUP "DR_FG" SET REPLICATION_SCHEDULE = 'USING CRON 0 2 * * * UTC'`},
		{"unset schedule", func() (string, error) { return BuildAlterScheduleSQL("DR_FG", "") },
			`ALTER FAILOVER GROUP "DR_FG" UNSET REPLICATION_SCHEDULE`},
		{"set opt refresh", func() (string, error) { return BuildAlterOptimizedRefreshSQL("DR_FG", "FALSE") },
			`ALTER FAILOVER GROUP "DR_FG" SET OPTIMIZED_REFRESH = FALSE`},
		{"unset opt refresh", func() (string, error) { return BuildAlterOptimizedRefreshSQL("DR_FG", "") },
			`ALTER FAILOVER GROUP "DR_FG" UNSET OPTIMIZED_REFRESH`},
		{"set err int", func() (string, error) { return BuildAlterErrorIntegrationSQL("DR_FG", "NOTIF_1") },
			`ALTER FAILOVER GROUP "DR_FG" SET ERROR_INTEGRATION = "NOTIF_1"`},
		{"unset err int", func() (string, error) { return BuildAlterErrorIntegrationSQL("DR_FG", "") },
			`ALTER FAILOVER GROUP "DR_FG" UNSET ERROR_INTEGRATION`},
		{"set comment", func() (string, error) { return BuildAlterCommentSQL("DR_FG", "prod dr") },
			`ALTER FAILOVER GROUP "DR_FG" SET COMMENT = 'prod dr'`},
		{"unset comment", func() (string, error) { return BuildAlterCommentSQL("DR_FG", "") },
			`ALTER FAILOVER GROUP "DR_FG" UNSET COMMENT`},
		{"rename", func() (string, error) { return BuildRenameSQL("DR_FG", "DR_FG_2", false) },
			`ALTER FAILOVER GROUP "DR_FG" RENAME TO DR_FG_2`},
		{"refresh", func() (string, error) { return BuildRefreshSQL("DR_FG") },
			`ALTER FAILOVER GROUP "DR_FG" REFRESH`},
		{"promote", func() (string, error) { return BuildPromotePrimarySQL("DR_FG") },
			`ALTER FAILOVER GROUP "DR_FG" PRIMARY`},
		{"suspend", func() (string, error) { return BuildSuspendSQL("DR_FG", false) },
			`ALTER FAILOVER GROUP "DR_FG" SUSPEND`},
		{"suspend immediate", func() (string, error) { return BuildSuspendSQL("DR_FG", true) },
			`ALTER FAILOVER GROUP "DR_FG" SUSPEND IMMEDIATE`},
		{"resume", func() (string, error) { return BuildResumeSQL("DR_FG") },
			`ALTER FAILOVER GROUP "DR_FG" RESUME`},
		{"drop", func() (string, error) { return BuildDropSQL("DR_FG") },
			`DROP FAILOVER GROUP "DR_FG"`},
		{"show dbs", func() (string, error) { return BuildShowDatabasesSQL("DR_FG") },
			`SHOW DATABASES IN FAILOVER GROUP "DR_FG"`},
		{"show shares", func() (string, error) { return BuildShowSharesSQL("DR_FG") },
			`SHOW SHARES IN FAILOVER GROUP "DR_FG"`},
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

func TestParseShowAndNameList(t *testing.T) {
	if rows := ParseShowResult(nil); rows == nil || len(rows) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", rows)
	}
	rows := ParseShowResult(&snowflake.QueryResult{
		Columns: []string{
			"region_group", "snowflake_region", "created_on", "account_name", "name",
			"type", "comment", "is_primary", "primary", "object_types",
			"allowed_integration_types", "allowed_accounts", "organization_name",
			"account_locator", "replication_schedule", "secondary_state",
			"next_scheduled_refresh", "owner", "is_listing_auto_fulfillment_group",
			"error_integration", "is_optimized_refresh_enabled",
		},
		Rows: [][]any{{
			"PUBLIC", "AWS_US_WEST_2", "2026-01-01", "PROD", "DR_FG",
			"FAILOVER", "primary dr", true, "MYORG.PROD.DR_FG",
			"[DATABASES, ROLES, ACCOUNT PARAMETERS]",
			"[SECURITY INTEGRATIONS, STORAGE INTEGRATIONS]",
			"[MYORG.DR1, MYORG.DR2]", "MYORG", "XY12345",
			"10 MINUTE", "STARTED", "2026-01-02", "ACCOUNTADMIN", false,
			"ERR_INT", true,
		}},
	})
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	r := rows[0]
	if r.Name != "DR_FG" || !r.IsPrimary || !r.IsOptimizedRefreshEnabled || r.OptimizedRefresh != "TRUE" || r.ErrorIntegration != "ERR_INT" {
		t.Fatalf("unexpected parsed row: %+v", r)
	}
	if len(r.ObjectTypes) != 3 || r.ObjectTypes[2] != "ACCOUNT PARAMETERS" {
		t.Errorf("unexpected object types: %+v", r.ObjectTypes)
	}
	if len(r.AllowedIntegrationTypes) != 2 || r.AllowedIntegrationTypes[0] != "SECURITY INTEGRATIONS" {
		t.Errorf("unexpected integration types: %+v", r.AllowedIntegrationTypes)
	}
	if len(r.AllowedAccounts) != 2 || r.AllowedAccounts[1] != "MYORG.DR2" {
		t.Errorf("unexpected allowed accounts: %+v", r.AllowedAccounts)
	}

	// Unset/null optimized_refresh stays "" (distinct from FALSE)
	unsetRows := ParseShowResult(&snowflake.QueryResult{
		Columns: []string{"name", "is_optimized_refresh_enabled"},
		Rows:    [][]any{{"FG_UNSET", nil}, {"FG_FALSE", false}},
	})
	if unsetRows[0].OptimizedRefresh != "" || unsetRows[1].OptimizedRefresh != "FALSE" {
		t.Fatalf("unexpected tri-state optimized refresh: %+v", unsetRows)
	}

	// MarkLocalRows distinguishes local from remote rows and fails closed on empty identity
	marked := MarkLocalRows(
		[]FailoverGroupRow{
			{Name: "DR_FG", OrganizationName: "MYORG", AccountName: "PROD", AccountLocator: "XY12345"},
			{Name: "DR_FG", OrganizationName: "MYORG", AccountName: "DR1", AccountLocator: "AB99999"},
		},
		snowflake.AccountIdentity{OrganizationName: "MYORG", AccountName: "DR1", AccountLocator: "AB99999"},
	)
	if marked[0].IsLocal || !marked[1].IsLocal {
		t.Fatalf("unexpected local flags: %+v", marked)
	}
	failClosed := MarkLocalRows(marked, snowflake.AccountIdentity{})
	if failClosed[0].IsLocal || failClosed[1].IsLocal {
		t.Fatalf("expected fail-closed IsLocal=false, got %+v", failClosed)
	}

	names := ParseNameListResult(&snowflake.QueryResult{
		Columns: []string{"name"},
		Rows:    [][]any{{"DB1"}, {"DB2"}},
	})
	if len(names) != 2 || names[1] != "DB2" {
		t.Fatalf("unexpected names: %+v", names)
	}
}

func TestCanonicalLowercaseIdentifiersAreQuoted(t *testing.T) {
	createSQL, err := BuildCreateSQL(CreateParams{
		Name:                   "fg",
		ObjectTypes:            []string{"DATABASES", "SHARES", "EXTERNAL VOLUMES"},
		AllowedDatabases:       []string{"sales_db", `"already_quoted"`, "MY DB"},
		AllowedShares:          []string{"partner_share"},
		AllowedExternalVolumes: []string{"iceberg_vol", "ALL"},
		AllowedAccounts:        []string{"MYORG.DR1"},
		ErrorIntegration:       "notif_int",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	for _, want := range []string{
		`ALLOWED_DATABASES = "sales_db", "already_quoted", "MY DB"`,
		`ALLOWED_SHARES = "partner_share"`,
		`ALLOWED_EXTERNAL_VOLUMES = "iceberg_vol", ALL`,
		`ERROR_INTEGRATION = "notif_int"`,
	} {
		if !strings.Contains(createSQL, want) {
			t.Errorf("expected %q in SQL:\n%s", want, createSQL)
		}
	}
	assertValidSQL(t, createSQL)

	alterSetSQL, err := BuildAlterSetObjectsSQL(AlterSetParams{
		Name:                   "FG",
		UpdateAllowedDatabases: true,
		AllowedDatabases:       []string{"sales_db", "MY DB"},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !strings.Contains(alterSetSQL, `ALLOWED_DATABASES = "sales_db", "MY DB"`) {
		t.Errorf("lowercase canonical db was not quoted:\n%s", alterSetSQL)
	}
	assertValidSQL(t, alterSetSQL)

	addSQL, err := BuildAlterListMemberSQL("FG", "ADD", "ALLOWED_DATABASES", []string{"sales_db"}, false)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if addSQL != `ALTER FAILOVER GROUP "FG" ADD "sales_db" TO ALLOWED_DATABASES` {
		t.Errorf("got %q", addSQL)
	}
	assertValidSQL(t, addSQL)

	errIntSQL, err := BuildAlterErrorIntegrationSQL("FG", "lower_notif")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if errIntSQL != `ALTER FAILOVER GROUP "FG" SET ERROR_INTEGRATION = "lower_notif"` {
		t.Errorf("got %q", errIntSQL)
	}
	assertValidSQL(t, errIntSQL)
}
