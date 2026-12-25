// SPDX-License-Identifier: GPL-3.0-or-later

package accountpolicy

import (
	"context"
	"fmt"
	"strings"

	"thaw/internal/snowflake"
)

// AttachedPolicy represents one policy currently attached at the account level.
type AttachedPolicy struct {
	Kind       string `json:"kind"`       // NETWORK | AUTHENTICATION | SESSION | PASSWORD | PACKAGES | FEATURE | MAINTENANCE
	PolicyName string `json:"policyName"` // readable FQN or bare name (for NETWORK)
	PolicyFQN  string `json:"policyFqn"`  // quoted FQN (or quoted ident for NETWORK)
	Status     string `json:"status"`     // ACTIVE / etc.
	Scope      string `json:"scope"`      // "" | "FOR ALL PERSON USERS" | "FOR ALL SERVICE USERS" | "FOR ALL APPLICATIONS"
}

// ListResult holds the account-level policies returned by ListAttached along
// with any non-fatal warnings or informational notices when one of the
// underlying metadata probes (NETWORK_POLICY account parameter or
// INFORMATION_SCHEMA.POLICY_REFERENCES) failed, could not be run, or fell back
// to SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES.
type ListResult struct {
	Policies []AttachedPolicy `json:"policies"`
	Warnings []string         `json:"warnings"`
	Notice   string           `json:"notice,omitempty"`
}
// SetPolicyParams holds parameters for ALTER ACCOUNT SET ... POLICY.
type SetPolicyParams struct {
	Kind       string `json:"kind"`       // NETWORK | AUTHENTICATION | SESSION | PASSWORD | PACKAGES | FEATURE | MAINTENANCE
	PolicyName string `json:"policyName"` // bare name for NETWORK, 1-3 part name for schema-scoped policies
	UserScope  string `json:"userScope"`  // "" | "PERSON" | "SERVICE" (AUTHENTICATION / SESSION only)
	Force      bool   `json:"force"`      // optional FORCE (not applicable to NETWORK)
}

// UnsetPolicyParams holds parameters for ALTER ACCOUNT UNSET ... POLICY.
type UnsetPolicyParams struct {
	Kind      string `json:"kind"`
	UserScope string `json:"userScope"` // "" | "PERSON" | "SERVICE" (AUTHENTICATION / SESSION only)
}

var (
	validPolicyKinds = []string{
		"NETWORK", "AUTHENTICATION", "SESSION", "PASSWORD", "PACKAGES", "FEATURE", "MAINTENANCE",
	}
	validUserScopes = []string{"PERSON", "SERVICE"}
)

