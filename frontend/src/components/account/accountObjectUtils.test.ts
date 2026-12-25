// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, it, expect, vi } from "vitest";

// ObjectNameCaseControl loads reserved keywords on module import; mock the
// Wails binding so tests run cleanly in Node without a Wails runtime.
vi.mock("../../../bindings/thaw/internal/sqleditor/service", () => ({
  GetSnowflakeKeywords: () => Promise.resolve(["SELECT", "ROLE", "TABLE"]),
}));

import {
  ACCOUNT_POLICY_KINDS,
  accountPolicyKindLabel,
  addLocation,
  addTrigger,
  baseUrlPlaceholder,
  buildGroupObjectsAlterParams,
  buildNotifyUsersAlterPayload,
  buildScheduleAlterPayload,
  buildTriggersAlterPayload,
  connectionActions,
  connectionRowKey,
  emptyStorageLocation,
  extractProvisionedThroughputDefaults,
  extractProvisionedThroughputState,
  failoverGroupActions,
  formatAccountExportSummary,
  formatApplicationPackageSubtitle,
  formatApplicationSubtitle,
  formatAvailableListingSubtitle,
  formatConnectionSubtitle,
  formatGroupSubtitle,
  formatListingSubtitle,
  formatManagedAccountSubtitle,
  formatNetworkPolicyCounts,
  formatPostgresInstanceSubtitle,
  groupRowKey,
  isCaseSensitiveIdent,
  isS3Family,
  maskManagedAccountPreviewParams,
  objectsPreloadWarnings,
  parseNotifyUsersCell,
  quoteQualifiedIdent,
  removeLocationAt,
  removeTriggerAt,
  replicationGroupActions,
  resolvedIdentName,
  sortTopologyRows,
  switchLocationProvider,
  updateLocationAt,
  updateTriggerAt,
} from "./accountObjectUtils";

describe("resolvedIdentName", () => {
  it("folds bare unquoted identifiers to uppercase", () => {
    expect(resolvedIdentName("analyst_role", false)).toBe("ANALYST_ROLE");
    expect(resolvedIdentName("  my_np_1  ", false)).toBe("MY_NP_1");
  });

  it("preserves exact case when caseSensitive is true", () => {
    expect(resolvedIdentName("MixedRole", true)).toBe("MixedRole");
  });

  it("preserves exact case when name requires quoting even if caseSensitive is false", () => {
    expect(resolvedIdentName("my role", false)).toBe("my role");
    expect(resolvedIdentName("my-policy", false)).toBe("my-policy");
    expect(resolvedIdentName("123_role", false)).toBe("123_role");
  });

  it("preserves exact case for reserved keywords when caseSensitive is false", () => {
    expect(resolvedIdentName("select", false)).toBe("select");
  });

  it("returns empty string for blank input", () => {
    expect(resolvedIdentName("   ", false)).toBe("");
  });
});

describe("external volume storage-location helpers", () => {
  it("adds, updates, and removes locations while keeping at least one", () => {
    const initial = [emptyStorageLocation(1)];
    expect(initial[0].name).toBe("loc_1");
    expect(initial[0].storageProvider).toBe("S3");

    // Cannot remove the only location
    expect(removeLocationAt(initial, 0)).toHaveLength(1);

    const two = addLocation(initial);
    expect(two).toHaveLength(2);
    expect(two[1].name).toBe("loc_2");

    const updated = updateLocationAt(two, 1, {
      ...two[1],
      name: "gcs_primary",
      storageProvider: "GCS",
      storageBaseUrl: "gcs://bucket/path/",
    });
    expect(updated[1].name).toBe("gcs_primary");
    expect(updated[0].name).toBe("loc_1");

    const afterRemove = removeLocationAt(updated, 0);
    expect(afterRemove).toHaveLength(1);
    expect(afterRemove[0].name).toBe("gcs_primary");
  });

  it("resets encryption and KMS key when switching provider", () => {
    const loc = {
      ...emptyStorageLocation(1),
      storageProvider: "S3",
      encryptionType: "AWS_SSE_KMS",
      kmsKeyId: "arn:aws:kms:us-east-1:123:key/abc",
    };
    const switched = switchLocationProvider(loc, "AZURE");
    expect(switched.storageProvider).toBe("AZURE");
    expect(switched.encryptionType).toBe("");
    expect(switched.kmsKeyId).toBe("");
  });

  it("identifies S3 family providers and returns matching URL placeholders", () => {
    expect(isS3Family("S3")).toBe(true);
    expect(isS3Family("S3GOV")).toBe(true);
    expect(isS3Family("S3CHINA")).toBe(true);
    expect(isS3Family("S3COMPAT")).toBe(false);
    expect(isS3Family("GCS")).toBe(false);
    expect(isS3Family("AZURE")).toBe(false);

    expect(baseUrlPlaceholder("S3")).toContain("s3://");
    expect(baseUrlPlaceholder("S3COMPAT")).toContain("s3compat://");
    expect(baseUrlPlaceholder("GCS")).toContain("gcs://");
    expect(baseUrlPlaceholder("AZURE")).toContain("azure://");
  });
});

