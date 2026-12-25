// SPDX-License-Identifier: GPL-3.0-or-later

package warehouse

import (
	"strings"
	"testing"

	"thaw/internal/snowflake"
	"thaw/internal/sqlgrammar"
)

func TestBuildAlterWarehousePropertySQL(t *testing.T) {
	tests := []struct {
		name     string
		property string
		value    string
		want     string
		wantErr  bool
	}{
		{name: "size valid", property: "size", value: "small", want: `ALTER WAREHOUSE "WH" SET WAREHOUSE_SIZE = SMALL`},
		{name: "size invalid", property: "size", value: "HUGE", wantErr: true},
		{name: "autoSuspend zero is null", property: "autoSuspend", value: "0", want: `ALTER WAREHOUSE "WH" SET AUTO_SUSPEND = NULL`},
		{name: "autoSuspend int", property: "autoSuspend", value: "300", want: `ALTER WAREHOUSE "WH" SET AUTO_SUSPEND = 300`},
		{name: "autoSuspend negative", property: "autoSuspend", value: "-5", wantErr: true},
		{name: "autoResume valid", property: "autoResume", value: "true", want: `ALTER WAREHOUSE "WH" SET AUTO_RESUME = TRUE`},
		{name: "autoResume invalid", property: "autoResume", value: "maybe", wantErr: true},
		{name: "comment escapes quotes", property: "comment", value: "it's fine", want: `ALTER WAREHOUSE "WH" SET COMMENT = 'it''s fine'`},
		{name: "comment escapes trailing backslash", property: "comment", value: `path\`, want: `ALTER WAREHOUSE "WH" SET COMMENT = 'path\\'`},
		{name: "scalingPolicy valid", property: "scalingPolicy", value: "economy", want: `ALTER WAREHOUSE "WH" SET SCALING_POLICY = ECONOMY`},
		{name: "resourceMonitor empty is null", property: "resourceMonitor", value: "", want: `ALTER WAREHOUSE "WH" SET RESOURCE_MONITOR = NULL`},
		{name: "resourceMonitor named", property: "resourceMonitor", value: "RM1", want: `ALTER WAREHOUSE "WH" SET RESOURCE_MONITOR = "RM1"`},
		{name: "maxClusterCount int", property: "maxClusterCount", value: "3", want: `ALTER WAREHOUSE "WH" SET MAX_CLUSTER_COUNT = 3`},
		{name: "unknown property", property: "bogus", value: "x", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BuildAlterWarehousePropertySQL("WH", tt.property, tt.value)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got SQL %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuildMeteringHistoryQuery(t *testing.T) {
	sql := BuildMeteringHistoryQuery("WH1", "2026-01-01T00:00:00Z", "2026-02-01T00:00:00Z")
	for _, want := range []string{
		"WAREHOUSE_NAME = 'WH1'",
		"START_TIME >= '2026-01-01T00:00:00Z'::TIMESTAMP_LTZ",
		"START_TIME < '2026-02-01T00:00:00Z'::TIMESTAMP_LTZ",
		"WAREHOUSE_METERING_HISTORY",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("expected %q in SQL:\n%s", want, sql)
		}
	}

	noFilter := BuildMeteringHistoryQuery("", "", "")
	if strings.Contains(noFilter, "WHERE") {
		t.Errorf("expected no WHERE clause when unfiltered:\n%s", noFilter)
	}
}

func TestBuildMeteringHistoryQueryEscapesWarehouse(t *testing.T) {
	sql := BuildMeteringHistoryQuery("O'Brien", "", "")
	if !strings.Contains(sql, "WAREHOUSE_NAME = 'O''Brien'") {
		t.Errorf("expected escaped warehouse name in SQL:\n%s", sql)
	}
}

func TestParseMeteringHistory(t *testing.T) {
	res := &snowflake.QueryResult{
		Columns: []string{
			"START_TIME", "END_TIME", "WAREHOUSE_NAME",
			"CREDITS_USED", "CREDITS_USED_COMPUTE", "CREDITS_USED_CLOUD_SERVICES",
		},
		Rows: [][]interface{}{
			{"2026-01-01T00:00:00Z", "2026-01-01T01:00:00Z", "WH1", 1.5, 1.2, 0.3},
		},
	}
	rows := ParseMeteringHistory(res)
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	got := rows[0]
	if got.WarehouseName != "WH1" || got.CreditsUsed != 1.5 || got.CreditsUsedCompute != 1.2 || got.CreditsUsedCloudServices != 0.3 {
		t.Errorf("unexpected projection: %+v", got)
	}
}

func TestParseMeteringHistoryNil(t *testing.T) {
	if rows := ParseMeteringHistory(nil); len(rows) != 0 {
		t.Errorf("expected empty slice for nil result, got %d", len(rows))
	}
}

func assertValidWarehouseSQL(t *testing.T, sql string) {
	t.Helper()
	v := sqlgrammar.New(sql)
	if !v.ParseTopLevel() {
		t.Fatalf("generated SQL failed sqlgrammar validation:\n%s", sql)
	}
}

func TestBuildCreateAndDropWarehouseSQL(t *testing.T) {
	sql, err := BuildCreateWarehouseSQL(CreateParams{
		Name:                            "analytics_wh",
		OrReplace:                       true,
		WarehouseType:                   "STANDARD",
		WarehouseSize:                   "2X-LARGE",
		Generation:                      "2",
		MaxClusterCount:                 4,
		MinClusterCount:                 1,
		ScalingPolicy:                   "ECONOMY",
		AutoSuspend:                     "300",
		AutoResume:                      true,
		InitiallySuspended:              true,
		ResourceMonitor:                 "RM_PROD",
		EnableQueryAcceleration:         true,
		QueryAccelerationMaxScaleFactor: 8,
		MaxConcurrencyLevel:             12,
		StatementQueuedTimeout:          60,
		StatementTimeout:                3600,
		Comment:                         "team warehouse",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	for _, want := range []string{
		"CREATE OR REPLACE WAREHOUSE analytics_wh",
		"WAREHOUSE_TYPE = STANDARD",
		"WAREHOUSE_SIZE = XXLARGE",
		"GENERATION = '2'",
		"MAX_CLUSTER_COUNT = 4",
		"MIN_CLUSTER_COUNT = 1",
		"SCALING_POLICY = ECONOMY",
		"AUTO_SUSPEND = 300",
		"AUTO_RESUME = TRUE",
		"INITIALLY_SUSPENDED = TRUE",
		`RESOURCE_MONITOR = "RM_PROD"`,
		"ENABLE_QUERY_ACCELERATION = TRUE",
		"QUERY_ACCELERATION_MAX_SCALE_FACTOR = 8",
		"MAX_CONCURRENCY_LEVEL = 12",
		"STATEMENT_QUEUED_TIMEOUT_IN_SECONDS = 60",
		"STATEMENT_TIMEOUT_IN_SECONDS = 3600",
		"COMMENT = 'team warehouse'",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("expected %q in SQL:\n%s", want, sql)
		}
	}
	assertValidWarehouseSQL(t, sql)

	snowparkSQL, err := BuildCreateWarehouseSQL(CreateParams{
		Name:               "ml_wh",
		WarehouseType:      "SNOWPARK-OPTIMIZED",
		WarehouseSize:      "MEDIUM",
		Generation:         "1",
		AutoResume:         true,
		InitiallySuspended: true,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !strings.Contains(snowparkSQL, "WAREHOUSE_TYPE = 'SNOWPARK-OPTIMIZED'") {
		t.Errorf("expected SNOWPARK-OPTIMIZED clause:\n%s", snowparkSQL)
	}
	assertValidWarehouseSQL(t, snowparkSQL)

	interactiveSQL, err := BuildCreateWarehouseSQL(CreateParams{
		Name:               "fast_wh",
		IfNotExists:        true,
		Interactive:        true,
		WarehouseSize:      "SMALL",
		AutoSuspend:        "0",
		AutoResume:         true,
		InitiallySuspended: true,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !strings.Contains(interactiveSQL, "CREATE INTERACTIVE WAREHOUSE IF NOT EXISTS fast_wh") {
		t.Errorf("expected INTERACTIVE WAREHOUSE clause:\n%s", interactiveSQL)
	}
	if !strings.Contains(interactiveSQL, "AUTO_SUSPEND = NULL") {
		t.Errorf("expected AUTO_SUSPEND = NULL:\n%s", interactiveSQL)
	}
	assertValidWarehouseSQL(t, interactiveSQL)

	if _, err := BuildCreateWarehouseSQL(CreateParams{}); err == nil {
		t.Error("expected error for missing name")
	}
	if _, err := BuildCreateWarehouseSQL(CreateParams{Name: "wh", OrReplace: true, IfNotExists: true}); err == nil {
		t.Error("expected error for mutually exclusive flags")
	}
	if _, err := BuildCreateWarehouseSQL(CreateParams{Name: "wh", WarehouseSize: "GIGANTIC"}); err == nil {
		t.Error("expected error for invalid size")
	}
	if _, err := BuildCreateWarehouseSQL(CreateParams{Name: "wh", MinClusterCount: 4, MaxClusterCount: 2}); err == nil {
		t.Error("expected error when MIN_CLUSTER_COUNT > MAX_CLUSTER_COUNT")
	}
	if _, err := BuildCreateWarehouseSQL(CreateParams{Name: "wh", WarehouseType: "SNOWPARK-OPTIMIZED", Generation: "2"}); err == nil {
		t.Error("expected error for SNOWPARK-OPTIMIZED + GENERATION = '2'")
	}

	dropSQL, err := BuildDropWarehouseSQL("ANALYTICS_WH")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dropSQL != `DROP WAREHOUSE "ANALYTICS_WH"` {
		t.Errorf("got %q", dropSQL)
	}
	assertValidWarehouseSQL(t, dropSQL)
}
