// SPDX-License-Identifier: GPL-3.0-or-later

package provisionedthroughput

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

func TestBuildProvisionedThroughputSQL(t *testing.T) {
	createSQL, err := BuildCreateSQL(CreateParams{
		Name:          "cortex_llama_prod",
		OrReplace:     true,
		CloudProvider: "aws",
		Model:         "llama3.1-70b",
		PTUs:          "10",
		TermStart:     "2026-06-01",
		TermEnd:       "2026-07-01",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	for _, want := range []string{
		"CREATE OR REPLACE PROVISIONED THROUGHPUT cortex_llama_prod",
		"CLOUD_PROVIDER = 'aws'",
		"MODEL = 'llama3.1-70b'",
		"PTUS = 10",
		"TERM_START = '2026-06-01'",
		"TERM_END = '2026-07-01'",
	} {
		if !strings.Contains(createSQL, want) {
			t.Errorf("expected %q in SQL:\n%s", want, createSQL)
		}
	}
	assertValidSQL(t, createSQL)

	qualifiedCreateSQL, err := BuildCreateSQL(CreateParams{
		Name:          `ai_db.cortex."My PTU"`,
		CloudProvider: "azure",
		Model:         "llama3.1-70b",
		PTUs:          "20",
		TermStart:     "2026-06-01",
		TermEnd:       "2026-07-01",
	})
	if err != nil {
		t.Fatalf("qualified create err: %v", err)
	}
	if !strings.Contains(qualifiedCreateSQL, `CREATE PROVISIONED THROUGHPUT ai_db.cortex."My PTU"`) {
		t.Errorf("unexpected qualified CREATE SQL:\n%s", qualifiedCreateSQL)
	}
	assertValidSQL(t, qualifiedCreateSQL)

	for _, tc := range []struct {
		input string
		want  string
	}{
		{"CORTEX_LLAMA_PROD", "DESCRIBE PROVISIONED THROUGHPUT CORTEX_LLAMA_PROD"},
		{"cortex_llama_prod", "DESCRIBE PROVISIONED THROUGHPUT cortex_llama_prod"},
		{`"My PTU"`, `DESCRIBE PROVISIONED THROUGHPUT "My PTU"`},
		{"AI_DB.CORTEX.PTU_1", "DESCRIBE PROVISIONED THROUGHPUT AI_DB.CORTEX.PTU_1"},
	} {
		descSQL, err := BuildDescribeSQL(tc.input)
		if err != nil {
			t.Fatalf("describe(%q) err: %v", tc.input, err)
		}
		if descSQL != tc.want {
			t.Errorf("describe(%q) = %q, want %q", tc.input, descSQL, tc.want)
		}
		assertValidSQL(t, descSQL)
	}

	dropSQL, err := BuildDropSQL("AI_DB.CORTEX.CORTEX_LLAMA_PROD")
	if err != nil {
		t.Fatalf("drop err: %v", err)
	}
	if dropSQL != "DROP PROVISIONED THROUGHPUT AI_DB.CORTEX.CORTEX_LLAMA_PROD" {
		t.Errorf("unexpected drop SQL: %q", dropSQL)
	}
	assertValidSQL(t, dropSQL)
}

func TestRenderCreateNameRoundTripsToDescribeAndDrop(t *testing.T) {
	cases := []struct {
		name          string
		input         string
		caseSensitive bool
		wantRef       string
	}{
		{"bare lowercase folds", "cortex_prod", false, "cortex_prod"},
		{"case-sensitive preserves exact case", "myPtu", true, `"myPtu"`},
		{"hyphenated bare name gets quoted", "my-ptu", false, `"my-ptu"`},
		{"reserved keyword gets quoted", "select", false, `"select"`},
		{"dotted name parsed as qualified path ignoring CaseSensitive", "a.b", true, "a.b"},
		{"explicitly quoted literal dot stays single identifier", `"a.b"`, false, `"a.b"`},
		{"3-part qualified with quoted leaf", `ai_db.cortex."My PTU"`, false, `ai_db.cortex."My PTU"`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ref, err := renderCreateName(tc.input, tc.caseSensitive)
			if err != nil {
				t.Fatalf("renderCreateName(%q, %v) err: %v", tc.input, tc.caseSensitive, err)
			}
			if ref != tc.wantRef {
				t.Fatalf("renderCreateName(%q, %v) = %q, want %q", tc.input, tc.caseSensitive, ref, tc.wantRef)
			}
			descSQL, err := BuildDescribeSQL(ref)
			if err != nil {
				t.Fatalf("BuildDescribeSQL(%q) err: %v", ref, err)
			}
			if descSQL != "DESCRIBE PROVISIONED THROUGHPUT "+tc.wantRef {
				t.Errorf("BuildDescribeSQL(%q) = %q, want suffix %q", ref, descSQL, tc.wantRef)
			}
			assertValidSQL(t, descSQL)

			dropSQL, err := BuildDropSQL(ref)
			if err != nil {
				t.Fatalf("BuildDropSQL(%q) err: %v", ref, err)
			}
			if dropSQL != "DROP PROVISIONED THROUGHPUT "+tc.wantRef {
				t.Errorf("BuildDropSQL(%q) = %q, want suffix %q", ref, dropSQL, tc.wantRef)
			}
			assertValidSQL(t, dropSQL)
		})
	}
}

func TestBuildProvisionedThroughputSQL_Errors(t *testing.T) {
	if _, err := BuildDescribeSQL(""); err == nil {
		t.Fatal("expected error for empty describe name")
	}
	if _, err := BuildDescribeSQL("a; DROP TABLE x"); err == nil {
		t.Fatal("expected error for invalid describe identifier")
	}
	if _, err := BuildDropSQL(""); err == nil {
		t.Fatal("expected error for empty drop name")
	}
	if _, err := BuildDropSQL("a.b.c.d"); err == nil {
		t.Fatal("expected error for 4-part drop name")
	}
}

func TestParseDescribeResult(t *testing.T) {
	t.Run("property/value rows", func(t *testing.T) {
		res := &snowflake.QueryResult{
			Columns: []string{"property", "value"},
			Rows: [][]interface{}{
				{"MODEL", "llama3.1-70b"},
				{"PTUS", "10"},
			},
		}
		pairs := ParseDescribeResult(res)
		if len(pairs) != 2 || pairs[0].Key != "MODEL" || pairs[0].Value != "llama3.1-70b" {
			t.Fatalf("unexpected pairs: %+v", pairs)
		}
	})

	t.Run("single-row tabular fallback", func(t *testing.T) {
		res := &snowflake.QueryResult{
			Columns: []string{"name", "cloud_provider", "model", "ptus", "status"},
			Rows: [][]interface{}{
				{"PTU_1", "aws", "llama3.1-70b", "10", "ACTIVE"},
			},
		}
		pairs := ParseDescribeResult(res)
		if len(pairs) != 5 || pairs[0].Key != "name" || pairs[4].Value != "ACTIVE" {
			t.Fatalf("unexpected pairs: %+v", pairs)
		}
	})
}
