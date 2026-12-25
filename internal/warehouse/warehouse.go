// SPDX-License-Identifier: GPL-3.0-or-later

package warehouse

import (
	"context"
	"fmt"
	"strings"

	"thaw/internal/snowflake"
)

// WarehouseMeteringRow holds one row from ACCOUNT_USAGE.WAREHOUSE_METERING_HISTORY.
type WarehouseMeteringRow struct {
	StartTime                string  `json:"startTime"`
	EndTime                  string  `json:"endTime"`
	WarehouseName            string  `json:"warehouseName"`
	CreditsUsed              float64 `json:"creditsUsed"`
	CreditsUsedCompute       float64 `json:"creditsUsedCompute"`
	CreditsUsedCloudServices float64 `json:"creditsUsedCloudServices"`
}

// CreateParams holds the form parameters for CREATE [INTERACTIVE] WAREHOUSE.
type CreateParams struct {
	Name                            string `json:"name"`
	OrReplace                       bool   `json:"orReplace"`
	IfNotExists                     bool   `json:"ifNotExists"`
	CaseSensitive                   bool   `json:"caseSensitive"`
	Interactive                     bool   `json:"interactive"`
	WarehouseType                   string `json:"warehouseType"`                   // "", STANDARD, SNOWPARK-OPTIMIZED
	WarehouseSize                   string `json:"warehouseSize"`                   // "", XSMALL..X6LARGE
	Generation                      string `json:"generation"`                      // "", "1", "2"
	MaxClusterCount                 int    `json:"maxClusterCount"`                 // 0 = omit
	MinClusterCount                 int    `json:"minClusterCount"`                 // 0 = omit
	ScalingPolicy                   string `json:"scalingPolicy"`                   // "", STANDARD, ECONOMY
	AutoSuspend                     string `json:"autoSuspend"`                     // "", "0"/"NULL" (disabled), or seconds
	AutoResume                      bool   `json:"autoResume"`                      // default true
	InitiallySuspended              bool   `json:"initiallySuspended"`              // default true
	ResourceMonitor                 string `json:"resourceMonitor"`                 // optional monitor name
	EnableQueryAcceleration         bool   `json:"enableQueryAcceleration"`         // optional
	QueryAccelerationMaxScaleFactor int    `json:"queryAccelerationMaxScaleFactor"` // 0 = omit
	MaxConcurrencyLevel             int    `json:"maxConcurrencyLevel"`             // 0 = omit
	StatementQueuedTimeout          int    `json:"statementQueuedTimeout"`          // 0 = omit
	StatementTimeout                int    `json:"statementTimeout"`                // 0 = omit
	Comment                         string `json:"comment"`
}

func normalizeWarehouseSize(raw string) (string, error) {
	up := strings.ToUpper(strings.TrimSpace(raw))
	aliases := map[string]string{
		"X-SMALL":  "XSMALL",
		"XSMALL":   "XSMALL",
		"SMALL":    "SMALL",
		"MEDIUM":   "MEDIUM",
		"LARGE":    "LARGE",
		"X-LARGE":  "XLARGE",
		"XLARGE":   "XLARGE",
		"2X-LARGE": "XXLARGE",
		"XXLARGE":  "XXLARGE",
		"3X-LARGE": "XXXLARGE",
		"XXXLARGE": "XXXLARGE",
		"4X-LARGE": "X4LARGE",
		"X4LARGE":  "X4LARGE",
		"5X-LARGE": "X5LARGE",
		"X5LARGE":  "X5LARGE",
		"6X-LARGE": "X6LARGE",
		"X6LARGE":  "X6LARGE",
	}
	if canon, ok := aliases[up]; ok {
		return canon, nil
	}
	return "", fmt.Errorf("invalid warehouse size %q", raw)
}