describe("resource monitor trigger & alter payload helpers", () => {
  it("adds, updates, and removes triggers immutably", () => {
    const t0 = addTrigger([]);
    expect(t0).toEqual([{ threshold: 75, action: "NOTIFY" }]);

    const t1 = addTrigger(t0);
    const t2 = updateTriggerAt(t1, 1, { threshold: 100, action: "SUSPEND" });
    expect(t2).toEqual([
      { threshold: 75, action: "NOTIFY" },
      { threshold: 100, action: "SUSPEND" },
    ]);

    expect(removeTriggerAt(t2, 0)).toEqual([{ threshold: 100, action: "SUSPEND" }]);
  });

  it("parses comma-separated notify_users cells", () => {
    expect(parseNotifyUsersCell("")).toEqual([]);
    expect(parseNotifyUsersCell("ALICE, BOB , CHARLIE")).toEqual(["ALICE", "BOB", "CHARLIE"]);
  });

  it("omits unchanged schedule fields and avoids re-sending START_TIMESTAMP under KEEP", () => {
    const current = {
      name: "RM_PROD",
      frequency: "MONTHLY",
      endTime: "2026-12-31 00:00:00.000 -0800",
    };

    // Unchanged draft returns null (Save button disabled)
    expect(
      buildScheduleAlterPayload(current, {
        frequency: "MONTHLY",
        startMode: "KEEP",
        startCustom: "",
        endTimestamp: "2026-12-31 00:00:00.000 -0800",
      }),
    ).toBeNull();

    // Changing only FREQUENCY omits START_TIMESTAMP and unchanged END_TIMESTAMP
    const freqOnly = buildScheduleAlterPayload(current, {
      frequency: "WEEKLY",
      startMode: "KEEP",
      startCustom: "",
      endTimestamp: "2026-12-31 00:00:00.000 -0800",
    });
    expect(freqOnly).not.toBeNull();
    expect(freqOnly?.frequency).toBe("WEEKLY");
    expect(freqOnly?.startTimestamp).toBe("");
    expect(freqOnly?.endTimestamp).toBe("");

    // Explicitly choosing IMMEDIATELY sends START_TIMESTAMP = IMMEDIATELY
    const withImm = buildScheduleAlterPayload(current, {
      frequency: "MONTHLY",
      startMode: "IMMEDIATELY",
      startCustom: "",
      endTimestamp: "",
    });
    expect(withImm?.startTimestamp).toBe("IMMEDIATELY");
    expect(withImm?.frequency).toBe("");
    expect(withImm?.endTimestamp).toBe("");

    // Custom timestamp + new end timestamp
    const withCustom = buildScheduleAlterPayload(current, {
      frequency: "DAILY",
      startMode: "CUSTOM",
      startCustom: "2027-01-01 00:00",
      endTimestamp: "2027-06-01 00:00",
    });
    expect(withCustom?.frequency).toBe("DAILY");
    expect(withCustom?.startTimestamp).toBe("2027-01-01 00:00");
    expect(withCustom?.endTimestamp).toBe("2027-06-01 00:00");
  });

  it("builds notify users and triggers alter payloads", () => {
    const cleared = buildNotifyUsersAlterPayload("RM1", []);
    expect(cleared.updateNotifyUsers).toBe(true);
    expect(cleared.notifyUsers).toEqual([]);
    expect(cleared.updateTriggers).toBe(false);

    const tr = buildTriggersAlterPayload("RM1", [{ threshold: 90, action: "NOTIFY" }]);
    expect(tr.updateTriggers).toBe(true);
    expect(tr.triggers).toEqual([{ threshold: 90, action: "NOTIFY" }]);
    expect(tr.updateNotifyUsers).toBe(false);
  });
});

