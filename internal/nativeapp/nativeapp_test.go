// SPDX-License-Identifier: GPL-3.0-or-later

package nativeapp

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

func TestBuildCreateApplicationSQL(t *testing.T) {
	cases := []struct {
		name   string
		params CreateApplicationParams
		wants  []string
	}{
		{
			name: "from package with version and patch",
			params: CreateApplicationParams{
				Name:                           "my_app",
				OrReplace:                      true,
				SourceType:                     "APPLICATION_PACKAGE",
				SourceName:                     "my_pkg",
				UsingMode:                      "VERSION",
				Version:                        "v1_0",
				Patch:                          "2",
				DebugMode:                      "TRUE",
				AuthorizeTelemetryEventSharing: "FALSE",
				FeaturePolicy:                  "gov.sec.fp_apps",
				Comment:                        "test app",
			},
			wants: []string{
				"CREATE OR REPLACE APPLICATION my_app",
				"FROM APPLICATION PACKAGE my_pkg",
				"USING VERSION v1_0 PATCH 2",
				"DEBUG_MODE = TRUE",
				"AUTHORIZE_TELEMETRY_EVENT_SHARING = FALSE",
				"COMMENT = 'test app'",
				"WITH FEATURE POLICY = gov.sec.fp_apps",
			},
		},
		{
			name: "from package with stage path",
			params: CreateApplicationParams{
				Name:       "dev_app",
				SourceType: "APPLICATION_PACKAGE",
				SourceName: "dev_pkg",
				UsingMode:  "STAGE_PATH",
				StagePath:  "@dev_pkg.stage_schema.app_stage/v1",
				DebugMode:  "TRUE",
			},
			wants: []string{
				"CREATE APPLICATION dev_app",
				"FROM APPLICATION PACKAGE dev_pkg",
				"USING '@dev_pkg.stage_schema.app_stage/v1'",
				"DEBUG_MODE = TRUE",
			},
		},
		{
			name: "from listing with release channel and background install",
			params: CreateApplicationParams{
				Name:              "MarketApp",
				CaseSensitive:     true,
				SourceType:        "LISTING",
				SourceName:        "GZT1Z12345",
				UsingMode:         "RELEASE_CHANNEL",
				ReleaseChannel:    "DEFAULT",
				BackgroundInstall: "TRUE",
			},
			wants: []string{
				`CREATE APPLICATION "MarketApp"`,
				"FROM LISTING GZT1Z12345",
				"USING RELEASE CHANNEL DEFAULT",
				"BACKGROUND_INSTALL = TRUE",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sql, err := BuildCreateApplicationSQL(tc.params)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			for _, w := range tc.wants {
				if !strings.Contains(sql, w) {
					t.Errorf("expected %q in SQL:\n%s", w, sql)
				}
			}
			assertValidSQL(t, sql)
		})
	}
}

func TestBuildCreateApplicationSQL_Errors(t *testing.T) {
	if _, err := BuildCreateApplicationSQL(CreateApplicationParams{}); err == nil {
		t.Fatal("expected error for missing name")
	}
	if _, err := BuildCreateApplicationSQL(CreateApplicationParams{
		Name: "a", SourceType: "LISTING", SourceName: "L1", UsingMode: "VERSION", Version: "v1",
	}); err == nil {
		t.Fatal("expected error for USING VERSION with LISTING")
	}
	if _, err := BuildCreateApplicationSQL(CreateApplicationParams{
		Name: "a", SourceType: "APPLICATION_PACKAGE", SourceName: "P1", BackgroundInstall: "TRUE",
	}); err == nil {
		t.Fatal("expected error for BACKGROUND_INSTALL with APPLICATION_PACKAGE")
	}
	if _, err := BuildCreateApplicationSQL(CreateApplicationParams{
		Name: "a", SourceType: "LISTING", SourceName: "L1", DebugMode: "TRUE",
	}); err == nil {
		t.Fatal("expected error for DEBUG_MODE with LISTING")
	}
	if _, err := BuildCreateApplicationSQL(CreateApplicationParams{
		Name: "a", SourceType: "APPLICATION_PACKAGE", SourceName: "P1", UsingMode: "RELEASE_CHANNEL", ReleaseChannel: "DEFAULT", DebugMode: "TRUE",
	}); err == nil {
		t.Fatal("expected error for DEBUG_MODE with RELEASE_CHANNEL")
	}
	if _, err := BuildCreatePackageSQL(CreatePackageParams{
		Name: "p", MultipleInstances: "FALSE",
	}); err == nil {
		t.Fatal("expected error for MULTIPLE_INSTANCES = FALSE")
	}
	if _, err := BuildAlterPackagePropertySQL("P", "enableReleaseChannels", "FALSE"); err == nil {
		t.Fatal("expected error for ENABLE_RELEASE_CHANNELS = FALSE")
	}
}

