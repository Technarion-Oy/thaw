# internal/postgresinstance

> Snowflake Postgres Instances domain package (`SHOW` / `DESCRIBE` / `CREATE` [standard & `FORK`] / `ALTER` / `SUSPEND` / `RESUME` / `RESET ACCESS` / `DROP POSTGRES INSTANCE`).

## Responsibility

Owns SQL generation, `SHOW` / `DESCRIBE` result parsing, and live execution for account-level Snowflake Postgres Instances.

## Files

| File | Purpose |
|---|---|
| `doc.go` | Package doc and `// thaw:domain: Object Browser & Administration` annotation. |
| `postgresinstance.go` | `PostgresInstanceRow`, `CreateParams`, `AlterPropertyParams`, pure `Build*SQL` builders, parsers, and live execution wrappers. |
| `postgresinstance_test.go` | Unit tests validating generated SQL against `internal/sqlgrammar` and testing `SHOW` result parsing. |
