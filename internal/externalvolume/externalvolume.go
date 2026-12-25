// SPDX-License-Identifier: GPL-3.0-or-later

package externalvolume

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"thaw/internal/snowflake"
)

// ExternalVolumeRow holds one row from SHOW EXTERNAL VOLUMES.
type ExternalVolumeRow struct {
	Name        string `json:"name"`
	AllowWrites bool   `json:"allowWrites"`
	Comment     string `json:"comment"`
	CreatedOn   string `json:"createdOn"`
	Owner       string `json:"owner"`
}

// StorageLocation holds the parameters for a single STORAGE_LOCATIONS block in
// CREATE EXTERNAL VOLUME or ALTER EXTERNAL VOLUME ... ADD STORAGE_LOCATION.
type StorageLocation struct {
	Name                     string `json:"name"`
	StorageProvider          string `json:"storageProvider"` // S3, S3GOV, S3CHINA, S3COMPAT, GCS, AZURE
	StorageBaseURL           string `json:"storageBaseUrl"`
	StorageAwsRoleArn        string `json:"storageAwsRoleArn"`
	StorageAwsAccessPointArn string `json:"storageAwsAccessPointArn"`
	StorageAwsExternalId     string `json:"storageAwsExternalId"`
	AzureTenantId            string `json:"azureTenantId"`
	StorageEndpoint          string `json:"storageEndpoint"`
	AwsKeyId                 string `json:"awsKeyId"`
	AwsSecretKey             string `json:"awsSecretKey"`
	EncryptionType           string `json:"encryptionType"` // "", NONE, AWS_SSE_S3, AWS_SSE_KMS, GCS_SSE_KMS
	KmsKeyId                 string `json:"kmsKeyId"`
	UsePrivatelinkEndpoint   bool   `json:"usePrivatelinkEndpoint"`
}

// CreateParams holds the form parameters for CREATE EXTERNAL VOLUME.
type CreateParams struct {
	Name             string            `json:"name"`
	OrReplace        bool              `json:"orReplace"`
	IfNotExists      bool              `json:"ifNotExists"`
	CaseSensitive    bool              `json:"caseSensitive"`
	StorageLocations []StorageLocation `json:"storageLocations"`
	AllowWrites      bool              `json:"allowWrites"`
	Comment          string            `json:"comment"`
}

// DescribeProperty holds one raw row from DESCRIBE EXTERNAL VOLUME.
type DescribeProperty struct {
	ParentProperty  string `json:"parentProperty"`
	Property        string `json:"property"`
	PropertyType    string `json:"propertyType"`
	PropertyValue   string `json:"propertyValue"`
	PropertyDefault string `json:"propertyDefault"`
}

// StorageLocationDetail holds parsed metadata for a single STORAGE_LOCATION_*
// entry returned by DESCRIBE EXTERNAL VOLUME, including Snowflake-generated
// cloud identity values needed to configure cloud trust/consent.
type StorageLocationDetail struct {
	PropertyName             string `json:"propertyName"`
	Name                     string `json:"name"`
	StorageProvider          string `json:"storageProvider"`
	StorageBaseURL           string `json:"storageBaseUrl"`
	StorageAllowedLocations  string `json:"storageAllowedLocations"`
	StorageAwsRoleArn        string `json:"storageAwsRoleArn"`
	StorageAwsIamUserArn     string `json:"storageAwsIamUserArn"`
	StorageAwsExternalId     string `json:"storageAwsExternalId"`
	StorageAwsAccessPointArn string `json:"storageAwsAccessPointArn"`
	StorageGcpServiceAccount string `json:"storageGcpServiceAccount"`
	AzureTenantId            string `json:"azureTenantId"`
	AzureConsentURL          string `json:"azureConsentUrl"`
	AzureMultiTenantAppName  string `json:"azureMultiTenantAppName"`
	StorageEndpoint          string `json:"storageEndpoint"`
	EncryptionType           string `json:"encryptionType"`
	EncryptionKmsKeyId       string `json:"encryptionKmsKeyId"`
	UsePrivatelinkEndpoint   string `json:"usePrivatelinkEndpoint"`
	RawJSON                  string `json:"rawJson"`
}

