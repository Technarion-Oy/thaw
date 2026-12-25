// SPDX-License-Identifier: GPL-3.0-or-later

package nativeapp

import (
	"context"
	"fmt"
	"strings"

	"thaw/internal/snowflake"
)

// ApplicationRow holds one row from SHOW APPLICATIONS.
type ApplicationRow struct {
	CreatedOn          string `json:"createdOn"`
	Name               string `json:"name"`
	IsDefault          bool   `json:"isDefault"`
	IsCurrent          bool   `json:"isCurrent"`
	SourceType         string `json:"sourceType"`
	Source             string `json:"source"`
	Owner              string `json:"owner"`
	Comment            string `json:"comment"`
	Version            string `json:"version"`
	Label              string `json:"label"`
	Patch              string `json:"patch"`
	Options            string `json:"options"`
	RetentionTime      string `json:"retentionTime"`
	UpgradeState       string `json:"upgradeState"`
	DisablementReasons string `json:"disablementReasons"`
	LastUpgradedOn     string `json:"lastUpgradedOn"`
	Type               string `json:"type"`
}

// ApplicationPackageRow holds one row from SHOW APPLICATION PACKAGES.
type ApplicationPackageRow struct {
	CreatedOn        string `json:"createdOn"`
	Name             string `json:"name"`
	IsDefault        bool   `json:"isDefault"`
	IsCurrent        bool   `json:"isCurrent"`
	Distribution     string `json:"distribution"`
	Owner            string `json:"owner"`
	Comment          string `json:"comment"`
	Options          string `json:"options"`
	RetentionTime    string `json:"retentionTime"`
	DroppedOn        string `json:"droppedOn"`
	ApplicationClass string `json:"applicationClass"`
	Type             string `json:"type"`
}

// CreateApplicationParams holds parameters for CREATE APPLICATION.
type CreateApplicationParams struct {
	Name                           string `json:"name"`
	OrReplace                      bool   `json:"orReplace"`
	CaseSensitive                  bool   `json:"caseSensitive"`
	SourceType                     string `json:"sourceType"` // "APPLICATION_PACKAGE" | "LISTING"
	SourceName                     string `json:"sourceName"`
	UsingMode                      string `json:"usingMode"` // "" | "RELEASE_CHANNEL" | "VERSION" | "STAGE_PATH"
	ReleaseChannel                 string `json:"releaseChannel"`
	Version                        string `json:"version"`
	Patch                          string `json:"patch"`
	StagePath                      string `json:"stagePath"`
	DebugMode                      string `json:"debugMode"` // "" | "TRUE" | "FALSE"
	BackgroundInstall              string `json:"backgroundInstall"`
	AuthorizeTelemetryEventSharing string `json:"authorizeTelemetryEventSharing"`
	FeaturePolicy                  string `json:"featurePolicy"`
	Comment                        string `json:"comment"`
}

// UpgradeApplicationParams holds parameters for ALTER APPLICATION … UPGRADE.
type UpgradeApplicationParams struct {
	Name      string `json:"name"`
	Mode      string `json:"mode"` // "" (default) | "VERSION" | "STAGE_PATH"
	Version   string `json:"version"`
	Patch     string `json:"patch"`
	StagePath string `json:"stagePath"`
}

// CreatePackageParams holds parameters for CREATE APPLICATION PACKAGE.
type CreatePackageParams struct {
	Name                      string `json:"name"`
	IfNotExists               bool   `json:"ifNotExists"`
	CaseSensitive             bool   `json:"caseSensitive"`
	Distribution              string `json:"distribution"` // "" | "INTERNAL" | "EXTERNAL"
	DataRetentionTimeInDays   string `json:"dataRetentionTimeInDays"`
	MaxDataExtensionTimeDays  string `json:"maxDataExtensionTimeDays"`
	DefaultDDLCollation       string `json:"defaultDdlCollation"`
	MultipleInstances         string `json:"multipleInstances"`
	EnableReleaseChannels     string `json:"enableReleaseChannels"`
	ListingAutoRefresh        string `json:"listingAutoRefresh"`
	Comment                   string `json:"comment"`
}

