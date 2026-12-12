// SPDX-License-Identifier: GPL-3.0-or-later

package sqleditor

import (
	"context"
	"strings"
	"testing"
)

// TestIssue1070_InsertOverwriteDeletingWhere_AntiPatterns verifies structural
// anti-pattern diagnostics for Snowflake's conditional INSERT OVERWRITE ...
// DELETING WHERE syntax (issue #1070).
func TestIssue1070_InsertOverwriteDeletingWhere_AntiPatterns(t *testing.T) {
	clean := []string{
		`INSERT OVERWRITE INTO t DELETING WHERE (region = 'Europe') SELECT region, id FROM staging`,
		`INSERT OVERWRITE INTO t AS tgt DELETING WHERE (tgt.region = 'Europe') VALUES ('Europe', 1)`,
		`INSERT OVERWRITE INTO db.s.t AS tgt DELETING WHERE (tgt.region = 'Europe') (region, id) VALUES ('Europe', 1)`,
		`INSERT OVERWRITE INTO t AS tgt USING (SELECT id, val FROM src) AS d DELETING WHERE (tgt.id IN (SELECT id FROM d)) SELECT id, val FROM d`,
		`INSERT OVERWRITE INTO t AS tgt USING (SELECT id, val FROM src) d DELETING WHERE (tgt.id IN (SELECT id FROM d)) (id, val) SELECT id, val FROM d`,
		`INSERT OVERWRITE INTO t DELETING WHERE (id = 1) (SELECT 1, 2)`,
		`INSERT OVERWRITE INTO t DELETING WHERE (id = 1) WITH c AS (SELECT 1) SELECT * FROM c`,
	}
	for _, sql := range clean {
		if m := antiPatternMarkers(sql); len(m) != 0 {
			t.Errorf("expected no anti-pattern markers for %q, got %+v", sql, m)
		}
	}

	flagged := []struct {
		sql  string
		want string
	}{
		{
			`INSERT INTO t DELETING WHERE (a = 1) SELECT 1`,
			"DELETING WHERE is only supported with INSERT OVERWRITE INTO",
		},
		{
			`INSERT OVERWRITE ALL DELETING WHERE (a = 1) INTO t1 SELECT 1`,
			"DELETING WHERE is not supported with multi-table INSERT",
		},
		{
			`INSERT OVERWRITE INTO t AS tgt USING (SELECT id FROM src) AS d DELETING WHERE (tgt.id IN (SELECT id FROM d))`,
			"INSERT OVERWRITE INTO requires a source SELECT or VALUES clause",
		},
		{
			`INSERT OVERWRITE INTO t DELETING (a = 1) SELECT 1`,
			"DELETING must be followed by WHERE",
		},
		{
			`INSERT OVERWRITE INTO t DELETING WHERE a = 1 SELECT 1`,
			"DELETING WHERE requires a parenthesized predicate",
		},
		{
			`INSERT OVERWRITE INTO t DELETING WHERE () SELECT 1`,
			"DELETING WHERE predicate must not be empty",
		},
		{
			`INSERT OVERWRITE INTO t USING (SELECT id FROM src) AS d SELECT id FROM d`,
			"USING clause in INSERT OVERWRITE requires DELETING WHERE",
		},
		{
			`INSERT OVERWRITE INTO t AS tgt SELECT 1`,
			"Target table alias (AS <alias>) in INSERT OVERWRITE requires DELETING WHERE",
		},
	}
	for _, tc := range flagged {
		m := antiPatternMarkers(tc.sql)
		found := false
		for _, k := range m {
			if strings.Contains(k.Message, tc.want) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("for %q: expected marker containing %q, got %+v", tc.sql, tc.want, m)
		}
	}
}

