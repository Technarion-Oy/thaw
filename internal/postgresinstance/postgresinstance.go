// SPDX-License-Identifier: GPL-3.0-or-later

package postgresinstance

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"thaw/internal/snowflake"
)

func validatePositiveInt(what, value string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid positive integer %q for %s", value, what)
	}
	return n, nil
}

func validateSignedInt(what, value string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0, fmt.Errorf("invalid integer %q for %s", value, what)
	}
	return n, nil
}

// PostgresInstanceRow holds one row from SHOW POSTGRES INSTANCES.
type PostgresInstanceRow struct {
	CreatedOn                    string `json:"createdOn"`
	Name                         string `json:"name"`
	Owner                        string `json:"owner"`
	OwnerRoleType                string `json:"ownerRoleType"`
	State                        string `json:"state"`
	ComputeFamily                string `json:"computeFamily"`
	StorageSizeGB                string `json:"storageSizeGb"`
	PostgresVersion              string `json:"postgresVersion"`
	HighAvailability             bool   `json:"highAvailability"`
	Host                         string `json:"host"`
	PrivatelinkServiceIdentifier string `json:"privatelinkServiceIdentifier"`
	Origin                       string `json:"origin"`
	Comment                      string `json:"comment"`
}

// CreateParams holds parameters for CREATE POSTGRES INSTANCE (standard or FORK).
type CreateParams struct {
	Name                    string `json:"name"`
	CaseSensitive           bool   `json:"caseSensitive"`
	ForkSource              string `json:"forkSource"`
	ForkTimeMode            string `json:"forkTimeMode"` // "" | "AT_TIMESTAMP" | "BEFORE_TIMESTAMP" | "AT_OFFSET" | "BEFORE_OFFSET"
	ForkTimeValue           string `json:"forkTimeValue"`
	ComputeFamily           string `json:"computeFamily"`
	StorageSizeGB           string `json:"storageSizeGb"`
	AuthenticationAuthority string `json:"authenticationAuthority"` // "POSTGRES" | "POSTGRES_OR_SNOWFLAKE"
	PostgresVersion         string `json:"postgresVersion"`         // "" | "16" | "17" | "18"
	NetworkPolicy           string `json:"networkPolicy"`
	HighAvailability        string `json:"highAvailability"` // "" | "TRUE" | "FALSE"
	StorageIntegration      string `json:"storageIntegration"`
	PostgresSettings        string `json:"postgresSettings"` // JSON string
	Comment                 string `json:"comment"`
}

// AlterPropertyParams holds parameters for ALTER POSTGRES INSTANCE <name> SET/UNSET.
type AlterPropertyParams struct {
	Name        string `json:"name"`
	Property    string `json:"property"`
	Value       string `json:"value"`
	ApplyMode   string `json:"applyMode"` // "" | "IMMEDIATELY" | "ON"
	ApplyOnTime string `json:"applyOnTime"`
}

var (
	validAuthAuthorities = []string{"POSTGRES", "POSTGRES_OR_SNOWFLAKE"}
	validPgVersions      = []string{"16", "17", "18"}
	validBools           = []string{"TRUE", "FALSE"}
	validResetRoles      = []string{"snowflake_admin", "application"}
)