// BuildSetAccountPolicySQL builds ALTER ACCOUNT SET ... for account-level policies:
//   - NETWORK:        ALTER ACCOUNT SET NETWORK_POLICY = <name>
//   - AUTHENTICATION: ALTER ACCOUNT SET AUTHENTICATION POLICY <fqn> [FOR ALL {PERSON|SERVICE} USERS] [FORCE]
//   - SESSION:        ALTER ACCOUNT SET SESSION POLICY <fqn> [FOR ALL {PERSON|SERVICE} USERS] [FORCE]
//   - PASSWORD:       ALTER ACCOUNT SET PASSWORD POLICY <fqn> [FORCE]
//   - PACKAGES:       ALTER ACCOUNT SET PACKAGES POLICY <fqn> [FORCE]
//   - FEATURE:        ALTER ACCOUNT SET FEATURE POLICY <fqn> FOR ALL APPLICATIONS [FORCE]
//   - MAINTENANCE:    ALTER ACCOUNT SET MAINTENANCE POLICY <fqn> [FORCE] FOR ALL APPLICATIONS
func BuildSetAccountPolicySQL(p SetPolicyParams) (string, error) {
	kind, err := snowflake.ValidateEnumValue("policy kind", p.Kind, validPolicyKinds...)
	if err != nil {
		return "", err
	}
	rawName := strings.TrimSpace(p.PolicyName)
	if rawName == "" {
		return "", fmt.Errorf("policy name is required")
	}

	if kind == "NETWORK" {
		if strings.TrimSpace(p.UserScope) != "" {
			return "", fmt.Errorf("user scope is only supported for AUTHENTICATION and SESSION policies")
		}
		npRef, err := snowflake.RenderQualifiedName("network policy", rawName, 1)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ALTER ACCOUNT SET NETWORK_POLICY = %s", npRef), nil
	}

	fqn, err := snowflake.RenderQualifiedName("policy name", rawName, 3)
	if err != nil {
		return "", err
	}

	scopeClause := ""
	if us := strings.TrimSpace(p.UserScope); us != "" {
		if kind != "AUTHENTICATION" && kind != "SESSION" {
			return "", fmt.Errorf("user scope is only supported for AUTHENTICATION and SESSION policies")
		}
		s, err := snowflake.ValidateEnumValue("user scope", us, validUserScopes...)
		if err != nil {
			return "", err
		}
		scopeClause = fmt.Sprintf(" FOR ALL %s USERS", s)
	}

	switch kind {
	case "AUTHENTICATION", "SESSION":
		sql := fmt.Sprintf("ALTER ACCOUNT SET %s POLICY %s%s", kind, fqn, scopeClause)
		if p.Force {
			sql += " FORCE"
		}
		return sql, nil
	case "PASSWORD", "PACKAGES":
		sql := fmt.Sprintf("ALTER ACCOUNT SET %s POLICY %s", kind, fqn)
		if p.Force {
			sql += " FORCE"
		}
		return sql, nil
	case "FEATURE":
		sql := fmt.Sprintf("ALTER ACCOUNT SET FEATURE POLICY %s FOR ALL APPLICATIONS", fqn)
		if p.Force {
			sql += " FORCE"
		}
		return sql, nil
	case "MAINTENANCE":
		// Per Snowflake docs and ParseAlterAccount: FORCE precedes FOR ALL APPLICATIONS.
		if p.Force {
			return fmt.Sprintf("ALTER ACCOUNT SET MAINTENANCE POLICY %s FORCE FOR ALL APPLICATIONS", fqn), nil
		}
		return fmt.Sprintf("ALTER ACCOUNT SET MAINTENANCE POLICY %s FOR ALL APPLICATIONS", fqn), nil
	default:
		return "", fmt.Errorf("unsupported policy kind %q", p.Kind)
	}
}

// BuildUnsetAccountPolicySQL builds ALTER ACCOUNT UNSET ... for account-level policies.
func BuildUnsetAccountPolicySQL(p UnsetPolicyParams) (string, error) {
	kind, err := snowflake.ValidateEnumValue("policy kind", p.Kind, validPolicyKinds...)
	if err != nil {
		return "", err
	}

	scopeClause := ""
	if us := strings.TrimSpace(p.UserScope); us != "" {
		if kind != "AUTHENTICATION" && kind != "SESSION" {
			return "", fmt.Errorf("user scope is only supported for AUTHENTICATION and SESSION policies")
		}
		s, err := snowflake.ValidateEnumValue("user scope", us, validUserScopes...)
		if err != nil {
			return "", err
		}
		scopeClause = fmt.Sprintf(" FOR ALL %s USERS", s)
	}

	switch kind {
	case "NETWORK":
		return "ALTER ACCOUNT UNSET NETWORK_POLICY", nil
	case "AUTHENTICATION", "SESSION":
		return fmt.Sprintf("ALTER ACCOUNT UNSET %s POLICY%s", kind, scopeClause), nil
	case "PASSWORD", "PACKAGES":
		return fmt.Sprintf("ALTER ACCOUNT UNSET %s POLICY", kind), nil
	case "FEATURE":
		return "ALTER ACCOUNT UNSET FEATURE POLICY FOR ALL APPLICATIONS", nil
	case "MAINTENANCE":
		return "ALTER ACCOUNT UNSET MAINTENANCE POLICY FOR ALL APPLICATIONS", nil
	default:
		return "", fmt.Errorf("unsupported policy kind %q", p.Kind)
	}
}

// mapPolicyKind normalizes INFORMATION_SCHEMA.POLICY_REFERENCES' POLICY_KIND
// column into our canonical kind keyword.
func mapPolicyKind(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "NETWORK_POLICY":
		return "NETWORK"
	case "AUTHENTICATION_POLICY":
		return "AUTHENTICATION"
	case "SESSION_POLICY":
		return "SESSION"
	case "PASSWORD_POLICY":
		return "PASSWORD"
	case "PACKAGES_POLICY":
		return "PACKAGES"
	case "FEATURE_POLICY":
		return "FEATURE"
	case "MAINTENANCE_POLICY":
		return "MAINTENANCE"
	default:
		return ""
	}
}