// TestIssue1070_InsertOverwriteDeletingWhere_BareColRefs verifies that explicit
// target column lists AFTER DELETING WHERE (...) are validated against the
// target table's columns, and that a parenthesized subquery `(SELECT ...)` is
// not misread as a column list.
func TestIssue1070_InsertOverwriteDeletingWhere_BareColRefs(t *testing.T) {
	resolved := []ResolvedRef{
		{Alias: "TGT", DB: "DB", Schema: "SCH", Name: "TARGET_TBL"},
		{Alias: "TARGET_TBL", DB: "DB", Schema: "SCH", Name: "TARGET_TBL"},
		{Alias: "STAGING", DB: "DB", Schema: "SCH", Name: "STAGING"},
	}
	colEntries := []ColEntry{
		{DB: "DB", Schema: "SCH", Name: "TARGET_TBL", Cols: []ColInfo{
			{Name: "ID", DataType: "NUMBER"},
			{Name: "REGION", DataType: "VARCHAR"},
		}},
		{DB: "DB", Schema: "SCH", Name: "STAGING", Cols: []ColInfo{
			{Name: "ID", DataType: "NUMBER"},
			{Name: "REGION", DataType: "VARCHAR"},
		}},
	}

	validSQL := `INSERT OVERWRITE INTO target_tbl AS tgt
		USING (SELECT id, region FROM staging) AS d
		DELETING WHERE (tgt.id IN (SELECT id FROM d))
		(id, region)
		SELECT id, region FROM d`
	if m := ValidateBareColumnRefs(ValidateBareColsRequest{
		SQL:          validSQL,
		StmtRanges:   GetStatementRanges(validSQL),
		ResolvedRefs: resolved,
		ColEntries:   colEntries,
	}); len(m) != 0 {
		t.Errorf("expected no bare-col markers for valid column list, got %+v", m)
	}

	invalidSQL := `INSERT OVERWRITE INTO target_tbl AS tgt
		USING (SELECT id, region FROM staging) AS d
		DELETING WHERE (tgt.id IN (SELECT id FROM d))
		(id, bogus_col)
		SELECT id, region FROM d`
	m := ValidateBareColumnRefs(ValidateBareColsRequest{
		SQL:          invalidSQL,
		StmtRanges:   GetStatementRanges(invalidSQL),
		ResolvedRefs: resolved,
		ColEntries:   colEntries,
	})
	if len(m) != 1 || !strings.Contains(m[0].Message, "bogus_col") {
		t.Errorf("expected missing-column marker for bogus_col, got %+v", m)
	}

	// Parenthesized subquery must NOT be mistaken for a column list.
	subqSQL := `INSERT OVERWRITE INTO target_tbl DELETING WHERE (id = 1) (SELECT id, region FROM staging)`
	if m := ValidateBareColumnRefs(ValidateBareColsRequest{
		SQL:          subqSQL,
		StmtRanges:   GetStatementRanges(subqSQL),
		ResolvedRefs: resolved,
		ColEntries:   colEntries,
	}); len(m) != 0 {
		t.Errorf("parenthesized subquery misread as column list: %+v", m)
	}
}

// TestIssue1070_InsertOverwriteDeletingWhere_TablesExistAndSemantics verifies
// end-to-end schema-aware diagnostics (via Diagnose):
//   - target_tbl and staging are existence-checked
//   - delta alias `d` from USING (...) AS d is NOT flagged as a missing table
//   - target alias `tgt.col` and delta alias `d.col` are semantically validated
//   - typos in target/delta columns or missing target tables ARE flagged
func TestIssue1070_InsertOverwriteDeletingWhere_TablesExistAndSemantics(t *testing.T) {
	provider := &fakeProvider{
		session:   SessionContext{Database: "DB", Schema: "SCH"},
		databases: []string{"DB"},
		schemas:   map[string][]string{"DB": {"SCH"}},
		objects: map[string][]StoreObject{
			schemaObjectKey("DB", "SCH"): {
				{DB: "DB", Schema: "SCH", Name: "TARGET_TBL", Kind: "TABLE"},
				{DB: "DB", Schema: "SCH", Name: "STAGING", Kind: "TABLE"},
			},
		},
		columns: map[string][]ColInfo{
			"DB\x00SCH\x00TARGET_TBL": {
				{Name: "ID", DataType: "NUMBER"},
				{Name: "REGION", DataType: "VARCHAR"},
			},
			"DB\x00SCH\x00STAGING": {
				{Name: "ID", DataType: "NUMBER"},
				{Name: "REGION", DataType: "VARCHAR"},
			},
		},
	}

	// 1. Fully valid conditional INSERT OVERWRITE with USING + AS aliases -> 0 markers.
	cleanSQL := `INSERT OVERWRITE INTO target_tbl AS tgt
USING (SELECT id, region FROM staging) AS d
DELETING WHERE (tgt.id IN (SELECT id FROM d))
(id, region)
SELECT d.id, d.region FROM d;`
	if markers, _ := Diagnose(context.Background(), provider, cleanSQL); len(markers) != 0 {
		t.Errorf("expected 0 diagnostics for valid conditional INSERT OVERWRITE, got %+v", markers)
	}

	// 2. Valid conditional INSERT OVERWRITE with VALUES (no FROM/USING) -> 0 markers.
	valuesSQL := `INSERT OVERWRITE INTO target_tbl AS tgt
DELETING WHERE (tgt.region = 'Europe')
(id, region)
VALUES (1, 'Europe');`
	if markers, _ := Diagnose(context.Background(), provider, valuesSQL); len(markers) != 0 {
		t.Errorf("expected 0 diagnostics for VALUES conditional INSERT OVERWRITE, got %+v", markers)
	}

	// 3. Valid conditional INSERT OVERWRITE with wildcard USING (SELECT * FROM staging) -> 0 markers.
	wildcardUsingSQL := `INSERT OVERWRITE INTO target_tbl AS tgt
USING (SELECT * FROM staging) d
DELETING WHERE (tgt.id IN (SELECT id FROM d))
SELECT id, region FROM d;`
	if markers, _ := Diagnose(context.Background(), provider, wildcardUsingSQL); len(markers) != 0 {
		t.Errorf("expected 0 diagnostics for wildcard USING conditional INSERT OVERWRITE, got %+v", markers)
	}

	// 4. Missing target table MUST be flagged.
	missingTargetSQL := `INSERT OVERWRITE INTO ghost_tbl DELETING WHERE (id = 1) VALUES (1, 'EU');`
	markers, _ := Diagnose(context.Background(), provider, missingTargetSQL)
	foundMissing := false
	for _, m := range markers {
		if strings.Contains(m.Message, "ghost_tbl") {
			foundMissing = true
			break
		}
	}
	if !foundMissing {
		t.Errorf("expected missing-table error for ghost_tbl, got %+v", markers)
	}

	// 5. Typo on target alias column in DELETING WHERE MUST be flagged.
	badTargetColSQL := `INSERT OVERWRITE INTO target_tbl AS tgt
DELETING WHERE (tgt.nonexistent_col = 'Europe')
VALUES (1, 'Europe');`
	markers, _ = Diagnose(context.Background(), provider, badTargetColSQL)
	foundBadCol := false
	for _, m := range markers {
		if strings.Contains(m.Message, "nonexistent_col") {
			foundBadCol = true
			break
		}
	}
	if !foundBadCol {
		t.Errorf("expected column-not-found marker for tgt.nonexistent_col, got %+v", markers)
	}

	// 6. Typo on delta alias column MUST be flagged.
	badDeltaColSQL := `INSERT OVERWRITE INTO target_tbl AS tgt
USING (SELECT id, region FROM staging) AS d
DELETING WHERE (tgt.id IN (SELECT id FROM d))
SELECT d.id, d.typo_col FROM d;`
	markers, _ = Diagnose(context.Background(), provider, badDeltaColSQL)
	foundBadDelta := false
	for _, m := range markers {
		if strings.Contains(m.Message, "typo_col") {
			foundBadDelta = true
			break
		}
	}
	if !foundBadDelta {
		t.Errorf("expected column-not-found marker for d.typo_col, got %+v", markers)
	}
}

