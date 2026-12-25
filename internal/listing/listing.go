// SPDX-License-Identifier: GPL-3.0-or-later

package listing

import (
	"context"
	"fmt"
	"strings"

	"thaw/internal/snowflake"
)

// ListingRow holds one row from SHOW LISTINGS (provider-owned/accessible listings).
type ListingRow struct {
	GlobalName              string `json:"globalName"`
	Name                    string `json:"name"`
	Title                   string `json:"title"`
	Subtitle                string `json:"subtitle"`
	Profile                 string `json:"profile"`
	CreatedOn               string `json:"createdOn"`
	UpdatedOn               string `json:"updatedOn"`
	PublishedOn             string `json:"publishedOn"`
	State                   string `json:"state"`
	ReviewState             string `json:"reviewState"`
	Share                   string `json:"share"`
	IsMonetized             bool   `json:"isMonetized"`
	IsApplication           bool   `json:"isApplication"`
	IsTargeted              bool   `json:"isTargeted"`
	IsLimitedTrial          bool   `json:"isLimitedTrial"`
	IsByRequest             bool   `json:"isByRequest"`
	Distribution            string `json:"distribution"`
	Owner                   string `json:"owner"`
	OwnerRoleType           string `json:"ownerRoleType"`
	OrganizationProfileName string `json:"organizationProfileName"`
	UnifiedListingLocator   string `json:"unifiedListingLocator"`
	Comment                 string `json:"comment"`
}

// AvailableListingRow holds one row from SHOW AVAILABLE LISTINGS (consumer/marketplace view).
type AvailableListingRow struct {
	GlobalName              string `json:"globalName"`
	CreatedOn               string `json:"createdOn"`
	Title                   string `json:"title"`
	Subtitle                string `json:"subtitle"`
	Description             string `json:"description"`
	Profile                 string `json:"profile"`
	IsMonetized             bool   `json:"isMonetized"`
	IsByRequest             bool   `json:"isByRequest"`
	IsLimitedTrial          bool   `json:"isLimitedTrial"`
	IsReadyForImport        bool   `json:"isReadyForImport"`
	IsImported              bool   `json:"isImported"`
	IsApplication           bool   `json:"isApplication"`
	IsPrivate               bool   `json:"isPrivate"`
	Categories              string `json:"categories"`
	Distribution            string `json:"distribution"`
	UniformListingLocator   string `json:"uniformListingLocator"`
	OrganizationProfileName string `json:"organizationProfileName"`
}

// ListingDetail holds structured metadata from DESCRIBE [AVAILABLE] LISTING.
type ListingDetail struct {
	ManifestYAML string                   `json:"manifestYaml"`
	Properties   []snowflake.PropertyPair `json:"properties"`
}

// CreateParams holds parameters for CREATE EXTERNAL LISTING.
type CreateParams struct {
	Name          string `json:"name"`
	IfNotExists   bool   `json:"ifNotExists"`
	CaseSensitive bool   `json:"caseSensitive"`
	TargetType    string `json:"targetType"` // "" | "SHARE" | "APPLICATION_PACKAGE"
	TargetName    string `json:"targetName"`
	SourceMode    string `json:"sourceMode"` // "YAML" | "STAGE"
	ManifestYAML  string `json:"manifestYaml"`
	StageLocation string `json:"stageLocation"`
	Publish       string `json:"publish"` // "" | "TRUE" | "FALSE"
	Review        string `json:"review"`  // "" | "TRUE" | "FALSE"
	Comment       string `json:"comment"`
}

// AlterManifestParams holds parameters for ALTER LISTING <name> AS '<yaml>' ...
type AlterManifestParams struct {
	Name         string `json:"name"`
	ManifestYAML string `json:"manifestYaml"`
	Publish      string `json:"publish"` // "" | "TRUE" | "FALSE"
	Review       string `json:"review"`  // "" | "TRUE" | "FALSE"
	Comment      string `json:"comment"`
}

var (
	validBools     = []string{"TRUE", "FALSE"}
	validActions   = []string{"PUBLISH", "UNPUBLISH", "REVIEW"}
	validRevisions = []string{"DRAFT", "PUBLISHED"}
)