var (
	validSourceTypes     = []string{"APPLICATION_PACKAGE", "LISTING"}
	validReleaseChannels = []string{"QA", "ALPHA", "DEFAULT"}
	validDistributions   = []string{"INTERNAL", "EXTERNAL"}
	validBools           = []string{"TRUE", "FALSE"}
)

// ── Application SQL builders ─────────────────────────────────────────────────

// BuildCreateApplicationSQL builds CREATE [OR REPLACE] APPLICATION <name> FROM ...
func BuildCreateApplicationSQL(p CreateApplicationParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("application name is required")
	}
	sourceType, err := snowflake.ValidateEnumValue("source type", p.SourceType, validSourceTypes...)
	if err != nil {
		return "", err
	}
	sourceName := strings.TrimSpace(p.SourceName)
	if sourceName == "" {
		return "", fmt.Errorf("source name is required")
	}

	var b strings.Builder
	b.WriteString("CREATE ")
	if p.OrReplace {
		b.WriteString("OR REPLACE ")
	}
	b.WriteString("APPLICATION ")
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))

	srcRef, err := snowflake.RenderQualifiedName("source name", sourceName, 3)
	if err != nil {
		return "", err
	}
	switch sourceType {
	case "APPLICATION_PACKAGE":
		b.WriteString("\n  FROM APPLICATION PACKAGE ")
		b.WriteString(srcRef)
	case "LISTING":
		b.WriteString("\n  FROM LISTING ")
		b.WriteString(srcRef)
	}

	usingMode := strings.ToUpper(strings.TrimSpace(p.UsingMode))
	switch usingMode {
	case "":
		// default release directive
	case "RELEASE_CHANNEL":
		ch, err := snowflake.ValidateEnumValue("release channel", p.ReleaseChannel, validReleaseChannels...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  USING RELEASE CHANNEL ")
		b.WriteString(ch)
	case "VERSION":
		if sourceType != "APPLICATION_PACKAGE" {
			return "", fmt.Errorf("USING VERSION is only supported when creating from an APPLICATION PACKAGE")
		}
		ver := strings.TrimSpace(p.Version)
		if ver == "" {
			return "", fmt.Errorf("version identifier is required")
		}
		verRef, err := snowflake.RenderQualifiedName("version", ver, 1)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  USING VERSION ")
		b.WriteString(verRef)
		if patch := strings.TrimSpace(p.Patch); patch != "" {
			n, err := snowflake.ValidateNonNegativeInt("patch", patch)
			if err != nil {
				return "", err
			}
			b.WriteString(" PATCH " + n)
		}
	case "STAGE_PATH":
		if sourceType != "APPLICATION_PACKAGE" {
			return "", fmt.Errorf("USING <stage_path> is only supported when creating from an APPLICATION PACKAGE")
		}
		sp := strings.TrimSpace(p.StagePath)
		if sp == "" {
			return "", fmt.Errorf("stage path is required")
		}
		b.WriteString("\n  USING ")
		b.WriteString(snowflake.QuoteTextLit(sp))
	default:
		return "", fmt.Errorf("unsupported USING mode %q", p.UsingMode)
	}

	if v := strings.TrimSpace(p.DebugMode); v != "" {
		if sourceType != "APPLICATION_PACKAGE" || (usingMode != "VERSION" && usingMode != "STAGE_PATH") {
			return "", fmt.Errorf("DEBUG_MODE is only supported when creating from an APPLICATION PACKAGE using VERSION or a stage path")
		}
		bv, err := snowflake.ValidateEnumValue("DEBUG_MODE", v, validBools...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  DEBUG_MODE = ")
		b.WriteString(bv)
	}
	if v := strings.TrimSpace(p.BackgroundInstall); v != "" {
		if sourceType != "LISTING" {
			return "", fmt.Errorf("BACKGROUND_INSTALL is only supported when creating from a LISTING")
		}
		bv, err := snowflake.ValidateEnumValue("BACKGROUND_INSTALL", v, validBools...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  BACKGROUND_INSTALL = ")
		b.WriteString(bv)
	}
	if v := strings.TrimSpace(p.AuthorizeTelemetryEventSharing); v != "" {
		bv, err := snowflake.ValidateEnumValue("AUTHORIZE_TELEMETRY_EVENT_SHARING", v, validBools...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  AUTHORIZE_TELEMETRY_EVENT_SHARING = ")
		b.WriteString(bv)
	}
	if comment := strings.TrimSpace(p.Comment); comment != "" {
		b.WriteString(snowflake.CommentClause(comment))
	}
	if fp := strings.TrimSpace(p.FeaturePolicy); fp != "" {
		fpRef, err := snowflake.RenderQualifiedName("feature policy", fp, 3)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  WITH FEATURE POLICY = ")
		b.WriteString(fpRef)
	}

	return b.String(), nil
}

// BuildAlterApplicationPropertySQL builds ALTER APPLICATION <name> SET/UNSET for
// allow-listed scalar properties: comment, debugMode, shareEventsWithProvider,
// authorizeTelemetryEventSharing.
func BuildAlterApplicationPropertySQL(name, property, value string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("application name is required")
	}
	qName := snowflake.QuoteIdent(n)
	val := strings.TrimSpace(value)

	switch property {
	case "comment":
		if val == "" {
			return fmt.Sprintf("ALTER APPLICATION %s UNSET COMMENT", qName), nil
		}
		return fmt.Sprintf("ALTER APPLICATION %s SET COMMENT = %s", qName, snowflake.QuoteTextLit(value)), nil
	case "debugMode":
		if val == "" {
			return fmt.Sprintf("ALTER APPLICATION %s UNSET DEBUG_MODE", qName), nil
		}
		bv, err := snowflake.ValidateEnumValue("DEBUG_MODE", val, validBools...)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ALTER APPLICATION %s SET DEBUG_MODE = %s", qName, bv), nil
	case "shareEventsWithProvider":
		if val == "" {
			return fmt.Sprintf("ALTER APPLICATION %s UNSET SHARE_EVENTS_WITH_PROVIDER", qName), nil
		}
		bv, err := snowflake.ValidateEnumValue("SHARE_EVENTS_WITH_PROVIDER", val, validBools...)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ALTER APPLICATION %s SET SHARE_EVENTS_WITH_PROVIDER = %s", qName, bv), nil
	case "authorizeTelemetryEventSharing":
		bv, err := snowflake.ValidateEnumValue("AUTHORIZE_TELEMETRY_EVENT_SHARING", val, validBools...)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ALTER APPLICATION %s SET AUTHORIZE_TELEMETRY_EVENT_SHARING = %s", qName, bv), nil
	default:
		return "", fmt.Errorf("unsupported application property %q", property)
	}
}

// BuildRenameApplicationSQL builds ALTER APPLICATION <name> RENAME TO <newName>.
func BuildRenameApplicationSQL(name, newName string, caseSensitive bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("application name is required")
	}
	nn := strings.TrimSpace(newName)
	if nn == "" {
		return "", fmt.Errorf("new application name is required")
	}
	return fmt.Sprintf("ALTER APPLICATION %s RENAME TO %s",
		snowflake.QuoteIdent(n), snowflake.QuoteOrBare(nn, caseSensitive)), nil
}

// BuildUpgradeApplicationSQL builds ALTER APPLICATION <name> UPGRADE [USING ...].
func BuildUpgradeApplicationSQL(p UpgradeApplicationParams) (string, error) {
	n := strings.TrimSpace(p.Name)
	if n == "" {
		return "", fmt.Errorf("application name is required")
	}
	qName := snowflake.QuoteIdent(n)
	switch strings.ToUpper(strings.TrimSpace(p.Mode)) {
	case "", "DEFAULT":
		return fmt.Sprintf("ALTER APPLICATION %s UPGRADE", qName), nil
	case "VERSION":
		ver := strings.TrimSpace(p.Version)
		if ver == "" {
			return "", fmt.Errorf("version identifier is required")
		}
		verRef, err := snowflake.RenderQualifiedName("version", ver, 1)
		if err != nil {
			return "", err
		}
		sql := fmt.Sprintf("ALTER APPLICATION %s UPGRADE USING VERSION %s", qName, verRef)
		if patch := strings.TrimSpace(p.Patch); patch != "" {
			num, err := snowflake.ValidateNonNegativeInt("patch", patch)
			if err != nil {
				return "", err
			}
			sql += " PATCH " + num
		}
		return sql, nil
	case "STAGE_PATH":
		sp := strings.TrimSpace(p.StagePath)
		if sp == "" {
			return "", fmt.Errorf("stage path is required")
		}
		return fmt.Sprintf("ALTER APPLICATION %s UPGRADE USING %s", qName, snowflake.QuoteTextLit(sp)), nil
	default:
		return "", fmt.Errorf("unsupported upgrade mode %q", p.Mode)
	}
}

// BuildSetApplicationPolicySQL builds ALTER APPLICATION <name> SET {FEATURE|MAINTENANCE} POLICY <policy> [FORCE].
func BuildSetApplicationPolicySQL(name, kind, policyName string, force bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("application name is required")
	}
	kw, err := snowflake.ValidateEnumValue("policy kind", kind, "FEATURE", "MAINTENANCE")
	if err != nil {
		return "", err
	}
	pol, err := snowflake.RenderQualifiedName("policy name", policyName, 3)
	if err != nil {
		return "", err
	}
	sql := fmt.Sprintf("ALTER APPLICATION %s SET %s POLICY %s", snowflake.QuoteIdent(n), kw, pol)
	if force {
		sql += " FORCE"
	}
	return sql, nil
}