// BuildCreateSQL builds CREATE POSTGRES INSTANCE <name> ... (standard or FORK).
func BuildCreateSQL(p CreateParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("postgres instance name is required")
	}
	isFork := strings.TrimSpace(p.ForkSource) != ""

	var b strings.Builder
	b.WriteString("CREATE POSTGRES INSTANCE ")
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))

	if isFork {
		b.WriteString("\n  FORK ")
		b.WriteString(snowflake.QuoteIdent(strings.TrimSpace(p.ForkSource)))
		if mode := strings.ToUpper(strings.TrimSpace(p.ForkTimeMode)); mode != "" {
			val := strings.TrimSpace(p.ForkTimeValue)
			if val == "" {
				return "", fmt.Errorf("fork time value is required when time-travel mode is set")
			}
			switch mode {
			case "AT_TIMESTAMP":
				b.WriteString("\n  AT (TIMESTAMP => ")
				b.WriteString(snowflake.QuoteTextLit(val))
				b.WriteString("::TIMESTAMP_TZ)")
			case "BEFORE_TIMESTAMP":
				b.WriteString("\n  BEFORE (TIMESTAMP => ")
				b.WriteString(snowflake.QuoteTextLit(val))
				b.WriteString("::TIMESTAMP_TZ)")
			case "AT_OFFSET":
				n, err := validateSignedInt("OFFSET", val)
				if err != nil {
					return "", err
				}
				if n > 0 {
					return "", fmt.Errorf("OFFSET must be <= 0 (seconds in the past), got %d", n)
				}
				b.WriteString(fmt.Sprintf("\n  AT (OFFSET => %d)", n))
			case "BEFORE_OFFSET":
				n, err := validateSignedInt("OFFSET", val)
				if err != nil {
					return "", err
				}
				if n > 0 {
					return "", fmt.Errorf("OFFSET must be <= 0 (seconds in the past), got %d", n)
				}
				b.WriteString(fmt.Sprintf("\n  BEFORE (OFFSET => %d)", n))
			default:
				return "", fmt.Errorf("unsupported fork time mode %q", p.ForkTimeMode)
			}
		}
	} else {
		if strings.TrimSpace(p.ComputeFamily) == "" {
			return "", fmt.Errorf("COMPUTE_FAMILY is required")
		}
		if strings.TrimSpace(p.StorageSizeGB) == "" {
			return "", fmt.Errorf("STORAGE_SIZE_GB is required")
		}
		if strings.TrimSpace(p.AuthenticationAuthority) == "" {
			return "", fmt.Errorf("AUTHENTICATION_AUTHORITY is required")
		}
	}

	if cf := strings.TrimSpace(p.ComputeFamily); cf != "" {
		b.WriteString("\n  COMPUTE_FAMILY = ")
		b.WriteString(snowflake.QuoteTextLit(cf))
	}
	if sz := strings.TrimSpace(p.StorageSizeGB); sz != "" {
		n, err := validatePositiveInt("STORAGE_SIZE_GB", sz)
		if err != nil {
			return "", err
		}
		b.WriteString(fmt.Sprintf("\n  STORAGE_SIZE_GB = %d", n))
	}
	if !isFork {
		aa, err := snowflake.ValidateEnumValue("AUTHENTICATION_AUTHORITY", p.AuthenticationAuthority, validAuthAuthorities...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  AUTHENTICATION_AUTHORITY = ")
		b.WriteString(aa)
		if pv := strings.TrimSpace(p.PostgresVersion); pv != "" {
			v, err := snowflake.ValidateEnumValue("POSTGRES_VERSION", pv, validPgVersions...)
			if err != nil {
				return "", err
			}
			b.WriteString("\n  POSTGRES_VERSION = ")
			b.WriteString(v)
		}
		if np := strings.TrimSpace(p.NetworkPolicy); np != "" {
			b.WriteString("\n  NETWORK_POLICY = ")
			b.WriteString(snowflake.QuoteTextLit(np))
		}
		if si := strings.TrimSpace(p.StorageIntegration); si != "" {
			b.WriteString("\n  STORAGE_INTEGRATION = ")
			b.WriteString(snowflake.QuoteTextLit(si))
		}
	}
	if ha := strings.TrimSpace(p.HighAvailability); ha != "" {
		bv, err := snowflake.ValidateEnumValue("HIGH_AVAILABILITY", ha, validBools...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  HIGH_AVAILABILITY = ")
		b.WriteString(bv)
	}
	if ps := strings.TrimSpace(p.PostgresSettings); ps != "" {
		b.WriteString("\n  POSTGRES_SETTINGS = ")
		b.WriteString(snowflake.QuoteTextLit(ps))
	}
	if comment := strings.TrimSpace(p.Comment); comment != "" {
		b.WriteString(snowflake.CommentClause(comment))
	}
	return b.String(), nil
}

func propertySupportsApply(property string) bool {
	switch property {
	case "computeFamily", "storageSizeGb", "postgresVersion", "postgresSettings":
		return true
	default:
		return false
	}
}

func appendApplyClause(sql, property, applyMode, applyOnTime string) (string, error) {
	mode := strings.ToUpper(strings.TrimSpace(applyMode))
	if mode == "" {
		return sql, nil
	}
	if !propertySupportsApply(property) {
		return "", fmt.Errorf("APPLY %s is only supported for COMPUTE_FAMILY, STORAGE_SIZE_GB, POSTGRES_VERSION, and POSTGRES_SETTINGS", mode)
	}
	switch mode {
	case "IMMEDIATELY":
		return sql + " APPLY IMMEDIATELY", nil
	case "ON":
		ts := strings.TrimSpace(applyOnTime)
		if ts == "" {
			return "", fmt.Errorf("timestamp is required when APPLY ON is selected")
		}
		return sql + " APPLY ON " + snowflake.QuoteTextLit(ts), nil
	default:
		return "", fmt.Errorf("unsupported APPLY mode %q", applyMode)
	}
}

// BuildAlterPropertySQL builds ALTER POSTGRES INSTANCE <name> SET/UNSET for
// allow-listed properties.
func BuildAlterPropertySQL(p AlterPropertyParams) (string, error) {
	n := strings.TrimSpace(p.Name)
	if n == "" {
		return "", fmt.Errorf("postgres instance name is required")
	}
	qName := snowflake.QuoteIdent(n)
	val := strings.TrimSpace(p.Value)

	var sql string
	switch p.Property {
	case "comment":
		if val == "" {
			return fmt.Sprintf("ALTER POSTGRES INSTANCE %s UNSET COMMENT", qName), nil
		}
		sql = fmt.Sprintf("ALTER POSTGRES INSTANCE %s SET COMMENT = %s", qName, snowflake.QuoteTextLit(p.Value))
	case "networkPolicy":
		if val == "" {
			return fmt.Sprintf("ALTER POSTGRES INSTANCE %s UNSET NETWORK_POLICY", qName), nil
		}
		sql = fmt.Sprintf("ALTER POSTGRES INSTANCE %s SET NETWORK_POLICY = %s", qName, snowflake.QuoteTextLit(val))
	case "storageIntegration":
		if val == "" {
			return fmt.Sprintf("ALTER POSTGRES INSTANCE %s UNSET STORAGE_INTEGRATION", qName), nil
		}
		sql = fmt.Sprintf("ALTER POSTGRES INSTANCE %s SET STORAGE_INTEGRATION = %s", qName, snowflake.QuoteTextLit(val))
	case "postgresSettings":
		if val == "" {
			return fmt.Sprintf("ALTER POSTGRES INSTANCE %s UNSET POSTGRES_SETTINGS", qName), nil
		}
		sql = fmt.Sprintf("ALTER POSTGRES INSTANCE %s SET POSTGRES_SETTINGS = %s", qName, snowflake.QuoteTextLit(val))
	case "maintenanceWindowStart":
		if val == "" {
			return fmt.Sprintf("ALTER POSTGRES INSTANCE %s UNSET MAINTENANCE_WINDOW_START", qName), nil
		}
		num, err := strconv.Atoi(val)
		if err != nil || num < 0 || num > 23 {
			return "", fmt.Errorf("MAINTENANCE_WINDOW_START must be an integer between 0 and 23")
		}
		sql = fmt.Sprintf("ALTER POSTGRES INSTANCE %s SET MAINTENANCE_WINDOW_START = %d", qName, num)
	case "computeFamily":
		if val == "" {
			return "", fmt.Errorf("COMPUTE_FAMILY is required")
		}
		sql = fmt.Sprintf("ALTER POSTGRES INSTANCE %s SET COMPUTE_FAMILY = %s", qName, snowflake.QuoteTextLit(val))
	case "storageSizeGb":
		num, err := validatePositiveInt("STORAGE_SIZE_GB", val)
		if err != nil {
			return "", err
		}
		sql = fmt.Sprintf("ALTER POSTGRES INSTANCE %s SET STORAGE_SIZE_GB = %d", qName, num)
	case "authenticationAuthority":
		aa, err := snowflake.ValidateEnumValue("AUTHENTICATION_AUTHORITY", val, validAuthAuthorities...)
		if err != nil {
			return "", err
		}
		sql = fmt.Sprintf("ALTER POSTGRES INSTANCE %s SET AUTHENTICATION_AUTHORITY = %s", qName, aa)
	case "highAvailability":
		bv, err := snowflake.ValidateEnumValue("HIGH_AVAILABILITY", val, validBools...)
		if err != nil {
			return "", err
		}
		sql = fmt.Sprintf("ALTER POSTGRES INSTANCE %s SET HIGH_AVAILABILITY = %s", qName, bv)
	case "postgresVersion":
		pv, err := snowflake.ValidateEnumValue("POSTGRES_VERSION", val, validPgVersions...)
		if err != nil {
			return "", err
		}
		sql = fmt.Sprintf("ALTER POSTGRES INSTANCE %s SET POSTGRES_VERSION = %s", qName, pv)
	default:
		return "", fmt.Errorf("unsupported Postgres instance property %q", p.Property)
	}
	return appendApplyClause(sql, p.Property, p.ApplyMode, p.ApplyOnTime)
}

// BuildRenameSQL builds ALTER POSTGRES INSTANCE <name> RENAME TO <newName>.
func BuildRenameSQL(name, newName string, caseSensitive bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("postgres instance name is required")
	}
	nn := strings.TrimSpace(newName)
	if nn == "" {
		return "", fmt.Errorf("new Postgres instance name is required")
	}
	return fmt.Sprintf("ALTER POSTGRES INSTANCE %s RENAME TO %s",
		snowflake.QuoteIdent(n), snowflake.QuoteOrBare(nn, caseSensitive)), nil
}

