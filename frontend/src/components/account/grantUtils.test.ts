// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect } from "vitest";
import type * as grants from "../../../bindings/thaw/internal/grants/models";
import {
  buildRevokeParamsFromGrant,
  formatFutureContainer,
  formatGrantTime,
  formatObjectTargetLabel,
  isChildRoleMembership,
  isDatabaseRoleUsageParams,
  isRevocablePrivilege,
  partitionRoleGrantsToRole,
  userHasGrantedRole,
} from "./grantUtils";

function makeGrant(overrides: Partial<grants.PrivilegeGrant> = {}): grants.PrivilegeGrant {
  return {
    createdOn: "2026-01-01T12:34:56Z",
    privilege: "SELECT",
    grantedOn: "TABLE",
    objectName: "DB.PUBLIC.ORDERS",
    grantedTo: "ROLE",
    granteeName: "ANALYST",
    grantOption: false,
    grantedBy: "SYSADMIN",
    isFuture: false,
    ...overrides,
  };
}

describe("grantUtils", () => {
  it("classifies child role memberships vs object privileges", () => {
    const child = makeGrant({ privilege: "USAGE", grantedOn: "ROLE", objectName: "READER" });
    const roleOwnership = makeGrant({ privilege: "OWNERSHIP", grantedOn: "ROLE", objectName: "READER" });
    const tableSelect = makeGrant({ privilege: "SELECT", grantedOn: "TABLE", objectName: "DB.S.T" });
    const futureRole = makeGrant({ privilege: "USAGE", grantedOn: "ROLE", isFuture: true });

    expect(isChildRoleMembership(child)).toBe(true);
    expect(isChildRoleMembership(roleOwnership)).toBe(false);
    expect(isChildRoleMembership(tableSelect)).toBe(false);
    expect(isChildRoleMembership(futureRole)).toBe(false);

    const { childRoles, privileges } = partitionRoleGrantsToRole([child, roleOwnership, tableSelect]);
    expect(childRoles).toEqual([child]);
    expect(privileges).toEqual([roleOwnership, tableSelect]);
  });

  it("marks OWNERSHIP as non-revocable and other privileges as revocable", () => {
    expect(isRevocablePrivilege(makeGrant({ privilege: "OWNERSHIP" }))).toBe(false);
    expect(isRevocablePrivilege(makeGrant({ privilege: "ownership" }))).toBe(false);
    expect(isRevocablePrivilege(makeGrant({ privilege: "SELECT" }))).toBe(true);
  });

  it("checks whether a user holds a granted default role (including implicit PUBLIC and exact case)", () => {
    const granted: grants.RoleGrant[] = [
      { createdOn: "", role: "ANALYST", grantedTo: "USER", granteeName: "JANE", grantedBy: "SECURITYADMIN" },
      { createdOn: "", role: "MyMixedRole", grantedTo: "USER", granteeName: "JANE", grantedBy: "SECURITYADMIN" },
    ];
    expect(userHasGrantedRole([], "PUBLIC")).toBe(true);
    expect(userHasGrantedRole(granted, "")).toBe(true);
    expect(userHasGrantedRole(granted, "PUBLIC")).toBe(true);
    expect(userHasGrantedRole(granted, "public")).toBe(false);
    expect(userHasGrantedRole(granted, "ANALYST")).toBe(true);
    expect(userHasGrantedRole(granted, "analyst")).toBe(false);
    expect(userHasGrantedRole(granted, "MyMixedRole")).toBe(true);
    expect(userHasGrantedRole(granted, "SYSADMIN")).toBe(false);
  });

  it("detects DATABASE ROLE membership revoke params", () => {
    const dbRoleRow = makeGrant({
      privilege: "USAGE",
      grantedOn: "DATABASE ROLE",
      objectName: "MY_DB.READER",
      granteeName: "ANALYST",
    });
    const params = buildRevokeParamsFromGrant(dbRoleRow, {
      granteeFallbackKind: "ROLE",
      granteeFallbackName: "ANALYST",
    });
    expect(isDatabaseRoleUsageParams(params)).toBe(true);

    const tableParams = buildRevokeParamsFromGrant(makeGrant());
    expect(isDatabaseRoleUsageParams(tableParams)).toBe(false);
  });

  it("builds revoke params for regular object grants using explicitTarget or rawName", () => {
    const row = makeGrant({ privilege: "INSERT", grantOption: true, granteeName: "WRITER" });
    const explicit: grants.ObjectTarget = {
      objectType: "TABLE",
      database: "DB",
      schema: "PUBLIC",
      name: "ORDERS",
      args: "",
      rawName: "",
    };

    const withExplicit = buildRevokeParamsFromGrant(row, {
      explicitTarget: explicit,
      grantOptionOnly: true,
      cascadeMode: "CASCADE",
    });
    expect(withExplicit.isFuture).toBe(false);
    expect(withExplicit.privileges).toEqual(["INSERT"]);
    expect(withExplicit.target).toEqual(explicit);
    expect(withExplicit.granteeName).toBe("WRITER");
    expect(withExplicit.grantOptionOnly).toBe(true);
    expect(withExplicit.cascadeMode).toBe("CASCADE");

    const fromRoleView = buildRevokeParamsFromGrant(
      makeGrant({ grantedTo: "", granteeName: "", grantedOn: "DYNAMIC TABLE", objectName: "DB.S.DT1" }),
      { granteeFallbackKind: "ROLE", granteeFallbackName: "ENG" },
    );
    expect(fromRoleView.target.rawName).toBe("DB.S.DT1");
    expect(fromRoleView.target.objectType).toBe("DYNAMIC TABLE");
    expect(fromRoleView.granteeKind).toBe("ROLE");
    expect(fromRoleView.granteeName).toBe("ENG");
  });

  it("builds revoke params for future grants at database and schema scope", () => {
    const futureRow = makeGrant({
      isFuture: true,
      privilege: "SELECT",
      grantedOn: "TABLE",
      objectName: "DB.PUBLIC.<TABLE>",
      futureScope: "SCHEMA",
      futureDb: "DB",
      futureSchema: "PUBLIC",
      granteeName: "ANALYST",
    });

    const params = buildRevokeParamsFromGrant(futureRow, { grantOptionOnly: false });
    expect(params.isFuture).toBe(true);
    expect(params.futureScope).toBe("SCHEMA");
    expect(params.futureObjectType).toBe("TABLE");
    expect(params.target.database).toBe("DB");
    expect(params.target.schema).toBe("PUBLIC");
    expect(params.cascadeMode).toBe("");
    expect(formatFutureContainer(futureRow)).toBe("DB.PUBLIC");
  });

  it("formats object target labels and timestamps", () => {
    expect(formatObjectTargetLabel({
      objectType: "ACCOUNT", database: "", schema: "", name: "", args: "", rawName: "",
    })).toBe("ACCOUNT");
    expect(formatObjectTargetLabel({
      objectType: "DATABASE", database: "PROD", schema: "", name: "", args: "", rawName: "",
    })).toBe("PROD");
    expect(formatObjectTargetLabel({
      objectType: "SCHEMA", database: "PROD", schema: "CORE", name: "", args: "", rawName: "",
    })).toBe("PROD.CORE");
    expect(formatObjectTargetLabel({
      objectType: "FUNCTION", database: "PROD", schema: "CORE", name: "CALC", args: "NUMBER", rawName: "",
    })).toBe("PROD.CORE.CALC(NUMBER)");
    expect(formatGrantTime("2026-04-15T09:30:45Z")).toBe("2026-04-15 09:30");
    expect(formatGrantTime("")).toBe("");
  });
});