// BuildUnsetApplicationPolicySQL builds ALTER APPLICATION <name> UNSET {FEATURE|MAINTENANCE} POLICY.
func BuildUnsetApplicationPolicySQL(name, kind string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("application name is required")
	}
	kw, err := snowflake.ValidateEnumValue("policy kind", kind, "FEATURE", "MAINTENANCE")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ALTER APPLICATION %s UNSET %s POLICY", snowflake.QuoteIdent(n), kw), nil
}

// BuildDropApplicationSQL builds DROP APPLICATION <name> [CASCADE].
func BuildDropApplicationSQL(name string, cascade bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("application name is required")
	}
	sql := fmt.Sprintf("DROP APPLICATION %s", snowflake.QuoteIdent(n))
	if cascade {
		sql += " CASCADE"
	}
	return sql, nil
}

// ── Application Package SQL builders ─────────────────────────────────────────

// BuildCreatePackageSQL builds CREATE APPLICATION PACKAGE [IF NOT EXISTS] <name> ...
func BuildCreatePackageSQL(p CreatePackageParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("application package name is required")
	}
	var b strings.Builder
	b.WriteString("CREATE APPLICATION PACKAGE ")
	if p.IfNotExists {
		b.WriteString("IF NOT EXISTS ")
	}
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))

	if v := strings.TrimSpace(p.DataRetentionTimeInDays); v != "" {
		n, err := snowflake.ValidateNonNegativeInt("DATA_RETENTION_TIME_IN_DAYS", v)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  DATA_RETENTION_TIME_IN_DAYS = " + n)
	}
	if v := strings.TrimSpace(p.MaxDataExtensionTimeDays); v != "" {
		n, err := snowflake.ValidateNonNegativeInt("MAX_DATA_EXTENSION_TIME_IN_DAYS", v)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  MAX_DATA_EXTENSION_TIME_IN_DAYS = " + n)
	}
	if v := strings.TrimSpace(p.DefaultDDLCollation); v != "" {
		b.WriteString("\n  DEFAULT_DDL_COLLATION = ")
		b.WriteString(snowflake.QuoteTextLit(v))
	}
	if v := strings.TrimSpace(p.Distribution); v != "" {
		d, err := snowflake.ValidateEnumValue("DISTRIBUTION", v, validDistributions...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  DISTRIBUTION = ")
		b.WriteString(d)
	}
	if v := strings.TrimSpace(p.MultipleInstances); v != "" {
		bv, err := snowflake.ValidateEnumValue("MULTIPLE_INSTANCES", v, "TRUE")
		if err != nil {
			return "", fmt.Errorf("MULTIPLE_INSTANCES can only be set to TRUE (cannot be disabled once enabled)")
		}
		b.WriteString("\n  MULTIPLE_INSTANCES = ")
		b.WriteString(bv)
	}
	if v := strings.TrimSpace(p.EnableReleaseChannels); v != "" {
		bv, err := snowflake.ValidateEnumValue("ENABLE_RELEASE_CHANNELS", v, "TRUE")
		if err != nil {
			return "", fmt.Errorf("ENABLE_RELEASE_CHANNELS can only be set to TRUE (cannot be disabled once enabled)")
		}
		b.WriteString("\n  ENABLE_RELEASE_CHANNELS = ")
		b.WriteString(bv)
	}
	if v := strings.TrimSpace(p.ListingAutoRefresh); v != "" {
		bv, err := snowflake.ValidateEnumValue("LISTING_AUTO_REFRESH", v, validBools...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  LISTING_AUTO_REFRESH = ")
		b.WriteString(bv)
	}
	if comment := strings.TrimSpace(p.Comment); comment != "" {
		b.WriteString(snowflake.CommentClause(comment))
	}
	return b.String(), nil
}

// BuildAlterPackagePropertySQL builds ALTER APPLICATION PACKAGE <name> SET/UNSET
// for allow-listed properties.
func BuildAlterPackagePropertySQL(name, property, value string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("application package name is required")
	}
	qName := snowflake.QuoteIdent(n)
	val := strings.TrimSpace(value)

	switch property {
	case "comment":
		if val == "" {
			return fmt.Sprintf("ALTER APPLICATION PACKAGE %s UNSET COMMENT", qName), nil
		}
		return fmt.Sprintf("ALTER APPLICATION PACKAGE %s SET COMMENT = %s", qName, snowflake.QuoteTextLit(value)), nil
	case "distribution":
		if val == "" {
			return fmt.Sprintf("ALTER APPLICATION PACKAGE %s UNSET DISTRIBUTION", qName), nil
		}
		d, err := snowflake.ValidateEnumValue("DISTRIBUTION", val, validDistributions...)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ALTER APPLICATION PACKAGE %s SET DISTRIBUTION = %s", qName, d), nil
	case "dataRetentionTimeInDays":
		if val == "" {
			return fmt.Sprintf("ALTER APPLICATION PACKAGE %s UNSET DATA_RETENTION_TIME_IN_DAYS", qName), nil
		}
		num, err := snowflake.ValidateNonNegativeInt("DATA_RETENTION_TIME_IN_DAYS", val)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ALTER APPLICATION PACKAGE %s SET DATA_RETENTION_TIME_IN_DAYS = %s", qName, num), nil
	case "maxDataExtensionTimeDays":
		if val == "" {
			return fmt.Sprintf("ALTER APPLICATION PACKAGE %s UNSET MAX_DATA_EXTENSION_TIME_IN_DAYS", qName), nil
		}
		num, err := snowflake.ValidateNonNegativeInt("MAX_DATA_EXTENSION_TIME_IN_DAYS", val)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ALTER APPLICATION PACKAGE %s SET MAX_DATA_EXTENSION_TIME_IN_DAYS = %s", qName, num), nil
	case "defaultDdlCollation":
		if val == "" {
			return fmt.Sprintf("ALTER APPLICATION PACKAGE %s UNSET DEFAULT_DDL_COLLATION", qName), nil
		}
		return fmt.Sprintf("ALTER APPLICATION PACKAGE %s SET DEFAULT_DDL_COLLATION = %s", qName, snowflake.QuoteTextLit(val)), nil
	case "multipleInstances":
		bv, err := snowflake.ValidateEnumValue("MULTIPLE_INSTANCES", val, "TRUE")
		if err != nil {
			return "", fmt.Errorf("MULTIPLE_INSTANCES can only be set to TRUE (cannot be disabled once enabled)")
		}
		return fmt.Sprintf("ALTER APPLICATION PACKAGE %s SET MULTIPLE_INSTANCES = %s", qName, bv), nil
	case "enableReleaseChannels":
		bv, err := snowflake.ValidateEnumValue("ENABLE_RELEASE_CHANNELS", val, "TRUE")
		if err != nil {
			return "", fmt.Errorf("ENABLE_RELEASE_CHANNELS can only be set to TRUE (cannot be disabled once enabled)")
		}
		return fmt.Sprintf("ALTER APPLICATION PACKAGE %s SET ENABLE_RELEASE_CHANNELS = %s", qName, bv), nil
	case "listingAutoRefresh":
		bv, err := snowflake.ValidateEnumValue("LISTING_AUTO_REFRESH", val, validBools...)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ALTER APPLICATION PACKAGE %s SET LISTING_AUTO_REFRESH = %s", qName, bv), nil
	case "automaticApplicationMaintenance":
		bv, err := snowflake.ValidateEnumValue("AUTOMATIC_APPLICATION_MAINTENANCE", val, validBools...)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ALTER APPLICATION PACKAGE %s SET AUTOMATIC_APPLICATION_MAINTENANCE = %s", qName, bv), nil
	default:
		return "", fmt.Errorf("unsupported application package property %q", property)
	}
}

