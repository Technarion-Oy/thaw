// SPDX-License-Identifier: GPL-3.0-or-later

package failovergroup

import (
	"context"
	"fmt"
	"strings"

	"thaw/internal/snowflake"
)

// ValidObjectTypes lists Snowflake's documented OBJECT_TYPES values for failover
// and replication groups.
var ValidObjectTypes = []string{
	"ACCOUNT PARAMETERS",
	"DATABASES",
	"EXTERNAL VOLUMES",
	"INTEGRATIONS",
	"LISTINGS",
	"NETWORK POLICIES",
	"REPLICATION GROUPS",
	"RESOURCE MONITORS",
	"ROLES",
	"SHARES",
	"USERS",
	"WAREHOUSES",
}

// ValidIntegrationTypes lists Snowflake's documented ALLOWED_INTEGRATION_TYPES
// values when INTEGRATIONS is included in OBJECT_TYPES.
var ValidIntegrationTypes = []string{
	"API INTEGRATIONS",
	"EXTERNAL ACCESS INTEGRATIONS",
	"NOTIFICATION INTEGRATIONS",
	"SECURITY INTEGRATIONS",
	"STORAGE INTEGRATIONS",
}

// FailoverGroupRow holds one row from SHOW FAILOVER GROUPS.
type FailoverGroupRow struct {
	RegionGroup                   string   `json:"regionGroup"`
	SnowflakeRegion               string   `json:"snowflakeRegion"`
	CreatedOn                     string   `json:"createdOn"`
	AccountName                   string   `json:"accountName"`
	Name                          string   `json:"name"`
	Type                          string   `json:"type"`
	Comment                       string   `json:"comment"`
	IsPrimary                     bool     `json:"isPrimary"`
	Primary                       string   `json:"primary"`
	ObjectTypes                   []string `json:"objectTypes"`
	AllowedIntegrationTypes       []string `json:"allowedIntegrationTypes"`
	AllowedAccounts               []string `json:"allowedAccounts"`
	OrganizationName              string   `json:"organizationName"`
	AccountLocator                string   `json:"accountLocator"`
	ReplicationSchedule           string   `json:"replicationSchedule"`
	SecondaryState                string   `json:"secondaryState"`
	NextScheduledRefresh          string   `json:"nextScheduledRefresh"`
	Owner                         string   `json:"owner"`
	IsListingAutoFulfillmentGroup bool     `json:"isListingAutoFulfillmentGroup"`
	ErrorIntegration              string   `json:"errorIntegration"`
	IsOptimizedRefreshEnabled     bool     `json:"isOptimizedRefreshEnabled"`
	OptimizedRefresh              string   `json:"optimizedRefresh"` // "TRUE", "FALSE", or "" when unset/absent
	IsLocal                       bool     `json:"isLocal"`
}

// ObjectsResult holds the databases and shares currently assigned to a failover
// group, loaded via SHOW DATABASES/SHARES IN FAILOVER GROUP <name>.
type ObjectsResult struct {
	Databases      []string `json:"databases"`
	Shares         []string `json:"shares"`
	DatabasesError string   `json:"databasesError,omitempty"`
	SharesError    string   `json:"sharesError,omitempty"`
}

// CreateParams holds parameters for CREATE FAILOVER GROUP (primary or replica).
type CreateParams struct {
	Name                    string   `json:"name"`
	IfNotExists             bool     `json:"ifNotExists"`
	CaseSensitive           bool     `json:"caseSensitive"`
	AsReplica               bool     `json:"asReplica"`
	ReplicaOf               string   `json:"replicaOf"`
	ObjectTypes             []string `json:"objectTypes"`
	AllowedDatabases        []string `json:"allowedDatabases"`
	AllowedExternalVolumes  []string `json:"allowedExternalVolumes"`
	AllowedShares           []string `json:"allowedShares"`
	AllowedIntegrationTypes []string `json:"allowedIntegrationTypes"`
	AllowedAccounts         []string `json:"allowedAccounts"`
	IgnoreEditionCheck      bool     `json:"ignoreEditionCheck"`
	ReplicationSchedule     string   `json:"replicationSchedule"`
	OptimizedRefresh        string   `json:"optimizedRefresh"` // "", "TRUE", "FALSE"
	ErrorIntegration        string   `json:"errorIntegration"`
}

