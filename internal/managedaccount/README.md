# internal/managedaccount

> SQL builders, SHOW parsers, and execution helpers for Snowflake Managed (Reader) Accounts.

## Responsibility

Implements pure DDL builders, result parsers, and live Snowflake helpers for managing reader accounts (`SHOW MANAGED ACCOUNTS`, `CREATE MANAGED ACCOUNT … TYPE = READER`, and `DROP MANAGED ACCOUNT`).

## Key files

- `doc.go` — package doc comment and `// thaw:domain: Object Browser & Administration`.
- `managedaccount.go` — `ManagedAccountRow`, `CreateParams`, `BuildCreateSQL`, `BuildDropSQL`, `ParseShowResult`, and live `List` / `Create` / `Drop` helpers.
- `managedaccount_test.go` — unit tests covering builders, error paths, SHOW parsing (both modern `account_name`/`account_locator`/`account_url` and legacy `name`/`locator`/`url` column names), and `internal/sqlgrammar` validation.