// ParsePolicyReferencesResult parses rows returned by
// INFORMATION_SCHEMA.POLICY_REFERENCES(..., REF_ENTITY_DOMAIN => 'ACCOUNT').
func ParsePolicyReferencesResult(res *snowflake.QueryResult) []AttachedPolicy {
	if res == nil || len(res.Rows) == 0 {
		return []AttachedPolicy{}
	}
	c := snowflake.ColumnIndexes(res, "policy_db", "policy_schema", "policy_name", "policy_kind", "policy_status", "ref_entity_name")
	out := make([]AttachedPolicy, 0, len(res.Rows))
	for _, row := range res.Rows {
		kind := mapPolicyKind(snowflake.Cell(row, c["policy_kind"]))
		if kind == "" {
			continue
		}
		name := snowflake.Cell(row, c["policy_name"])
		if name == "" {
			continue
		}
		db := snowflake.Cell(row, c["policy_db"])
		sc := snowflake.Cell(row, c["policy_schema"])
		var labelParts, quotedParts []string
		for _, part := range []string{db, sc, name} {
			if part != "" {
				labelParts = append(labelParts, part)
				quotedParts = append(quotedParts, snowflake.QuoteIdent(part))
			}
		}
		scope := ""
		if kind == "FEATURE" || kind == "MAINTENANCE" {
			scope = "FOR ALL APPLICATIONS"
		}
		out = append(out, AttachedPolicy{
			Kind:       kind,
			PolicyName: strings.Join(labelParts, "."),
			PolicyFQN:  strings.Join(quotedParts, "."),
			Status:     snowflake.Cell(row, c["policy_status"]),
			Scope:      scope,
		})
	}
	return out
}

// ParseNetworkPolicyParamResult extracts the active account NETWORK_POLICY value
// from SHOW PARAMETERS LIKE 'NETWORK_POLICY' IN ACCOUNT.
func ParseNetworkPolicyParamResult(res *snowflake.QueryResult) string {
	if res == nil || len(res.Rows) == 0 {
		return ""
	}
	keyIdx := snowflake.ColIdx(res.Columns, "key")
	valIdx := snowflake.ColIdx(res.Columns, "value")
	if valIdx < 0 {
		return ""
	}
	for _, row := range res.Rows {
		if keyIdx >= 0 && !strings.EqualFold(snowflake.Cell(row, keyIdx), "NETWORK_POLICY") {
			continue
		}
		if v := snowflake.Cell(row, valIdx); v != "" {
			return v
		}
	}
	return ""
}

// ── Metadata query builders ──────────────────────────────────────────────────

// AccountUsagePolicyReferencesSQL queries SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES
// as a fallback when INFORMATION_SCHEMA.POLICY_REFERENCES cannot be queried
// (for example, when the active role lacks an account-level privilege on
// ACCOUNT or has no accessible host database). Account Usage has up to 2-hour
// propagation latency and per Snowflake documentation may not include
// authentication, password, or session policies.
const AccountUsagePolicyReferencesSQL = "SELECT POLICY_DB, POLICY_SCHEMA, POLICY_NAME, POLICY_KIND, POLICY_STATUS " +
	"FROM SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES " +
	"WHERE UPPER(REF_ENTITY_DOMAIN) = 'ACCOUNT' " +
	"ORDER BY POLICY_KIND, POLICY_NAME"

// BuildInfoSchemaPolicyReferencesSQL builds the real-time
// INFORMATION_SCHEMA.POLICY_REFERENCES query for account-level policies.
func BuildInfoSchemaPolicyReferencesSQL(hostDB string) string {
	return fmt.Sprintf(
		"SELECT POLICY_DB, POLICY_SCHEMA, POLICY_NAME, POLICY_KIND, POLICY_STATUS "+
			"FROM TABLE(%s.INFORMATION_SCHEMA.POLICY_REFERENCES(REF_ENTITY_NAME => CURRENT_ACCOUNT_NAME(), REF_ENTITY_DOMAIN => 'ACCOUNT')) "+
			"ORDER BY POLICY_KIND, POLICY_NAME",
		snowflake.QuoteIdent(hostDB),
	)
}

