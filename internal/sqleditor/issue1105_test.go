package sqleditor

import (
	"slices"
	"strings"
	"testing"
)

// Regression tests for issue #1105 — wiring query-construct grammar into
// SELECT / WITH for GrammarExpectedAt, GetExpectedKindsAtPosition,
// ValidateGrammar, and ValidateAntiPatterns.

func TestIssue1105_GrammarExpectedAt(t *testing.T) {
	tests := []struct {
		name         string
		sql          string // `|` marks cursor position
		wantKeywords []string
		notKeywords  []string
		wantKinds    []string
	}{
		{
			name:         "FROM slot offers table/view/stream kinds and FROM construct keywords",
			sql:          "SELECT * FROM |",
			wantKeywords: []string{"LATERAL", "TABLE", "DIRECTORY", "SEMANTIC_VIEW"},
			notKeywords:  []string{"WHERE", "GROUP", "ORDER"},
			wantKinds:    []string{"table", "view", "stream"},
		},
		{
			name:      "stage ref after @ offers stage kind",
			sql:       "SELECT $1 FROM @|",
			wantKinds: []string{"stage"},
		},
		{
			name:      "SEMANTIC_VIEW( offers semantic view kind",
			sql:       "SELECT * FROM SEMANTIC_VIEW(|",
			wantKinds: []string{"semantic view"},
		},
		{
			name: "after FROM t offers join, time-travel, transform, sample, resample, connect-by keywords",
			sql:  "SELECT * FROM t |",
			wantKeywords: []string{
				"JOIN", "INNER", "LEFT", "RIGHT", "FULL", "NATURAL", "CROSS", "ASOF",
				"AT", "BEFORE", "CHANGES", "MATCH_RECOGNIZE", "PIVOT", "UNPIVOT",
				"SAMPLE", "TABLESAMPLE", "RESAMPLE", "START", "CONNECT",
				"WHERE", "GROUP", "ORDER", "LIMIT", "OFFSET", "FETCH", "FOR",
			},
			notKeywords: []string{"FROM", "OUTER", "DIRECTED", "ON", "USING", "MATCH_CONDITION"},
		},
		{
			name:         "after FROM t INNER offers DIRECTED and JOIN",
			sql:          "SELECT * FROM t INNER |",
			wantKeywords: []string{"DIRECTED", "JOIN"},
			notKeywords:  []string{"OUTER", "WHERE"},
		},
		{
			name:         "ORDER BY a offers ASC, DESC, NULLS",
			sql:          "SELECT a FROM t ORDER BY a |",
			wantKeywords: []string{"ASC", "DESC", "NULLS", "LIMIT", "OFFSET", "FETCH", "FOR"},
			notKeywords:  []string{"WHERE", "GROUP", "HAVING", "QUALIFY", "ORDER"},
		},
		{
			name:         "FOR UPDATE offers NOWAIT, WAIT",
			sql:          "SELECT a FROM t FOR UPDATE |",
			wantKeywords: []string{"NOWAIT", "WAIT"},
			notKeywords:  []string{"WHERE", "ORDER", "LIMIT"},
		},
		{
			name:         "FETCH offers FIRST, NEXT",
			sql:          "SELECT a FROM t FETCH |",
			wantKeywords: []string{"FIRST", "NEXT"},
		},
		{
			name:         "LIMIT 5 offers OFFSET, FOR, set ops — not WHERE/GROUP/HAVING/QUALIFY/ORDER",
			sql:          "SELECT a FROM t LIMIT 5 |",
			wantKeywords: []string{"OFFSET", "FOR", "UNION", "INTERSECT", "EXCEPT", "MINUS"},
			notKeywords:  []string{"WHERE", "GROUP", "HAVING", "QUALIFY", "ORDER", "LIMIT", "FETCH"},
		},
		{
			name:        "SELECT TOP does not offer FROM/WHERE",
			sql:         "SELECT TOP |",
			notKeywords: []string{"FROM", "WHERE", "GROUP", "ORDER"},
			wantKinds:   []string{"NumberLit"},
		},
		{
			name:         "SELECT a offers INTO alongside FROM",
			sql:          "SELECT a |",
			wantKeywords: []string{"INTO", "FROM", "WHERE"},
		},
		{
			name:         "AT ( offers TIMESTAMP, OFFSET, STATEMENT, STREAM, Iceberg VERSION_*",
			sql:          "SELECT * FROM t AT (|",
			wantKeywords: []string{"TIMESTAMP", "OFFSET", "STATEMENT", "STREAM", "VERSION_TAG", "VERSION_REF", "VERSION"},
		},
		{
			name:         "MATCH_RECOGNIZE ( offers PARTITION, ORDER, MEASURES, ONE, ALL, AFTER, PATTERN",
			sql:          "SELECT * FROM t MATCH_RECOGNIZE (|",
			wantKeywords: []string{"PARTITION", "ORDER", "MEASURES", "ONE", "ALL", "AFTER", "PATTERN"},
		},
		{
			name:         "RESAMPLE ( offers USING, INCREMENT, PARTITION, METADATA_COLUMNS",
			sql:          "SELECT * FROM t RESAMPLE (|",
			wantKeywords: []string{"USING", "INCREMENT", "PARTITION", "METADATA_COLUMNS"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			idx := strings.IndexByte(tt.sql, '|')
			if idx < 0 {
				t.Fatalf("missing cursor marker | in %q", tt.sql)
			}
			src := tt.sql[:idx] + tt.sql[idx+1:]
			exp := GrammarExpectedAt(src, idx)
			if exp == nil {
				t.Fatalf("GrammarExpectedAt(%q, %d) = nil", src, idx)
			}
			for _, kw := range tt.wantKeywords {
				if !grammarExpHas(exp, kw) {
					t.Errorf("GrammarExpectedAt(%q) keywords=%v; missing %q", src, exp.Keywords, kw)
				}
			}
			for _, kw := range tt.notKeywords {
				if grammarExpHas(exp, kw) {
					t.Errorf("GrammarExpectedAt(%q) keywords=%v; unexpected %q", src, exp.Keywords, kw)
				}
			}
			for _, k := range tt.wantKinds {
				if !grammarKindHas(exp, k) {
					t.Errorf("GrammarExpectedAt(%q) kinds=%v; missing %q", src, exp.Kinds, k)
				}
			}
		})
	}
}