func TestBuildAlterUpgradePolicyDropApplicationSQL(t *testing.T) {
	sqls := []struct {
		fn func() (string, error)
	}{
		{func() (string, error) { return BuildAlterApplicationPropertySQL("APP1", "comment", "hello") }},
		{func() (string, error) { return BuildAlterApplicationPropertySQL("APP1", "comment", "") }},
		{func() (string, error) { return BuildAlterApplicationPropertySQL("APP1", "debugMode", "TRUE") }},
		{func() (string, error) { return BuildAlterApplicationPropertySQL("APP1", "debugMode", "") }},
		{func() (string, error) { return BuildAlterApplicationPropertySQL("APP1", "shareEventsWithProvider", "FALSE") }},
		{func() (string, error) { return BuildAlterApplicationPropertySQL("APP1", "shareEventsWithProvider", "") }},
		{func() (string, error) { return BuildAlterApplicationPropertySQL("APP1", "authorizeTelemetryEventSharing", "TRUE") }},
		{func() (string, error) { return BuildRenameApplicationSQL("APP1", "APP2", false) }},
		{func() (string, error) { return BuildUpgradeApplicationSQL(UpgradeApplicationParams{Name: "APP1"}) }},
		{func() (string, error) { return BuildUpgradeApplicationSQL(UpgradeApplicationParams{Name: "APP1", Mode: "VERSION", Version: "V2", Patch: "1"}) }},
		{func() (string, error) { return BuildUpgradeApplicationSQL(UpgradeApplicationParams{Name: "APP1", Mode: "STAGE_PATH", StagePath: "@pkg.sch.stg/v2"}) }},
		{func() (string, error) { return BuildSetApplicationPolicySQL("APP1", "FEATURE", "DB.SCH.FP", true) }},
		{func() (string, error) { return BuildUnsetApplicationPolicySQL("APP1", "FEATURE") }},
		{func() (string, error) { return BuildSetApplicationPolicySQL("APP1", "MAINTENANCE", "DB.SCH.MP", false) }},
		{func() (string, error) { return BuildUnsetApplicationPolicySQL("APP1", "MAINTENANCE") }},
		{func() (string, error) { return BuildDropApplicationSQL("APP1", false) }},
		{func() (string, error) { return BuildDropApplicationSQL("APP1", true) }},
	}
	for _, tc := range sqls {
		sql, err := tc.fn()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertValidSQL(t, sql)
	}
}

func TestBuildPackageSQL(t *testing.T) {
	createSQL, err := BuildCreatePackageSQL(CreatePackageParams{
		Name:                     "my_pkg",
		IfNotExists:              true,
		Distribution:             "EXTERNAL",
		DataRetentionTimeInDays:  "7",
		MaxDataExtensionTimeDays: "14",
		DefaultDDLCollation:      "en-ci",
		MultipleInstances:        "TRUE",
		EnableReleaseChannels:    "TRUE",
		ListingAutoRefresh:       "FALSE",
		Comment:                  "pkg comment",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	assertValidSQL(t, createSQL)

	alters := []struct {
		prop, val string
	}{
		{"comment", "updated"},
		{"comment", ""},
		{"distribution", "INTERNAL"},
		{"distribution", ""},
		{"dataRetentionTimeInDays", "5"},
		{"dataRetentionTimeInDays", ""},
		{"maxDataExtensionTimeDays", "10"},
		{"maxDataExtensionTimeDays", ""},
		{"defaultDdlCollation", "en-ci"},
		{"defaultDdlCollation", ""},
		{"multipleInstances", "TRUE"},
		{"enableReleaseChannels", "TRUE"},
		{"listingAutoRefresh", "TRUE"},
		{"automaticApplicationMaintenance", "FALSE"},
	}
	for _, a := range alters {
		sql, err := BuildAlterPackagePropertySQL("MY_PKG", a.prop, a.val)
		if err != nil {
			t.Fatalf("alter %s=%q err: %v", a.prop, a.val, err)
		}
		assertValidSQL(t, sql)
	}

	dropSQL, err := BuildDropPackageSQL("MY_PKG")
	if err != nil {
		t.Fatalf("drop err: %v", err)
	}
	assertValidSQL(t, dropSQL)
}

func TestParseShowResults(t *testing.T) {
	appRes := &snowflake.QueryResult{
		Columns: []string{"created_on", "name", "is_default", "is_current", "source_type", "source", "owner", "comment", "version", "label", "patch", "upgrade_state"},
		Rows: [][]interface{}{
			{"2026-01-01", "MY_APP", "Y", "N", "APP_PACKAGE", "MY_PKG", "ACCOUNTADMIN", "hello", "V1", "1.0", "0", "COMPLETE"},
		},
	}
	apps := ParseShowApplicationsResult(appRes)
	if len(apps) != 1 || apps[0].Name != "MY_APP" || !apps[0].IsDefault || apps[0].Source != "MY_PKG" {
		t.Fatalf("unexpected parsed apps: %+v", apps)
	}

	pkgRes := &snowflake.QueryResult{
		Columns: []string{"created_on", "name", "distribution", "owner", "comment", "retention_time"},
		Rows: [][]interface{}{
			{"2026-01-01", "MY_PKG", "EXTERNAL", "ACCOUNTADMIN", "pkg", "1"},
		},
	}
	pkgs := ParseShowPackagesResult(pkgRes)
	if len(pkgs) != 1 || pkgs[0].Name != "MY_PKG" || pkgs[0].Distribution != "EXTERNAL" {
		t.Fatalf("unexpected parsed pkgs: %+v", pkgs)
	}
}