// DescribeResult holds the parsed DESCRIBE EXTERNAL VOLUME output.
type DescribeResult struct {
	AllowWrites string                  `json:"allowWrites"`
	Comment     string                  `json:"comment"`
	Active      string                  `json:"active"`
	Locations   []StorageLocationDetail `json:"locations"`
	Properties  []DescribeProperty      `json:"properties"`
}

// VerifyResult holds the structured output of SYSTEM$VERIFY_EXTERNAL_VOLUME.
type VerifyResult struct {
	Success         bool   `json:"success"`
	StorageLocation string `json:"storageLocation"`
	ErrorCode       string `json:"errorCode"`
	Message         string `json:"message"`
	RawJSON         string `json:"rawJson"`
}

// buildStorageLocationBlock formats one parenthesized storage location block
// shared by CREATE EXTERNAL VOLUME and ALTER EXTERNAL VOLUME ... ADD STORAGE_LOCATION.
func buildStorageLocationBlock(loc StorageLocation, indent string) (string, error) {
	locName := strings.TrimSpace(loc.Name)
	if locName == "" {
		return "", fmt.Errorf("storage location name is required")
	}
	provider, err := snowflake.ValidateEnumValue(
		"STORAGE_PROVIDER", loc.StorageProvider,
		"S3", "S3GOV", "S3CHINA", "S3COMPAT", "GCS", "AZURE",
	)
	if err != nil {
		return "", err
	}
	baseURL := strings.TrimSpace(loc.StorageBaseURL)
	if baseURL == "" {
		return "", fmt.Errorf("storage base URL is required for location %q", locName)
	}

	inner := indent + "  "
	lines := []string{
		fmt.Sprintf("%sNAME = %s", inner, snowflake.QuoteTextLit(locName)),
		fmt.Sprintf("%sSTORAGE_PROVIDER = %s", inner, snowflake.QuoteTextLit(provider)),
		fmt.Sprintf("%sSTORAGE_BASE_URL = %s", inner, snowflake.QuoteTextLit(baseURL)),
	}

	switch provider {
	case "S3", "S3GOV", "S3CHINA":
		roleArn := strings.TrimSpace(loc.StorageAwsRoleArn)
		if roleArn == "" {
			return "", fmt.Errorf("STORAGE_AWS_ROLE_ARN is required for %s location %q", provider, locName)
		}
		lines = append(lines, fmt.Sprintf("%sSTORAGE_AWS_ROLE_ARN = %s", inner, snowflake.QuoteTextLit(roleArn)))
		if ap := strings.TrimSpace(loc.StorageAwsAccessPointArn); ap != "" {
			lines = append(lines, fmt.Sprintf("%sSTORAGE_AWS_ACCESS_POINT_ARN = %s", inner, snowflake.QuoteTextLit(ap)))
		}
		if extID := strings.TrimSpace(loc.StorageAwsExternalId); extID != "" {
			lines = append(lines, fmt.Sprintf("%sSTORAGE_AWS_EXTERNAL_ID = %s", inner, snowflake.QuoteTextLit(extID)))
		}
		if enc := strings.TrimSpace(loc.EncryptionType); enc != "" {
			encType, err := snowflake.ValidateEnumValue("ENCRYPTION TYPE", enc, "NONE", "AWS_SSE_S3", "AWS_SSE_KMS")
			if err != nil {
				return "", err
			}
			encParts := []string{fmt.Sprintf("TYPE = %s", snowflake.QuoteTextLit(encType))}
			if encType == "AWS_SSE_KMS" {
				if kms := strings.TrimSpace(loc.KmsKeyId); kms != "" {
					encParts = append(encParts, fmt.Sprintf("KMS_KEY_ID = %s", snowflake.QuoteTextLit(kms)))
				}
			}
			lines = append(lines, fmt.Sprintf("%sENCRYPTION = (%s)", inner, strings.Join(encParts, " ")))
		}
		if loc.UsePrivatelinkEndpoint {
			lines = append(lines, fmt.Sprintf("%sUSE_PRIVATELINK_ENDPOINT = TRUE", inner))
		}

	case "S3COMPAT":
		endpoint := strings.TrimSpace(loc.StorageEndpoint)
		if endpoint == "" {
			return "", fmt.Errorf("STORAGE_ENDPOINT is required for S3COMPAT location %q", locName)
		}
		keyID := strings.TrimSpace(loc.AwsKeyId)
		secretKey := strings.TrimSpace(loc.AwsSecretKey)
		if keyID == "" || secretKey == "" {
			return "", fmt.Errorf("CREDENTIALS (AWS_KEY_ID and AWS_SECRET_KEY) are required for S3COMPAT location %q", locName)
		}
		lines = append(lines,
			fmt.Sprintf("%sSTORAGE_ENDPOINT = %s", inner, snowflake.QuoteTextLit(endpoint)),
			fmt.Sprintf("%sCREDENTIALS = (AWS_KEY_ID = %s AWS_SECRET_KEY = %s)",
				inner, snowflake.QuoteTextLit(keyID), snowflake.QuoteTextLit(secretKey)),
		)

	case "GCS":
		if enc := strings.TrimSpace(loc.EncryptionType); enc != "" {
			encType, err := snowflake.ValidateEnumValue("ENCRYPTION TYPE", enc, "NONE", "GCS_SSE_KMS")
			if err != nil {
				return "", err
			}
			encParts := []string{fmt.Sprintf("TYPE = %s", snowflake.QuoteTextLit(encType))}
			if encType == "GCS_SSE_KMS" {
				if kms := strings.TrimSpace(loc.KmsKeyId); kms != "" {
					encParts = append(encParts, fmt.Sprintf("KMS_KEY_ID = %s", snowflake.QuoteTextLit(kms)))
				}
			}
			lines = append(lines, fmt.Sprintf("%sENCRYPTION = (%s)", inner, strings.Join(encParts, " ")))
		}

	case "AZURE":
		tenantID := strings.TrimSpace(loc.AzureTenantId)
		if tenantID == "" {
			return "", fmt.Errorf("AZURE_TENANT_ID is required for AZURE location %q", locName)
		}
		lines = append(lines, fmt.Sprintf("%sAZURE_TENANT_ID = %s", inner, snowflake.QuoteTextLit(tenantID)))
		if loc.UsePrivatelinkEndpoint {
			lines = append(lines, fmt.Sprintf("%sUSE_PRIVATELINK_ENDPOINT = TRUE", inner))
		}
	}

	return indent + "(\n" + strings.Join(lines, "\n") + "\n" + indent + ")", nil
}