// AlterSetParams holds object-list updates for ALTER FAILOVER GROUP <name> SET ...
type AlterSetParams struct {
	Name                          string   `json:"name"`
	UpdateObjectTypes             bool     `json:"updateObjectTypes"`
	ObjectTypes                   []string `json:"objectTypes"`
	UpdateAllowedDatabases        bool     `json:"updateAllowedDatabases"`
	AllowedDatabases              []string `json:"allowedDatabases"`
	UpdateAllowedExternalVolumes  bool     `json:"updateAllowedExternalVolumes"`
	AllowedExternalVolumes        []string `json:"allowedExternalVolumes"`
	UpdateAllowedShares           bool     `json:"updateAllowedShares"`
	AllowedShares                 []string `json:"allowedShares"`
	UpdateAllowedIntegrationTypes bool     `json:"updateAllowedIntegrationTypes"`
	AllowedIntegrationTypes       []string `json:"allowedIntegrationTypes"`
}

func validateObjectTypes(items []string) ([]string, error) {
	cleaned := snowflake.CleanList(items)
	if len(cleaned) == 0 {
		return nil, fmt.Errorf("at least one object type is required")
	}
	out := make([]string, 0, len(cleaned))
	for _, it := range cleaned {
		v, err := snowflake.ValidateEnumValue("OBJECT_TYPES", it, ValidObjectTypes...)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func validateIntegrationTypes(items []string) ([]string, error) {
	cleaned := snowflake.CleanList(items)
	if len(cleaned) == 0 {
		return nil, fmt.Errorf("at least one integration type is required")
	}
	out := make([]string, 0, len(cleaned))
	for _, it := range cleaned {
		v, err := snowflake.ValidateEnumValue("ALLOWED_INTEGRATION_TYPES", it, ValidIntegrationTypes...)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func renderAccountList(accounts []string) ([]string, error) {
	cleaned := snowflake.CleanList(accounts)
	if len(cleaned) == 0 {
		return nil, fmt.Errorf("at least one target account (org.account) is required")
	}
	out := make([]string, 0, len(cleaned))
	for _, a := range cleaned {
		rendered, err := snowflake.RenderQualifiedName("account", a, 2)
		if err != nil {
			return nil, err
		}
		out = append(out, rendered)
	}
	return out, nil
}

// renderIdentItem quotes a canonical Snowflake identifier for SQL interpolation.
// Values arrive from Snowflake metadata pickers (ListDatabases, ListShares,
// ListExternalVolumes, ListNotificationIntegrations) and SHOW pre-loads, where
// a lowercase/mixed-case identifier like `sales_db` is a canonical stored name
// that MUST be double-quoted to avoid folding to SALES_DB. If the caller passed
// an already-quoted single-part identifier (e.g. `"sales_db"`), it is unwrapped
// first so it is not double-double-quoted. When allowAll is true, the keyword
// ALL is emitted unquoted.
func renderIdentItem(what, raw string, allowAll bool) (string, error) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return "", fmt.Errorf("%s cannot be empty", what)
	}
	if allowAll && strings.EqualFold(t, "ALL") {
		return "ALL", nil
	}
	if strings.HasPrefix(t, `"`) {
		parts, err := snowflake.SplitQualifiedName(t, 1)
		if err != nil || len(parts) != 1 {
			return "", fmt.Errorf("invalid %s %q", what, raw)
		}
		return snowflake.QuoteIdent(parts[0].Text), nil
	}
	return snowflake.QuoteIdent(t), nil
}

func renderIdentList(what string, items []string, allowAll bool) ([]string, error) {
	cleaned := snowflake.CleanList(items)
	if len(cleaned) == 0 {
		return nil, fmt.Errorf("at least one %s is required", what)
	}
	out := make([]string, 0, len(cleaned))
	for _, it := range cleaned {
		r, err := renderIdentItem(what, it, allowAll)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func renderReplicaSource(ref string) (string, error) {
	parts, err := snowflake.SplitQualifiedName(ref, 3)
	if err != nil || len(parts) != 3 {
		return "", fmt.Errorf("replica source must be in <org_name>.<source_account_name>.<failover_group_name> format")
	}
	rendered := make([]string, len(parts))
	for i, p := range parts {
		if p.Quoted {
			rendered[i] = snowflake.QuoteIdent(p.Text)
		} else {
			rendered[i] = snowflake.QuoteOrBare(p.Text, false)
		}
	}
	return strings.Join(rendered, "."), nil
}

// BuildCreateSQL builds CREATE FAILOVER GROUP (primary or AS REPLICA OF).
func BuildCreateSQL(p CreateParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("failover group name is required")
	}

	var b strings.Builder
	b.WriteString("CREATE FAILOVER GROUP ")
	if p.IfNotExists {
		b.WriteString("IF NOT EXISTS ")
	}
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))

	if p.AsReplica {
		src, err := renderReplicaSource(p.ReplicaOf)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  AS REPLICA OF ")
		b.WriteString(src)
		return b.String(), nil
	}

	objTypes, err := validateObjectTypes(p.ObjectTypes)
	if err != nil {
		return "", err
	}
	b.WriteString("\n  OBJECT_TYPES = ")
	b.WriteString(strings.Join(objTypes, ", "))

	if snowflake.HasNonBlankToken(p.AllowedDatabases) {
		dbs, err := renderIdentList("database", p.AllowedDatabases, false)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  ALLOWED_DATABASES = ")
		b.WriteString(strings.Join(dbs, ", "))
	}
	if snowflake.HasNonBlankToken(p.AllowedExternalVolumes) {
		vols, err := renderIdentList("external volume", p.AllowedExternalVolumes, true)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  ALLOWED_EXTERNAL_VOLUMES = ")
		b.WriteString(strings.Join(vols, ", "))
	}
	if snowflake.HasNonBlankToken(p.AllowedShares) {
		shares, err := renderIdentList("share", p.AllowedShares, false)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  ALLOWED_SHARES = ")
		b.WriteString(strings.Join(shares, ", "))
	}
	if snowflake.HasNonBlankToken(p.AllowedIntegrationTypes) {
		intTypes, err := validateIntegrationTypes(p.AllowedIntegrationTypes)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  ALLOWED_INTEGRATION_TYPES = ")
		b.WriteString(strings.Join(intTypes, ", "))
	}

	accts, err := renderAccountList(p.AllowedAccounts)
	if err != nil {
		return "", err
	}
	b.WriteString("\n  ALLOWED_ACCOUNTS = ")
	b.WriteString(strings.Join(accts, ", "))
	if p.IgnoreEditionCheck {
		b.WriteString("\n  IGNORE EDITION CHECK")
	}

	if sched := strings.TrimSpace(p.ReplicationSchedule); sched != "" {
		b.WriteString("\n  REPLICATION_SCHEDULE = ")
		b.WriteString(snowflake.QuoteTextLit(sched))
	}
	if opt := strings.TrimSpace(p.OptimizedRefresh); opt != "" {
		v, err := snowflake.ValidateEnumValue("OPTIMIZED_REFRESH", opt, "TRUE", "FALSE")
		if err != nil {
			return "", err
		}
		b.WriteString("\n  OPTIMIZED_REFRESH = ")
		b.WriteString(v)
	}
	if errInt := strings.TrimSpace(p.ErrorIntegration); errInt != "" {
		r, err := renderIdentItem("ERROR_INTEGRATION", errInt, false)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  ERROR_INTEGRATION = ")
		b.WriteString(r)
	}

	return b.String(), nil
}

// BuildAlterSetObjectsSQL builds ALTER FAILOVER GROUP <name> SET ... for
// object types and allowed object lists.
func BuildAlterSetObjectsSQL(p AlterSetParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	var clauses []string
	if p.UpdateObjectTypes {
		objTypes, err := validateObjectTypes(p.ObjectTypes)
		if err != nil {
			return "", err
		}
		clauses = append(clauses, "OBJECT_TYPES = "+strings.Join(objTypes, ", "))
	}
	if p.UpdateAllowedDatabases {
		dbs, err := renderIdentList("database", p.AllowedDatabases, false)
		if err != nil {
			return "", err
		}
		clauses = append(clauses, "ALLOWED_DATABASES = "+strings.Join(dbs, ", "))
	}
	if p.UpdateAllowedExternalVolumes {
		vols, err := renderIdentList("external volume", p.AllowedExternalVolumes, true)
		if err != nil {
			return "", err
		}
		clauses = append(clauses, "ALLOWED_EXTERNAL_VOLUMES = "+strings.Join(vols, ", "))
	}
	if p.UpdateAllowedShares {
		shares, err := renderIdentList("share", p.AllowedShares, false)
		if err != nil {
			return "", err
		}
		clauses = append(clauses, "ALLOWED_SHARES = "+strings.Join(shares, ", "))
	}
	if p.UpdateAllowedIntegrationTypes {
		intTypes, err := validateIntegrationTypes(p.AllowedIntegrationTypes)
		if err != nil {
			return "", err
		}
		clauses = append(clauses, "ALLOWED_INTEGRATION_TYPES = "+strings.Join(intTypes, ", "))
	}
	if len(clauses) == 0 {
		return "", fmt.Errorf("no failover group object properties selected to update")
	}
	return fmt.Sprintf("ALTER FAILOVER GROUP %s SET\n  %s",
		snowflake.QuoteIdent(name), strings.Join(clauses, "\n  ")), nil
}

// BuildAlterListMemberSQL builds ALTER FAILOVER GROUP <name> ADD/REMOVE <items>
// TO/FROM { ALLOWED_DATABASES | ALLOWED_SHARES | ALLOWED_ACCOUNTS } [IGNORE EDITION CHECK].
func BuildAlterListMemberSQL(name, op, target string, items []string, ignoreEditionCheck bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	verb, err := snowflake.ValidateEnumValue("operation", op, "ADD", "REMOVE")
	if err != nil {
		return "", err
	}
	tgt, err := snowflake.ValidateEnumValue("target list", target, "ALLOWED_DATABASES", "ALLOWED_SHARES", "ALLOWED_ACCOUNTS")
	if err != nil {
		return "", err
	}
	var rendered []string
	if tgt == "ALLOWED_ACCOUNTS" {
		rendered, err = renderAccountList(items)
	} else {
		rendered, err = renderIdentList(strings.ToLower(tgt), items, false)
	}
	if err != nil {
		return "", err
	}
	prep := "TO"
	if verb == "REMOVE" {
		prep = "FROM"
	}
	sql := fmt.Sprintf("ALTER FAILOVER GROUP %s %s %s %s %s",
		snowflake.QuoteIdent(n), verb, strings.Join(rendered, ", "), prep, tgt)
	if verb == "ADD" && tgt == "ALLOWED_ACCOUNTS" && ignoreEditionCheck {
		sql += " IGNORE EDITION CHECK"
	}
	return sql, nil
}

// BuildAlterScheduleSQL builds SET/UNSET REPLICATION_SCHEDULE.
func BuildAlterScheduleSQL(name, schedule string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	s := strings.TrimSpace(schedule)
	if s == "" {
		return fmt.Sprintf("ALTER FAILOVER GROUP %s UNSET REPLICATION_SCHEDULE", snowflake.QuoteIdent(n)), nil
	}
	return fmt.Sprintf("ALTER FAILOVER GROUP %s SET REPLICATION_SCHEDULE = %s",
		snowflake.QuoteIdent(n), snowflake.QuoteTextLit(s)), nil
}

// BuildAlterOptimizedRefreshSQL builds SET/UNSET OPTIMIZED_REFRESH.
func BuildAlterOptimizedRefreshSQL(name, value string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	v := strings.TrimSpace(value)
	if v == "" {
		return fmt.Sprintf("ALTER FAILOVER GROUP %s UNSET OPTIMIZED_REFRESH", snowflake.QuoteIdent(n)), nil
	}
	norm, err := snowflake.ValidateEnumValue("OPTIMIZED_REFRESH", v, "TRUE", "FALSE")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ALTER FAILOVER GROUP %s SET OPTIMIZED_REFRESH = %s", snowflake.QuoteIdent(n), norm), nil
}

// BuildAlterErrorIntegrationSQL builds SET/UNSET ERROR_INTEGRATION.
func BuildAlterErrorIntegrationSQL(name, integration string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	ig := strings.TrimSpace(integration)
	if ig == "" {
		return fmt.Sprintf("ALTER FAILOVER GROUP %s UNSET ERROR_INTEGRATION", snowflake.QuoteIdent(n)), nil
	}
	r, err := renderIdentItem("ERROR_INTEGRATION", ig, false)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ALTER FAILOVER GROUP %s SET ERROR_INTEGRATION = %s", snowflake.QuoteIdent(n), r), nil
}

// BuildAlterCommentSQL builds SET/UNSET COMMENT.
func BuildAlterCommentSQL(name, comment string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	if comment == "" {
		return fmt.Sprintf("ALTER FAILOVER GROUP %s UNSET COMMENT", snowflake.QuoteIdent(n)), nil
	}
	return fmt.Sprintf("ALTER FAILOVER GROUP %s SET COMMENT = %s",
		snowflake.QuoteIdent(n), snowflake.QuoteTextLit(comment)), nil
}

// BuildRenameSQL builds ALTER FAILOVER GROUP <name> RENAME TO <newName>.
func BuildRenameSQL(name, newName string, caseSensitive bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	nn := strings.TrimSpace(newName)
	if nn == "" {
		return "", fmt.Errorf("new failover group name is required")
	}
	return fmt.Sprintf("ALTER FAILOVER GROUP %s RENAME TO %s",
		snowflake.QuoteIdent(n), snowflake.QuoteOrBare(nn, caseSensitive)), nil
}

// BuildRefreshSQL builds ALTER FAILOVER GROUP <name> REFRESH.
func BuildRefreshSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	return fmt.Sprintf("ALTER FAILOVER GROUP %s REFRESH", snowflake.QuoteIdent(n)), nil
}