// BuildShowAvailableSQL builds SHOW AVAILABLE LISTINGS [LIMIT <n>] [IS_* = TRUE].
func BuildShowAvailableSQL(filter string, limit int) (string, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 10000 {
		limit = 10000
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("SHOW AVAILABLE LISTINGS LIMIT %d", limit))
	switch strings.ToUpper(strings.TrimSpace(filter)) {
	case "", "ALL":
		// no flag
	case "SHARED_WITH_ME":
		b.WriteString(" IS_SHARED_WITH_ME = TRUE")
	case "IMPORTED":
		b.WriteString(" IS_IMPORTED = TRUE")
	case "ORGANIZATION":
		b.WriteString(" IS_ORGANIZATION = TRUE")
	default:
		return "", fmt.Errorf("unsupported available-listings filter %q", filter)
	}
	return b.String(), nil
}

// BuildDescribeSQL builds DESCRIBE LISTING <name> [REVISION = {DRAFT|PUBLISHED}].
func BuildDescribeSQL(name, revision string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("listing name is required")
	}
	sql := "DESCRIBE LISTING " + snowflake.QuoteIdent(n)
	if rev := strings.TrimSpace(revision); rev != "" {
		rv, err := snowflake.ValidateEnumValue("REVISION", rev, validRevisions...)
		if err != nil {
			return "", err
		}
		sql += " REVISION = " + rv
	}
	return sql, nil
}

// BuildDescribeAvailableSQL builds DESCRIBE AVAILABLE LISTING <global_name>.
func BuildDescribeAvailableSQL(globalName string) (string, error) {
	n := strings.TrimSpace(globalName)
	if n == "" {
		return "", fmt.Errorf("listing global name is required")
	}
	return "DESCRIBE AVAILABLE LISTING " + snowflake.QuoteIdent(n), nil
}

// BuildCreateSQL builds CREATE EXTERNAL LISTING [IF NOT EXISTS] <name> ...
func BuildCreateSQL(p CreateParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("listing name is required")
	}
	var b strings.Builder
	b.WriteString("CREATE EXTERNAL LISTING ")
	if p.IfNotExists {
		b.WriteString("IF NOT EXISTS ")
	}
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))

	switch strings.ToUpper(strings.TrimSpace(p.TargetType)) {
	case "":
		// optional
	case "SHARE":
		tn := strings.TrimSpace(p.TargetName)
		if tn == "" {
			return "", fmt.Errorf("share name is required")
		}
		ref, err := snowflake.RenderQualifiedName("share name", tn, 1)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  SHARE ")
		b.WriteString(ref)
	case "APPLICATION_PACKAGE":
		tn := strings.TrimSpace(p.TargetName)
		if tn == "" {
			return "", fmt.Errorf("application package name is required")
		}
		ref, err := snowflake.RenderQualifiedName("application package name", tn, 1)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  APPLICATION PACKAGE ")
		b.WriteString(ref)
	default:
		return "", fmt.Errorf("unsupported listing target type %q", p.TargetType)
	}

	switch strings.ToUpper(strings.TrimSpace(p.SourceMode)) {
	case "", "YAML":
		if strings.TrimSpace(p.ManifestYAML) == "" {
			return "", fmt.Errorf("YAML manifest is required")
		}
		b.WriteString("\n  AS ")
		b.WriteString(snowflake.QuoteTextLit(p.ManifestYAML))
	case "STAGE":
		loc := strings.TrimSpace(p.StageLocation)
		if loc == "" {
			return "", fmt.Errorf("manifest stage location is required")
		}
		b.WriteString("\n  FROM ")
		b.WriteString(snowflake.QuoteTextLit(loc))
	default:
		return "", fmt.Errorf("unsupported listing source mode %q", p.SourceMode)
	}

	if v := strings.TrimSpace(p.Publish); v != "" {
		bv, err := snowflake.ValidateEnumValue("PUBLISH", v, validBools...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  PUBLISH = ")
		b.WriteString(bv)
	}
	if v := strings.TrimSpace(p.Review); v != "" {
		bv, err := snowflake.ValidateEnumValue("REVIEW", v, validBools...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  REVIEW = ")
		b.WriteString(bv)
	}
	if comment := strings.TrimSpace(p.Comment); comment != "" {
		if strings.EqualFold(strings.TrimSpace(p.SourceMode), "STAGE") {
			return "", fmt.Errorf("COMMENT is only supported with inline AS '<manifest>' listings")
		}
		b.WriteString(snowflake.CommentClause(comment))
	}
	return b.String(), nil
}

// BuildAlterActionSQL builds ALTER LISTING <name> { PUBLISH | UNPUBLISH | REVIEW }.
func BuildAlterActionSQL(name, action string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("listing name is required")
	}
	act, err := snowflake.ValidateEnumValue("listing action", action, validActions...)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ALTER LISTING %s %s", snowflake.QuoteIdent(n), act), nil
}

