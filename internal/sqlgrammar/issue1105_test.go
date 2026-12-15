package sqlgrammar

import (
	"slices"
	"strings"
	"testing"
)

// Regression tests for issue #1105 — wiring query-construct grammar into
// SELECT / WITH for ExpectedAt autocomplete and diagnostics.

func TestIssue1105_ExpectedAt(t *testing.T) {
	tests := []struct {
		name    string
		sql     string // `|` marks cursor position (or end of string if omitted)
		want    []string
		notWant []string
	}{
		// ── FROM slot kind-aware completion ──
		{
			name:    "SELECT * FROM | offers table, view, stream, and construct keywords",
			sql:     "SELECT * FROM |",
			want:    []string{KindTable, KindView, "LATERAL", "TABLE", "DIRECTORY", "SEMANTIC_VIEW", "ERROR_TABLE", "DYNAMIC_TABLE_REFRESH_BOUNDARY"},
			notWant: []string{"WHERE", "GROUP", "ORDER"},
		},
		{
			name:    "SELECT * FROM t1, | offers table, view, LATERAL",
			sql:     "SELECT * FROM t1, |",
			want:    []string{KindTable, KindView, "LATERAL"},
			notWant: []string{"WHERE", "GROUP"},
		},
		{
			name:    "SELECT * FROM t1 JOIN | offers table, view, LATERAL",
			sql:     "SELECT * FROM t1 JOIN |",
			want:    []string{KindTable, KindView, "LATERAL"},
			notWant: []string{"ON", "USING", "WHERE"},
		},
		{
			name:    "SELECT $1 FROM @| offers stage kind",
			sql:     "SELECT $1 FROM @|",
			want:    []string{KindStage},
			notWant: []string{"WHERE"},
		},
		{
			name:    "SELECT * FROM DIRECTORY(@| offers stage kind",
			sql:     "SELECT * FROM DIRECTORY(@|",
			want:    []string{KindStage},
			notWant: []string{"WHERE"},
		},
		{
			name:    "SELECT * FROM SEMANTIC_VIEW(| offers semantic view kind",
			sql:     "SELECT * FROM SEMANTIC_VIEW(|",
			want:    []string{KindSemanticView},
			notWant: []string{"WHERE"},
		},

		// ── Post-FROM construct keywords ──
		{
			name: "SELECT * FROM t | offers joins, time travel, transforms, sample, resample, connect by, and clauses",
			sql:  "SELECT * FROM t |",
			want: []string{
				"JOIN", "INNER", "LEFT", "RIGHT", "FULL", "NATURAL", "CROSS", "ASOF",
				"AT", "BEFORE", "CHANGES",
				"MATCH_RECOGNIZE", "PIVOT", "UNPIVOT",
				"SAMPLE", "TABLESAMPLE", "RESAMPLE",
				"START", "CONNECT",
				"WHERE", "GROUP", "HAVING", "QUALIFY", "ORDER", "LIMIT", "OFFSET", "FETCH", "FOR",
				"UNION", "INTERSECT", "EXCEPT", "MINUS",
			},
			notWant: []string{"FROM", "OUTER", "DIRECTED", "ON", "USING", "MATCH_CONDITION"},
		},
		{
			name:    "SELECT * FROM t INNER | offers DIRECTED, JOIN",
			sql:     "SELECT * FROM t INNER |",
			want:    []string{"DIRECTED", "JOIN"},
			notWant: []string{"OUTER", "WHERE"},
		},
		{
			name:    "SELECT * FROM t LEFT | offers OUTER, DIRECTED, JOIN",
			sql:     "SELECT * FROM t LEFT |",
			want:    []string{"OUTER", "DIRECTED", "JOIN"},
			notWant: []string{"INNER", "WHERE"},
		},
		{
			name:    "SELECT * FROM t NATURAL | offers INNER, LEFT, RIGHT, FULL, JOIN",
			sql:     "SELECT * FROM t NATURAL |",
			want:    []string{"INNER", "LEFT", "RIGHT", "FULL", "JOIN"},
			notWant: []string{"CROSS", "DIRECTED", "WHERE"},
		},
		{
			name:    "SELECT * FROM t NATURAL INNER | offers DIRECTED, JOIN",
			sql:     "SELECT * FROM t NATURAL INNER |",
			want:    []string{"DIRECTED", "JOIN"},
			notWant: []string{"OUTER", "WHERE"},
		},
		{
			name:    "SELECT * FROM t CROSS | offers DIRECTED, JOIN",
			sql:     "SELECT * FROM t CROSS |",
			want:    []string{"DIRECTED", "JOIN"},
			notWant: []string{"OUTER", "INNER"},
		},
		{
			name:    "SELECT * FROM a JOIN b | offers ON, USING",
			sql:     "SELECT * FROM a JOIN b |",
			want:    []string{"ON", "USING", "WHERE", "JOIN"},
			notWant: []string{"MATCH_CONDITION"},
		},
		{
			name:    "SELECT * FROM a CROSS JOIN b | does not offer ON or USING",
			sql:     "SELECT * FROM a CROSS JOIN b |",
			want:    []string{"WHERE", "JOIN"},
			notWant: []string{"ON", "USING"},
		},
		{
			name:    "SELECT * FROM a NATURAL JOIN b | does not offer ON or USING",
			sql:     "SELECT * FROM a NATURAL JOIN b |",
			want:    []string{"WHERE", "JOIN"},
			notWant: []string{"ON", "USING"},
		},
		{
			name:    "SELECT * FROM a INNER DIRECTED JOIN b ON a.id = b.id | offers FIRST, LAST",
			sql:     "SELECT * FROM a INNER DIRECTED JOIN b ON a.id = b.id |",
			want:    []string{"FIRST", "LAST", "WHERE"},
		},
		{
			name:    "SELECT * FROM a ASOF | offers JOIN",
			sql:     "SELECT * FROM a ASOF |",
			want:    []string{"JOIN"},
			notWant: []string{"LEFT", "WHERE"},
		},
		{
			name:    "SELECT * FROM a ASOF JOIN b | offers MATCH_CONDITION",
			sql:     "SELECT * FROM a ASOF JOIN b |",
			want:    []string{"MATCH_CONDITION"},
			notWant: []string{"ON", "USING", "WHERE"},
		},
		{
			name:    "SELECT * FROM a ASOF JOIN b MATCH_CONDITION (a.ts >= b.ts) | offers ON, USING",
			sql:     "SELECT * FROM a ASOF JOIN b MATCH_CONDITION (a.ts >= b.ts) |",
			want:    []string{"ON", "USING", "WHERE"},
		},

		// ── Time travel & CHANGES ──
		{
			name:    "SELECT * FROM t AT (| offers all AT keys including Iceberg",
			sql:     "SELECT * FROM t AT (|",
			want:    []string{"TIMESTAMP", "OFFSET", "STATEMENT", "STREAM", "VERSION_TAG", "VERSION_REF", "VERSION"},
			notWant: []string{"WHERE"},
		},
		{
			name:    "SELECT * FROM t BEFORE (| offers TIMESTAMP, OFFSET, STATEMENT",
			sql:     "SELECT * FROM t BEFORE (|",
			want:    []string{"TIMESTAMP", "OFFSET", "STATEMENT"},
			notWant: []string{"STREAM", "VERSION_TAG", "VERSION_REF", "VERSION"},
		},
		{
			name:    "SELECT * FROM t CHANGES (INFORMATION => DEFAULT) BEFORE (| offers STATEMENT only",
			sql:     "SELECT * FROM t CHANGES (INFORMATION => DEFAULT) BEFORE (|",
			want:    []string{"STATEMENT"},
			notWant: []string{"TIMESTAMP", "OFFSET", "STREAM", "VERSION_TAG"},
		},
		{
			name:    "SELECT * FROM t CHANGES (| offers INFORMATION",
			sql:     "SELECT * FROM t CHANGES (|",
			want:    []string{"INFORMATION"},
			notWant: []string{"WHERE"},
		},
		{
			name:    "SELECT * FROM t CHANGES (INFORMATION => | offers DEFAULT, APPEND_ONLY",
			sql:     "SELECT * FROM t CHANGES (INFORMATION => |",
			want:    []string{"DEFAULT", "APPEND_ONLY"},
		},
		{
			name:    "SELECT * FROM t CHANGES (INFORMATION => DEFAULT) | offers AT, BEFORE",
			sql:     "SELECT * FROM t CHANGES (INFORMATION => DEFAULT) |",
			want:    []string{"AT", "BEFORE"},
			notWant: []string{"WHERE", "END"},
		},
		{
			name:    "SELECT * FROM t CHANGES (INFORMATION => DEFAULT) AT (OFFSET => -60) | offers END",
			sql:     "SELECT * FROM t CHANGES (INFORMATION => DEFAULT) AT (OFFSET => -60) |",
			want:    []string{"END", "WHERE"},
		},
		{
			name:    "SELECT * FROM t CHANGES (INFORMATION => DEFAULT) AT (OFFSET => -60) END (| offers TIMESTAMP, OFFSET, STATEMENT",
			sql:     "SELECT * FROM t CHANGES (INFORMATION => DEFAULT) AT (OFFSET => -60) END (|",
			want:    []string{"TIMESTAMP", "OFFSET", "STATEMENT"},
			notWant: []string{"STREAM"},
		},

		// ── SAMPLE / TABLESAMPLE ──
		{
			name:    "SELECT * FROM t SAMPLE | offers BERNOULLI, ROW, SYSTEM, BLOCK",
			sql:     "SELECT * FROM t SAMPLE |",
			want:    []string{"BERNOULLI", "ROW", "SYSTEM", "BLOCK"},
			notWant: []string{"WHERE", "REPEATABLE", "SEED"},
		},
		{
			name:    "SELECT * FROM t TABLESAMPLE SYSTEM (10) | offers REPEATABLE, SEED",
			sql:     "SELECT * FROM t TABLESAMPLE SYSTEM (10) |",
			want:    []string{"REPEATABLE", "SEED", "WHERE"},
		},
		{
			name:    "SELECT * FROM t SAMPLE (10 | offers ROWS",
			sql:     "SELECT * FROM t SAMPLE (10 |",
			want:    []string{"ROWS"},
		},

		// ── PIVOT / UNPIVOT ──
		{
			name:    "SELECT * FROM t PIVOT (SUM(a) | offers FOR",
			sql:     "SELECT * FROM t PIVOT (SUM(a) |",
			want:    []string{"FOR"},
		},
		{
			name:    "SELECT * FROM t PIVOT (SUM(a) FOR m | offers IN",
			sql:     "SELECT * FROM t PIVOT (SUM(a) FOR m |",
			want:    []string{"IN"},
		},
		{
			name:    "SELECT * FROM t PIVOT (SUM(a) FOR m IN (| offers ANY, SELECT",
			sql:     "SELECT * FROM t PIVOT (SUM(a) FOR m IN (|",
			want:    []string{"ANY", "SELECT"},
		},
		{
			name:    "SELECT * FROM t PIVOT (SUM(a) FOR m IN ('jan') | offers DEFAULT",
			sql:     "SELECT * FROM t PIVOT (SUM(a) FOR m IN ('jan') |",
			want:    []string{"DEFAULT"},
		},
		{
			name:    "SELECT * FROM t UNPIVOT | offers INCLUDE, EXCLUDE",
			sql:     "SELECT * FROM t UNPIVOT |",
			want:    []string{"INCLUDE", "EXCLUDE"},
			notWant: []string{"WHERE"},
		},
		{
			name:    "SELECT * FROM t UNPIVOT INCLUDE | offers NULLS",
			sql:     "SELECT * FROM t UNPIVOT INCLUDE |",
			want:    []string{"NULLS"},
			notWant: []string{"WHERE"},
		},
		{
			name:    "SELECT * FROM t UNPIVOT (v | offers FOR",
			sql:     "SELECT * FROM t UNPIVOT (v |",
			want:    []string{"FOR"},
		},

		// ── MATCH_RECOGNIZE ──
		{
			name:    "SELECT * FROM t MATCH_RECOGNIZE (| offers PARTITION, ORDER, MEASURES, ONE, ALL, AFTER, PATTERN",
			sql:     "SELECT * FROM t MATCH_RECOGNIZE (|",
			want:    []string{"PARTITION", "ORDER", "MEASURES", "ONE", "ALL", "AFTER", "PATTERN"},
			notWant: []string{"WHERE", "DEFINE"},
		},
		{
			name:    "SELECT * FROM t MATCH_RECOGNIZE (PARTITION BY c | offers ORDER, MEASURES, ONE, ALL, AFTER, PATTERN",
			sql:     "SELECT * FROM t MATCH_RECOGNIZE (PARTITION BY c |",
			want:    []string{"ORDER", "MEASURES", "ONE", "ALL", "AFTER", "PATTERN"},
			notWant: []string{"PARTITION"},
		},
		{
			name:    "SELECT * FROM t MATCH_RECOGNIZE (PATTERN (a b) | offers DEFINE",
			sql:     "SELECT * FROM t MATCH_RECOGNIZE (PATTERN (a b) |",
			want:    []string{"DEFINE"},
			notWant: []string{"PATTERN", "WHERE"},
		},

		// ── RESAMPLE ──
		{
			name:    "SELECT * FROM t RESAMPLE (| offers USING, INCREMENT, PARTITION, METADATA_COLUMNS",
			sql:     "SELECT * FROM t RESAMPLE (|",
			want:    []string{"USING", "INCREMENT", "PARTITION", "METADATA_COLUMNS"},
			notWant: []string{"WHERE"},
		},
		{
			name:    "SELECT * FROM t RESAMPLE (USING ts INCREMENT BY 1 METADATA_COLUMNS | offers IS_GENERATED, BUCKET_START",
			sql:     "SELECT * FROM t RESAMPLE (USING ts INCREMENT BY 1 METADATA_COLUMNS |",
			want:    []string{"IS_GENERATED", "BUCKET_START"},
			notWant: []string{"WHERE"},
		},

		// ── SEMANTIC_VIEW ──
		{
			name:    "SELECT * FROM SEMANTIC_VIEW(sv | offers METRICS, FACTS, DIMENSIONS, WHERE, VARIABLES",
			sql:     "SELECT * FROM SEMANTIC_VIEW(sv |",
			want:    []string{"METRICS", "FACTS", "DIMENSIONS", "WHERE", "VARIABLES"},
		},

		// ── START WITH / CONNECT BY ──
		{
			name:    "SELECT * FROM t START | offers WITH",
			sql:     "SELECT * FROM t START |",
			want:    []string{"WITH"},
			notWant: []string{"WHERE"},
		},
		{
			name:    "SELECT * FROM t START WITH a = 1 | offers CONNECT",
			sql:     "SELECT * FROM t START WITH a = 1 |",
			want:    []string{"CONNECT"},
			notWant: []string{"WHERE", "ORDER"},
		},
		{
			name:    "SELECT * FROM t START WITH a = 1 CONNECT | offers BY",
			sql:     "SELECT * FROM t START WITH a = 1 CONNECT |",
			want:    []string{"BY"},
		},
		{
			name:    "SELECT * FROM t START WITH a = 1 CONNECT BY | offers PRIOR",
			sql:     "SELECT * FROM t START WITH a = 1 CONNECT BY |",
			want:    []string{"PRIOR"},
		},

		// ── GROUP BY ──
		{
			name:    "SELECT a FROM t GROUP BY | offers ALL, CUBE, ROLLUP, GROUPING",
			sql:     "SELECT a FROM t GROUP BY |",
			want:    []string{"ALL", "CUBE", "ROLLUP", "GROUPING"},
			notWant: []string{"HAVING", "ORDER"},
		},
		{
			name:    "SELECT a FROM t GROUP BY GROUPING | offers SETS",
			sql:     "SELECT a FROM t GROUP BY GROUPING |",
			want:    []string{"SETS"},
		},

		// ── Other positions from Section 1 table ──
		{
			name:    "SELECT a FROM t ORDER BY a | offers ASC, DESC, NULLS",
			sql:     "SELECT a FROM t ORDER BY a |",
			want:    []string{"ASC", "DESC", "NULLS", "LIMIT", "OFFSET", "FETCH", "FOR"},
			notWant: []string{"WHERE", "GROUP", "HAVING", "QUALIFY", "ORDER"},
		},
		{
			name:    "SELECT a FROM t ORDER BY a NULLS | offers FIRST, LAST",
			sql:     "SELECT a FROM t ORDER BY a NULLS |",
			want:    []string{"FIRST", "LAST"},
			notWant: []string{"ASC", "DESC", "LIMIT"},
		},
		{
			name:    "SELECT a FROM t FOR UPDATE | offers NOWAIT, WAIT",
			sql:     "SELECT a FROM t FOR UPDATE |",
			want:    []string{"NOWAIT", "WAIT"},
			notWant: []string{"WHERE", "ORDER", "LIMIT", "OFFSET", "FETCH", "FOR"},
		},
		{
			name:    "SELECT a FROM t FETCH | offers FIRST, NEXT",
			sql:     "SELECT a FROM t FETCH |",
			want:    []string{"FIRST", "NEXT"},
			notWant: []string{"WHERE", "ORDER"},
		},
		{
			name:    "SELECT a FROM t FETCH FIRST 5 | offers ROW, ROWS, ONLY",
			sql:     "SELECT a FROM t FETCH FIRST 5 |",
			want:    []string{"ROW", "ROWS", "ONLY"},
			notWant: []string{"WHERE", "ORDER", "FIRST", "NEXT"},
		},
		{
			name:    "SELECT a FROM t LIMIT 5 | offers OFFSET, FOR, set ops — NOT WHERE/GROUP/HAVING/QUALIFY/ORDER",
			sql:     "SELECT a FROM t LIMIT 5 |",
			want:    []string{"OFFSET", "FOR", "UNION", "INTERSECT", "EXCEPT", "MINUS"},
			notWant: []string{"WHERE", "GROUP", "HAVING", "QUALIFY", "ORDER", "LIMIT", "FETCH"},
		},
		{
			name:    "SELECT TOP | offers NumberLit — NOT FROM/WHERE",
			sql:     "SELECT TOP |",
			want:    []string{"NumberLit"},
			notWant: []string{"FROM", "WHERE", "GROUP", "ORDER"},
		},
		{
			name:    "SELECT a | offers INTO alongside FROM, WHERE, etc.",
			sql:     "SELECT a |",
			want:    []string{"INTO", "FROM", "WHERE", "GROUP", "ORDER", "UNION"},
		},

		// ── CTE (WITH) query completion ──
		{
			name:    "WITH c AS (SELECT 1) SELECT * FROM c | offers full SELECT construct completions",
			sql:     "WITH c AS (SELECT 1) SELECT * FROM c |",
			want:    []string{"JOIN", "LEFT", "ASOF", "WHERE", "ORDER", "LIMIT"},
		},
		{
			name:    "WITH c AS (SELECT 1) | offers SELECT (not empty)",
			sql:     "WITH c AS (SELECT 1) |",
			want:    []string{"SELECT"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := tt.sql
			offset := len(src)
			if idx := strings.IndexByte(src, '|'); idx >= 0 {
				src = src[:idx] + src[idx+1:]
				offset = idx
			}
			got := New(src).ExpectedAt(offset)
			for _, w := range tt.want {
				if !slices.Contains(got, w) {
					t.Errorf("ExpectedAt(%q, %d) = %v; missing %q", src, offset, got, w)
				}
			}
			for _, nw := range tt.notWant {
				if slices.Contains(got, nw) {
					t.Errorf("ExpectedAt(%q, %d) = %v; unexpected %q", src, offset, got, nw)
				}
			}
		})
	}
}

