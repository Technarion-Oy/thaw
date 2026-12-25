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

	descSQL, err := BuildDescribeSQL("CORTEX_LLAMA_PROD")
	if err != nil {
		t.Fatalf("describe err: %v", err)
	}
	assertValidSQL(t, descSQL)

	dropSQL, err := BuildDropSQL("CORTEX_LLAMA_PROD")
	if err != nil {
		t.Fatalf("drop err: %v", err)
	}
	assertValidSQL(t, dropSQL)
}

func TestParseShowResult(t *testing.T) {
	res := &snowflake.QueryResult{
		Columns: []string{"name", "cloud_provider", "model", "ptus", "term_start", "term_end", "status", "owner"},
		Rows: [][]interface{}{
			{"PTU_1", "aws", "llama3.1-70b", "10", "2026-06-01", "2026-07-01", "ACTIVE", "ACCOUNTADMIN"},
		},
	}
	rows := ParseShowResult(res)
	if len(rows) != 1 || rows[0].Name != "PTU_1" || rows[0].State != "ACTIVE" || len(rows[0].RawProperties) != 8 {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}
