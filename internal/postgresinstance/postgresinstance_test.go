// SPDX-License-Identifier: GPL-3.0-or-later

package postgresinstance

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
		Name:                    "pg_prod",
		ComputeFamily:           "STANDARD_M",
		StorageSizeGB:           "100",
		AuthenticationAuthority: "POSTGRES_OR_SNOWFLAKE",
		PostgresVersion:         "17",
		NetworkPolicy:           "CORP_NP",
		HighAvailability:        "TRUE",
		StorageIntegration:      "S3_INT",
		PostgresSettings:        `{"max_connections": 200}`,
		Comment:                 "prod db",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	for _, want := range []string{
		"CREATE POSTGRES INSTANCE pg_prod",
		"COMPUTE_FAMILY = 'STANDARD_M'",
		"STORAGE_SIZE_GB = 100",
		"AUTHENTICATION_AUTHORITY = POSTGRES_OR_SNOWFLAKE",
		"POSTGRES_VERSION = 17",
		"NETWORK_POLICY = 'CORP_NP'",
		"HIGH_AVAILABILITY = TRUE",
		"STORAGE_INTEGRATION = 'S3_INT'",
		`POSTGRES_SETTINGS = '{"max_connections": 200}'`,
		"COMMENT = 'prod db'",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("expected %q in SQL:\n%s", want, sql)
		}
	}
	assertValidSQL(t, sql)

	forkSQL, err := BuildCreateSQL(CreateParams{
		Name:             "pg_dev",
		ForkSource:       "MyPgProd",
		ForkTimeMode:     "BEFORE_OFFSET",
		ForkTimeValue:    "-300",
		ComputeFamily:    "STANDARD_S",
		HighAvailability: "FALSE",
	})
	if err != nil {
		t.Fatalf("fork err: %v", err)
	}
	if !strings.Contains(forkSQL, `FORK "MyPgProd"`) {
		t.Errorf("expected quoted FORK source, got:\n%s", forkSQL)
	}
	assertValidSQL(t, forkSQL)

	forkTsSQL, err := BuildCreateSQL(CreateParams{
		Name:          "pg_pit",
		ForkSource:    "pg_prod",
		ForkTimeMode:  "AT_TIMESTAMP",
		ForkTimeValue: "2026-06-01 00:00:00 +0000",
	})
	if err != nil {
		t.Fatalf("fork timestamp err: %v", err)
	}
	if !strings.Contains(forkTsSQL, "AT (TIMESTAMP => '2026-06-01 00:00:00 +0000'::TIMESTAMP_TZ)") {
		t.Errorf("expected ::TIMESTAMP_TZ cast, got:\n%s", forkTsSQL)
	}
	assertValidSQL(t, forkTsSQL)

	if _, err := BuildCreateSQL(CreateParams{
		Name:          "pg_bad",
		ForkSource:    "pg_prod",
		ForkTimeMode:  "BEFORE_OFFSET",
		ForkTimeValue: "300",
	}); err == nil {
		t.Fatal("expected error for positive OFFSET")
	}
}

func TestBuildAlterAndLifecycleSQL(t *testing.T) {
	alters := []AlterPropertyParams{
		{Name: "PG1", Property: "comment", Value: "updated"},
		{Name: "PG1", Property: "comment", Value: ""},
		{Name: "PG1", Property: "networkPolicy", Value: "NP1"},
		{Name: "PG1", Property: "networkPolicy", Value: ""},
		{Name: "PG1", Property: "storageIntegration", Value: "S3_INT"},
		{Name: "PG1", Property: "storageIntegration", Value: ""},
		{Name: "PG1", Property: "postgresSettings", Value: `{"work_mem": "64MB"}`, ApplyMode: "IMMEDIATELY"},
		{Name: "PG1", Property: "postgresSettings", Value: ""},
		{Name: "PG1", Property: "maintenanceWindowStart", Value: "3"},
		{Name: "PG1", Property: "maintenanceWindowStart", Value: ""},
		{Name: "PG1", Property: "computeFamily", Value: "HIGHMEM_L", ApplyMode: "ON", ApplyOnTime: "2026-12-31 02:00:00"},
		{Name: "PG1", Property: "storageSizeGb", Value: "250"},
		{Name: "PG1", Property: "authenticationAuthority", Value: "POSTGRES"},
		{Name: "PG1", Property: "highAvailability", Value: "TRUE"},
		{Name: "PG1", Property: "postgresVersion", Value: "18"},
	}
	for _, p := range alters {
		sql, err := BuildAlterPropertySQL(p)
		if err != nil {
			t.Fatalf("alter %+v err: %v", p, err)
		}
		assertValidSQL(t, sql)
	}

	if _, err := BuildAlterPropertySQL(AlterPropertyParams{
		Name: "PG1", Property: "comment", Value: "nope", ApplyMode: "IMMEDIATELY",
	}); err == nil {
		t.Fatal("expected error when APPLY IMMEDIATELY is used on comment")
	}
	if _, err := BuildAlterPropertySQL(AlterPropertyParams{
		Name: "PG1", Property: "networkPolicy", Value: "NP1", ApplyMode: "IMMEDIATELY",
	}); err == nil {
		t.Fatal("expected error when APPLY IMMEDIATELY is used on networkPolicy")
	}

	lifecycle := []func() (string, error){
		func() (string, error) { return BuildRenameSQL("PG1", "PG2", false) },
		func() (string, error) { return BuildSuspendSQL("PG1") },
		func() (string, error) { return BuildResumeSQL("PG1") },
		func() (string, error) { return BuildResetAccessSQL("PG1", "snowflake_admin") },
		func() (string, error) { return BuildResetAccessSQL("PG1", "application") },
		func() (string, error) { return BuildDropSQL("PG1") },
	}
	for _, fn := range lifecycle {
		sql, err := fn()
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		assertValidSQL(t, sql)
	}
}

func TestParseShowResult(t *testing.T) {
	res := &snowflake.QueryResult{
		Columns: []string{"created_on", "name", "owner", "state", "compute_family", "storage_size_gb", "postgres_version", "is_ha", "host"},
		Rows: [][]interface{}{
			{"2026-01-01", "PG_PROD", "ACCOUNTADMIN", "READY", "STANDARD_M", "100", "17", "true", "pg.snowflake.app"},
		},
	}
	rows := ParseShowResult(res)
	if len(rows) != 1 || rows[0].Name != "PG_PROD" || !rows[0].HighAvailability || rows[0].Host != "pg.snowflake.app" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}

func TestFormatCommandOutput(t *testing.T) {
	res := &snowflake.QueryResult{
		Columns: []string{"status", "host", "access_roles", "default_database"},
		Rows: [][]interface{}{
			{"Postgres instance created.", "pg.snowflake.app", `{"snowflake_admin":"secret1","application":"secret2"}`, "postgres"},
		},
	}
	got := FormatCommandOutput(res)
	for _, want := range []string{
		"status: Postgres instance created.",
		"host: pg.snowflake.app",
		`access_roles: {"snowflake_admin":"secret1","application":"secret2"}`,
		"default_database: postgres",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in formatted output:\n%s", want, got)
		}
	}
}