describe("formatNetworkPolicyCounts", () => {
  it("formats rule and IP counts compactly", () => {
    expect(
      formatNetworkPolicyCounts({
        name: "NP1",
        createdOn: "",
        comment: "",
        entriesInAllowedNetworkRules: "2",
        entriesInBlockedNetworkRules: "1",
        entriesInAllowedIpList: "3",
        entriesInBlockedIpList: "0",
      }),
    ).toBe("rules: +2/-1 · IPs: +3/-0");

    expect(
      formatNetworkPolicyCounts({
        name: "EMPTY",
        createdOn: "",
        comment: "",
        entriesInAllowedNetworkRules: "0",
        entriesInBlockedNetworkRules: "0",
        entriesInAllowedIpList: "0",
        entriesInBlockedIpList: "0",
      }),
    ).toBe("no rules/IPs");
  });
});


describe("Phase 2 replication, connection, and managed account helpers", () => {
  it("builds unique row keys across org/account/name", () => {
    expect(groupRowKey({ organizationName: "ORG", accountName: "PROD", name: "FG1" })).toBe("ORG.PROD.FG1");
    expect(connectionRowKey({ organizationName: "ORG", accountName: "DR", name: "C1" })).toBe("ORG.DR.C1");
  });

  it("formats failover/replication group subtitles", () => {
    expect(
      formatGroupSubtitle({
        isPrimary: true,
        accountName: "PROD",
        objectTypes: ["DATABASES", "ROLES"],
        replicationSchedule: "10 MINUTE",
        secondaryState: "",
      }),
    ).toBe("PRIMARY · PROD · 2 types · 10 MINUTE");

    expect(
      formatGroupSubtitle({
        isPrimary: false,
        accountName: "DR",
        objectTypes: ["DATABASES"],
        replicationSchedule: "",
        secondaryState: "SUSPENDED",
      }),
    ).toBe("SECONDARY · DR · 1 type · SUSPENDED");
  });

  it("formats connection subtitles", () => {
    expect(
      formatConnectionSubtitle({
        isPrimary: true,
        accountName: "PROD",
        snowflakeRegion: "AWS_US_WEST_2",
        failoverAllowedToAccounts: ["ORG.DR1", "ORG.DR2"],
      }),
    ).toBe("PRIMARY · PROD · AWS_US_WEST_2 · 2 failover targets");

    expect(
      formatConnectionSubtitle({
        isPrimary: false,
        accountName: "DR1",
        snowflakeRegion: "AWS_US_EAST_1",
        failoverAllowedToAccounts: [],
      }),
    ).toBe("SECONDARY · DR1 · AWS_US_EAST_1");
  });

  it("formats managed account subtitles and masks admin password in preview", () => {
    expect(
      formatManagedAccountSubtitle({ cloud: "AWS", region: "US_WEST_2", accountLocator: "XY123" }),
    ).toBe("AWS · US_WEST_2 · XY123");
    expect(
      formatManagedAccountSubtitle({ cloud: "", region: "", accountLocator: "" }),
    ).toBe("READER");

    const masked = maskManagedAccountPreviewParams({
      name: "reader_1",
      caseSensitive: false,
      adminName: "admin",
      adminPassword: "super-secret-password",
      comment: "partner",
    });
    expect(masked.adminPassword).toBe("********");
    expect(
      maskManagedAccountPreviewParams({
        name: "reader_1",
        caseSensitive: false,
        adminName: "admin",
        adminPassword: "",
        comment: "",
      }).adminPassword,
    ).toBe("");
  });
});

