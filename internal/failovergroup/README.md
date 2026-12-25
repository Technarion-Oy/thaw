# internal/failovergroup

> SQL builders, SHOW parsers, and execution helpers for Snowflake account-level Failover Groups.

## Responsibility

Implements pure DDL builders, result parsers, and live Snowflake helpers for managing Failover Groups (`SHOW FAILOVER GROUPS`, `SHOW DATABASES / SHARES IN FAILOVER GROUP`, `CREATE FAILOVER GROUP` primary and `AS REPLICA OF` secondary, `ALTER FAILOVER GROUP` for object lists, allowed accounts, schedule, `OPTIMIZED_REFRESH`, `ERROR_INTEGRATION`, `COMMENT`, `RENAME TO`, `REFRESH`, `PRIMARY`, `SUSPEND [IMMEDIATE]`, `RESUME`, and `DROP FAILOVER GROUP`).

## Key files

- `doc.go` — package doc comment and `// thaw:domain: Object Browser & Administration`.
- `failovergroup.go` — `FailoverGroupRow`, `CreateParams`, `AlterSetParams`, `ObjectsResult`, allow-lists for `OBJECT_TYPES` and `ALLOWED_INTEGRATION_TYPES`, pure `Build*SQL` builders, `ParseShowResult` / `ParseNameListResult`, and live `List` / `ListObjects` / `Create` / `Alter*` / `Refresh` / `PromotePrimary` / `Suspend` / `Resume` / `Drop` helpers.
- `failovergroup_test.go` — unit tests covering builders, error paths, SHOW parsing, and `internal/sqlgrammar` validation of every generated statement.