func TestIssue1105_MalformedDiagnostics(t *testing.T) {
	// Every malformed statement listed in issue #1105 Section 2 must fail ParseTopLevel.
	invalid := []string{
		// ASOF JOIN
		`SELECT * FROM a ASOF JOIN b ON a.id = b.id`,
		`SELECT * FROM a ASOF JOIN b MATCH_CONDITION (a.t = b.t)`,
		`SELECT * FROM a ASOF JOIN b`,
		`SELECT * FROM a ASOF JOIN b MATCH_CONDITION (a.ts >= b.ts) ON a.x = b.x OR a.y = b.y`,
		`SELECT * FROM a ASOF JOIN b MATCH_CONDITION (a.ts >= b.ts) ON a.x > b.x`,
		// SAMPLE / TABLESAMPLE
		`SELECT * FROM t SAMPLE`,
		`SELECT * FROM t SAMPLE FOO (10)`,
		`SELECT * FROM t SAMPLE ()`,
		`SELECT * FROM t SAMPLE SYSTEM (10 ROWS)`,
		`SELECT * FROM t SAMPLE BLOCK (10 ROWS)`,
		`SELECT * FROM t SAMPLE (10 ROWS) SEED`,
		`SELECT * FROM t SAMPLE (10 ROWS) SEED (1)`,
		// AT / BEFORE
		`SELECT * FROM t AT`,
		`SELECT * FROM t AT (BOGUS => 1)`,
		`SELECT * FROM t BEFORE (STREAM => 's')`,
		`SELECT * FROM t BEFORE (VERSION_TAG => 'v1')`,
		`SELECT * FROM t AT (TIMESTAMP => )`,
		// CHANGES
		`SELECT * FROM t CHANGES (INFORMATION => DEFAULT)`,
		`SELECT * FROM t CHANGES (INFORMATION => DEFAULT) BEFORE (TIMESTAMP => 1)`,
		`SELECT * FROM t CHANGES (INFORMATION => DEFAULT) BEFORE (OFFSET => -60)`,
		`SELECT * FROM t CHANGES (BOGUS => DEFAULT) AT (OFFSET => -60)`,
		// PIVOT / UNPIVOT
		`SELECT * FROM t PIVOT`,
		`SELECT * FROM t PIVOT (SUM(a))`,
		`SELECT * FROM t PIVOT (SUM(a) FOR m IN ())`,
		`SELECT * FROM t UNPIVOT`,
		`SELECT * FROM t UNPIVOT INCLUDE (v FOR n IN (a, b))`,
		`SELECT * FROM t UNPIVOT (v FOR n IN ())`,
		// MATCH_RECOGNIZE
		`SELECT * FROM t MATCH_RECOGNIZE (PARTITION BY c)`,
		`SELECT * FROM t MATCH_RECOGNIZE (PATTERN (a b))`,
		`SELECT * FROM t MATCH_RECOGNIZE ()`,
		// JOIN
		`SELECT * FROM a LEFT INNER JOIN b ON a.id = b.id`,
		`SELECT * FROM a OUTER JOIN b ON a.id = b.id`,
		`SELECT * FROM a JOIN`,
		`SELECT * FROM a CROSS JOIN b ON a.id = b.id`,
		`SELECT * FROM a NATURAL JOIN b ON a.id = b.id`,
		`SELECT * FROM a DIRECTED JOIN b ON a.id = b.id`,
		`SELECT * FROM a NATURAL DIRECTED JOIN b`,
		`SELECT * FROM a JOIN b ON a.id = b.id USING (id)`,
		`SELECT * FROM a JOIN b ON a.id = b.id FIRST(b)`,
		// LATERAL / VALUES / stage params
		`SELECT * FROM LATERAL t`,
		`SELECT * FROM (VALUES ())`,
		`SELECT * FROM (VALUES)`,
		`SELECT * FROM VALUES ()`,
		`SELECT * FROM @stage (BOGUS => 1)`,
		// GROUP BY
		`SELECT a FROM t GROUP BY CUBE ()`,
		`SELECT a FROM t GROUP BY ROLLUP ()`,
		`SELECT a FROM t GROUP BY GROUPING SETS`,
		`SELECT a FROM t GROUP BY GROUPING SETS ()`,
		// ORDER BY
		`SELECT a FROM t ORDER BY a NULLS`,
		`SELECT a FROM t ORDER BY a NULLS MIDDLE`,
		// LIMIT / OFFSET / FETCH
		`SELECT a FROM t LIMIT`,
		`SELECT a FROM t LIMIT 10 OFFSET`,
		`SELECT a FROM t FETCH FIRST ROWS ONLY`,
		`SELECT a FROM t FETCH`,
		`SELECT a FROM t WHERE x = 1 LIMIT`,
		`SELECT a FROM t ORDER BY a LIMIT`,
		// FOR UPDATE
		`SELECT a FROM t FOR UPDATE WAIT`,
		`SELECT a FROM t FOR UPDATE BOGUS`,
		// SELECT header / TOP / INTO
		`SELECT TOP`,
		`SELECT TOP 5 TOP 5 a FROM t`,
		`SELECT DISTINCT ALL a FROM t`,
		`SELECT ALL DISTINCT a FROM t`,
		`SELECT , FROM t`,
		`SELECT , a FROM t`,
		`SELECT a,, FROM t`,
		`SELECT a,, b FROM t`,
		`SELECT a INTO FROM t`,
		`SELECT INTO :v FROM t`,
		// START WITH / CONNECT BY
		`SELECT * FROM t START WITH a = 1`,
		`SELECT * FROM t CONNECT BY`,
		`SELECT * FROM t START WITH a = 1 CONNECT BY`,
		`SELECT * FROM t CONNECT BY a = b`,
		`SELECT * FROM t CONNECT BY PRIOR a = PRIOR b`,
		// RESAMPLE
		`SELECT * FROM t RESAMPLE (PARTITION BY id)`,
		`SELECT * FROM t RESAMPLE ()`,
		`SELECT * FROM t RESAMPLE (USING ts INCREMENT BY 1 METADATA_COLUMNS FOO())`,
		// SEMANTIC_VIEW
		`SELECT * FROM SEMANTIC_VIEW()`,
		`SELECT * FROM SEMANTIC_VIEW(sv)`,
		`SELECT * FROM SEMANTIC_VIEW(sv WHERE x = 1)`,
		// WITH without trailing query
		`WITH c AS (SELECT 1)`,
		// Stray tokens / dangling AS after FROM ref
		`SELECT * FROM t AS`,
		`SELECT * FROM t 1000`,
		`SELECT * FROM t a b`,
	}

	for _, sql := range invalid {
		v := New(sql)
		if !v.Recognized() {
			t.Errorf("expected %q to be recognized", sql)
			continue
		}
		if v.ParseTopLevel() {
			t.Errorf("expected malformed SQL to fail ParseTopLevel, but it passed: %s", sql)
		}
	}
}

