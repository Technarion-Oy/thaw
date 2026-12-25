// SPDX-License-Identifier: GPL-3.0-or-later

package resourcemonitor

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"thaw/internal/snowflake"
)

// Trigger represents a single resource monitor trigger:
// ON <threshold> PERCENT DO { NOTIFY | SUSPEND | SUSPEND_IMMEDIATE }.
type Trigger struct {
	Threshold int    `json:"threshold"`
	Action    string `json:"action"` // NOTIFY, SUSPEND, SUSPEND_IMMEDIATE
}

// ResourceMonitorRow holds one row from SHOW RESOURCE MONITORS.
type ResourceMonitorRow struct {
	Name               string    `json:"name"`
	CreditQuota        string    `json:"creditQuota"`
	UsedCredits        string    `json:"usedCredits"`
	RemainingCredits   string    `json:"remainingCredits"`
	Level              string    `json:"level"` // ACCOUNT, WAREHOUSE, or ""
	Frequency          string    `json:"frequency"`
	StartTime          string    `json:"startTime"`
	EndTime            string    `json:"endTime"`
	SuspendAt          string    `json:"suspendAt"`
	SuspendImmediateAt string    `json:"suspendImmediateAt"`
	NotifyAt           string    `json:"notifyAt"`
	NotifyUsers        string    `json:"notifyUsers"`
	CreatedOn          string    `json:"createdOn"`
	Owner              string    `json:"owner"`
	Comment            string    `json:"comment"`
	Triggers           []Trigger `json:"triggers"`
}

// CreateParams holds the form parameters for CREATE RESOURCE MONITOR.
type CreateParams struct {
	Name           string    `json:"name"`
	OrReplace      bool      `json:"orReplace"`
	IfNotExists    bool      `json:"ifNotExists"`
	CaseSensitive  bool      `json:"caseSensitive"`
	CreditQuota    string    `json:"creditQuota"`
	Frequency      string    `json:"frequency"`      // "", MONTHLY, DAILY, WEEKLY, YEARLY, NEVER
	StartTimestamp string    `json:"startTimestamp"` // "", IMMEDIATELY, or timestamp string
	EndTimestamp   string    `json:"endTimestamp"`   // "", or timestamp string
	NotifyUsers    []string  `json:"notifyUsers"`
	Triggers       []Trigger `json:"triggers"`
}

// AlterParams holds parameters for ALTER RESOURCE MONITOR.
// Only fields with non-empty values (or explicit Update* flags) are emitted.
type AlterParams struct {
	Name              string    `json:"name"`
	CreditQuota       string    `json:"creditQuota"`
	Frequency         string    `json:"frequency"`
	StartTimestamp    string    `json:"startTimestamp"`
	EndTimestamp      string    `json:"endTimestamp"`
	UpdateNotifyUsers bool      `json:"updateNotifyUsers"`
	NotifyUsers       []string  `json:"notifyUsers"`
	UpdateTriggers    bool      `json:"updateTriggers"`
	Triggers          []Trigger `json:"triggers"`
}

var reCreditQuota = regexp.MustCompile(`^\d+(\.\d+)?$`)

func validateCreditQuota(v string) (string, error) {
	s := strings.TrimSpace(v)
	if !reCreditQuota.MatchString(s) {
		return "", fmt.Errorf("invalid CREDIT_QUOTA %q: expected a non-negative number", v)
	}
	return s, nil
}

func formatStartTimestamp(v string) string {
	s := strings.TrimSpace(v)
	if strings.EqualFold(s, "IMMEDIATELY") {
		return "IMMEDIATELY"
	}
	return snowflake.QuoteTextLit(s)
}

