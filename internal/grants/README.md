# internal/grants

> Pure SQL builders, result parsers, and live execution helpers for Snowflake access management (roles, object/account privileges, and future grants).

## Responsibility

Provides the backend logic for viewing, granting, and revoking Snowflake roles and privileges without any implicit side-effect statements (one UI action = one explicit SQL statement):

- **Role memberships**: `SHOW GRANTS TO USER`, `SHOW GRANTS OF ROLE`, `GRANT ROLE … TO { USER | ROLE }`, `REVOKE ROLE … FROM { USER | ROLE }`.
- **Object & account privileges**: `SHOW GRANTS ON ACCOUNT`, `SHOW GRANTS ON <object_type> <object>`, `SHOW GRANTS TO ROLE`, `GRANT <privileges> ON … TO ROLE … [WITH GRANT OPTION]`, `REVOKE [GRANT OPTION FOR] <privileges> ON … FROM ROLE … [CASCADE | RESTRICT]`.
- **Future grants**: `SHOW FUTURE GRANTS IN DATABASE|SCHEMA`, `SHOW FUTURE GRANTS TO ROLE`, `GRANT/REVOKE <privileges> ON FUTURE <plural_type> IN DATABASE|SCHEMA …`.
- **Privilege catalog**: canonical allowlist of Snowflake securable object types, their plural forms for future grants, and documented privileges per object type (`ObjectTypeSpecs`).

## Key Functions

- `ObjectTypeSpecs`, `NormalizeObjectType`
- Builders: `BuildShowGrantsToUserSQL`, `BuildShowGrantsOfRoleSQL`, `BuildShowGrantsToRoleSQL`, `BuildShowFutureGrantsToRoleSQL`, `BuildShowGrantsOnObjectSQL`, `BuildShowFutureGrantsInContainerSQL`, `BuildGrantRoleSQL`, `BuildRevokeRoleSQL`, `BuildGrantPrivilegeSQL`, `BuildRevokePrivilegeSQL`
- Parsers: `ParseRoleGrants`, `ParsePrivilegeGrants`, `ParseFutureGrantScope`
- Live helpers: `ShowGrantsToUser`, `ShowGrantsOfRole`, `ShowGrantsToRole`, `ShowFutureGrantsToRole`, `ShowGrantsOnObject`, `ShowFutureGrantsInContainer`, `GrantRole`, `RevokeRole`, `GrantPrivilege`, `RevokePrivilege`

## Gotchas

- `SHOW FUTURE GRANTS` returns `grant_on` and `grant_to` columns instead of `granted_on` and `granted_to`; `ParsePrivilegeGrants` checks both column spellings.
- `SHOW GRANTS` often returns underscored object types (e.g. `DYNAMIC_TABLE`, `MASKING_POLICY`, `DATABASE_ROLE`); `NormalizeObjectType` maps them to Snowflake's space-separated DDL keywords (`DYNAMIC TABLE`, `MASKING POLICY`, `DATABASE ROLE`). `USAGE` on `DATABASE ROLE` emits `GRANT/REVOKE DATABASE ROLE "<db>"."<role>" TO/FROM <grantee>`.
- Recent Snowflake versions include parameter names and `DEFAULT` values in callable names from `SHOW GRANTS TO ROLE` (e.g. `DB.S."FN(X NUMBER, Y VARCHAR):NUMBER"`); `formatRawCallableRef` strips leading parameter names and defaults so `GRANT/REVOKE ON FUNCTION/PROCEDURE` receives the required types-only signature.
- `OWNERSHIP` is rejected with action-specific errors in both `BuildGrantPrivilegeSQL` and `BuildRevokePrivilegeSQL` (ownership must be transferred with `GRANT OWNERSHIP`).