// BuildCreateSQL builds a CREATE EXTERNAL VOLUME DDL statement.
func BuildCreateSQL(p CreateParams) (string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("external volume name is required")
	}
	if p.OrReplace && p.IfNotExists {
		return "", fmt.Errorf("OR REPLACE and IF NOT EXISTS are mutually exclusive")
	}
	if len(p.StorageLocations) == 0 {
		return "", fmt.Errorf("at least one storage location is required")
	}

	blocks := make([]string, 0, len(p.StorageLocations))
	for _, loc := range p.StorageLocations {
		b, err := buildStorageLocationBlock(loc, "    ")
		if err != nil {
			return "", err
		}
		blocks = append(blocks, b)
	}

	var b strings.Builder
	b.WriteString("CREATE ")
	if p.OrReplace {
		b.WriteString("OR REPLACE ")
	}
	b.WriteString("EXTERNAL VOLUME ")
	if p.IfNotExists {
		b.WriteString("IF NOT EXISTS ")
	}
	b.WriteString(snowflake.QuoteOrBare(name, p.CaseSensitive))
	b.WriteString("\n  STORAGE_LOCATIONS = (\n")
	b.WriteString(strings.Join(blocks, ",\n"))
	b.WriteString("\n  )")
	if p.AllowWrites {
		b.WriteString("\n  ALLOW_WRITES = TRUE")
	} else {
		b.WriteString("\n  ALLOW_WRITES = FALSE")
	}
	if comment := strings.TrimSpace(p.Comment); comment != "" {
		b.WriteString(snowflake.CommentClause(comment))
	}
	return b.String(), nil
}