// BuildDropPackageSQL builds DROP APPLICATION PACKAGE <name>.
func BuildDropPackageSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("application package name is required")
	}
	return fmt.Sprintf("DROP APPLICATION PACKAGE %s", snowflake.QuoteIdent(n)), nil
}

// ── Parsers ──────────────────────────────────────────────────────────────────

// ParseShowApplicationsResult parses SHOW APPLICATIONS rows.
func ParseShowApplicationsResult(res *snowflake.QueryResult) []ApplicationRow {
	if res == nil || len(res.Rows) == 0 {
		return []ApplicationRow{}
	}
	c := snowflake.ColumnIndexes(res,
		"created_on", "name", "is_default", "is_current", "source_type", "source",
		"owner", "comment", "version", "label", "patch", "options",
		"retention_time", "upgrade_state", "disablement_reasons", "last_upgraded_on", "type",
	)
	out := make([]ApplicationRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, c["name"])
		if name == "" {
			continue
		}
		var isDef, isCur bool
		if i := c["is_default"]; i >= 0 && i < len(row) {
			isDef = snowflake.CellBool(row[i])
		}
		if i := c["is_current"]; i >= 0 && i < len(row) {
			isCur = snowflake.CellBool(row[i])
		}
		out = append(out, ApplicationRow{
			CreatedOn:          snowflake.Cell(row, c["created_on"]),
			Name:               name,
			IsDefault:          isDef,
			IsCurrent:          isCur,
			SourceType:         snowflake.Cell(row, c["source_type"]),
			Source:             snowflake.Cell(row, c["source"]),
			Owner:              snowflake.Cell(row, c["owner"]),
			Comment:            snowflake.Cell(row, c["comment"]),
			Version:            snowflake.Cell(row, c["version"]),
			Label:              snowflake.Cell(row, c["label"]),
			Patch:              snowflake.Cell(row, c["patch"]),
			Options:            snowflake.Cell(row, c["options"]),
			RetentionTime:      snowflake.Cell(row, c["retention_time"]),
			UpgradeState:       snowflake.Cell(row, c["upgrade_state"]),
			DisablementReasons: snowflake.Cell(row, c["disablement_reasons"]),
			LastUpgradedOn:     snowflake.Cell(row, c["last_upgraded_on"]),
			Type:               snowflake.Cell(row, c["type"]),
		})
	}
	return out
}

