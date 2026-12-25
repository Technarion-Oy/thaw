# internal/accountpolicy

> Account-level policy attachment domain package (`ALTER ACCOUNT SET / UNSET` for Network, Authentication, Session, Password, Packages, Feature, and Maintenance policies).

## Responsibility

Owns SQL generation, `POLICY_REFERENCES` / `SHOW PARAMETERS LIKE 'NETWORK_POLICY' IN ACCOUNT` parsing, and live execution for attaching and detaching policies at the Snowflake account level.

When `INFORMATION_SCHEMA.POLICY_REFERENCES(REF_ENTITY_NAME => CURRENT_ACCOUNT_NAME(), REF_ENTITY_DOMAIN => 'ACCOUNT')` fails with a privilege error (e.g. `002003` under `SYSADMIN`) or no accessible host database is available, `ListAttached` automatically falls back to `SNOWFLAKE.ACCOUNT_USAGE.POLICY_REFERENCES WHERE UPPER(REF_ENTITY_DOMAIN) = 'ACCOUNT'` (surfacing a latency/coverage `Notice`). If both probes fail due to insufficient privileges, `MergeAttachedResults` returns an actionable privilege hint instead of the raw `002003` compiler message.

## Files

| File | Purpose |
|---|---|
| `doc.go` | Package doc and `// thaw:domain: Object Browser & Administration` annotation. |
| `accountpolicy.go` | `AttachedPolicy`, `ListResult`, `ProbeResults`, `SetPolicyParams`, `UnsetPolicyParams`, pure `Build*SQL` builders, parsers, `MergeAttachedResults`, and live `ListAttached` / `Set` / `Unset` helpers. |
| `accountpolicy_test.go` | Unit tests validating all generated SQL statements against `internal/sqlgrammar` and testing parsers, fallback selection, and privilege hints. |
