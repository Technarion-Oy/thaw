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

// ── Live execution helpers ───────────────────────────────────────────────────

// ListAttached collects account-level policy attachments by combining:
//   - SHOW PARAMETERS LIKE 'NETWORK_POLICY' IN ACCOUNT (authoritative for NETWORK_POLICY)
//   - TABLE(<hostDB>.INFORMATION_SCHEMA.POLICY_REFERENCES(REF_ENTITY_NAME => CURRENT_ACCOUNT_NAME(), REF_ENTITY_DOMAIN => 'ACCOUNT'))
//
// Each source is best-effort when hostDB is empty or privileges differ, returning
// the merged list and surfacing an error only if all probes fail.
func ListAttached(ctx context.Context, client *snowflake.Client, hostDB string) ([]AttachedPolicy, error) {
	out := make([]AttachedPolicy, 0, 8)
	seenNetwork := false

	var paramErr, refErr error
	if paramRes, err := client.QuerySingle(ctx, "SHOW PARAMETERS LIKE 'NETWORK_POLICY' IN ACCOUNT"); err == nil {
		if np := ParseNetworkPolicyParamResult(paramRes); np != "" {
			seenNetwork = true
			out = append(out, AttachedPolicy{
				Kind:       "NETWORK",
				PolicyName: np,
				PolicyFQN:  snowflake.QuoteIdent(np),
				Status:     "ACTIVE",
			})
		}
	} else {
		paramErr = err
	}

	if hostDB != "" {
		sql := fmt.Sprintf(
			"SELECT POLICY_DB, POLICY_SCHEMA, POLICY_NAME, POLICY_KIND, POLICY_STATUS "+
				"FROM TABLE(%s.INFORMATION_SCHEMA.POLICY_REFERENCES(REF_ENTITY_NAME => CURRENT_ACCOUNT_NAME(), REF_ENTITY_DOMAIN => 'ACCOUNT')) "+
				"ORDER BY POLICY_KIND, POLICY_NAME",
			snowflake.QuoteIdent(hostDB),
		)
		if refRes, err := client.QuerySingle(ctx, sql); err == nil {
			for _, p := range ParsePolicyReferencesResult(refRes) {
				if p.Kind == "NETWORK" && seenNetwork {
					continue
				}
				out = append(out, p)
			}
		} else {
			refErr = err
		}
	}

	if len(out) == 0 && paramErr != nil && (hostDB == "" || refErr != nil) {
		return nil, paramErr
	}
	return out, nil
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
