# internal/networkpolicy

> SQL builders and result parsers for Snowflake `NETWORK POLICY` objects.

## Responsibility

Provides pure DDL builders (`CREATE`, `ALTER` list/comment/rename, `DROP`, `DESCRIBE`) and parsers for `SHOW NETWORK POLICIES`, `DESCRIBE NETWORK POLICY`, and `SHOW NETWORK RULES IN ACCOUNT` (used to populate `ALLOWED_NETWORK_RULE_LIST` / `BLOCKED_NETWORK_RULE_LIST` pickers).

## Key Functions

- `BuildCreateSQL`, `BuildAlterListSQL`, `BuildAlterCommentSQL`, `BuildRenameSQL`, `BuildDropSQL`, `BuildDescribeSQL`
- `ParseShowResult`, `ParseDescribeResult`, `ParseNetworkRulesResult`
- Live helpers: `List`, `ListAccountNetworkRules`, `Describe`, `Create`, `AlterList`, `AlterComment`, `Rename`, `Drop`