// TestIssue1070_AutocompleteAndCasing verifies autocomplete (ParseJoinTables,
// CTEColumns for delta alias, GrammarExpected) and keyword casing for DELETING.
func TestIssue1070_AutocompleteAndCasing(t *testing.T) {
	sql := `INSERT OVERWRITE INTO db.sch.target_tbl AS tgt
USING (SELECT id, region FROM db.sch.staging) AS d
DELETING WHERE (tgt.id IN (SELECT id FROM d))
SELECT d.id, d.region FROM d`

	// ParseJoinTables must extract target_tbl with alias TGT and staging.
	refs := ParseJoinTables(sql)
	foundTgt := false
	for _, r := range refs {
		if r.DB == "DB" && r.Schema == "SCH" && r.Name == "TARGET_TBL" && r.Alias == "TGT" {
			foundTgt = true
		}
	}
	if !foundTgt {
		t.Errorf("ParseJoinTables missing target_tbl AS tgt: %+v", refs)
	}

	// Unaliased INSERT OVERWRITE INTO target_tbl DELETING WHERE ... must NOT capture DELETING as alias.
	unaliased := `INSERT OVERWRITE INTO target_tbl DELETING WHERE (id = 1) VALUES (1)`
	refs2 := ParseJoinTables(unaliased)
	if len(refs2) != 1 || refs2[0].Name != "TARGET_TBL" || refs2[0].Alias != "TARGET_TBL" {
		t.Errorf("ParseJoinTables(%q) = %+v, want TARGET_TBL with alias TARGET_TBL", unaliased, refs2)
	}

	// GetAutocompleteContext must expose delta alias `D` columns in CTEColumns.
	ctx := GetAutocompleteContext(sql, len(sql))
	foundDeltaCols := false
	for _, entry := range ctx.CTEColumns {
		if entry.Name == "D" && len(entry.Cols) == 2 {
			foundDeltaCols = true
		}
	}
	if !foundDeltaCols {
		t.Errorf("GetAutocompleteContext missing CTEColumns for USING delta alias D: %+v", ctx.CTEColumns)
	}

	// ApplyCasing must treat DELETING and OVERWRITE as keywords (not identifiers).
	got := ApplyCasing("insert overwrite into my_tbl deleting where (region = 'EU') select 1", "UPPER", "lower", "UPPER")
	want := "INSERT OVERWRITE INTO my_tbl DELETING WHERE (region = 'EU') SELECT 1"
	if got != want {
		t.Errorf("ApplyCasing = %q, want %q", got, want)
	}
}