// BuildSuspendSQL builds ALTER POSTGRES INSTANCE <name> SUSPEND.
func BuildSuspendSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("postgres instance name is required")
	}
	return fmt.Sprintf("ALTER POSTGRES INSTANCE %s SUSPEND", snowflake.QuoteIdent(n)), nil
}

// BuildResumeSQL builds ALTER POSTGRES INSTANCE <name> RESUME.
func BuildResumeSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("postgres instance name is required")
	}
	return fmt.Sprintf("ALTER POSTGRES INSTANCE %s RESUME", snowflake.QuoteIdent(n)), nil
}

// BuildResetAccessSQL builds ALTER POSTGRES INSTANCE <name> RESET ACCESS FOR '<role>'.
func BuildResetAccessSQL(name, role string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("postgres instance name is required")
	}
	r := strings.ToLower(strings.TrimSpace(role))
	matched := ""
	for _, allowed := range validResetRoles {
		if r == allowed {
			matched = allowed
			break
		}
	}
	if matched == "" {
		return "", fmt.Errorf("RESET ACCESS role must be 'snowflake_admin' or 'application'")
	}
	return fmt.Sprintf("ALTER POSTGRES INSTANCE %s RESET ACCESS FOR %s",
		snowflake.QuoteIdent(n), snowflake.QuoteTextLit(matched)), nil
}