describe("Phase 2 local/remote & primary/secondary action gating", () => {
  it("disables all mutating failover group actions on remote rows", () => {
    expect(failoverGroupActions({ isLocal: false, isPrimary: true })).toEqual({
      canEditPrimary: false,
      canRefresh: false,
      canSuspendResume: false,
      canPromote: false,
      canRename: false,
      canDrop: false,
    });
    expect(failoverGroupActions({ isLocal: false, isPrimary: false })).toEqual({
      canEditPrimary: false,
      canRefresh: false,
      canSuspendResume: false,
      canPromote: false,
      canRename: false,
      canDrop: false,
    });
  });

  it("gates local failover group actions strictly by primary vs secondary role", () => {
    expect(failoverGroupActions({ isLocal: true, isPrimary: true })).toEqual({
      canEditPrimary: true,
      canRefresh: false,
      canSuspendResume: false,
      canPromote: false,
      canRename: true,
      canDrop: true,
    });
    expect(failoverGroupActions({ isLocal: true, isPrimary: false })).toEqual({
      canEditPrimary: false,
      canRefresh: true,
      canSuspendResume: true,
      canPromote: true,
      canRename: true,
      canDrop: true,
    });
  });

  it("disables mutating replication group actions on remote rows and gates by role locally", () => {
    expect(replicationGroupActions({ isLocal: false, isPrimary: false })).toEqual({
      canEditPrimary: false,
      canRefresh: false,
      canSuspendResume: false,
      canRename: false,
      canDrop: false,
    });
    expect(replicationGroupActions({ isLocal: true, isPrimary: true })).toEqual({
      canEditPrimary: true,
      canRefresh: false,
      canSuspendResume: false,
      canRename: true,
      canDrop: true,
    });
    expect(replicationGroupActions({ isLocal: true, isPrimary: false })).toEqual({
      canEditPrimary: false,
      canRefresh: true,
      canSuspendResume: true,
      canRename: true,
      canDrop: true,
    });
  });

  it("disables mutating connection actions on remote rows and gates by role locally", () => {
    expect(connectionActions({ isLocal: false, isPrimary: true })).toEqual({
      canEditFailover: false,
      canPromote: false,
      canEditComment: false,
      canDrop: false,
    });
    expect(connectionActions({ isLocal: false, isPrimary: false })).toEqual({
      canEditFailover: false,
      canPromote: false,
      canEditComment: false,
      canDrop: false,
    });
    expect(connectionActions({ isLocal: true, isPrimary: true })).toEqual({
      canEditFailover: true,
      canPromote: false,
      canEditComment: true,
      canDrop: true,
    });
    expect(connectionActions({ isLocal: true, isPrimary: false })).toEqual({
      canEditFailover: false,
      canPromote: true,
      canEditComment: true,
      canDrop: true,
    });
  });

  it("sorts topology rows by name with the local account row first", () => {
    const sorted = sortTopologyRows([
      { name: "FG_B", isLocal: false, accountName: "AAA" },
      { name: "FG_A", isLocal: false, accountName: "AAA" },
      { name: "FG_A", isLocal: true, accountName: "ZZZ" },
      { name: "FG_A", isLocal: false, accountName: "MMM" },
    ]);
    expect(sorted.map((r) => `${r.name}:${r.accountName}:${r.isLocal}`)).toEqual([
      "FG_A:ZZZ:true",
      "FG_A:AAA:false",
      "FG_A:MMM:false",
      "FG_B:AAA:false",
    ]);
  });

  it("surfaces object pre-load warnings only for included object types", () => {
    expect(
      objectsPreloadWarnings(["DATABASES"], {
        databasesError: "access denied",
        sharesError: "group has no shares",
      }),
    ).toEqual(["Could not pre-load ALLOWED_DATABASES: access denied"]);

    expect(
      objectsPreloadWarnings(["ROLES"], {
        databasesError: "ignored",
        sharesError: "ignored",
      }),
    ).toEqual([]);

    expect(
      objectsPreloadWarnings(["DATABASES", "SHARES"], {
        databasesError: "err1",
        sharesError: "err2",
      }),
    ).toEqual([
      "Could not pre-load ALLOWED_DATABASES: err1",
      "Could not pre-load ALLOWED_SHARES: err2",
    ]);
  });
});