// BuildAlterCommentSQL builds ALTER LISTING <name> SET COMMENT = '<comment>'.
func BuildAlterCommentSQL(name, comment string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("listing name is required")
	}
	return fmt.Sprintf("ALTER LISTING %s SET COMMENT = %s",
		snowflake.QuoteIdent(n), snowflake.QuoteTextLit(comment)), nil
}

// BuildRenameSQL builds ALTER LISTING <name> RENAME TO <newName>.
func BuildRenameSQL(name, newName string, caseSensitive bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("listing name is required")
	}
	nn := strings.TrimSpace(newName)
	if nn == "" {
		return "", fmt.Errorf("new listing name is required")
	}
	return fmt.Sprintf("ALTER LISTING %s RENAME TO %s",
		snowflake.QuoteIdent(n), snowflake.QuoteOrBare(nn, caseSensitive)), nil
}

// BuildAlterManifestSQL builds ALTER LISTING <name> AS '<yaml>' [PUBLISH=...] [REVIEW=...] [COMMENT=...].
func BuildAlterManifestSQL(p AlterManifestParams) (string, error) {
	n := strings.TrimSpace(p.Name)
	if n == "" {
		return "", fmt.Errorf("listing name is required")
	}
	if strings.TrimSpace(p.ManifestYAML) == "" {
		return "", fmt.Errorf("YAML manifest is required")
	}
	var b strings.Builder
	b.WriteString("ALTER LISTING ")
	b.WriteString(snowflake.QuoteIdent(n))
	b.WriteString("\n  AS ")
	b.WriteString(snowflake.QuoteTextLit(p.ManifestYAML))
	if v := strings.TrimSpace(p.Publish); v != "" {
		bv, err := snowflake.ValidateEnumValue("PUBLISH", v, validBools...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  PUBLISH = ")
		b.WriteString(bv)
	}
	if v := strings.TrimSpace(p.Review); v != "" {
		bv, err := snowflake.ValidateEnumValue("REVIEW", v, validBools...)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  REVIEW = ")
		b.WriteString(bv)
	}
	if comment := strings.TrimSpace(p.Comment); comment != "" {
		b.WriteString(snowflake.CommentClause(comment))
	}
	return b.String(), nil
}

// BuildDropSQL builds DROP LISTING <name>.
func BuildDropSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("listing name is required")
	}
	return fmt.Sprintf("DROP LISTING %s", snowflake.QuoteIdent(n)), nil
}

// ── Parsers ──────────────────────────────────────────────────────────────────

func cellBoolAt(row []interface{}, idx int) bool {
	if idx < 0 || idx >= len(row) {
		return false
	}
	return snowflake.CellBool(row[idx])
}