// BuildAlterPropertySQL builds an ALTER EXTERNAL VOLUME ... SET statement for
// an allow-listed property ("allowWrites" or "comment").
func BuildAlterPropertySQL(name, property, value string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("external volume name is required")
	}
	vol := snowflake.QuoteIdent(n)
	switch property {
	case "allowWrites":
		v, err := snowflake.ValidateEnumValue("ALLOW_WRITES", value, "TRUE", "FALSE")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ALTER EXTERNAL VOLUME %s SET ALLOW_WRITES = %s", vol, v), nil
	case "comment":
		return fmt.Sprintf("ALTER EXTERNAL VOLUME %s SET COMMENT = %s", vol, snowflake.QuoteTextLit(value)), nil
	default:
		return "", fmt.Errorf("unknown external volume property: %s", property)
	}
}

// BuildAddStorageLocationSQL builds ALTER EXTERNAL VOLUME <name> ADD STORAGE_LOCATION = (...).
func BuildAddStorageLocationSQL(name string, loc StorageLocation) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("external volume name is required")
	}
	block, err := buildStorageLocationBlock(loc, "  ")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ALTER EXTERNAL VOLUME %s\n  ADD STORAGE_LOCATION =\n%s", snowflake.QuoteIdent(n), block), nil
}

// BuildRemoveStorageLocationSQL builds ALTER EXTERNAL VOLUME <name> REMOVE STORAGE_LOCATION '<loc>'.
func BuildRemoveStorageLocationSQL(name, locationName string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("external volume name is required")
	}
	loc := strings.TrimSpace(locationName)
	if loc == "" {
		return "", fmt.Errorf("storage location name is required")
	}
	return fmt.Sprintf("ALTER EXTERNAL VOLUME %s REMOVE STORAGE_LOCATION %s", snowflake.QuoteIdent(n), snowflake.QuoteTextLit(loc)), nil
}

// BuildDropSQL builds DROP EXTERNAL VOLUME <name>.
func BuildDropSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("external volume name is required")
	}
	return fmt.Sprintf("DROP EXTERNAL VOLUME %s", snowflake.QuoteIdent(n)), nil
}

// BuildUndropSQL builds UNDROP EXTERNAL VOLUME <name>.
func BuildUndropSQL(name string, caseSensitive bool) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("external volume name is required")
	}
	return fmt.Sprintf("UNDROP EXTERNAL VOLUME %s", snowflake.QuoteOrBare(n, caseSensitive)), nil
}

// BuildDescribeSQL builds DESCRIBE EXTERNAL VOLUME <name>.
func BuildDescribeSQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("external volume name is required")
	}
	return fmt.Sprintf("DESCRIBE EXTERNAL VOLUME %s", snowflake.QuoteIdent(n)), nil
}

// BuildVerifySQL builds SELECT SYSTEM$VERIFY_EXTERNAL_VOLUME('<name>').
func BuildVerifySQL(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("external volume name is required")
	}
	// QuoteIdent preserves case-sensitive identifiers inside the function's
	// string-literal argument while also resolving standard uppercase names.
	arg := snowflake.QuoteIdent(n)
	return fmt.Sprintf("SELECT SYSTEM$VERIFY_EXTERNAL_VOLUME(%s)", snowflake.QuoteTextLit(arg)), nil
}

// ParseShowResult parses SHOW EXTERNAL VOLUMES rows.
func ParseShowResult(res *snowflake.QueryResult) []ExternalVolumeRow {
	if res == nil || len(res.Rows) == 0 {
		return []ExternalVolumeRow{}
	}
	nameIdx := snowflake.ColIdx(res.Columns, "name")
	writesIdx := snowflake.ColIdx(res.Columns, "allow_writes")
	commentIdx := snowflake.ColIdx(res.Columns, "comment")
	createdIdx := snowflake.ColIdx(res.Columns, "created_on")
	ownerIdx := snowflake.ColIdx(res.Columns, "owner")

	out := make([]ExternalVolumeRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, nameIdx)
		if name == "" {
			continue
		}
		var allowWrites bool
		if writesIdx >= 0 && writesIdx < len(row) {
			allowWrites = snowflake.CellBool(row[writesIdx])
		}
		out = append(out, ExternalVolumeRow{
			Name:        name,
			AllowWrites: allowWrites,
			Comment:     snowflake.Cell(row, commentIdx),
			CreatedOn:   snowflake.Cell(row, createdIdx),
			Owner:       snowflake.Cell(row, ownerIdx),
		})
	}
	return out
}

