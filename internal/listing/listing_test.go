// SPDX-License-Identifier: GPL-3.0-or-later

package listing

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

func TestBuildListingSQL(t *testing.T) {
	createYAML, err := BuildCreateSQL(CreateParams{
		Name:         "my_listing",
		IfNotExists:  true,
		TargetType:   "SHARE",
		TargetName:   "my_share",
		SourceMode:   "YAML",
		ManifestYAML: "title: My Dataset\nsubtitle: Demo",
		Publish:      "FALSE",
		Review:       "FALSE",
		Comment:      "draft listing",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	for _, want := range []string{
		"CREATE EXTERNAL LISTING IF NOT EXISTS my_listing",
		"SHARE my_share",
		"PUBLISH = FALSE",
		"REVIEW = FALSE",
		"COMMENT = 'draft listing'",
	} {
		if !strings.Contains(createYAML, want) {
			t.Errorf("expected %q in SQL:\n%s", want, createYAML)
		}
	}
	assertValidSQL(t, createYAML)

	createStage, err := BuildCreateSQL(CreateParams{
		Name:          "pkg_listing",
		TargetType:    "APPLICATION_PACKAGE",
		TargetName:    `"MyPkg"`,
		SourceMode:    "STAGE",
		StageLocation: "@db.sch.stg/manifest.yml",
		Publish:       "TRUE",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !strings.Contains(createStage, `APPLICATION PACKAGE "MyPkg"`) {
		t.Errorf("expected quoted package name, got:\n%s", createStage)
	}
	assertValidSQL(t, createStage)

	createQualShare, err := BuildCreateSQL(CreateParams{
		Name:         "qual_share_listing",
		TargetType:   "SHARE",
		TargetName:   `MYORG.ACCT."MyShare"`,
		SourceMode:   "YAML",
		ManifestYAML: "title: Shared",
	})
	if err != nil {
		t.Fatalf("qualified share err: %v", err)
	}
	assertValidSQL(t, createQualShare)

	sqls := []struct {
		fn func() (string, error)
	}{
		{func() (string, error) { return BuildShowAvailableSQL("ALL", 200) }},
		{func() (string, error) { return BuildShowAvailableSQL("SHARED_WITH_ME", 100) }},
		{func() (string, error) { return BuildShowAvailableSQL("IMPORTED", 50) }},
		{func() (string, error) { return BuildShowAvailableSQL("ORGANIZATION", 50) }},
		{func() (string, error) { return BuildDescribeSQL("MY_LISTING", "") }},
		{func() (string, error) { return BuildDescribeSQL("MY_LISTING", "DRAFT") }},
		{func() (string, error) { return BuildDescribeSQL("MY_LISTING", "PUBLISHED") }},
		{func() (string, error) { return BuildDescribeAvailableSQL("GZT1Z12345") }},
		{func() (string, error) { return BuildAlterActionSQL("MY_LISTING", "PUBLISH") }},
		{func() (string, error) { return BuildAlterActionSQL("MY_LISTING", "UNPUBLISH") }},
		{func() (string, error) { return BuildAlterActionSQL("MY_LISTING", "REVIEW") }},
		{func() (string, error) { return BuildAlterCommentSQL("MY_LISTING", "updated") }},
		{func() (string, error) { return BuildRenameSQL("MY_LISTING", "NEW_LISTING", false) }},
		{func() (string, error) {
			return BuildAlterManifestSQL(AlterManifestParams{
				Name:         "MY_LISTING",
				ManifestYAML: "title: Updated",
				Publish:      "TRUE",
				Comment:      "rev 2",
			})
		}},
		{func() (string, error) { return BuildDropSQL("MY_LISTING") }},
	}
	for _, tc := range sqls {
		sql, err := tc.fn()
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		assertValidSQL(t, sql)
	}
}

func TestParseListingResults(t *testing.T) {
	showRes := &snowflake.QueryResult{
		Columns: []string{"global_name", "name", "title", "state", "is_application", "owner", "comment"},
		Rows: [][]interface{}{
			{"GZ123", "MY_LISTING", "Sales Data", "PUBLISHED", "false", "ACCOUNTADMIN", "prod"},
		},
	}
	rows := ParseShowResult(showRes)
	if len(rows) != 1 || rows[0].Name != "MY_LISTING" || rows[0].State != "PUBLISHED" {
		t.Fatalf("unexpected rows: %+v", rows)
	}

	availRes := &snowflake.QueryResult{
		Columns: []string{"global_name", "title", "profile", "is_imported", "is_application"},
		Rows: [][]interface{}{
			{"GZ999", "Weather Feed", "Acme", "true", "false"},
		},
	}
	avail := ParseShowAvailableResult(availRes)
	if len(avail) != 1 || avail[0].GlobalName != "GZ999" || !avail[0].IsImported {
		t.Fatalf("unexpected avail rows: %+v", avail)
	}

	descTabular := &snowflake.QueryResult{
		Columns: []string{"global_name", "name", "state", "manifest_yaml"},
		Rows: [][]interface{}{
			{"GZ123", "MY_LISTING", "DRAFT", "title: Hello\n"},
		},
	}
	detail := ParseDescribeResult(descTabular)
	if strings.TrimSpace(detail.ManifestYAML) != "title: Hello" || len(detail.Properties) != 4 {
		t.Fatalf("unexpected tabular describe: %+v", detail)
	}
}