const (
	accountUsageFallbackNotice = "Showing results from SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES (may lag up to 2 hours and may omit authentication, password, or session policies). Switch to ACCOUNTADMIN or a role with an account-level privilege for complete real-time results."
	policyRefsPrivilegeHint    = "Insufficient privileges to inspect account-level policies beyond NETWORK_POLICY. Switch to ACCOUNTADMIN (or a role with an account-level privilege on the account), or grant SNOWFLAKE.GOVERNANCE_VIEWER to enable the Account Usage fallback."
	noHostDBPrivilegeHint      = "No accessible database for INFORMATION_SCHEMA.POLICY_REFERENCES, and insufficient privileges for SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES. Switch to ACCOUNTADMIN (or a role with database access and an account-level privilege), or grant SNOWFLAKE.GOVERNANCE_VIEWER."
)

// ProbeResults captures the outcomes of the metadata probes executed by
// ListAttached so MergeAttachedResults can be unit-tested without a live
// Snowflake connection.
type ProbeResults struct {
	ParamRes        *snowflake.QueryResult
	ParamErr        error
	HostDB          string
	HostDBErr       error
	InfoSchemaRes   *snowflake.QueryResult
	InfoSchemaErr   error
	AccountUsageRan bool
	AccountUsageRes *snowflake.QueryResult
	AccountUsageErr error
}

// shouldFallbackToAccountUsage reports whether ListAttached should try
// SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES after the INFORMATION_SCHEMA probe
// either could not be run (no host DB) or failed with a privilege error.
func shouldFallbackToAccountUsage(hostDB string, infoSchemaErr error) bool {
	return hostDB == "" || snowflake.IsPrivilegeError(infoSchemaErr)
}

// ── Live execution helpers ───────────────────────────────────────────────────

// MergeAttachedResults combines the results/errors of the account-policy
// metadata probes (SHOW PARAMETERS LIKE 'NETWORK_POLICY' IN ACCOUNT,
// INFORMATION_SCHEMA.POLICY_REFERENCES, and optional
// SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES fallback). Partial failures are
// surfaced as actionable Warnings alongside whatever policies were retrieved so
// missing privileges or an absent host database never masquerade as "no
// policies attached".
func MergeAttachedResults(p ProbeResults) (ListResult, error) {
	out := ListResult{
		Policies: make([]AttachedPolicy, 0, 8),
		Warnings: make([]string, 0, 2),
	}
	seenNetwork := false

	if p.ParamErr != nil {
		if snowflake.IsPrivilegeError(p.ParamErr) {
			out.Warnings = append(out.Warnings, "Insufficient privileges to read the account NETWORK_POLICY parameter.")
		} else {
			out.Warnings = append(out.Warnings, fmt.Sprintf("Could not read account NETWORK_POLICY parameter: %v", p.ParamErr))
		}
	} else if np := ParseNetworkPolicyParamResult(p.ParamRes); np != "" {
		seenNetwork = true
		out.Policies = append(out.Policies, AttachedPolicy{
			Kind:       "NETWORK",
			PolicyName: np,
			PolicyFQN:  snowflake.QuoteIdent(np),
			Status:     "ACTIVE",
		})
	}

	appendRefs := func(res *snowflake.QueryResult) {
		for _, pol := range ParsePolicyReferencesResult(res) {
			if pol.Kind == "NETWORK" && seenNetwork {
				continue
			}
			out.Policies = append(out.Policies, pol)
		}
	}

	var refFailure error
	refAuthFailure := false
	switch {
	case p.HostDB != "" && p.InfoSchemaErr == nil:
		appendRefs(p.InfoSchemaRes)
	case p.AccountUsageRan && p.AccountUsageErr == nil:
		appendRefs(p.AccountUsageRes)
		out.Notice = accountUsageFallbackNotice
	case p.HostDB == "":
		switch {
		case p.AccountUsageRan && snowflake.IsPrivilegeError(p.AccountUsageErr):
			refFailure = p.AccountUsageErr
			refAuthFailure = true
			out.Warnings = append(out.Warnings, noHostDBPrivilegeHint)
		case p.AccountUsageRan && p.AccountUsageErr != nil:
			refFailure = p.AccountUsageErr
			out.Warnings = append(out.Warnings, fmt.Sprintf(
				"Could not query account POLICY_REFERENCES (no accessible host database; ACCOUNT_USAGE fallback failed: %v)",
				p.AccountUsageErr,
			))
		case p.HostDBErr != nil:
			refFailure = p.HostDBErr
			out.Warnings = append(out.Warnings, fmt.Sprintf("Could not query account POLICY_REFERENCES (no accessible host database): %v", p.HostDBErr))
		default:
			refFailure = fmt.Errorf("no accessible database to host INFORMATION_SCHEMA.POLICY_REFERENCES")
			out.Warnings = append(out.Warnings, "Could not query account POLICY_REFERENCES: no accessible database.")
		}
	case snowflake.IsPrivilegeError(p.InfoSchemaErr):
		if p.AccountUsageRan && p.AccountUsageErr != nil && !snowflake.IsPrivilegeError(p.AccountUsageErr) {
			refFailure = p.AccountUsageErr
			out.Warnings = append(out.Warnings, fmt.Sprintf(
				"Could not query account POLICY_REFERENCES (insufficient privileges for INFORMATION_SCHEMA; ACCOUNT_USAGE fallback failed: %v)",
				p.AccountUsageErr,
			))
		} else {
			refFailure = p.InfoSchemaErr
			refAuthFailure = true
			out.Warnings = append(out.Warnings, policyRefsPrivilegeHint)
		}
	default:
		refFailure = p.InfoSchemaErr
		out.Warnings = append(out.Warnings, fmt.Sprintf("Could not query account POLICY_REFERENCES: %v", p.InfoSchemaErr))
	}

	if p.ParamErr != nil && refFailure != nil {
		if snowflake.IsPrivilegeError(p.ParamErr) && refAuthFailure {
			return out, fmt.Errorf("insufficient privileges to inspect account policies; switch to ACCOUNTADMIN (or a role with an account-level privilege), or grant SNOWFLAKE.GOVERNANCE_VIEWER")
		}
		return out, fmt.Errorf("failed to inspect account policies: %w; %v", p.ParamErr, refFailure)
	}
	return out, nil
}