describe("buildGroupObjectsAlterParams", () => {
  it("skips rewriting unchanged ALLOWED_DATABASES/ALLOWED_SHARES on unrelated OBJECT_TYPES edits", () => {
    const res = buildGroupObjectsAlterParams({
      name: "FG1",
      initialObjectTypes: ["DATABASES", "SHARES"],
      objectTypes: ["DATABASES", "SHARES", "ROLES"],
      initialDatabases: ["DB1"],
      allowedDatabases: ["DB1"],
      initialShares: ["S1"],
      allowedShares: ["S1"],
      initialIntegrationTypes: [],
      allowedIntegrationTypes: [],
      updateExternalVolumes: false,
      allowedExternalVolumes: [],
    });
    expect(res.updateObjectTypes).toBe(true);
    expect(res.updateAllowedDatabases).toBe(false);
    expect(res.updateAllowedShares).toBe(false);
    expect(res.updateAllowedIntegrationTypes).toBe(false);
  });

  it("includes ALLOWED_DATABASES when changed or newly added to OBJECT_TYPES", () => {
    const edited = buildGroupObjectsAlterParams({
      name: "FG1",
      initialObjectTypes: ["DATABASES"],
      objectTypes: ["DATABASES"],
      initialDatabases: ["DB1"],
      allowedDatabases: ["DB1", "sales_db"],
      initialShares: [],
      allowedShares: [],
      initialIntegrationTypes: [],
      allowedIntegrationTypes: [],
      updateExternalVolumes: false,
      allowedExternalVolumes: [],
    });
    expect(edited.updateAllowedDatabases).toBe(true);

    const newlyAdded = buildGroupObjectsAlterParams({
      name: "FG1",
      initialObjectTypes: ["ROLES"],
      objectTypes: ["ROLES", "DATABASES", "INTEGRATIONS"],
      initialDatabases: [],
      allowedDatabases: ["sales_db"],
      initialShares: [],
      allowedShares: [],
      initialIntegrationTypes: [],
      allowedIntegrationTypes: ["SECURITY INTEGRATIONS"],
      updateExternalVolumes: false,
      allowedExternalVolumes: [],
    });
    expect(newlyAdded.updateAllowedDatabases).toBe(true);
    expect(newlyAdded.updateAllowedIntegrationTypes).toBe(true);
  });
});