// ParseShowPackagesResult parses SHOW APPLICATION PACKAGES rows.
func ParseShowPackagesResult(res *snowflake.QueryResult) []ApplicationPackageRow {
	if res == nil || len(res.Rows) == 0 {
		return []ApplicationPackageRow{}
	}
	c := snowflake.ColumnIndexes(res,
		"created_on", "name", "is_default", "is_current", "distribution",
		"owner", "comment", "options", "retention_time", "dropped_on",
		"application_class", "type",
	)
	out := make([]ApplicationPackageRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, c["name"])
		if name == "" {
			continue
		}
		var isDef, isCur bool
		if i := c["is_default"]; i >= 0 && i < len(row) {
			isDef = snowflake.CellBool(row[i])
		}
		if i := c["is_current"]; i >= 0 && i < len(row) {
			isCur = snowflake.CellBool(row[i])
		}
		out = append(out, ApplicationPackageRow{
			CreatedOn:        snowflake.Cell(row, c["created_on"]),
			Name:             name,
			IsDefault:        isDef,
			IsCurrent:        isCur,
			Distribution:     snowflake.Cell(row, c["distribution"]),
			Owner:            snowflake.Cell(row, c["owner"]),
			Comment:          snowflake.Cell(row, c["comment"]),
			Options:          snowflake.Cell(row, c["options"]),
			RetentionTime:    snowflake.Cell(row, c["retention_time"]),
			DroppedOn:        snowflake.Cell(row, c["dropped_on"]),
			ApplicationClass: snowflake.Cell(row, c["application_class"]),
			Type:             snowflake.Cell(row, c["type"]),
		})
	}
	return out
}