func TestIssue1105_GetExpectedKindsAtPosition(t *testing.T) {
	gotFrom := GetExpectedKindsAtPosition("SELECT * FROM my_tbl", 1, 17)
	for _, want := range []string{"table", "view", "stream"} {
		if !slices.Contains(gotFrom, want) {
			t.Errorf("GetExpectedKindsAtPosition(FROM my_tbl) = %v; missing %q", gotFrom, want)
		}
	}

	gotSV := GetExpectedKindsAtPosition("SELECT * FROM SEMANTIC_VIEW(my_sv DIMENSIONS r)", 1, 31)
	if !slices.Contains(gotSV, "semantic view") {
		t.Errorf("GetExpectedKindsAtPosition(SEMANTIC_VIEW(my_sv)) = %v; missing semantic view", gotSV)
	}
}

func TestIssue1105_ValidateGrammarAndAntiPatterns(t *testing.T) {
	// Malformed constructs must produce grammar warnings.
	malformed := []string{
		`SELECT * FROM a ASOF JOIN b ON a.id = b.id`,
		`SELECT * FROM a ASOF JOIN b MATCH_CONDITION (a.t = b.t)`,
		`SELECT * FROM a ASOF JOIN b MATCH_CONDITION (a.ts >= b.ts) ON a.x = b.x OR a.y = b.y`,
		`SELECT * FROM t SAMPLE`,
		`SELECT * FROM t SAMPLE FOO (10)`,
		`SELECT * FROM t SAMPLE SYSTEM (10 ROWS)`,
		`SELECT * FROM t AT`,
		`SELECT * FROM t AT (BOGUS => 1)`,
		`SELECT * FROM t BEFORE (STREAM => 's')`,
		`SELECT * FROM t CHANGES (INFORMATION => DEFAULT)`,
		`SELECT * FROM t CHANGES (INFORMATION => DEFAULT) BEFORE (TIMESTAMP => 1)`,
		`SELECT * FROM t PIVOT (SUM(a))`,
		`SELECT * FROM t UNPIVOT INCLUDE (v FOR n IN (a))`,
		`SELECT * FROM t MATCH_RECOGNIZE (PARTITION BY c)`,
		`SELECT * FROM a LEFT INNER JOIN b ON a.id = b.id`,
		`SELECT * FROM a CROSS JOIN b ON a.id = b.id`,
		`SELECT * FROM a DIRECTED JOIN b ON a.id = b.id`,
		`SELECT a FROM t GROUP BY CUBE ()`,
		`SELECT a FROM t GROUP BY GROUPING SETS`,
		`SELECT a FROM t ORDER BY a NULLS MIDDLE`,
		`SELECT a FROM t LIMIT`,
		`SELECT a FROM t FETCH FIRST ROWS ONLY`,
		`SELECT a FROM t FOR UPDATE WAIT`,
		`SELECT TOP`,
		`SELECT a INTO FROM t`,
		`SELECT * FROM t START WITH a = 1`,
		`SELECT * FROM t CONNECT BY a = b`,
		`SELECT * FROM t CONNECT BY PRIOR a = PRIOR b`,
		`SELECT * FROM t RESAMPLE (PARTITION BY id)`,
		`SELECT * FROM SEMANTIC_VIEW()`,
		`SELECT * FROM SEMANTIC_VIEW(sv)`,
		`SELECT * FROM SEMANTIC_VIEW(sv WHERE x = 1)`,
		`WITH c AS (SELECT 1)`,
	}
	for _, sql := range malformed {
		if m := grammarMarkers(sql); len(m) == 0 {
			t.Errorf("expected ValidateGrammar diagnostic for %q, got none", sql)
		}
	}

	// Valid Iceberg AT (VERSION_TAG / VERSION_REF / VERSION) and other new forms
	// must produce zero grammar AND zero anti-pattern markers.
	clean := []string{
		`SELECT * FROM my_iceberg AT (VERSION_TAG => 'audit_2026_q1')`,
		`SELECT * FROM my_iceberg AT (VERSION_REF => 'main')`,
		`SELECT * FROM my_iceberg AT (VERSION => 1234567890)`,
		`SELECT * FROM t BEFORE (TIMESTAMP => '2024-01-01'::timestamp_ltz)`,
		`SELECT * FROM t BEFORE (OFFSET => -60)`,
		`SELECT * FROM t BEFORE (STATEMENT => '01a2b3c4')`,
		`SELECT * FROM (SELECT 1 AS a, 2 AS d, 'x' AS q1, 'x' AS q2) PIVOT (SUM(a) FOR q1 IN ('x','y')) PIVOT (MAX(d) FOR q2 IN ('x','y'))`,
		`SELECT * FROM t PIVOT (SUM(a) FOR m IN ('x','y')) UNPIVOT (v FOR k IN (x, y))`,
		`SELECT * FROM db..t`,
		`SELECT * FROM ((SELECT 1) UNION ALL (SELECT 2)) u`,
		`SELECT * FROM IDENTIFIER(?)`,
		`SELECT * FROM a INNER DIRECTED JOIN b ON a.id = b.id FIRST(b)`,
		`SELECT * FROM SEMANTIC_VIEW(my_sv DIMENSIONS r METRICS m VARIABLES min_amt => 100)`,
		`SELECT a FROM t LIMIT NULL`,
		`SELECT a FROM t LIMIT ''`,
		`SELECT a FROM t LIMIT $$$$`,
		`SELECT * FROM sample SAMPLE (10)`,
		`SELECT * FROM limit LIMIT 5`,
		`SELECT * FROM VALUES (1, 'one'), (2, 'two')`,
		`SELECT * FROM t SAMPLE (?)`,
		`SELECT a FROM t GROUP BY cube, rollup`,
		`SELECT a FROM t GROUP BY cube ORDER BY 1`,
		`SELECT top FROM t`,
		`SELECT TOP 1 top FROM t`,
		`SELECT * FROM t match_recognize`,
		`SELECT * FROM t resample`,
		`SELECT * FROM t AT (TIMESTAMP => $x) CHANGES (INFORMATION => DEFAULT)`,
		`SELECT $1 FROM '@my stage/path'`,
		`SELECT a, b, FROM t`,
	}
	for _, sql := range clean {
		if m := grammarMarkers(sql); len(m) != 0 {
			t.Errorf("expected no grammar markers for %q, got %+v", sql, m)
		}
		if m := antiPatternMarkers(sql); len(m) != 0 {
			t.Errorf("expected no anti-pattern markers for %q, got %+v", sql, m)
		}
	}
}