describe("Phase 3 formatters & account export summary", () => {
  it("formats subtitles for applications, packages, listings, and Postgres instances", () => {
    expect(formatApplicationSubtitle({ sourceType: "APP_PACKAGE", source: "MY_PKG", upgradeState: "COMPLETE" }))
      .toBe("MY_PKG · COMPLETE");
    expect(formatApplicationPackageSubtitle({ owner: "ACCOUNTADMIN", retentionTime: "7", comment: "prod" }))
      .toBe("ACCOUNTADMIN · 7d retention · prod");
    expect(formatListingSubtitle({ title: "Sales Feed", isApplication: false, distribution: "EXTERNAL", owner: "ADMIN" }))
      .toBe("Sales Feed · EXTERNAL");
    expect(formatAvailableListingSubtitle({ profile: "Acme", globalName: "GZ123", isApplication: true, isPrivate: true }))
      .toBe("Acme · App · Private · GZ123");
    expect(formatPostgresInstanceSubtitle({ computeFamily: "STANDARD_M", storageSizeGb: "100", postgresVersion: "17" }))
      .toBe("STANDARD_M · 100 GB · PG 17");
  });

  it("extracts provisioned throughput state and replace defaults from DESCRIBE pairs", () => {
    const pairs = [
      { key: "CLOUD_PROVIDER", value: "AWS" },
      { key: "MODEL", value: "llama3.1-70b" },
      { key: "PTUS", value: "10" },
      { key: "TERM_START", value: "2026-06-01" },
      { key: "TERM_END", value: "2026-07-01" },
      { key: "STATUS", value: "ACTIVE" },
    ];
    expect(extractProvisionedThroughputState(pairs)).toBe("ACTIVE");
    expect(extractProvisionedThroughputDefaults("PTU_PROD", pairs)).toEqual({
      name: "PTU_PROD",
      orReplace: true,
      caseSensitive: false,
      cloudProvider: "aws",
      model: "llama3.1-70b",
      ptus: "10",
      termStart: "2026-06-01",
      termEnd: "2026-07-01",
    });
    expect(extractProvisionedThroughputDefaults("db.sch.ptu_1", pairs).caseSensitive).toBe(false);
    // Lowercase typed name resolved under Snowflake case-folding: Replace must
    // keep caseSensitive=false so it replaces CORTEX_PROD instead of creating a
    // second billed reservation named "cortex_prod".
    expect(extractProvisionedThroughputDefaults("cortex_prod", pairs)).toMatchObject({
      name: "cortex_prod",
      orReplace: true,
      caseSensitive: false,
    });
    // Explicitly quoted case-sensitive reference stays quoted as-is.
    expect(extractProvisionedThroughputDefaults('"myPtu"', pairs)).toMatchObject({
      name: '"myPtu"',
      orReplace: true,
      caseSensitive: false,
    });
  });

  it("maps every account policy kind to a human label", () => {
    expect(ACCOUNT_POLICY_KINDS.length).toBe(7);
    expect(accountPolicyKindLabel("NETWORK")).toBe("Network");
    expect(accountPolicyKindLabel("AUTHENTICATION")).toBe("Authentication");
    expect(accountPolicyKindLabel("MAINTENANCE")).toBe("Maintenance");
  });

  it("formats AccountExportResult summaries cleanly", () => {
    expect(formatAccountExportSummary({
      roles: 0,
      warehouses: 0,
      users: 0,
      resourceMonitors: 0,
      networkPolicies: 0,
      externalVolumes: 0,
      integrations: 0,
      failoverGroups: 0,
      replicationGroups: 0,
      connections: 0,
      applicationPackages: 0,
      postgresInstances: 0,
    })).toBe("0 account objects exported.");

    expect(formatAccountExportSummary({
      roles: 3,
      warehouses: 1,
      users: 2,
      resourceMonitors: 1,
      networkPolicies: 2,
      externalVolumes: 1,
      integrations: 0,
      failoverGroups: 1,
      replicationGroups: 0,
      connections: 1,
      applicationPackages: 0,
      postgresInstances: 1,
    })).toBe(
      "3 roles, 1 warehouse, 2 users, 1 resource monitor, 2 network policies, 1 external volume, 1 failover group, 1 connection, 1 Postgres instance exported.",
    );
  });

  it("detects case-sensitive identifiers and quotes qualified SHOW names", () => {
    expect(isCaseSensitiveIdent("MY_PT")).toBe(false);
    expect(isCaseSensitiveIdent("my_pt")).toBe(true);
    expect(isCaseSensitiveIdent("MyPt")).toBe(true);
    expect(isCaseSensitiveIdent("my-pt")).toBe(true);

    expect(quoteQualifiedIdent("myPkg")).toBe('"myPkg"');
    expect(quoteQualifiedIdent("my-pkg")).toBe('"my-pkg"');
    expect(quoteQualifiedIdent("ORG.ACCT.MyShare")).toBe('"ORG"."ACCT"."MyShare"');
    expect(quoteQualifiedIdent('ORG.ACCT."MyShare"')).toBe('"ORG"."ACCT"."MyShare"');
  });
});