// BuildCreateWarehouseSQL builds a CREATE [INTERACTIVE] WAREHOUSE DDL statement.
func BuildCreateWarehouseSQL(p CreateParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("warehouse name is required")
	}
	if p.OrReplace && p.IfNotExists {
		return "", fmt.Errorf("OR REPLACE and IF NOT EXISTS are mutually exclusive")
	}

	var props []string

	var normalizedType string
	if !p.Interactive {
		if wt := strings.TrimSpace(p.WarehouseType); wt != "" {
			v, err := snowflake.ValidateEnumValue("WAREHOUSE_TYPE", wt, "STANDARD", "SNOWPARK-OPTIMIZED")
			if err != nil {
				return "", err
			}
			normalizedType = v
			if v == "SNOWPARK-OPTIMIZED" {
				props = append(props, "WAREHOUSE_TYPE = 'SNOWPARK-OPTIMIZED'")
			} else {
				props = append(props, "WAREHOUSE_TYPE = "+v)
			}
		}
	}

	if sz := strings.TrimSpace(p.WarehouseSize); sz != "" {
		v, err := normalizeWarehouseSize(sz)
		if err != nil {
			return "", err
		}
		props = append(props, "WAREHOUSE_SIZE = "+v)
	}

	if !p.Interactive {
		if gen := strings.TrimSpace(p.Generation); gen != "" {
			v, err := snowflake.ValidateEnumValue("GENERATION", gen, "1", "2")
			if err != nil {
				return "", err
			}
			if v == "2" && normalizedType == "SNOWPARK-OPTIMIZED" {
				return "", fmt.Errorf("GENERATION = '2' is not supported with WAREHOUSE_TYPE = 'SNOWPARK-OPTIMIZED'")
			}
			props = append(props, fmt.Sprintf("GENERATION = '%s'", v))
		}
	}

	if p.MaxClusterCount < 0 {
		return "", fmt.Errorf("MAX_CLUSTER_COUNT must be non-negative")
	}
	if p.MinClusterCount < 0 {
		return "", fmt.Errorf("MIN_CLUSTER_COUNT must be non-negative")
	}
	if p.MinClusterCount > 0 && p.MaxClusterCount > 0 && p.MinClusterCount > p.MaxClusterCount {
		return "", fmt.Errorf("MIN_CLUSTER_COUNT (%d) cannot exceed MAX_CLUSTER_COUNT (%d)", p.MinClusterCount, p.MaxClusterCount)
	}
	if p.MaxClusterCount > 0 {
		props = append(props, fmt.Sprintf("MAX_CLUSTER_COUNT = %d", p.MaxClusterCount))
	}
	if p.MinClusterCount > 0 {
		props = append(props, fmt.Sprintf("MIN_CLUSTER_COUNT = %d", p.MinClusterCount))
	}
	if !p.Interactive && strings.TrimSpace(p.ScalingPolicy) != "" {
		v, err := snowflake.ValidateEnumValue("SCALING_POLICY", p.ScalingPolicy, "STANDARD", "ECONOMY")
		if err != nil {
			return "", err
		}
		props = append(props, "SCALING_POLICY = "+v)
	}

	if as := strings.TrimSpace(p.AutoSuspend); as != "" {
		if strings.EqualFold(as, "NULL") || as == "0" {
			props = append(props, "AUTO_SUSPEND = NULL")
		} else {
			v, err := snowflake.ValidateNonNegativeInt("AUTO_SUSPEND", as)
			if err != nil {
				return "", err
			}
			props = append(props, "AUTO_SUSPEND = "+v)
		}
	}

	if p.AutoResume {
		props = append(props, "AUTO_RESUME = TRUE")
	} else {
		props = append(props, "AUTO_RESUME = FALSE")
	}

	if p.InitiallySuspended {
		props = append(props, "INITIALLY_SUSPENDED = TRUE")
	} else {
		props = append(props, "INITIALLY_SUSPENDED = FALSE")
	}

	if rm := strings.TrimSpace(p.ResourceMonitor); rm != "" {
		props = append(props, "RESOURCE_MONITOR = "+snowflake.QuoteIdent(rm))
	}

	if !p.Interactive {
		if p.EnableQueryAcceleration {
			props = append(props, "ENABLE_QUERY_ACCELERATION = TRUE")
			if p.QueryAccelerationMaxScaleFactor < 0 {
				return "", fmt.Errorf("QUERY_ACCELERATION_MAX_SCALE_FACTOR must be non-negative")
			}
			if p.QueryAccelerationMaxScaleFactor > 0 {
				props = append(props, fmt.Sprintf("QUERY_ACCELERATION_MAX_SCALE_FACTOR = %d", p.QueryAccelerationMaxScaleFactor))
			}
		}
	}

	if p.MaxConcurrencyLevel < 0 || p.StatementQueuedTimeout < 0 || p.StatementTimeout < 0 {
		return "", fmt.Errorf("warehouse concurrency and timeout parameters must be non-negative")
	}
	if p.MaxConcurrencyLevel > 0 {
		props = append(props, fmt.Sprintf("MAX_CONCURRENCY_LEVEL = %d", p.MaxConcurrencyLevel))
	}
	if p.StatementQueuedTimeout > 0 {
		props = append(props, fmt.Sprintf("STATEMENT_QUEUED_TIMEOUT_IN_SECONDS = %d", p.StatementQueuedTimeout))
	}
	if p.StatementTimeout > 0 {
		props = append(props, fmt.Sprintf("STATEMENT_TIMEOUT_IN_SECONDS = %d", p.StatementTimeout))
	}

	if c := strings.TrimSpace(p.Comment); c != "" {
		props = append(props, "COMMENT = "+snowflake.QuoteTextLit(c))
	}

	var b strings.Builder
	b.WriteString("CREATE ")
	if p.OrReplace {
		b.WriteString("OR REPLACE ")
	}
	if p.Interactive {
		b.WriteString("INTERACTIVE ")
	}
	b.WriteString("WAREHOUSE ")
	if p.IfNotExists {
		b.WriteString("IF NOT EXISTS ")
	}
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))
	if len(props) > 0 {
		b.WriteString("\n  WITH\n  ")
		b.WriteString(strings.Join(props, "\n  "))
	}
	return b.String(), nil
}