// BuildPromotePrimarySQL builds ALTER FAILOVER GROUP <name> PRIMARY.
func BuildPromotePrimarySQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	return fmt.Sprintf("ALTER FAILOVER GROUP %s PRIMARY", snowflake.QuoteIdent(n)), nil
}

// BuildSuspendSQL builds ALTER FAILOVER GROUP <name> SUSPEND [IMMEDIATE].
func BuildSuspendSQL(name string, immediate bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	if immediate {
		return fmt.Sprintf("ALTER FAILOVER GROUP %s SUSPEND IMMEDIATE", snowflake.QuoteIdent(n)), nil
	}
	return fmt.Sprintf("ALTER FAILOVER GROUP %s SUSPEND", snowflake.QuoteIdent(n)), nil
}

// BuildResumeSQL builds ALTER FAILOVER GROUP <name> RESUME.
func BuildResumeSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	return fmt.Sprintf("ALTER FAILOVER GROUP %s RESUME", snowflake.QuoteIdent(n)), nil
}

// BuildDropSQL builds DROP FAILOVER GROUP <name>.
func BuildDropSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	return fmt.Sprintf("DROP FAILOVER GROUP %s", snowflake.QuoteIdent(n)), nil
}

// BuildShowDatabasesSQL builds SHOW DATABASES IN FAILOVER GROUP <name>.
func BuildShowDatabasesSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	return fmt.Sprintf("SHOW DATABASES IN FAILOVER GROUP %s", snowflake.QuoteIdent(n)), nil
}