// ListAttached collects account-level policy attachments by combining:
//   - SHOW PARAMETERS LIKE 'NETWORK_POLICY' IN ACCOUNT (authoritative for NETWORK_POLICY)
//   - TABLE(<hostDB>.INFORMATION_SCHEMA.POLICY_REFERENCES(REF_ENTITY_NAME => CURRENT_ACCOUNT_NAME(), REF_ENTITY_DOMAIN => 'ACCOUNT'))
//   - SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES WHERE UPPER(REF_ENTITY_DOMAIN) = 'ACCOUNT'
//     (automatic fallback when the INFORMATION_SCHEMA table function cannot be
//     queried due to missing account-level privileges or no accessible host DB)
//
// Partial probe failures are returned in ListResult.Warnings rather than being
// silently hidden.
func ListAttached(ctx context.Context, client *snowflake.Client, hostDB string, hostDBErr error) (ListResult, error) {
	probes := ProbeResults{
		HostDB:    hostDB,
		HostDBErr: hostDBErr,
	}
	probes.ParamRes, probes.ParamErr = client.QuerySingle(ctx, "SHOW PARAMETERS LIKE 'NETWORK_POLICY' IN ACCOUNT")

	if hostDB != "" {
		probes.InfoSchemaRes, probes.InfoSchemaErr = client.QuerySingle(ctx, BuildInfoSchemaPolicyReferencesSQL(hostDB))
	}

	if ctx.Err() == nil && shouldFallbackToAccountUsage(hostDB, probes.InfoSchemaErr) {
		probes.AccountUsageRan = true
		probes.AccountUsageRes, probes.AccountUsageErr = client.QuerySingle(ctx, AccountUsagePolicyReferencesSQL)
	}

	return MergeAttachedResults(probes)
}

// Set attaches a policy at the account level.
func Set(ctx context.Context, client *snowflake.Client, p SetPolicyParams) error {
	sql, err := BuildSetAccountPolicySQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}

// Unset detaches a policy at the account level.
func Unset(ctx context.Context, client *snowflake.Client, p UnsetPolicyParams) error {
	sql, err := BuildUnsetAccountPolicySQL(p)
	if err != nil {
		return err
	}
	return client.ExecDDL(ctx, sql)
}