// ParseDescribeResult parses DESCRIBE EXTERNAL VOLUME output into structured
// properties and parsed storage-location detail cards.
func ParseDescribeResult(res *snowflake.QueryResult) DescribeResult {
	out := DescribeResult{
		Locations:  []StorageLocationDetail{},
		Properties: []DescribeProperty{},
	}
	if res == nil || len(res.Rows) == 0 {
		return out
	}

	parentIdx := snowflake.ColIdx(res.Columns, "parent_property")
	propIdx := snowflake.ColIdx(res.Columns, "property")
	typeIdx := snowflake.ColIdx(res.Columns, "property_type")
	valIdx := snowflake.ColIdx(res.Columns, "property_value")
	defIdx := snowflake.ColIdx(res.Columns, "property_default")

	for _, row := range res.Rows {
		p := DescribeProperty{
			ParentProperty:  snowflake.Cell(row, parentIdx),
			Property:        snowflake.Cell(row, propIdx),
			PropertyType:    snowflake.Cell(row, typeIdx),
			PropertyValue:   snowflake.Cell(row, valIdx),
			PropertyDefault: snowflake.Cell(row, defIdx),
		}
		if p.Property == "" {
			continue
		}
		out.Properties = append(out.Properties, p)

		switch strings.ToUpper(p.Property) {
		case "ALLOW_WRITES":
			out.AllowWrites = p.PropertyValue
		case "COMMENT":
			out.Comment = p.PropertyValue
		case "ACTIVE":
			out.Active = p.PropertyValue
		}

		if strings.EqualFold(p.ParentProperty, "STORAGE_LOCATIONS") &&
			strings.HasPrefix(strings.ToUpper(p.Property), "STORAGE_LOCATION") &&
			strings.TrimSpace(p.PropertyValue) != "" {
			out.Locations = append(out.Locations, parseStorageLocationJSON(p.Property, p.PropertyValue))
		}
	}
	return out
}

func parseStorageLocationJSON(propName, raw string) StorageLocationDetail {
	d := StorageLocationDetail{
		PropertyName: propName,
		RawJSON:      raw,
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return d
	}
	get := func(keys ...string) string {
		for _, want := range keys {
			lw := strings.ToLower(want)
			for k, v := range m {
				if strings.ToLower(k) == lw && v != nil {
					if arr, ok := v.([]any); ok {
						parts := make([]string, 0, len(arr))
						for _, item := range arr {
							if s := snowflake.CellString(item); s != "" {
								parts = append(parts, s)
							}
						}
						return strings.Join(parts, ", ")
					}
					return snowflake.CellString(v)
				}
			}
		}
		return ""
	}
	d.Name = get("NAME")
	d.StorageProvider = get("STORAGE_PROVIDER")
	d.StorageBaseURL = get("STORAGE_BASE_URL")
	d.StorageAllowedLocations = get("STORAGE_ALLOWED_LOCATIONS")
	d.StorageAwsRoleArn = get("STORAGE_AWS_ROLE_ARN")
	d.StorageAwsIamUserArn = get("STORAGE_AWS_IAM_USER_ARN")
	d.StorageAwsExternalId = get("STORAGE_AWS_EXTERNAL_ID")
	d.StorageAwsAccessPointArn = get("STORAGE_AWS_ACCESS_POINT_ARN")
	d.StorageGcpServiceAccount = get("STORAGE_GCP_SERVICE_ACCOUNT")
	d.AzureTenantId = get("AZURE_TENANT_ID")
	d.AzureConsentURL = get("AZURE_CONSENT_URL")
	d.AzureMultiTenantAppName = get("AZURE_MULTI_TENANT_APP_NAME")
	d.StorageEndpoint = get("STORAGE_ENDPOINT")
	d.EncryptionType = get("ENCRYPTION_TYPE")
	d.EncryptionKmsKeyId = get("ENCRYPTION_KMS_KEY_ID")
	d.UsePrivatelinkEndpoint = get("USE_PRIVATELINK_ENDPOINT")
	return d
}

