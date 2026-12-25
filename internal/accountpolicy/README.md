# internal/accountpolicy

> Account-level policy attachment domain package (`ALTER ACCOUNT SET / UNSET` for Network, Authentication, Session, Password, Packages, Feature, and Maintenance policies).

## Responsibility

Owns SQL generation, `POLICY_REFERENCES` / `SHOW PARAMETERS LIKE 'NETWORK_POLICY' IN ACCOUNT` parsing, and live execution for attaching and detaching policies at the Snowflake account level.

## Files

| File | Purpose |
|---|---|
| `doc.go` | Package doc and `// thaw:domain: Object Browser & Administration` annotation. |
| `accountpolicy.go` | `AttachedPolicy`, `SetPolicyParams`, `UnsetPolicyParams`, `BuildSetAccountPolicySQL`, `BuildUnsetAccountPolicySQL`, `ParsePolicyReferencesResult`, `ParseNetworkPolicyParamResult`, and live `ListAttached` / `Set` / `Unset` helpers. |
| `accountpolicy_test.go` | Unit tests validating all generated `ALTER ACCOUNT` policy statements against `internal/sqlgrammar` and testing parsers. |