// BuildDropSQL builds DROP POSTGRES INSTANCE <name>.
func BuildDropSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("postgres instance name is required")
	}
	return fmt.Sprintf("DROP POSTGRES INSTANCE %s", snowflake.QuoteIdent(n)), nil
}

// ── Parsers ──────────────────────────────────────────────────────────────────

// ParseShowResult parses SHOW POSTGRES INSTANCES rows.
func ParseShowResult(res *snowflake.QueryResult) []PostgresInstanceRow {
	if res == nil || len(res.Rows) == 0 {
		return []PostgresInstanceRow{}
	}
	c := snowflake.ColumnIndexes(res,
		"created_on", "name", "owner", "owner_role_type", "state",
		"compute_family", "storage_size_gb", "storage_size", "postgres_version",
		"high_availability", "is_ha", "host", "privatelink_service_identifier",
		"origin", "comment",
	)
	out := make([]PostgresInstanceRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, c["name"])
		if name == "" {
			continue
		}
		sz := snowflake.Cell(row, c["storage_size_gb"])
		if sz == "" {
			sz = snowflake.Cell(row, c["storage_size"])
		}
		var ha bool
		if i := c["high_availability"]; i >= 0 && i < len(row) {
			ha = snowflake.CellBool(row[i])
		} else if i := c["is_ha"]; i >= 0 && i < len(row) {
			ha = snowflake.CellBool(row[i])
		}
		out = append(out, PostgresInstanceRow{
			CreatedOn:                    snowflake.Cell(row, c["created_on"]),
			Name:                         name,
			Owner:                        snowflake.Cell(row, c["owner"]),
			OwnerRoleType:                snowflake.Cell(row, c["owner_role_type"]),
			State:                        snowflake.Cell(row, c["state"]),
			ComputeFamily:                snowflake.Cell(row, c["compute_family"]),
			StorageSizeGB:                sz,
			PostgresVersion:              snowflake.Cell(row, c["postgres_version"]),
			HighAvailability:             ha,
			Host:                         snowflake.Cell(row, c["host"]),
			PrivatelinkServiceIdentifier: snowflake.Cell(row, c["privatelink_service_identifier"]),
			Origin:                       snowflake.Cell(row, c["origin"]),
			Comment:                      snowflake.Cell(row, c["comment"]),
		})
	}
	return out
}