// ParseShowResult parses SHOW LISTINGS rows.
func ParseShowResult(res *snowflake.QueryResult) []ListingRow {
	if res == nil || len(res.Rows) == 0 {
		return []ListingRow{}
	}
	c := snowflake.ColumnIndexes(res,
		"global_name", "name", "title", "subtitle", "profile",
		"created_on", "updated_on", "published_on", "state", "review_state",
		"share", "is_monetized", "is_application", "is_targeted",
		"is_limited_trial", "is_by_request", "distribution",
		"owner", "owner_role_type", "organization_profile_name",
		"unified_listing_locator", "uniform_listing_locator", "comment",
	)
	out := make([]ListingRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, c["name"])
		globalName := snowflake.Cell(row, c["global_name"])
		if name == "" && globalName == "" {
			continue
		}
		if name == "" {
			name = globalName
		}
		locator := snowflake.Cell(row, c["unified_listing_locator"])
		if locator == "" {
			locator = snowflake.Cell(row, c["uniform_listing_locator"])
		}
		out = append(out, ListingRow{
			GlobalName:              globalName,
			Name:                    name,
			Title:                   snowflake.Cell(row, c["title"]),
			Subtitle:                snowflake.Cell(row, c["subtitle"]),
			Profile:                 snowflake.Cell(row, c["profile"]),
			CreatedOn:               snowflake.Cell(row, c["created_on"]),
			UpdatedOn:               snowflake.Cell(row, c["updated_on"]),
			PublishedOn:             snowflake.Cell(row, c["published_on"]),
			State:                   snowflake.Cell(row, c["state"]),
			ReviewState:             snowflake.Cell(row, c["review_state"]),
			Share:                   snowflake.Cell(row, c["share"]),
			IsMonetized:             cellBoolAt(row, c["is_monetized"]),
			IsApplication:           cellBoolAt(row, c["is_application"]),
			IsTargeted:              cellBoolAt(row, c["is_targeted"]),
			IsLimitedTrial:          cellBoolAt(row, c["is_limited_trial"]),
			IsByRequest:             cellBoolAt(row, c["is_by_request"]),
			Distribution:            snowflake.Cell(row, c["distribution"]),
			Owner:                   snowflake.Cell(row, c["owner"]),
			OwnerRoleType:           snowflake.Cell(row, c["owner_role_type"]),
			OrganizationProfileName: snowflake.Cell(row, c["organization_profile_name"]),
			UnifiedListingLocator:   locator,
			Comment:                 snowflake.Cell(row, c["comment"]),
		})
	}
	return out
}

// ParseShowAvailableResult parses SHOW AVAILABLE LISTINGS rows.
func ParseShowAvailableResult(res *snowflake.QueryResult) []AvailableListingRow {
	if res == nil || len(res.Rows) == 0 {
		return []AvailableListingRow{}
	}
	c := snowflake.ColumnIndexes(res,
		"global_name", "created_on", "title", "subtitle", "description", "profile",
		"is_monetized", "is_by_request", "is_limited_trial", "is_ready_for_import",
		"is_imported", "is_application", "is_private", "categories", "distribution",
		"uniform_listing_locator", "unified_listing_locator", "organization_profile_name",
	)
	out := make([]AvailableListingRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		gn := snowflake.Cell(row, c["global_name"])
		if gn == "" {
			continue
		}
		locator := snowflake.Cell(row, c["uniform_listing_locator"])
		if locator == "" {
			locator = snowflake.Cell(row, c["unified_listing_locator"])
		}
		out = append(out, AvailableListingRow{
			GlobalName:              gn,
			CreatedOn:               snowflake.Cell(row, c["created_on"]),
			Title:                   snowflake.Cell(row, c["title"]),
			Subtitle:                snowflake.Cell(row, c["subtitle"]),
			Description:             snowflake.Cell(row, c["description"]),
			Profile:                 snowflake.Cell(row, c["profile"]),
			IsMonetized:             cellBoolAt(row, c["is_monetized"]),
			IsByRequest:             cellBoolAt(row, c["is_by_request"]),
			IsLimitedTrial:          cellBoolAt(row, c["is_limited_trial"]),
			IsReadyForImport:        cellBoolAt(row, c["is_ready_for_import"]),
			IsImported:              cellBoolAt(row, c["is_imported"]),
			IsApplication:           cellBoolAt(row, c["is_application"]),
			IsPrivate:               cellBoolAt(row, c["is_private"]),
			Categories:              snowflake.Cell(row, c["categories"]),
			Distribution:            snowflake.Cell(row, c["distribution"]),
			UniformListingLocator:   locator,
			OrganizationProfileName: snowflake.Cell(row, c["organization_profile_name"]),
		})
	}
	return out
}