// BuildDropWarehouseSQL builds DROP WAREHOUSE <name>.
func BuildDropWarehouseSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("warehouse name is required")
	}
	return fmt.Sprintf("DROP WAREHOUSE %s", snowflake.QuoteIdent(n)), nil
}

// Create builds and executes CREATE [INTERACTIVE] WAREHOUSE.
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) error {
	sql, err := BuildCreateWarehouseSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Drop runs DROP WAREHOUSE <name>.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropWarehouseSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// BuildAlterWarehousePropertySQL builds an ALTER WAREHOUSE ... SET statement for
// a single property. property must be one of: size, warehouseType, autoSuspend,
// autoResume, comment, maxClusterCount, minClusterCount, scalingPolicy,
// resourceMonitor, enableQueryAcceleration, queryAccelerationMaxScaleFactor,
// maxConcurrencyLevel, statementQueuedTimeout, statementTimeout. Enum and integer
// values are validated before being interpolated into the SQL string.
func BuildAlterWarehousePropertySQL(name, property, value string) (string, error) {
	wh := snowflake.QuoteIdent(name)

	// Shared validators for enum/integer values that are interpolated unquoted
	// into SQL (also used by the internal/users property builder).
	what := fmt.Sprintf("warehouse property %q", property)
	checkEnum := func(v string, allowed ...string) (string, error) {
		return snowflake.ValidateEnumValue(what, v, allowed...)
	}
	validateInt := func(v string) (string, error) {
		return snowflake.ValidateNonNegativeInt(what, v)
	}

	switch property {
	case "size":
		v, err := checkEnum(value,
			"X-SMALL", "SMALL", "MEDIUM", "LARGE", "X-LARGE",
			"2X-LARGE", "3X-LARGE", "4X-LARGE", "5X-LARGE", "6X-LARGE")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET WAREHOUSE_SIZE = %s`, wh, v), nil
	case "warehouseType":
		v, err := checkEnum(value, "STANDARD", "SNOWPARK-OPTIMIZED")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET WAREHOUSE_TYPE = %s`, wh, v), nil
	case "autoSuspend":
		if value == "0" || value == "" {
			return fmt.Sprintf(`ALTER WAREHOUSE %s SET AUTO_SUSPEND = NULL`, wh), nil
		}
		v, err := validateInt(value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET AUTO_SUSPEND = %s`, wh, v), nil
	case "autoResume":
		v, err := checkEnum(value, "TRUE", "FALSE")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET AUTO_RESUME = %s`, wh, v), nil
	case "comment":
		// QuoteTextLit: comments are free text — a trailing backslash must not
		// escape the closing quote.
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET COMMENT = %s`, wh, snowflake.QuoteTextLit(value)), nil
	case "maxClusterCount":
		v, err := validateInt(value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET MAX_CLUSTER_COUNT = %s`, wh, v), nil
	case "minClusterCount":
		v, err := validateInt(value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET MIN_CLUSTER_COUNT = %s`, wh, v), nil
	case "scalingPolicy":
		v, err := checkEnum(value, "STANDARD", "ECONOMY")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET SCALING_POLICY = %s`, wh, v), nil
	case "resourceMonitor":
		if strings.TrimSpace(value) == "" {
			return fmt.Sprintf(`ALTER WAREHOUSE %s SET RESOURCE_MONITOR = NULL`, wh), nil
		}
		return fmt.Sprintf("ALTER WAREHOUSE %s SET RESOURCE_MONITOR = %s", wh, snowflake.QuoteIdent(value)), nil
	case "enableQueryAcceleration":
		v, err := checkEnum(value, "TRUE", "FALSE")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET ENABLE_QUERY_ACCELERATION = %s`, wh, v), nil
	case "queryAccelerationMaxScaleFactor":
		v, err := validateInt(value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET QUERY_ACCELERATION_MAX_SCALE_FACTOR = %s`, wh, v), nil
	case "maxConcurrencyLevel":
		v, err := validateInt(value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET MAX_CONCURRENCY_LEVEL = %s`, wh, v), nil
	case "statementQueuedTimeout":
		v, err := validateInt(value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET STATEMENT_QUEUED_TIMEOUT_IN_SECONDS = %s`, wh, v), nil
	case "statementTimeout":
		v, err := validateInt(value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`ALTER WAREHOUSE %s SET STATEMENT_TIMEOUT_IN_SECONDS = %s`, wh, v), nil
	default:
		return "", fmt.Errorf("unknown warehouse property: %s", property)
	}
}

