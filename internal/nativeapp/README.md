# internal/nativeapp

> Snowflake Native App Framework domain package: `APPLICATION` and `APPLICATION PACKAGE` SQL builders, parsers, and executors.

## Responsibility

Owns SQL generation, `SHOW` / `DESCRIBE` result parsing, and live DDL execution for Snowflake **Applications** (`SHOW` / `DESCRIBE` / `CREATE` / `ALTER` / `UPGRADE` / `DROP APPLICATION`) and **Application Packages** (`SHOW` / `DESCRIBE` / `CREATE` / `ALTER` / `DROP APPLICATION PACKAGE`).

## Files

| File | Purpose |
|---|---|
| `doc.go` | Package doc and `// thaw:domain: Object Browser & Administration` annotation. |
| `nativeapp.go` | `ApplicationRow`, `ApplicationPackageRow`, `CreateApplicationParams`, `UpgradeApplicationParams`, `CreatePackageParams`, pure `Build*SQL` builders, `ParseShow*Result` / `ParseDescribeResult` parsers, and live execution wrappers. |
| `nativeapp_test.go` | Unit tests verifying all generated SQL statements against `internal/sqlgrammar` and `SHOW` parsers. |