// BuildShowSharesSQL builds SHOW SHARES IN FAILOVER GROUP <name>.
func BuildShowSharesSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("failover group name is required")
	}
	return fmt.Sprintf("SHOW SHARES IN FAILOVER GROUP %s", snowflake.QuoteIdent(n)), nil
}

func parseListCell(raw string) []string {
	parsed := snowflake.ParseSqlListVerbatim(raw)
	if len(parsed) == 0 {
		return []string{}
	}
	return parsed
}

// ParseShowResult parses SHOW FAILOVER GROUPS rows.
func ParseShowResult(res *snowflake.QueryResult) []FailoverGroupRow {
	if res == nil || len(res.Rows) == 0 {
		return []FailoverGroupRow{}
	}
	regionGroupIdx := snowflake.ColIdx(res.Columns, "region_group")
	sfRegionIdx := snowflake.ColIdx(res.Columns, "snowflake_region")
	createdIdx := snowflake.ColIdx(res.Columns, "created_on")
	accountIdx := snowflake.ColIdx(res.Columns, "account_name")
	nameIdx := snowflake.ColIdx(res.Columns, "name")
	typeIdx := snowflake.ColIdx(res.Columns, "type")
	commentIdx := snowflake.ColIdx(res.Columns, "comment")
	isPrimaryIdx := snowflake.ColIdx(res.Columns, "is_primary")
	primaryIdx := snowflake.ColIdx(res.Columns, "primary")
	objTypesIdx := snowflake.ColIdx(res.Columns, "object_types")
	intTypesIdx := snowflake.ColIdx(res.Columns, "allowed_integration_types")
	acctsIdx := snowflake.ColIdx(res.Columns, "allowed_accounts")
	orgIdx := snowflake.ColIdx(res.Columns, "organization_name")
	locatorIdx := snowflake.ColIdx(res.Columns, "account_locator")
	schedIdx := snowflake.ColIdx(res.Columns, "replication_schedule")
	secStateIdx := snowflake.ColIdx(res.Columns, "secondary_state")
	nextRefreshIdx := snowflake.ColIdx(res.Columns, "next_scheduled_refresh")
	ownerIdx := snowflake.ColIdx(res.Columns, "owner")
	autoFulfillIdx := snowflake.ColIdx(res.Columns, "is_listing_auto_fulfillment_group")
	errIntIdx := snowflake.ColIdx(res.Columns, "error_integration")
	optRefreshIdx := snowflake.ColIdx(res.Columns, "is_optimized_refresh_enabled")

	out := make([]FailoverGroupRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, nameIdx)
		if name == "" {
			continue
		}
		var isPrimary, autoFulfill, optRefresh bool
		var optRefreshState string
		if isPrimaryIdx >= 0 && isPrimaryIdx < len(row) {
			isPrimary = snowflake.CellBool(row[isPrimaryIdx])
		}
		if autoFulfillIdx >= 0 && autoFulfillIdx < len(row) {
			autoFulfill = snowflake.CellBool(row[autoFulfillIdx])
		}
		if optRefreshIdx >= 0 && optRefreshIdx < len(row) {
			rawOpt := strings.TrimSpace(snowflake.Cell(row, optRefreshIdx))
			if rawOpt != "" && !strings.EqualFold(rawOpt, "null") {
				optRefresh = snowflake.CellBool(row[optRefreshIdx])
				if optRefresh {
					optRefreshState = "TRUE"
				} else {
					optRefreshState = "FALSE"
				}
			}
		}
		out = append(out, FailoverGroupRow{
			RegionGroup:                   snowflake.Cell(row, regionGroupIdx),
			SnowflakeRegion:               snowflake.Cell(row, sfRegionIdx),
			CreatedOn:                     snowflake.Cell(row, createdIdx),
			AccountName:                   snowflake.Cell(row, accountIdx),
			Name:                          name,
			Type:                          snowflake.Cell(row, typeIdx),
			Comment:                       snowflake.Cell(row, commentIdx),
			IsPrimary:                     isPrimary,
			Primary:                       snowflake.Cell(row, primaryIdx),
			ObjectTypes:                   parseListCell(snowflake.Cell(row, objTypesIdx)),
			AllowedIntegrationTypes:       parseListCell(snowflake.Cell(row, intTypesIdx)),
			AllowedAccounts:               parseListCell(snowflake.Cell(row, acctsIdx)),
			OrganizationName:              snowflake.Cell(row, orgIdx),
			AccountLocator:                snowflake.Cell(row, locatorIdx),
			ReplicationSchedule:           snowflake.Cell(row, schedIdx),
			SecondaryState:                snowflake.Cell(row, secStateIdx),
			NextScheduledRefresh:          snowflake.Cell(row, nextRefreshIdx),
			Owner:                         snowflake.Cell(row, ownerIdx),
			IsListingAutoFulfillmentGroup: autoFulfill,
			ErrorIntegration:              snowflake.Cell(row, errIntIdx),
			IsOptimizedRefreshEnabled:     optRefresh,
			OptimizedRefresh:              optRefreshState,
		})
	}
	return out
}