// AlterProperty applies a single SET property to a warehouse.
func AlterProperty(ctx context.Context, client *snowflake.Client, name, property, value string) error {
	query, err := BuildAlterWarehousePropertySQL(name, property, value)
	if err != nil {
		return err
	}
	_, err = client.Execute(ctx, query)
	return err
}

// Suspend suspends the named warehouse.
func Suspend(ctx context.Context, client *snowflake.Client, name string) error {
	_, err := client.Execute(ctx, fmt.Sprintf("ALTER WAREHOUSE %s SUSPEND", snowflake.QuoteIdent(name)))
	return err
}

// Resume resumes the named warehouse if it is suspended.
func Resume(ctx context.Context, client *snowflake.Client, name string) error {
	_, err := client.Execute(ctx, fmt.Sprintf("ALTER WAREHOUSE %s RESUME IF SUSPENDED", snowflake.QuoteIdent(name)))
	return err
}

// AbortAllQueries issues ABORT ALL QUERIES on the named warehouse.
func AbortAllQueries(ctx context.Context, client *snowflake.Client, name string) error {
	_, err := client.Execute(ctx, fmt.Sprintf("ALTER WAREHOUSE %s ABORT ALL QUERIES", snowflake.QuoteIdent(name)))
	return err
}

// Rename renames a warehouse.
func Rename(ctx context.Context, client *snowflake.Client, name, newName string) error {
	_, err := client.Execute(ctx, fmt.Sprintf("ALTER WAREHOUSE %s RENAME TO %s", snowflake.QuoteIdent(name), snowflake.QuoteIdent(newName)))
	return err
}