// ParseDescribeResult parses DESCRIBE POSTGRES INSTANCE property/value rows.
func ParseDescribeResult(res *snowflake.QueryResult) []snowflake.PropertyPair {
	pairs := snowflake.ResultPropertyValueRows(res)
	if len(pairs) == 0 {
		return []snowflake.PropertyPair{}
	}
	return pairs
}

// ── Live execution helpers ───────────────────────────────────────────────────

// List runs SHOW POSTGRES INSTANCES.
func List(ctx context.Context, client *snowflake.Client) ([]PostgresInstanceRow, error) {
	res, err := client.Execute(ctx, "SHOW POSTGRES INSTANCES")
	if err != nil {
		return nil, err
	}
	return ParseShowResult(res), nil
}

// Describe runs DESCRIBE POSTGRES INSTANCE <name>.
func Describe(ctx context.Context, client *snowflake.Client, name string) ([]snowflake.PropertyPair, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return nil, fmt.Errorf("postgres instance name is required")
	}
	res, err := client.Execute(ctx, "DESCRIBE POSTGRES INSTANCE "+snowflake.QuoteIdent(n))
	if err != nil {
		return nil, err
	}
	return ParseDescribeResult(res), nil
}

// FormatCommandOutput formats every column and row returned by a Postgres
// DDL command (such as CREATE POSTGRES INSTANCE, which returns status, host,
// access_roles, and default_database, or RESET ACCESS, which returns password)
// as labeled lines so single-use credentials are never truncated or dropped.
func FormatCommandOutput(res *snowflake.QueryResult) string {
	if res == nil || len(res.Rows) == 0 {
		return ""
	}
	var blocks []string
	for _, row := range res.Rows {
		var lines []string
		for i, col := range res.Columns {
			val := snowflake.Cell(row, i)
			if val == "" {
				continue
			}
			lines = append(lines, fmt.Sprintf("%s: %s", col, val))
		}
		if len(lines) == 0 {
			for i := range row {
				if val := snowflake.Cell(row, i); val != "" {
					lines = append(lines, val)
				}
			}
		}
		if len(lines) > 0 {
			blocks = append(blocks, strings.Join(lines, "\n"))
		}
	}
	return strings.Join(blocks, "\n\n")
}

// Create builds and executes CREATE POSTGRES INSTANCE and returns all columns
// of Snowflake's response (including host, access_roles, and default_database).
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) (string, error) {
	sql, err := BuildCreateSQL(p)
	if err != nil {
		return "", err
	}
	res, err := client.Execute(ctx, sql)
	if err != nil {
		return "", err
	}
	return FormatCommandOutput(res), nil
}

// AlterProperty applies a single SET/UNSET property change.
func AlterProperty(ctx context.Context, client *snowflake.Client, p AlterPropertyParams) error {
	sql, err := BuildAlterPropertySQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Rename renames a Postgres instance.
func Rename(ctx context.Context, client *snowflake.Client, name, newName string, caseSensitive bool) error {
	sql, err := BuildRenameSQL(name, newName, caseSensitive)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Suspend suspends a Postgres instance.
func Suspend(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildSuspendSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Resume resumes a Postgres instance.
func Resume(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildResumeSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// ResetAccess runs ALTER POSTGRES INSTANCE <name> RESET ACCESS FOR '<role>' and
// returns Snowflake's formatted response (carrying the newly generated password).
func ResetAccess(ctx context.Context, client *snowflake.Client, name, role string) (string, error) {
	sql, err := BuildResetAccessSQL(name, role)
	if err != nil {
		return "", err
	}
	res, err := client.Execute(ctx, sql)
	if err != nil {
		return "", err
	}
	return FormatCommandOutput(res), nil
}

// Drop drops a Postgres instance.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}