// MarkLocalRows sets IsLocal on each row by matching against the connected
// account's identity. Fails closed (IsLocal = false) when id is empty.
func MarkLocalRows(rows []FailoverGroupRow, id snowflake.AccountIdentity) []FailoverGroupRow {
	for i := range rows {
		rows[i].IsLocal = id.MatchesRow(rows[i].OrganizationName, rows[i].AccountName, rows[i].AccountLocator)
	}
	return rows
}

// ParseNameListResult extracts non-empty "name" column values from
// SHOW DATABASES/SHARES IN FAILOVER GROUP output.
func ParseNameListResult(res *snowflake.QueryResult) []string {
	if res == nil || len(res.Rows) == 0 {
		return []string{}
	}
	idx := snowflake.ColIdx(res.Columns, "name")
	if idx < 0 {
		return []string{}
	}
	out := make([]string, 0, len(res.Rows))
	for _, row := range res.Rows {
		if n := snowflake.Cell(row, idx); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// ── Live execution helpers ────────────────────────────────────────────────────

// List runs SHOW FAILOVER GROUPS and marks rows belonging to the connected
// account via CurrentAccountIdentity (failing closed if identity lookup fails).
func List(ctx context.Context, client *snowflake.Client) ([]FailoverGroupRow, error) {
	res, err := client.Execute(ctx, "SHOW FAILOVER GROUPS")
	if err != nil {
		return nil, err
	}
	rows := ParseShowResult(res)
	if id, idErr := client.CurrentAccountIdentity(ctx); idErr == nil {
		rows = MarkLocalRows(rows, id)
	}
	return rows, nil
}

// ListObjects queries SHOW DATABASES IN FAILOVER GROUP and SHOW SHARES IN
// FAILOVER GROUP, recording per-kind errors so the UI can warn when pre-load fails.
func ListObjects(ctx context.Context, client *snowflake.Client, name string) (ObjectsResult, error) {
	out := ObjectsResult{
		Databases: []string{},
		Shares:    []string{},
	}
	dbSQL, err := BuildShowDatabasesSQL(name)
	if err != nil {
		return out, err
	}
	shSQL, err := BuildShowSharesSQL(name)
	if err != nil {
		return out, err
	}
	if res, dbErr := client.Execute(ctx, dbSQL); dbErr == nil {
		out.Databases = ParseNameListResult(res)
	} else {
		out.DatabasesError = dbErr.Error()
	}
	if res, shErr := client.Execute(ctx, shSQL); shErr == nil {
		out.Shares = ParseNameListResult(res)
	} else {
		out.SharesError = shErr.Error()
	}
	return out, nil
}

// Create builds and executes CREATE FAILOVER GROUP.
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) error {
	sql, err := BuildCreateSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterSetObjects builds and executes ALTER FAILOVER GROUP <name> SET ...
func AlterSetObjects(ctx context.Context, client *snowflake.Client, p AlterSetParams) error {
	sql, err := BuildAlterSetObjectsSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterListMember builds and executes ADD/REMOVE on ALLOWED_DATABASES /
// ALLOWED_SHARES / ALLOWED_ACCOUNTS.
func AlterListMember(ctx context.Context, client *snowflake.Client, name, op, target string, items []string, ignoreEditionCheck bool) error {
	sql, err := BuildAlterListMemberSQL(name, op, target, items, ignoreEditionCheck)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterSchedule updates or unsets REPLICATION_SCHEDULE.
func AlterSchedule(ctx context.Context, client *snowflake.Client, name, schedule string) error {
	sql, err := BuildAlterScheduleSQL(name, schedule)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterOptimizedRefresh updates or unsets OPTIMIZED_REFRESH.
func AlterOptimizedRefresh(ctx context.Context, client *snowflake.Client, name, value string) error {
	sql, err := BuildAlterOptimizedRefreshSQL(name, value)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterErrorIntegration updates or unsets ERROR_INTEGRATION.
func AlterErrorIntegration(ctx context.Context, client *snowflake.Client, name, integration string) error {
	sql, err := BuildAlterErrorIntegrationSQL(name, integration)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterComment updates or unsets COMMENT.
func AlterComment(ctx context.Context, client *snowflake.Client, name, comment string) error {
	sql, err := BuildAlterCommentSQL(name, comment)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Rename renames a failover group.
func Rename(ctx context.Context, client *snowflake.Client, name, newName string, caseSensitive bool) error {
	sql, err := BuildRenameSQL(name, newName, caseSensitive)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Refresh triggers a manual refresh on a secondary failover group.
func Refresh(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildRefreshSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// PromotePrimary promotes a secondary failover group to PRIMARY.
func PromotePrimary(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildPromotePrimarySQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Suspend suspends scheduled refresh on a secondary failover group.
func Suspend(ctx context.Context, client *snowflake.Client, name string, immediate bool) error {
	sql, err := BuildSuspendSQL(name, immediate)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Resume resumes scheduled refresh on a secondary failover group.
func Resume(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildResumeSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Drop runs DROP FAILOVER GROUP <name>.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}