// ParseVerifyResult parses the single-cell JSON returned by
// SELECT SYSTEM$VERIFY_EXTERNAL_VOLUME('<name>').
func ParseVerifyResult(res *snowflake.QueryResult) VerifyResult {
	out := VerifyResult{}
	if res == nil || len(res.Rows) == 0 || len(res.Rows[0]) == 0 {
		return out
	}
	raw := snowflake.CellString(res.Rows[0][0])
	out.RawJSON = raw
	if strings.TrimSpace(raw) == "" {
		return out
	}
	var payload struct {
		Success         bool   `json:"success"`
		StorageLocation string `json:"storageLocation"`
		ErrorCode       string `json:"errorCode"`
		Message         string `json:"message"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err == nil {
		out.Success = payload.Success
		out.StorageLocation = payload.StorageLocation
		out.ErrorCode = payload.ErrorCode
		out.Message = payload.Message
		return out
	}
	out.Message = raw
	return out
}

// ── Live execution helpers ────────────────────────────────────────────────────

// List runs SHOW EXTERNAL VOLUMES and returns structured rows.
func List(ctx context.Context, client *snowflake.Client) ([]ExternalVolumeRow, error) {
	res, err := client.Execute(ctx, "SHOW EXTERNAL VOLUMES")
	if err != nil {
		return nil, err
	}
	return ParseShowResult(res), nil
}

// Describe runs DESCRIBE EXTERNAL VOLUME <name> and returns structured properties and locations.
func Describe(ctx context.Context, client *snowflake.Client, name string) (DescribeResult, error) {
	sql, err := BuildDescribeSQL(name)
	if err != nil {
		return DescribeResult{}, err
	}
	res, err := client.Execute(ctx, sql)
	if err != nil {
		return DescribeResult{}, err
	}
	return ParseDescribeResult(res), nil
}

// Create builds and executes CREATE EXTERNAL VOLUME.
func Create(ctx context.Context, client *snowflake.Client, p CreateParams) error {
	sql, err := BuildCreateSQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AlterProperty builds and executes ALTER EXTERNAL VOLUME ... SET <prop> = <val>.
func AlterProperty(ctx context.Context, client *snowflake.Client, name, property, value string) error {
	sql, err := BuildAlterPropertySQL(name, property, value)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// AddStorageLocation builds and executes ALTER EXTERNAL VOLUME ... ADD STORAGE_LOCATION.
func AddStorageLocation(ctx context.Context, client *snowflake.Client, name string, loc StorageLocation) error {
	sql, err := BuildAddStorageLocationSQL(name, loc)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// RemoveStorageLocation builds and executes ALTER EXTERNAL VOLUME ... REMOVE STORAGE_LOCATION.
func RemoveStorageLocation(ctx context.Context, client *snowflake.Client, name, locationName string) error {
	sql, err := BuildRemoveStorageLocationSQL(name, locationName)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Verify runs SELECT SYSTEM$VERIFY_EXTERNAL_VOLUME('<name>') and parses the JSON output.
func Verify(ctx context.Context, client *snowflake.Client, name string) (VerifyResult, error) {
	sql, err := BuildVerifySQL(name)
	if err != nil {
		return VerifyResult{}, err
	}
	res, err := client.QuerySingle(ctx, sql)
	if err != nil {
		return VerifyResult{}, err
	}
	return ParseVerifyResult(res), nil
}

// Drop runs DROP EXTERNAL VOLUME <name>.
func Drop(ctx context.Context, client *snowflake.Client, name string) error {
	sql, err := BuildDropSQL(name)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Undrop runs UNDROP EXTERNAL VOLUME <name>.
func Undrop(ctx context.Context, client *snowflake.Client, name string, caseSensitive bool) error {
	sql, err := BuildUndropSQL(name, caseSensitive)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}
