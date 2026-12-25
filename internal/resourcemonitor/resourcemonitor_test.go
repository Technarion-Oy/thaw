// SPDX-License-Identifier: GPL-3.0-or-later

package resourcemonitor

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
		Name:           "monthly_cap",
		OrReplace:      true,
		CreditQuota:    "500",
		Frequency:      "MONTHLY",
		StartTimestamp: "IMMEDIATELY",
		EndTimestamp:   "2027-01-01 00:00",
		NotifyUsers:    []string{"ALICE", "BOB"},
		Triggers: []Trigger{
			{Threshold: 75, Action: "NOTIFY"},
			{Threshold: 100, Action: "SUSPEND"},
			{Threshold: 110, Action: "SUSPEND_IMMEDIATE"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	for _, want := range []string{
		"CREATE OR REPLACE RESOURCE MONITOR monthly_cap WITH",
		"CREDIT_QUOTA = 500",
		"FREQUENCY = MONTHLY",
		"START_TIMESTAMP = IMMEDIATELY",
		"END_TIMESTAMP = '2027-01-01 00:00'",
		`NOTIFY_USERS = ("ALICE", "BOB")`,
		"TRIGGERS ON 75 PERCENT DO NOTIFY ON 100 PERCENT DO SUSPEND ON 110 PERCENT DO SUSPEND_IMMEDIATE",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("expected %q in SQL:\n%s", want, sql)
		}
	}
	assertValidSQL(t, sql)

	// Custom start timestamp literal
	sql2, err := BuildCreateSQL(CreateParams{
		Name:           "rm2",
		IfNotExists:    true,
		StartTimestamp: "2026-06-01 00:00",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !strings.Contains(sql2, "START_TIMESTAMP = '2026-06-01 00:00'") {
		t.Errorf("expected quoted timestamp, got:\n%s", sql2)
	}
	assertValidSQL(t, sql2)

	// Error cases
	if _, err := BuildCreateSQL(CreateParams{}); err == nil {
		t.Error("expected error for missing name")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "rm", OrReplace: true, IfNotExists: true}); err == nil {
		t.Error("expected error for mutually exclusive flags")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "rm", CreditQuota: "abc"}); err == nil {
		t.Error("expected error for invalid quota")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "rm", Frequency: "HOURLY"}); err == nil {
		t.Error("expected error for invalid frequency")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "rm", Triggers: []Trigger{{Threshold: 0, Action: "NOTIFY"}}}); err == nil {
		t.Error("expected error for non-positive threshold")
	}
	if _, err := BuildCreateSQL(CreateParams{Name: "rm", Triggers: []Trigger{{Threshold: 80, Action: "KILL"}}}); err == nil {
		t.Error("expected error for invalid trigger action")
	}
}

func TestBuildAlterAndDropSQL(t *testing.T) {
	sql, err := BuildAlterSQL(AlterParams{
		Name:              "RM1",
		CreditQuota:       "250",
		Frequency:         "WEEKLY",
		StartTimestamp:    "IMMEDIATELY",
		UpdateNotifyUsers: true,
		NotifyUsers:       []string{"ADMIN"},
		UpdateTriggers:    true,
		Triggers:          []Trigger{{Threshold: 90, Action: "NOTIFY"}},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	want := `ALTER RESOURCE MONITOR "RM1" SET CREDIT_QUOTA = 250 FREQUENCY = WEEKLY START_TIMESTAMP = IMMEDIATELY NOTIFY_USERS = ("ADMIN") TRIGGERS ON 90 PERCENT DO NOTIFY`
	if sql != want {
		t.Errorf("got %q, want %q", sql, want)
	}
	assertValidSQL(t, sql)

	// Triggers-only alter
	sqlTrig, err := BuildAlterSQL(AlterParams{
		Name:           "RM1",
		UpdateTriggers: true,
		Triggers:       []Trigger{{Threshold: 100, Action: "SUSPEND"}},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if sqlTrig != `ALTER RESOURCE MONITOR "RM1" TRIGGERS ON 100 PERCENT DO SUSPEND` {
		t.Errorf("got %q", sqlTrig)
	}
	assertValidSQL(t, sqlTrig)

	// Clearing NOTIFY_USERS emits NOTIFY_USERS = ()
	sqlClearUsers, err := BuildAlterSQL(AlterParams{
		Name:              "RM1",
		UpdateNotifyUsers: true,
		NotifyUsers:       []string{},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if sqlClearUsers != `ALTER RESOURCE MONITOR "RM1" SET NOTIFY_USERS = ()` {
		t.Errorf("got %q", sqlClearUsers)
	}
	assertValidSQL(t, sqlClearUsers)

	// Frequency-only alter without re-sending START_TIMESTAMP
	sqlFreqOnly, err := BuildAlterSQL(AlterParams{
		Name:      "RM1",
		Frequency: "WEEKLY",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if sqlFreqOnly != `ALTER RESOURCE MONITOR "RM1" SET FREQUENCY = WEEKLY` {
		t.Errorf("got %q", sqlFreqOnly)
	}
	assertValidSQL(t, sqlFreqOnly)

	// No changes error
	if _, err := BuildAlterSQL(AlterParams{Name: "RM1"}); err == nil {
		t.Error("expected error for no changes")
	}

	dropSQL, err := BuildDropSQL("RM1")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dropSQL != `DROP RESOURCE MONITOR "RM1"` {
		t.Errorf("got %q", dropSQL)
	}
	assertValidSQL(t, dropSQL)
}

func TestParseShowResult(t *testing.T) {
	if rows := ParseShowResult(nil); len(rows) != 0 || rows == nil {
		t.Fatalf("expected non-nil empty slice, got %#v", rows)
	}
	res := &snowflake.QueryResult{
		Columns: []string{
			"name", "credit_quota", "used_credits", "remaining_credits",
			"level", "frequency", "start_time", "end_time",
			"notify_at", "suspend_at", "suspend_immediate_at", "notify_users", "created_on", "owner", "comment",
		},
		Rows: [][]any{{
			"RM_PROD", "1000.00", "250.50", "749.50",
			"ACCOUNT", "MONTHLY", "2026-01-01", "",
			"75%, 90%", "100%", "110%", "ALICE, BOB", "2025-12-01", "ACCOUNTADMIN", "prod quota",
		}},
	}
	rows := ParseShowResult(res)
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	r := rows[0]
	if r.Name != "RM_PROD" || r.Level != "ACCOUNT" || r.CreditQuota != "1000.00" || r.UsedCredits != "250.50" {
		t.Fatalf("unexpected row: %+v", r)
	}
	if len(r.Triggers) != 4 || r.Triggers[0].Threshold != 75 || r.Triggers[0].Action != "NOTIFY" || r.Triggers[3].Threshold != 110 || r.Triggers[3].Action != "SUSPEND_IMMEDIATE" {
		t.Fatalf("unexpected parsed triggers: %+v", r.Triggers)
	}
}