// ParseDescribeResult parses DESCRIBE APPLICATION / DESCRIBE APPLICATION PACKAGE
// property/value rows.
func ParseDescribeResult(res *snowflake.QueryResult) []snowflake.PropertyPair {
	pairs := snowflake.ResultPropertyValueRows(res)
	if len(pairs) == 0 {
		return []snowflake.PropertyPair{}
	}
	return pairs
}

// ── Live execution helpers ───────────────────────────────────────────────────

// ListApplications runs SHOW APPLICATIONS.
func ListApplications(ctx context.Context, client *snowflake.Client) ([]ApplicationRow, error) {
	res, err := client.Execute(ctx, "SHOW APPLICATIONS")
	if err != nil {
		return nil, err
	}
	return ParseShowApplicationsResult(res), nil
}

// DescribeApplication runs DESCRIBE APPLICATION <name>.
func DescribeApplication(ctx context.Context, client *snowflake.Client, name string) ([]snowflake.PropertyPair, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return nil, fmt.Errorf("application name is required")
	}
	res, err := client.Execute(ctx, "DESCRIBE APPLICATION "+snowflake.QuoteIdent(n))
	if err != nil {
		return nil, err
	}
	return ParseDescribeResult(res), nil
}

// CreateApplication builds and executes CREATE APPLICATION.
func CreateApplication(ctx context.Context, client *snowflake.Client, p CreateApplicationParams) error {
	sql, err := BuildCreateApplicationSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterApplicationProperty applies a single SET/UNSET property change to an application.
func AlterApplicationProperty(ctx context.Context, client *snowflake.Client, name, property, value string) error {
	sql, err := BuildAlterApplicationPropertySQL(name, property, value)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// RenameApplication renames an application.
func RenameApplication(ctx context.Context, client *snowflake.Client, name, newName string, caseSensitive bool) error {
	sql, err := BuildRenameApplicationSQL(name, newName, caseSensitive)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// UpgradeApplication runs ALTER APPLICATION <name> UPGRADE ...
func UpgradeApplication(ctx context.Context, client *snowflake.Client, p UpgradeApplicationParams) error {
	sql, err := BuildUpgradeApplicationSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// SetApplicationPolicy attaches a FEATURE or MAINTENANCE policy to an application.
func SetApplicationPolicy(ctx context.Context, client *snowflake.Client, name, kind, policyName string, force bool) error {
	sql, err := BuildSetApplicationPolicySQL(name, kind, policyName, force)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// UnsetApplicationPolicy detaches a FEATURE or MAINTENANCE policy from an application.
func UnsetApplicationPolicy(ctx context.Context, client *snowflake.Client, name, kind string) error {
	sql, err := BuildUnsetApplicationPolicySQL(name, kind)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// DropApplication drops an application.
func DropApplication(ctx context.Context, client *snowflake.Client, name string, cascade bool) error {
	sql, err := BuildDropApplicationSQL(name, cascade)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// ListPackages runs SHOW APPLICATION PACKAGES.
func ListPackages(ctx context.Context, client *snowflake.Client) ([]ApplicationPackageRow, error) {
	res, err := client.Execute(ctx, "SHOW APPLICATION PACKAGES")
	if err != nil {
		return nil, err
	}
	return ParseShowPackagesResult(res), nil
}

// DescribePackage runs DESCRIBE APPLICATION PACKAGE <name>.
func DescribePackage(ctx context.Context, client *snowflake.Client, name string) ([]snowflake.PropertyPair, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return nil, fmt.Errorf("application package name is required")
	}
	res, err := client.Execute(ctx, "DESCRIBE APPLICATION PACKAGE "+snowflake.QuoteIdent(n))
	if err != nil {
		return nil, err
	}
	return ParseDescribeResult(res), nil
}

// CreatePackage builds and executes CREATE APPLICATION PACKAGE.
func CreatePackage(ctx context.Context, client *snowflake.Client, p CreatePackageParams) error {
	sql, err := BuildCreatePackageSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterPackageProperty applies a single SET/UNSET property change to an application package.
func AlterPackageProperty(ctx context.Context, client *snowflake.Client, name, property, value string) error {
	sql, err := BuildAlterPackagePropertySQL(name, property, value)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// DropPackage drops an application package.
func DropPackage(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropPackageSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}