func formatNotifyUsers(users []string) string {
	cleaned := snowflake.CleanList(users)
	parts := make([]string, 0, len(cleaned))
	for _, u := range cleaned {
		parts = append(parts, snowflake.QuoteIdent(u))
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

func formatTriggers(triggers []Trigger) (string, error) {
	if len(triggers) == 0 {
		return "", nil
	}
	parts := make([]string, 0, len(triggers))
	for _, tr := range triggers {
		if tr.Threshold <= 0 {
			return "", fmt.Errorf("trigger threshold must be a positive integer, got %d", tr.Threshold)
		}
		act, err := snowflake.ValidateEnumValue("trigger action", tr.Action, "NOTIFY", "SUSPEND", "SUSPEND_IMMEDIATE")
		if err != nil {
			return "", err
		}
		parts = append(parts, fmt.Sprintf("ON %d PERCENT DO %s", tr.Threshold, act))
	}
	return "TRIGGERS " + strings.Join(parts, " "), nil
}

// BuildCreateSQL builds a CREATE RESOURCE MONITOR DDL statement.
func BuildCreateSQL(p CreateParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("resource monitor name is required")
	}
	if p.OrReplace && p.IfNotExists {
		return "", fmt.Errorf("OR REPLACE and IF NOT EXISTS are mutually exclusive")
	}

	var clauses []string
	if q := strings.TrimSpace(p.CreditQuota); q != "" {
		validQ, err := validateCreditQuota(q)
		if err != nil {
			return "", err
		}
		clauses = append(clauses, "CREDIT_QUOTA = "+validQ)
	}
	if f := strings.TrimSpace(p.Frequency); f != "" {
		validF, err := snowflake.ValidateEnumValue("FREQUENCY", f, "MONTHLY", "DAILY", "WEEKLY", "YEARLY", "NEVER")
		if err != nil {
			return "", err
		}
		clauses = append(clauses, "FREQUENCY = "+validF)
	}
	if st := strings.TrimSpace(p.StartTimestamp); st != "" {
		clauses = append(clauses, "START_TIMESTAMP = "+formatStartTimestamp(st))
	}
	if et := strings.TrimSpace(p.EndTimestamp); et != "" {
		clauses = append(clauses, "END_TIMESTAMP = "+snowflake.QuoteTextLit(et))
	}
	if snowflake.HasNonBlankToken(p.NotifyUsers) {
		clauses = append(clauses, "NOTIFY_USERS = "+formatNotifyUsers(p.NotifyUsers))
	}
	if len(p.Triggers) > 0 {
		trSQL, err := formatTriggers(p.Triggers)
		if err != nil {
			return "", err
		}
		clauses = append(clauses, trSQL)
	}

	var b strings.Builder
	b.WriteString("CREATE ")
	if p.OrReplace {
		b.WriteString("OR REPLACE ")
	}
	b.WriteString("RESOURCE MONITOR ")
	if p.IfNotExists {
		b.WriteString("IF NOT EXISTS ")
	}
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))
	b.WriteString(" WITH")
	if len(clauses) > 0 {
		b.WriteString("\n  ")
		b.WriteString(strings.Join(clauses, "\n  "))
	}
	return b.String(), nil
}

// BuildAlterSQL builds an ALTER RESOURCE MONITOR statement.
func BuildAlterSQL(p AlterParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("resource monitor name is required")
	}

	var setOpts []string
	if q := strings.TrimSpace(p.CreditQuota); q != "" {
		validQ, err := validateCreditQuota(q)
		if err != nil {
			return "", err
		}
		setOpts = append(setOpts, "CREDIT_QUOTA = "+validQ)
	}
	if f := strings.TrimSpace(p.Frequency); f != "" {
		validF, err := snowflake.ValidateEnumValue("FREQUENCY", f, "MONTHLY", "DAILY", "WEEKLY", "YEARLY", "NEVER")
		if err != nil {
			return "", err
		}
		setOpts = append(setOpts, "FREQUENCY = "+validF)
	}
	if st := strings.TrimSpace(p.StartTimestamp); st != "" {
		setOpts = append(setOpts, "START_TIMESTAMP = "+formatStartTimestamp(st))
	}
	if et := strings.TrimSpace(p.EndTimestamp); et != "" {
		setOpts = append(setOpts, "END_TIMESTAMP = "+snowflake.QuoteTextLit(et))
	}
	if p.UpdateNotifyUsers {
		// Snowflake clears the non-administrator notification list via NOTIFY_USERS = ().
		setOpts = append(setOpts, "NOTIFY_USERS = "+formatNotifyUsers(p.NotifyUsers))
	}

	var triggersSQL string
	if p.UpdateTriggers {
		if len(p.Triggers) == 0 {
			return "", fmt.Errorf("at least one trigger is required when updating TRIGGERS")
		}
		var err error
		triggersSQL, err = formatTriggers(p.Triggers)
		if err != nil {
			return "", err
		}
	}

	if len(setOpts) == 0 && triggersSQL == "" {
		return "", fmt.Errorf("no changes specified for ALTER RESOURCE MONITOR")
	}

	var b strings.Builder
	b.WriteString("ALTER RESOURCE MONITOR ")
	b.WriteString(snowflake.QuoteIdent(name))
	if len(setOpts) > 0 {
		b.WriteString(" SET ")
		b.WriteString(strings.Join(setOpts, " "))
	}
	if triggersSQL != "" {
		b.WriteString(" ")
		b.WriteString(triggersSQL)
	}
	return b.String(), nil
}