func TestIssue1105_ValidConstructsNoFalsePositives(t *testing.T) {
	// Comprehensive valid SQL covering all 27 Snowflake query construct pages,
	// documented edge forms, and non-reserved words used as identifiers.
	valid := []string{
		// WITH / CTEs
		`WITH c AS (SELECT 1 AS a) SELECT * FROM c`,
		`WITH c (x, y) AS (SELECT 1, 2), d AS (SELECT x FROM c) SELECT * FROM d`,
		`WITH RECURSIVE r (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r WHERE n < 5) SELECT n FROM r`,
		`WITH c AS (SELECT 1 AS a) INSERT INTO t SELECT a FROM c`,
		`WITH c AS (SELECT 1 AS a) UPDATE t SET x = 1`,
		`WITH c AS (SELECT 1 AS a) DELETE FROM t WHERE id IN (SELECT a FROM c)`,
		`WITH c AS (SELECT 1 AS a) MERGE INTO t USING c ON t.id = c.a WHEN MATCHED THEN DELETE`,

		// TOP_N
		`SELECT TOP 10 a, b FROM t`,
		`SELECT DISTINCT TOP 5 * FROM t ORDER BY a`,
		`SELECT TOP 1 top FROM t`,
		`SELECT TOP :n a FROM t`,
		`SELECT TOP $n a FROM t`,
		`SELECT TOP ? a FROM t`,
		`SELECT top FROM t`,

		// INTO
		`SELECT 1 INTO :v`,
		`SELECT a, b INTO :x, :y FROM t WHERE id = 1`,

		// SELECT trailing comma in column list
		`SELECT a, b, FROM t`,
		`SELECT a, FROM t`,

		// FROM objectReference variants
		`SELECT * FROM db.sch.tbl AS t`,
		`SELECT * FROM db..t`,
		`SELECT * FROM t1, t2`,
		`SELECT * FROM (SELECT 1 AS a) AS s`,
		`SELECT * FROM ((SELECT 1) UNION ALL (SELECT 2)) u`,
		`SELECT * FROM (VALUES (1, 'a'), (2, 'b')) AS v (id, name)`,
		`SELECT * FROM VALUES (1, 'one'), (2, 'two')`,
		`SELECT * FROM VALUES (1, 'one'), (2, 'two') AS v (id, name)`,
		`SELECT * FROM (VALUES (1, 2)) SAMPLE (50)`,
		`SELECT * FROM TABLE(FLATTEN(input => parse_json('[1,2]'))) f`,
		`SELECT * FROM TABLE(GENERATOR(ROWCOUNT => 10))`,
		`SELECT * FROM TABLE(INFORMATION_SCHEMA.QUERY_HISTORY())`,
		`SELECT * FROM TABLE('my_table')`,
		`SELECT * FROM TABLE(:my_tbl)`,
		`SELECT * FROM IDENTIFIER('db.sch.tbl') AS t`,
		`SELECT * FROM IDENTIFIER(:tbl)`,
		`SELECT * FROM IDENTIFIER(?)`,
		`SELECT $1, $2 FROM @my_stage/path/to/2026-01-01/file.csv (FILE_FORMAT => 'my_ff', PATTERN => '.*[.]csv') AS s`,
		`SELECT $1 FROM '@my stage/path'`,
		`SELECT $1 FROM '@my stage/path' (FILE_FORMAT => 'my_ff') AS s`,
		`SELECT $1 FROM @~`,
		`SELECT $1 FROM @%my_table/file.csv`,
		`SELECT * FROM DIRECTORY(@db.sch.my_stage)`,
		`SELECT * FROM ERROR_TABLE(my_table) AS e`,
		`SELECT * FROM DYNAMIC_TABLE_REFRESH_BOUNDARY(my_dt) AT (OFFSET => -60) AS b`,

		// AT / BEFORE (including Iceberg VERSION_TAG / VERSION_REF / VERSION)
		`SELECT * FROM t AT (TIMESTAMP => '2024-01-01 00:00:00'::TIMESTAMP_TZ)`,
		`SELECT * FROM t AT (OFFSET => -60 * 5)`,
		`SELECT * FROM t AT (STATEMENT => '8e5d0ca9-005e-44e6-b858-a8f5b37c5726')`,
		`SELECT * FROM t AT (STREAM => 'my_stream')`,
		`SELECT * FROM my_iceberg AT (VERSION_TAG => 'audit_2026_q1')`,
		`SELECT * FROM my_iceberg AT (VERSION_REF => 'main')`,
		`SELECT * FROM my_iceberg AT (VERSION => 1234567890)`,
		`SELECT * FROM t BEFORE (TIMESTAMP => '2024-01-01'::timestamp_ltz)`,
		`SELECT * FROM t BEFORE (OFFSET => -60)`,
		`SELECT * FROM t BEFORE (STATEMENT => '8e5d0ca9-005e-44e6-b858-a8f5b37c5726')`,

		// CHANGES
		`SELECT * FROM t CHANGES (INFORMATION => DEFAULT) AT (OFFSET => -60)`,
		`SELECT * FROM t CHANGES (INFORMATION => APPEND_ONLY) BEFORE (STATEMENT => '01a')`,
		`SELECT * FROM t CHANGES (INFORMATION => DEFAULT) AT (OFFSET => -60) END (TIMESTAMP => CURRENT_TIMESTAMP())`,
		`SELECT * FROM t AT (TIMESTAMP => $x) CHANGES (INFORMATION => DEFAULT)`,
		`SELECT * FROM t AT (TIMESTAMP => $x) CHANGES (INFORMATION => DEFAULT) END (OFFSET => -1)`,

		// JOIN (all flavors + DIRECTED + FIRST/LAST read-order)
		`SELECT * FROM a JOIN b ON a.id = b.id`,
		`SELECT * FROM a INNER JOIN b ON a.id = b.id`,
		`SELECT * FROM a LEFT JOIN b ON a.id = b.id`,
		`SELECT * FROM a LEFT OUTER JOIN b ON a.id = b.id`,
		`SELECT * FROM a RIGHT OUTER JOIN b USING (id)`,
		`SELECT * FROM a FULL OUTER JOIN b ON a.id = b.id`,
		`SELECT * FROM a CROSS JOIN b`,
		`SELECT * FROM a CROSS DIRECTED JOIN b`,
		`SELECT * FROM a NATURAL JOIN b`,
		`SELECT * FROM a NATURAL LEFT OUTER JOIN b`,
		`SELECT * FROM a NATURAL INNER DIRECTED JOIN b`,
		`SELECT * FROM a INNER DIRECTED JOIN b ON a.id = b.id FIRST(b)`,
		`SELECT * FROM a LEFT DIRECTED JOIN b USING (id) LAST(a)`,
		`SELECT * FROM (a JOIN b ON a.id = b.id) LEFT JOIN c ON a.id = c.id`,
		`SELECT * FROM a JOIN b ON LEFT(a.code, 2) = RIGHT(b.code, 2)`,
		`SELECT * FROM a JOIN b ON a.id = b.id, c`,

		// ASOF JOIN
		`SELECT * FROM trades ASOF JOIN quotes MATCH_CONDITION (trades.ts >= quotes.ts)`,
		`SELECT * FROM trades t ASOF JOIN quotes q MATCH_CONDITION (t.ts <= q.ts) ON t.sym = q.sym`,
		`SELECT * FROM trades t ASOF JOIN quotes q MATCH_CONDITION (t.ts <= q.ts) ON t.sym = q.sym AND t.exch = q.exch`,
		`SELECT * FROM trades ASOF JOIN quotes MATCH_CONDITION (trades.ts > quotes.ts) USING (sym)`,

		// LATERAL
		`SELECT * FROM t, LATERAL (SELECT 1 AS x) s`,
		`SELECT * FROM t, LATERAL FLATTEN(input => t.arr) f`,
		`SELECT * FROM t, LATERAL my_udtf(t.a) OVER (PARTITION BY t.b ORDER BY t.c) u`,
		`SELECT * FROM t LEFT JOIN LATERAL FLATTEN(input => t.arr) f ON TRUE`,

		// MATCH_RECOGNIZE
		`SELECT * FROM t MATCH_RECOGNIZE (PATTERN (a b+) DEFINE a AS x > 0, b AS x > PREV(x))`,
		`SELECT * FROM t MATCH_RECOGNIZE (PARTITION BY sym ORDER BY ts ASC NULLS LAST MEASURES FIRST(a.price) AS start_p, LAST(b.price) AS end_p ONE ROW PER MATCH AFTER MATCH SKIP PAST LAST ROW PATTERN (a b+) DEFINE a AS price > 10, b AS price > a.price) AS mr`,
		`SELECT * FROM t MATCH_RECOGNIZE (ORDER BY ts ALL ROWS PER MATCH WITH UNMATCHED ROWS AFTER MATCH SKIP TO FIRST a PATTERN (a+) DEFINE a AS val > 0)`,
		`SELECT * FROM t MATCH_RECOGNIZE (MEASURES a.val AS one, b.val AS all_v PATTERN (a b) DEFINE a AS TRUE, b AS TRUE)`,

		// PIVOT / UNPIVOT
		`SELECT * FROM t PIVOT (SUM(amount) FOR month IN ('jan', 'feb')) AS p`,
		`SELECT * FROM t PIVOT (SUM(amount) FOR month IN (ANY ORDER BY month DESC) DEFAULT ON NULL (0))`,
		`SELECT * FROM t PIVOT (SUM(amount) FOR month IN (SELECT DISTINCT month FROM months))`,
		`SELECT * FROM (SELECT 1 AS a, 2 AS d, 'x' AS q1, 'x' AS q2) PIVOT (SUM(a) FOR q1 IN ('x','y')) PIVOT (MAX(d) FOR q2 IN ('x','y'))`,
		`SELECT * FROM t PIVOT (SUM(a) FOR m IN ('x','y')) UNPIVOT (v FOR k IN (x, y))`,
		`SELECT * FROM t UNPIVOT (val FOR col IN (q1, q2, q3, q4))`,
		`SELECT * FROM t UNPIVOT INCLUDE NULLS (val FOR col IN (q1, q2)) AS u`,
		`SELECT * FROM t UNPIVOT EXCLUDE NULLS ((v1, v2) FOR col IN ((a1, a2) AS 'a', (b1, b2) AS 'b'))`,

		// SAMPLE / TABLESAMPLE
		`SELECT * FROM t SAMPLE (10)`,
		`SELECT * FROM t SAMPLE (?)`,
		`SELECT * FROM t SAMPLE (? ROWS)`,
		`SELECT * FROM t SAMPLE (100 ROWS)`,
		`SELECT * FROM t TABLESAMPLE BERNOULLI (20.5)`,
		`SELECT * FROM t SAMPLE ROW (10 ROWS)`,
		`SELECT * FROM t SAMPLE SYSTEM (5) REPEATABLE (99)`,
		`SELECT * FROM t SAMPLE BLOCK (10) SEED (42)`,
		`SELECT * FROM t SAMPLE SYSTEM (?) SEED (?)`,
		`SELECT * FROM t AS a SAMPLE (10)`,
		`SELECT * FROM t SAMPLE (10) AS a`,

		// RESAMPLE
		`SELECT * FROM t RESAMPLE (USING ts INCREMENT BY INTERVAL '15 minutes')`,
		`SELECT * FROM t AS s RESAMPLE (USING ts INCREMENT BY 1 PARTITION BY id METADATA_COLUMNS IS_GENERATED() AS is_gen, BUCKET_START() AS bkt)`,

		// SEMANTIC_VIEW (including VARIABLES)
		`SELECT * FROM SEMANTIC_VIEW(my_sv DIMENSIONS r METRICS m)`,
		`SELECT * FROM SEMANTIC_VIEW(db.sch.sv FACTS f DIMENSIONS d WHERE d = 'EU' VARIABLES min_amt => 100, mult = 1.5)`,

		// START WITH / CONNECT BY
		`SELECT id, parent_id, LEVEL FROM emp START WITH parent_id IS NULL CONNECT BY parent_id = PRIOR id`,
		`SELECT id, LEVEL FROM emp CONNECT BY PRIOR id = parent_id`,
		`SELECT id FROM emp CONNECT BY PRIOR id = parent_id START WITH parent_id IS NULL`,
		`SELECT id FROM emp CONNECT BY PRIOR a = b, c = PRIOR d`,
		`SELECT id FROM emp CONNECT BY PRIOR a = b AND c = PRIOR d`,

		// GROUP BY / CUBE / ROLLUP / GROUPING SETS
		`SELECT a, b, COUNT(*) FROM t GROUP BY a, b`,
		`SELECT a, b, COUNT(*) FROM t GROUP BY ALL`,
		`SELECT a, b, COUNT(*) FROM t GROUP BY CUBE (a, b)`,
		`SELECT a, b, COUNT(*) FROM t GROUP BY x, ROLLUP (a, b)`,
		`SELECT a, b, COUNT(*) FROM t GROUP BY GROUPING SETS ((a, b), (a), ())`,
		`SELECT a, b, COUNT(*) FROM t GROUP BY a, CUBE (b, c) HAVING COUNT(*) > 1`,
		`SELECT a FROM t GROUP BY cube, rollup`,
		`SELECT a FROM t GROUP BY cube ORDER BY 1`,
		`SELECT a FROM t GROUP BY cube`,
		`SELECT a FROM t GROUP BY grouping`,
		`SELECT a FROM t GROUP BY rollup`,

		// ORDER BY
		`SELECT a, b FROM t ORDER BY a ASC NULLS FIRST, b DESC NULLS LAST`,
		`SELECT a, b FROM t ORDER BY ALL DESC NULLS LAST`,
		`SELECT a FROM t ORDER BY a + 1 DESC LIMIT 10`,

		// LIMIT / OFFSET / FETCH (including NULL, '', $$$$, bind variables)
		`SELECT a FROM t LIMIT 10`,
		`SELECT a FROM t LIMIT 10 OFFSET 5`,
		`SELECT a FROM t LIMIT NULL`,
		`SELECT a FROM t LIMIT ''`,
		`SELECT a FROM t LIMIT $$$$`,
		`SELECT a FROM t LIMIT :lim OFFSET :off`,
		`SELECT a FROM t LIMIT ? OFFSET ?`,
		`SELECT a FROM t LIMIT $lim OFFSET $off`,
		`SELECT a FROM t LIMIT 10 OFFSET NULL`,
		`SELECT a FROM t LIMIT 10 OFFSET ''`,
		`SELECT a FROM t LIMIT 10 OFFSET $$$$`,
		`SELECT a FROM t OFFSET 5 ROWS FETCH NEXT 10 ROWS ONLY`,
		`SELECT a FROM t OFFSET 5 ROW FETCH FIRST 1 ROW ONLY`,
		`SELECT a FROM t OFFSET 5`,
		`SELECT a FROM t FETCH FIRST 10 ROWS ONLY`,
		`SELECT a FROM t FETCH NEXT NULL ROWS ONLY`,
		`SELECT a FROM t FETCH 5`,
		`SELECT a FROM t WHERE x = 1 LIMIT 5`,
		`SELECT a FROM t GROUP BY a LIMIT 5`,
		`SELECT 1 LIMIT 1`,

		// FOR UPDATE
		`SELECT a FROM t FOR UPDATE`,
		`SELECT a FROM t FOR UPDATE NOWAIT`,
		`SELECT a FROM t FOR UPDATE WAIT 30`,
		`SELECT a FROM t ORDER BY a LIMIT 5 FOR UPDATE NOWAIT`,

		// Non-reserved words used as identifiers (columns, tables, aliases)
		`SELECT limit, offset, fetch, sample, tablesample, except, at, before, changes, pivot, unpivot, resample, first, last, wait, nowait, cube, rollup FROM t`,
		`SELECT t.top, t.limit, t.offset, t.sample FROM t`,
		`SELECT top, b FROM t`,
		`SELECT top AS t_val FROM t`,
		`SELECT "TOP" FROM t`,
		`SELECT * FROM limit`,
		`SELECT * FROM offset`,
		`SELECT * FROM fetch`,
		`SELECT * FROM sample`,
		`SELECT * FROM except`,
		`SELECT * FROM limit LIMIT 5`,
		`SELECT * FROM offset OFFSET 5`,
		`SELECT * FROM sample SAMPLE (10)`,
		`SELECT * FROM t AS limit`,
		`SELECT * FROM t AS offset`,
		`SELECT * FROM t AS sample`,
		`SELECT * FROM t AS key`,
		`SELECT * FROM t AS first`,
		`SELECT * FROM t match_recognize`,
		`SELECT * FROM t resample`,
		`SELECT * FROM t AS directed JOIN u ON directed.id = u.id`,
		`SELECT a FROM t WHERE limit > 0 AND offset < 10 LIMIT 5`,
		`SELECT a FROM t ORDER BY limit DESC LIMIT 5`,
		`SELECT a limit FROM t`,
		`SELECT a limit, b offset FROM t`,
		`SELECT * FROM t GROUP BY t.cube`,
		`SELECT * FROM t GROUP BY "CUBE"`,
	}

	for _, sql := range valid {
		v := New(sql)
		if !v.Recognized() {
			t.Errorf("expected %q to be recognized", sql)
			continue
		}
		if !v.ParseTopLevel() {
			t.Errorf("false positive on valid SQL %q: %s", sql, v.Failure().Message())
		}
	}
}