// ParseDescribeResult parses DESCRIBE [AVAILABLE] LISTING, handling both
// tabular single-row output (column-per-property, including manifest_yaml) and
// property/value key-pair rows.
func ParseDescribeResult(res *snowflake.QueryResult) ListingDetail {
	detail := ListingDetail{Properties: []snowflake.PropertyPair{}}
	if res == nil || len(res.Rows) == 0 {
		return detail
	}
	// Check if property/value two-column shape.
	if propIdx := snowflake.ColIdx(res.Columns, "property"); propIdx >= 0 && snowflake.ColIdx(res.Columns, "value") >= 0 {
		pairs := snowflake.ResultPropertyValueRows(res)
		for _, p := range pairs {
			if strings.EqualFold(p.Key, "manifest_yaml") {
				detail.ManifestYAML = p.Value
			}
		}
		if len(pairs) > 0 {
			detail.Properties = pairs
		}
		return detail
	}
	// Tabular single-row format: pivot columns of row 0 into PropertyPair rows.
	row := res.Rows[0]
	pairs := make([]snowflake.PropertyPair, 0, len(res.Columns))
	for i, col := range res.Columns {
		val := snowflake.Cell(row, i)
		if strings.EqualFold(col, "manifest_yaml") {
			detail.ManifestYAML = val
		}
		pairs = append(pairs, snowflake.PropertyPair{
			Key:   col,
			Value: val,
		})
	}
	detail.Properties = pairs
	return detail
}

// ── Live execution helpers ───────────────────────────────────────────────────

// List runs SHOW LISTINGS.
func List(ctx context.Context, client *snowflake.Client) ([]ListingRow, error) {
	res, err := client.Execute(ctx, "SHOW LISTINGS")
	if err != nil {
		return nil, err
	}
	return ParseShowResult(res), nil
}

// ListAvailable runs SHOW AVAILABLE LISTINGS with optional filter and limit.
func ListAvailable(ctx context.Context, client *snowflake.Client, filter string, limit int) ([]AvailableListingRow, error) {
	sql, err := BuildShowAvailableSQL(filter, limit)
	if err != nil {
		return nil, err
	}
	res, err := client.Execute(ctx, sql)
	if err != nil {
		return nil, err
	}
	return ParseShowAvailableResult(res), nil
}

// Describe runs DESCRIBE LISTING <name> [REVISION = ...].
func Describe(ctx context.Context, client *snowflake.Client, name, revision string) (ListingDetail, error) {
	sql, err := BuildDescribeSQL(name, revision)
	if err != nil {
		return ListingDetail{Properties: []snowflake.PropertyPair{}}, err
	}
	res, err := client.Execute(ctx, sql)
	if err != nil {
		return ListingDetail{Properties: []snowflake.PropertyPair{}}, err
	}
	return ParseDescribeResult(res), nil
}

// DescribeAvailable runs DESCRIBE AVAILABLE LISTING <globalName>.
func DescribeAvailable(ctx context.Context, client *snowflake.Client, globalName string) (ListingDetail, error) {
	sql, err := BuildDescribeAvailableSQL(globalName)
	if err != nil {
		return ListingDetail{Properties: []snowflake.PropertyPair{}}, err
	}
	res, err := client.Execute(ctx, sql)
	if err != nil {
		return ListingDetail{Properties: []snowflake.PropertyPair{}}, err
	}
	return ParseDescribeResult(res), nil
}

// Create builds and executes CREATE EXTERNAL LISTING.
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) error {
	sql, err := BuildCreateSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterAction runs ALTER LISTING <name> { PUBLISH | UNPUBLISH | REVIEW }.
func AlterAction(ctx context.Context, client *snowflake.Client, name, action string) error {
	sql, err := BuildAlterActionSQL(name, action)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterComment runs ALTER LISTING <name> SET COMMENT = '...'.
func AlterComment(ctx context.Context, client *snowflake.Client, name, comment string) error {
	sql, err := BuildAlterCommentSQL(name, comment)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Rename runs ALTER LISTING <name> RENAME TO <newName>.
func Rename(ctx context.Context, client *snowflake.Client, name, newName string, caseSensitive bool) error {
	sql, err := BuildRenameSQL(name, newName, caseSensitive)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterManifest runs ALTER LISTING <name> AS '<yaml>' ...
func AlterManifest(ctx context.Context, client *snowflake.Client, p AlterManifestParams) error {
	sql, err := BuildAlterManifestSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Drop runs DROP LISTING <name>.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}