// BuildDropSQL builds DROP RESOURCE MONITOR <name>.
func BuildDropSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("resource monitor name is required")
	}
	return fmt.Sprintf("DROP RESOURCE MONITOR %s", snowflake.QuoteIdent(n)), nil
}

// ParseTriggersFromRow extracts structured triggers from SHOW RESOURCE MONITORS'
// notify_at, suspend_at, and suspend_immediate_at columns (e.g. "75%, 90%").
func ParseTriggersFromRow(notifyAt, suspendAt, suspendImmediateAt string) []Trigger {
	out := make([]Trigger, 0, 4)
	add := func(raw, action string) {
		for _, tok := range strings.Split(raw, ",") {
			t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(tok), "%"))
			if t == "" {
				continue
			}
			n, err := strconv.Atoi(t)
			if err != nil || n <= 0 {
				continue
			}
			out = append(out, Trigger{Threshold: n, Action: action})
		}
	}
	add(notifyAt, "NOTIFY")
	add(suspendAt, "SUSPEND")
	add(suspendImmediateAt, "SUSPEND_IMMEDIATE")
	return out
}

// ParseShowResult parses SHOW RESOURCE MONITORS rows.
func ParseShowResult(res *snowflake.QueryResult) []ResourceMonitorRow {
	if res == nil || len(res.Rows) == 0 {
		return []ResourceMonitorRow{}
	}
	nameIdx := snowflake.ColIdx(res.Columns, "name")
	quotaIdx := snowflake.ColIdx(res.Columns, "credit_quota")
	usedIdx := snowflake.ColIdx(res.Columns, "used_credits")
	remIdx := snowflake.ColIdx(res.Columns, "remaining_credits")
	levelIdx := snowflake.ColIdx(res.Columns, "level")
	freqIdx := snowflake.ColIdx(res.Columns, "frequency")
	startIdx := snowflake.ColIdx(res.Columns, "start_time")
	endIdx := snowflake.ColIdx(res.Columns, "end_time")
	suspIdx := snowflake.ColIdx(res.Columns, "suspend_at")
	suspImmIdx := snowflake.ColIdx(res.Columns, "suspend_immediate_at")
	notifyIdx := snowflake.ColIdx(res.Columns, "notify_at")
	notifyUsersIdx := snowflake.ColIdx(res.Columns, "notify_users")
	createdIdx := snowflake.ColIdx(res.Columns, "created_on")
	ownerIdx := snowflake.ColIdx(res.Columns, "owner")
	commentIdx := snowflake.ColIdx(res.Columns, "comment")

	out := make([]ResourceMonitorRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, nameIdx)
		if name == "" {
			continue
		}
		notifyAt := snowflake.Cell(row, notifyIdx)
		suspendAt := snowflake.Cell(row, suspIdx)
		suspendImmAt := snowflake.Cell(row, suspImmIdx)
		out = append(out, ResourceMonitorRow{
			Name:               name,
			CreditQuota:        snowflake.Cell(row, quotaIdx),
			UsedCredits:        snowflake.Cell(row, usedIdx),
			RemainingCredits:   snowflake.Cell(row, remIdx),
			Level:              snowflake.Cell(row, levelIdx),
			Frequency:          snowflake.Cell(row, freqIdx),
			StartTime:          snowflake.Cell(row, startIdx),
			EndTime:            snowflake.Cell(row, endIdx),
			SuspendAt:          suspendAt,
			SuspendImmediateAt: suspendImmAt,
			NotifyAt:           notifyAt,
			NotifyUsers:        snowflake.Cell(row, notifyUsersIdx),
			CreatedOn:          snowflake.Cell(row, createdIdx),
			Owner:              snowflake.Cell(row, ownerIdx),
			Comment:            snowflake.Cell(row, commentIdx),
			Triggers:           ParseTriggersFromRow(notifyAt, suspendAt, suspendImmAt),
		})
	}
	return out
}

// ── Live execution helpers ────────────────────────────────────────────────────

// List runs SHOW RESOURCE MONITORS and returns structured rows.
func List(ctx context.Context, client *snowflake.Client) ([]ResourceMonitorRow, error) {
	res, err := client.Execute(ctx, "SHOW RESOURCE MONITORS")
	if err != nil {
		return nil, err
	}
	return ParseShowResult(res), nil
}

// Create builds and executes CREATE RESOURCE MONITOR.
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) error {
	sql, err := BuildCreateSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Alter builds and executes ALTER RESOURCE MONITOR.
func Alter(ctx context.Context, client *snowflake.Client, p AlterParams) error {
	sql, err := BuildAlterSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Drop runs DROP RESOURCE MONITOR <name>.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}