// GetParameters returns per-warehouse parameter overrides (MAX_CONCURRENCY_LEVEL,
// STATEMENT_QUEUED_TIMEOUT_IN_SECONDS, STATEMENT_TIMEOUT_IN_SECONDS) sourced from
// SHOW PARAMETERS IN WAREHOUSE.
func GetParameters(ctx context.Context, client *snowflake.Client, name string) ([]snowflake.PropertyPair, error) {
	qr, err := client.Execute(ctx, fmt.Sprintf("SHOW PARAMETERS IN WAREHOUSE %s", snowflake.QuoteIdent(name)))
	if err != nil {
		return nil, err
	}
	want := map[string]bool{
		"MAX_CONCURRENCY_LEVEL":               true,
		"STATEMENT_QUEUED_TIMEOUT_IN_SECONDS": true,
		"STATEMENT_TIMEOUT_IN_SECONDS":        true,
	}
	keyIdx := snowflake.ColIdx(qr.Columns, "key")
	valIdx := snowflake.ColIdx(qr.Columns, "value")
	var result []snowflake.PropertyPair
	for _, row := range qr.Rows {
		if keyIdx < 0 || keyIdx >= len(row) {
			continue
		}
		key := snowflake.CellString(row[keyIdx])
		val := ""
		if valIdx >= 0 && valIdx < len(row) {
			val = snowflake.CellString(row[valIdx])
		}
		if want[strings.ToUpper(key)] {
			result = append(result, snowflake.PropertyPair{Key: key, Value: val})
		}
	}
	return result, nil
}

// BuildMeteringHistoryQuery builds the WAREHOUSE_METERING_HISTORY query with
// optional warehouse-name and date-range filters. Dates must be RFC3339 strings.
func BuildMeteringHistoryQuery(warehouse, startDate, endDate string) string {
	var conds []string
	if warehouse != "" {
		conds = append(conds, fmt.Sprintf("WAREHOUSE_NAME = %s", snowflake.QuoteStringLit(warehouse)))
	}
	if startDate != "" {
		conds = append(conds, fmt.Sprintf("START_TIME >= '%s'::TIMESTAMP_LTZ", startDate))
	}
	if endDate != "" {
		conds = append(conds, fmt.Sprintf("START_TIME < '%s'::TIMESTAMP_LTZ", endDate))
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	return fmt.Sprintf(`
SELECT START_TIME, END_TIME, WAREHOUSE_NAME,
       CREDITS_USED, CREDITS_USED_COMPUTE, CREDITS_USED_CLOUD_SERVICES
FROM SNOWFLAKE.ACCOUNT_USAGE.WAREHOUSE_METERING_HISTORY
%s
ORDER BY START_TIME ASC`, where)
}

// ParseMeteringHistory projects a metering-history query result into WarehouseMeteringRow
// values.
func ParseMeteringHistory(res *snowflake.QueryResult) []WarehouseMeteringRow {
	if res == nil {
		return []WarehouseMeteringRow{}
	}
	startIdx := snowflake.ColIdx(res.Columns, "start_time")
	endIdx := snowflake.ColIdx(res.Columns, "end_time")
	nameIdx := snowflake.ColIdx(res.Columns, "warehouse_name")
	usedIdx := snowflake.ColIdx(res.Columns, "credits_used")
	compIdx := snowflake.ColIdx(res.Columns, "credits_used_compute")
	cloudIdx := snowflake.ColIdx(res.Columns, "credits_used_cloud_services")

	cell := func(row []interface{}, idx int) interface{} {
		if idx < 0 || idx >= len(row) {
			return nil
		}
		return row[idx]
	}

	rows := make([]WarehouseMeteringRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		rows = append(rows, WarehouseMeteringRow{
			StartTime:                snowflake.CellString(cell(row, startIdx)),
			EndTime:                  snowflake.CellString(cell(row, endIdx)),
			WarehouseName:            snowflake.CellString(cell(row, nameIdx)),
			CreditsUsed:              snowflake.CellFloat(cell(row, usedIdx)),
			CreditsUsedCompute:       snowflake.CellFloat(cell(row, compIdx)),
			CreditsUsedCloudServices: snowflake.CellFloat(cell(row, cloudIdx)),
		})
	}
	return rows
}

// GetMeteringHistory returns hourly credit usage records from
// SNOWFLAKE.ACCOUNT_USAGE.WAREHOUSE_METERING_HISTORY, ordered by START_TIME
// ascending. warehouse, startDate, and endDate are optional filters.
func GetMeteringHistory(ctx context.Context, client *snowflake.Client, warehouse, startDate, endDate string) ([]WarehouseMeteringRow, error) {
	res, err := client.QuerySingle(ctx, BuildMeteringHistoryQuery(warehouse, startDate, endDate))
	if err != nil {
		return nil, err
	}
	return ParseMeteringHistory(res), nil
}
