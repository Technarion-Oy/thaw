// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import type * as grants from "../../../bindings/thaw/internal/grants/models";

/**
 * Reports whether a SHOW GRANTS TO ROLE row represents a child-role membership
 * (`USAGE` on `ROLE`, i.e. `GRANT ROLE <child> TO ROLE <parent>`) rather than a
 * regular object privilege.
 */
export function isChildRoleMembership(g: grants.PrivilegeGrant): boolean {
  return (
    !g.isFuture &&
    g.grantedOn.trim().toUpperCase() === "ROLE" &&
    g.privilege.trim().toUpperCase() === "USAGE"
  );
}

/**
 * Splits SHOW GRANTS TO ROLE rows into child-role memberships (role hierarchy)
 * and object/account privilege grants.
 */
export function partitionRoleGrantsToRole(rows: grants.PrivilegeGrant[]): {
  childRoles: grants.PrivilegeGrant[];
  privileges: grants.PrivilegeGrant[];
} {
  const childRoles: grants.PrivilegeGrant[] = [];
  const privileges: grants.PrivilegeGrant[] = [];
  for (const r of rows) {
    if (isChildRoleMembership(r)) {
      childRoles.push(r);
    } else {
      privileges.push(r);
    }
  }
  return { childRoles, privileges };
}

/**
 * Reports whether a privilege row can be revoked via REVOKE.
 * Snowflake does not allow revoking OWNERSHIP (it must be transferred with
 * GRANT OWNERSHIP).
 */
export function isRevocablePrivilege(g: grants.PrivilegeGrant): boolean {
  return g.privilege.trim().toUpperCase() !== "OWNERSHIP";
}

/**
 * Reports whether a role name is held by a user.
 *
 * Snowflake grants the system role `PUBLIC` implicitly to every user and omits
 * it from `SHOW GRANTS TO USER`, so `PUBLIC` always counts as granted. Other
 * roles are compared by exact stored case because Snowflake returns canonical
 * identifier casing in both `SHOW USERS`/`DESCRIBE USER` and `SHOW GRANTS`.
 */
export function userHasGrantedRole(roleGrants: grants.RoleGrant[], roleName: string): boolean {
  const want = roleName.trim();
  if (!want || want === "PUBLIC") return true;
  return roleGrants.some((g) => g.role === want);
}

/**
 * Reports whether a PrivilegeGrantParams represents a DATABASE ROLE membership
 * (`USAGE` on `DATABASE ROLE`), which Snowflake expresses as
 * `GRANT/REVOKE DATABASE ROLE <db>.<role> TO/FROM ...` (without GRANT OPTION or
 * CASCADE/RESTRICT).
 */
export function isDatabaseRoleUsageParams(p: grants.PrivilegeGrantParams): boolean {
  if (p.isFuture) return false;
  const kind = p.target.objectType.trim().toUpperCase().replace(/_/g, " ");
  const privs = p.privileges ?? [];
  return kind === "DATABASE ROLE" && privs.length === 1 && privs[0].trim().toUpperCase() === "USAGE";
}

/**
 * Builds PrivilegeGrantParams to revoke a single PrivilegeGrant row returned by
 * SHOW GRANTS ON <object>, SHOW GRANTS TO ROLE, or SHOW FUTURE GRANTS.
 *
 * When `explicitTarget` is provided (from ObjectGrantsModal where the exact
 * structured database/schema/name/args are known), it is used for non-future
 * grants so callable signatures and quoted identifiers are preserved verbatim.
 */
export function buildRevokeParamsFromGrant(
  g: grants.PrivilegeGrant,
  opts?: {
    explicitTarget?: grants.ObjectTarget;
    granteeFallbackKind?: string;
    granteeFallbackName?: string;
    grantOptionOnly?: boolean;
    cascadeMode?: string;
  },
): grants.PrivilegeGrantParams {
  const granteeKind = g.grantedTo.trim() || opts?.granteeFallbackKind || "ROLE";
  const granteeName = g.granteeName.trim() || opts?.granteeFallbackName || "";

  if (g.isFuture) {
    const futureScope = (g.futureScope || "").toUpperCase() ||
      (opts?.explicitTarget?.objectType?.toUpperCase() === "SCHEMA" ? "SCHEMA" : "DATABASE");
    const db = g.futureDb || opts?.explicitTarget?.database || "";
    const schema = g.futureSchema || opts?.explicitTarget?.schema || "";
    return {
      privileges: [g.privilege],
      target: {
        objectType: g.grantedOn,
        database: db,
        schema,
        name: "",
        args: "",
        rawName: "",
      },
      granteeKind,
      granteeName,
      withGrantOption: false,
      grantOptionOnly: Boolean(opts?.grantOptionOnly),
      cascadeMode: "",
      isFuture: true,
      futureScope,
      futureObjectType: g.grantedOn,
    };
  }

  const target: grants.ObjectTarget = opts?.explicitTarget ?? {
    objectType: g.grantedOn,
    database: "",
    schema: "",
    name: "",
    args: "",
    rawName: g.objectName,
  };

  return {
    privileges: [g.privilege],
    target,
    granteeKind,
    granteeName,
    withGrantOption: false,
    grantOptionOnly: Boolean(opts?.grantOptionOnly),
    cascadeMode: opts?.cascadeMode ?? "",
    isFuture: false,
    futureScope: "",
    futureObjectType: "",
  };
}

/** Formats an ObjectTarget as a concise human-readable label for modal titles. */
export function formatObjectTargetLabel(target: grants.ObjectTarget): string {
  const kind = target.objectType.toUpperCase();
  if (kind === "ACCOUNT") return "ACCOUNT";
  if (kind === "DATABASE") return target.database || target.name || target.rawName;
  if (kind === "SCHEMA") {
    if (target.database && target.schema) return `${target.database}.${target.schema}`;
    return target.rawName || target.schema || target.name;
  }
  if (target.database && target.schema && target.name) {
    const base = `${target.database}.${target.schema}.${target.name}`;
    return target.args !== undefined && target.args !== "" ? `${base}(${target.args})` : base;
  }
  return target.name || target.rawName || kind;
}

/** Formats a future-grant container label (`DB` or `DB.SCHEMA`). */
export function formatFutureContainer(g: grants.PrivilegeGrant): string {
  if (g.futureScope === "SCHEMA" && g.futureDb && g.futureSchema) {
    return `${g.futureDb}.${g.futureSchema}`;
  }
  if (g.futureDb) return g.futureDb;
  return g.objectName;
}

/** Formats a timestamp cell cleanly (YYYY-MM-DD HH:MM) when ISO-like. */
export function formatGrantTime(ts: string): string {
  if (!ts) return "";
  const m = ts.match(/^(\d{4}-\d{2}-\d{2})[T ](\d{2}:\d{2})/);
  return m ? `${m[1]} ${m[2]}` : ts;
}
