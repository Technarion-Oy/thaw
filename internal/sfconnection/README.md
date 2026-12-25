# internal/sfconnection

> SQL builders, SHOW parsers, and execution helpers for Snowflake Client Redirect Connections.

## Responsibility

Implements pure DDL builders, result parsers, and live Snowflake helpers for managing Snowflake `CONNECTION` objects (`SHOW CONNECTIONS`, `CREATE CONNECTION` primary and `AS REPLICA OF` secondary, `ALTER CONNECTION` for `ENABLE FAILOVER TO ACCOUNTS`, `DISABLE FAILOVER`, `PRIMARY`, `SET/UNSET COMMENT`, and `DROP CONNECTION`).

## Key files

- `doc.go` — package doc comment and `// thaw:domain: Object Browser & Administration`.
- `sfconnection.go` — `ConnectionRow`, `CreateParams`, pure `Build*SQL` builders, `ParseShowResult`, and live `List` / `Create` / `EnableFailover` / `DisableFailover` / `PromotePrimary` / `AlterComment` / `Drop` helpers.
- `sfconnection_test.go` — unit tests covering builders, error paths, SHOW parsing, and `internal/sqlgrammar` validation.
