// SPDX-License-Identifier: GPL-3.0-or-later

package snowflake

import "testing"

func TestCell(t *testing.T) {
	row := []any{"alpha", nil, []byte("beta"), 42}
	tests := []struct {
		name string
		idx  int
		want string
	}{
		{"in range string", 0, "alpha"},
		{"in range nil → empty", 1, ""},
		{"in range bytes", 2, "beta"},
		{"in range int", 3, "42"},
		{"negative (ColIdx miss)", -1, ""},
		{"past end", 4, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Cell(row, tc.idx); got != tc.want {
				t.Errorf("Cell(row, %d) = %q, want %q", tc.idx, got, tc.want)
			}
		})
	}
}

func TestExtractVariantField(t *testing.T) {
	tests := []struct {
		name string
		val  any
		keys []string
		want string
	}{
		{"nil value", nil, []string{"finalize"}, ""},
		{"no keys", `{"finalize":"ROOT"}`, nil, ""},
		{"json string exact key", `{"finalize":"DB.SCH.ROOT"}`, []string{"finalize", "finalize_task"}, "DB.SCH.ROOT"},
		{"json string case-insensitive fallback key", `{"FINALIZE_TASK":"DB.SCH.ROOT"}`, []string{"finalize", "finalize_task"}, "DB.SCH.ROOT"},
		{"json string key priority order", `{"finalize_task":"SECOND","finalize":"FIRST"}`, []string{"finalize", "finalize_task"}, "FIRST"},
		{"json bytes", []byte(`{"finalizerTask":"DB.SCH.FIN"}`), []string{"finalizertask"}, "DB.SCH.FIN"},
		{"json null value skipped to fallback", `{"finalize":null,"finalize_task":"DB.SCH.ROOT"}`, []string{"finalize", "finalize_task"}, "DB.SCH.ROOT"},
		{"json string null literal ignored", `{"finalize":"null"}`, []string{"finalize"}, ""},
		{"map value", map[string]any{"Finalize": "DB.SCH.ROOT"}, []string{"finalize"}, "DB.SCH.ROOT"},
		{"map priority and null skip", map[string]any{"finalize": "null", "finalize_task": "DB.SCH.ROOT"}, []string{"finalize", "finalize_task"}, "DB.SCH.ROOT"},
		{"invalid json", "not-json", []string{"finalize"}, ""},
		{"raw null string", "null", []string{"finalize"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractVariantField(tc.val, tc.keys...); got != tc.want {
				t.Errorf("ExtractVariantField(%#v, %v) = %q, want %q", tc.val, tc.keys, got, tc.want)
			}
		})
	}
}
