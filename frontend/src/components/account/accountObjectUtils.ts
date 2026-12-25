// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import type * as ddl from "../../../bindings/thaw/internal/ddl/models";
import type * as externalvolume from "../../../bindings/thaw/internal/externalvolume/models";
import type * as failovergroup from "../../../bindings/thaw/internal/failovergroup/models";
import type * as listing from "../../../bindings/thaw/internal/listing/models";
import type * as managedaccount from "../../../bindings/thaw/internal/managedaccount/models";
import type * as nativeapp from "../../../bindings/thaw/internal/nativeapp/models";
import type * as networkpolicy from "../../../bindings/thaw/internal/networkpolicy/models";
import type * as postgresinstance from "../../../bindings/thaw/internal/postgresinstance/models";
import type * as provisionedthroughput from "../../../bindings/thaw/internal/provisionedthroughput/models";
import type * as replicationgroup from "../../../bindings/thaw/internal/replicationgroup/models";
import type * as resourcemonitor from "../../../bindings/thaw/internal/resourcemonitor/models";
import type * as sfconnection from "../../../bindings/thaw/internal/sfconnection/models";
import { needsQuoting } from "../shared/ObjectNameCaseControl";

// ── Identifier casing ─────────────────────────────────────────────────────────

/**
 * Returns the canonical Snowflake identifier name stored after a CREATE or
 * RENAME operation using `QuoteOrBare(raw, caseSensitive)`:
 * - When `caseSensitive` is true OR `raw` requires double-quoting (spaces,
 *   punctuation, leading digit, reserved keyword), Snowflake preserves exact
 *   case.
 * - Otherwise Snowflake folds the bare identifier to uppercase.
 */
export function resolvedIdentName(raw: string, caseSensitive: boolean): string {
  const trimmed = raw.trim();
  if (!trimmed) return "";
  return caseSensitive || needsQuoting(trimmed) ? trimmed : trimmed.toUpperCase();
}

/**
 * Returns true when an existing canonical Snowflake identifier from SHOW output
 * must be double-quoted to target the exact same object in CREATE OR REPLACE /
 * RENAME / FORK (any identifier that needs quoting or contains lowercase chars).
 */
export function isCaseSensitiveIdent(name: string): boolean {
  const trimmed = name.trim();
  if (!trimmed) return false;
  return needsQuoting(trimmed) || trimmed !== trimmed.toUpperCase();
}

/**
 * Quotes a 1-to-3 part Snowflake identifier coming from SHOW output so mixed-case
 * or punctuated names survive RenderQualifiedName without folding to uppercase.
 * Single-part names (the common case for packages/outbound shares) are wrapped
 * with double-quotes directly; dotted names (such as account-qualified inbound
 * shares) quote each segment.
 */
export function quoteQualifiedIdent(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return "";
  const quotePart = (p: string) => `"${p.replace(/"/g, '""')}"`;
  if (!trimmed.includes(".")) {
    return quotePart(trimmed);
  }
  return trimmed
    .split(".")
    .map((seg) => {
      const s = seg.trim();
      if (s.startsWith('"') && s.endsWith('"') && s.length >= 2) {
        return s;
      }
      return quotePart(s);
    })
    .join(".");
}

export const POSTGRES_APPLY_PROPERTIES = new Set([
  "computeFamily",
  "storageSizeGb",
  "postgresVersion",
  "postgresSettings",
]);

// ── External Volume storage-location helpers ──────────────────────────────────

export function emptyStorageLocation(index = 1): externalvolume.StorageLocation {
  return {
    name: `loc_${index}`,
    storageProvider: "S3",
    storageBaseUrl: "",
    storageAwsRoleArn: "",
    storageAwsAccessPointArn: "",
    storageAwsExternalId: "",
    azureTenantId: "",
    storageEndpoint: "",
    awsKeyId: "",
    awsSecretKey: "",
    encryptionType: "",
    kmsKeyId: "",
    usePrivatelinkEndpoint: false,
  };
}

export function isS3Family(provider: string): boolean {
  return provider === "S3" || provider === "S3GOV" || provider === "S3CHINA";
}

export function baseUrlPlaceholder(provider: string): string {
  switch (provider) {
    case "S3":       return "s3://my-bucket/iceberg/";
    case "S3GOV":    return "s3gov://my-bucket/iceberg/";
    case "S3CHINA":  return "s3china://my-bucket/iceberg/";
    case "S3COMPAT": return "s3compat://my-bucket/iceberg/";
    case "GCS":      return "gcs://my-bucket/iceberg/";
    case "AZURE":    return "azure://myaccount.blob.core.windows.net/mycontainer/";
    default:         return "s3://my-bucket/path/";
  }
}

export function switchLocationProvider(
  loc: externalvolume.StorageLocation,
  provider: string,
): externalvolume.StorageLocation {
  return {
    ...loc,
    storageProvider: provider,
    encryptionType: "",
    kmsKeyId: "",
  };
}

export function addLocation(
  locations: externalvolume.StorageLocation[],
): externalvolume.StorageLocation[] {
  return [...locations, emptyStorageLocation(locations.length + 1)];
}

export function updateLocationAt(
  locations: externalvolume.StorageLocation[],
  index: number,
  next: externalvolume.StorageLocation,
): externalvolume.StorageLocation[] {
  return locations.map((l, i) => (i === index ? next : l));
}

export function removeLocationAt(
  locations: externalvolume.StorageLocation[],
  index: number,
): externalvolume.StorageLocation[] {
  if (locations.length <= 1) return locations;
  return locations.filter((_, i) => i !== index);
}

// ── Resource Monitor helpers ──────────────────────────────────────────────────

export type StartTimestampMode = "KEEP" | "IMMEDIATELY" | "CUSTOM";

export function parseNotifyUsersCell(raw: string): string[] {
  if (!raw.trim()) return [];
  return raw
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
}

export function addTrigger(triggers: resourcemonitor.Trigger[]): resourcemonitor.Trigger[] {
  return [...triggers, { threshold: 75, action: "NOTIFY" }];
}

export function removeTriggerAt(
  triggers: resourcemonitor.Trigger[],
  index: number,
): resourcemonitor.Trigger[] {
  return triggers.filter((_, i) => i !== index);
}

export function updateTriggerAt(
  triggers: resourcemonitor.Trigger[],
  index: number,
  patch: Partial<resourcemonitor.Trigger>,
): resourcemonitor.Trigger[] {
  return triggers.map((tr, i) => (i === index ? { ...tr, ...patch } : tr));
}

export function emptyResourceMonitorAlter(name: string): resourcemonitor.AlterParams {
  return {
    name,
    creditQuota: "",
    frequency: "",
    startTimestamp: "",
    endTimestamp: "",
    updateNotifyUsers: false,
    notifyUsers: [],
    updateTriggers: false,
    triggers: [],
  };
}

export interface ScheduleDraft {
  frequency: string;
  startMode: StartTimestampMode;
  startCustom: string;
  endTimestamp: string;
}

/**
 * Builds an ALTER RESOURCE MONITOR payload for schedule changes without
 * blindly re-sending unchanged START_TIMESTAMP or END_TIMESTAMP values from
 * SHOW RESOURCE MONITORS.
 */
export function buildScheduleAlterPayload(
  current: Pick<resourcemonitor.ResourceMonitorRow, "name" | "frequency" | "endTime">,
  draft: ScheduleDraft,
): resourcemonitor.AlterParams | null {
  const payload = emptyResourceMonitorAlter(current.name);
  let dirty = false;

  const freq = draft.frequency.trim().toUpperCase();
  if (freq && freq !== (current.frequency ?? "").trim().toUpperCase()) {
    payload.frequency = freq;
    dirty = true;
  }

  if (draft.startMode === "IMMEDIATELY") {
    payload.startTimestamp = "IMMEDIATELY";
    dirty = true;
  } else if (draft.startMode === "CUSTOM") {
    const custom = draft.startCustom.trim();
    if (custom) {
      payload.startTimestamp = custom;
      dirty = true;
    }
  }

  const endTrimmed = draft.endTimestamp.trim();
  if (endTrimmed && endTrimmed !== (current.endTime ?? "").trim()) {
    payload.endTimestamp = endTrimmed;
    dirty = true;
  }

  return dirty ? payload : null;
}

export function buildNotifyUsersAlterPayload(
  name: string,
  notifyUsers: string[],
): resourcemonitor.AlterParams {
  return {
    ...emptyResourceMonitorAlter(name),
    updateNotifyUsers: true,
    notifyUsers,
  };
}

export function buildTriggersAlterPayload(
  name: string,
  triggers: resourcemonitor.Trigger[],
): resourcemonitor.AlterParams {
  return {
    ...emptyResourceMonitorAlter(name),
    updateTriggers: true,
    triggers,
  };
}

// ── Network Policy helpers ────────────────────────────────────────────────────

export function formatNetworkPolicyCounts(r: networkpolicy.NetworkPolicyRow): string {
  const parts: string[] = [];
  const ar = Number(r.entriesInAllowedNetworkRules || 0);
  const br = Number(r.entriesInBlockedNetworkRules || 0);
  const ai = Number(r.entriesInAllowedIpList || 0);
  const bi = Number(r.entriesInBlockedIpList || 0);
  if (ar || br) parts.push(`rules: +${ar}/-${br}`);
  if (ai || bi) parts.push(`IPs: +${ai}/-${bi}`);
  return parts.join(" · ") || "no rules/IPs";
}

// ── Phase 2: Replication, Failover, Connections & Managed Accounts ────────────

export const REPLICATION_OBJECT_TYPES = [
  "ACCOUNT PARAMETERS",
  "DATABASES",
  "EXTERNAL VOLUMES",
  "INTEGRATIONS",
  "LISTINGS",
  "NETWORK POLICIES",
  "REPLICATION GROUPS",
  "RESOURCE MONITORS",
  "ROLES",
  "SHARES",
  "USERS",
  "WAREHOUSES",
] as const;

export const REPLICATION_INTEGRATION_TYPES = [
  "API INTEGRATIONS",
  "EXTERNAL ACCESS INTEGRATIONS",
  "NOTIFICATION INTEGRATIONS",
  "SECURITY INTEGRATIONS",
  "STORAGE INTEGRATIONS",
] as const;

export function groupRowKey(
  r: Pick<failovergroup.FailoverGroupRow, "organizationName" | "accountName" | "name">,
): string {
  return `${r.organizationName || ""}.${r.accountName || ""}.${r.name}`;
}

export function formatGroupSubtitle(
  r: Pick<
    failovergroup.FailoverGroupRow | replicationgroup.ReplicationGroupRow,
    "isPrimary" | "accountName" | "replicationSchedule" | "secondaryState" | "objectTypes"
  >,
): string {
  const parts: string[] = [r.isPrimary ? "PRIMARY" : "SECONDARY"];
  if (r.accountName) parts.push(r.accountName);
  const objCount = (r.objectTypes ?? []).length;
  if (objCount > 0) parts.push(`${objCount} type${objCount === 1 ? "" : "s"}`);
  if (r.replicationSchedule) parts.push(r.replicationSchedule);
  else if (!r.isPrimary && r.secondaryState) parts.push(r.secondaryState);
  return parts.join(" · ");
}

export function connectionRowKey(
  r: Pick<sfconnection.ConnectionRow, "organizationName" | "accountName" | "name">,
): string {
  return `${r.organizationName || ""}.${r.accountName || ""}.${r.name}`;
}

export function formatConnectionSubtitle(
  r: Pick<sfconnection.ConnectionRow, "isPrimary" | "accountName" | "snowflakeRegion" | "failoverAllowedToAccounts">,
): string {
  const parts: string[] = [r.isPrimary ? "PRIMARY" : "SECONDARY"];
  if (r.accountName) parts.push(r.accountName);
  if (r.snowflakeRegion) parts.push(r.snowflakeRegion);
  const fa = (r.failoverAllowedToAccounts ?? []).length;
  if (r.isPrimary && fa > 0) parts.push(`${fa} failover target${fa === 1 ? "" : "s"}`);
  return parts.join(" · ");
}

export function formatManagedAccountSubtitle(
  r: Pick<managedaccount.ManagedAccountRow, "cloud" | "region" | "accountLocator">,
): string {
  const parts: string[] = [];
  if (r.cloud && r.region) parts.push(`${r.cloud} · ${r.region}`);
  else if (r.region) parts.push(r.region);
  else if (r.cloud) parts.push(r.cloud);
  if (r.accountLocator) parts.push(r.accountLocator);
  return parts.join(" · ") || "READER";
}

/**
 * Returns a copy of Managed Account CreateParams with the admin password
 * replaced by a fixed placeholder so live SQL preview never displays a typed
 * password in cleartext below the masked input.
 */
export function maskManagedAccountPreviewParams(
  p: managedaccount.CreateParams,
): managedaccount.CreateParams {
  return {
    ...p,
    adminPassword: p.adminPassword ? "********" : "",
  };
}

// ── Phase 2: Local-vs-Remote & Primary-vs-Secondary Action Gating ─────────────

export interface FailoverGroupActionFlags {
  canEditPrimary: boolean;
  canRefresh: boolean;
  canSuspendResume: boolean;
  canPromote: boolean;
  canRename: boolean;
  canDrop: boolean;
}

export function failoverGroupActions(
  r: Pick<failovergroup.FailoverGroupRow, "isLocal" | "isPrimary">,
): FailoverGroupActionFlags {
  const local = Boolean(r.isLocal);
  return {
    canEditPrimary: local && r.isPrimary,
    canRefresh: local && !r.isPrimary,
    canSuspendResume: local && !r.isPrimary,
    canPromote: local && !r.isPrimary,
    canRename: local,
    canDrop: local,
  };
}

export interface ReplicationGroupActionFlags {
  canEditPrimary: boolean;
  canRefresh: boolean;
  canSuspendResume: boolean;
  canRename: boolean;
  canDrop: boolean;
}

export function replicationGroupActions(
  r: Pick<replicationgroup.ReplicationGroupRow, "isLocal" | "isPrimary">,
): ReplicationGroupActionFlags {
  const local = Boolean(r.isLocal);
  return {
    canEditPrimary: local && r.isPrimary,
    canRefresh: local && !r.isPrimary,
    canSuspendResume: local && !r.isPrimary,
    canRename: local,
    canDrop: local,
  };
}

export interface ConnectionActionFlags {
  canEditFailover: boolean;
  canPromote: boolean;
  canEditComment: boolean;
  canDrop: boolean;
}

export function connectionActions(
  r: Pick<sfconnection.ConnectionRow, "isLocal" | "isPrimary">,
): ConnectionActionFlags {
  const local = Boolean(r.isLocal);
  return {
    canEditFailover: local && r.isPrimary,
    canPromote: local && !r.isPrimary,
    canEditComment: local,
    canDrop: local,
  };
}

/**
 * Sorts org-wide topology rows (failover groups, replication groups,
 * connections) grouped by object name, with the local account's row first.
 */
export function sortTopologyRows<T extends { name: string; isLocal: boolean; accountName: string }>(
  rows: T[],
): T[] {
  return [...rows].sort(
    (a, b) =>
      a.name.localeCompare(b.name) ||
      Number(b.isLocal) - Number(a.isLocal) ||
      a.accountName.localeCompare(b.accountName),
  );
}

/**
 * Collects human-readable pre-load warnings when SHOW DATABASES/SHARES IN
 * FAILOVER/REPLICATION GROUP fails for an object type included in the group.
 */
export function objectsPreloadWarnings(
  objectTypes: string[],
  res: { databasesError?: string; sharesError?: string },
): string[] {
  const warnings: string[] = [];
  if (objectTypes.includes("DATABASES") && res.databasesError) {
    warnings.push(`Could not pre-load ALLOWED_DATABASES: ${res.databasesError}`);
  }
  if (objectTypes.includes("SHARES") && res.sharesError) {
    warnings.push(`Could not pre-load ALLOWED_SHARES: ${res.sharesError}`);
  }
  return warnings;
}

function stringListsEqual(a: string[], b: string[]): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) return false;
  }
  return true;
}

export interface GroupObjectsAlterInput {
  name: string;
  initialObjectTypes: string[];
  objectTypes: string[];
  initialDatabases: string[];
  allowedDatabases: string[];
  initialShares: string[];
  allowedShares: string[];
  initialIntegrationTypes: string[];
  allowedIntegrationTypes: string[];
  updateExternalVolumes: boolean;
  allowedExternalVolumes: string[];
}

/**
 * Builds an AlterSetParams payload for ALTER FAILOVER/REPLICATION GROUP … SET.
 * Only sends ALLOWED_DATABASES / ALLOWED_SHARES when the list changed from the
 * preloaded snapshot or when DATABASES / SHARES was newly added to OBJECT_TYPES,
 * so an unrelated OBJECT_TYPES edit does not rewrite existing object lists.
 */
export function buildGroupObjectsAlterParams(
  input: GroupObjectsAlterInput,
): failovergroup.AlterSetParams {
  const hasDbs = input.objectTypes.includes("DATABASES");
  const hadDbs = input.initialObjectTypes.includes("DATABASES");
  const dbsChanged = !stringListsEqual(input.allowedDatabases, input.initialDatabases);

  const hasShares = input.objectTypes.includes("SHARES");
  const hadShares = input.initialObjectTypes.includes("SHARES");
  const sharesChanged = !stringListsEqual(input.allowedShares, input.initialShares);

  const hasInts = input.objectTypes.includes("INTEGRATIONS");
  const hadInts = input.initialObjectTypes.includes("INTEGRATIONS");
  const intsChanged = !stringListsEqual(input.allowedIntegrationTypes, input.initialIntegrationTypes);

  const hasVols = input.objectTypes.includes("EXTERNAL VOLUMES");

  return {
    name: input.name,
    updateObjectTypes: true,
    objectTypes: input.objectTypes,
    updateAllowedDatabases: hasDbs && input.allowedDatabases.length > 0 && (!hadDbs || dbsChanged),
    allowedDatabases: input.allowedDatabases,
    updateAllowedShares: hasShares && input.allowedShares.length > 0 && (!hadShares || sharesChanged),
    allowedShares: input.allowedShares,
    updateAllowedIntegrationTypes: hasInts && input.allowedIntegrationTypes.length > 0 && (!hadInts || intsChanged),
    allowedIntegrationTypes: input.allowedIntegrationTypes,
    updateAllowedExternalVolumes: hasVols && input.updateExternalVolumes && input.allowedExternalVolumes.length > 0,
    allowedExternalVolumes: input.allowedExternalVolumes,
  };
}

// ── Phase 3: Applications, Listings, Postgres, PTU, Account Policies & Export ─

export function formatApplicationSubtitle(
  r: Pick<nativeapp.ApplicationRow, "sourceType" | "source" | "upgradeState">,
): string {
  const parts: string[] = [];
  if (r.source) parts.push(r.source);
  else if (r.sourceType) parts.push(r.sourceType);
  if (r.upgradeState) parts.push(r.upgradeState);
  return parts.join(" · ") || "APPLICATION";
}

export function formatApplicationPackageSubtitle(
  r: Pick<nativeapp.ApplicationPackageRow, "owner" | "comment" | "retentionTime">,
): string {
  const parts: string[] = [];
  if (r.owner) parts.push(r.owner);
  if (r.retentionTime) parts.push(`${r.retentionTime}d retention`);
  if (r.comment) parts.push(r.comment);
  return parts.join(" · ") || "PACKAGE";
}

export function formatListingSubtitle(
  r: Pick<listing.ListingRow, "title" | "distribution" | "isApplication" | "owner">,
): string {
  const parts: string[] = [];
  if (r.title) parts.push(r.title);
  if (r.isApplication) parts.push("App");
  if (r.distribution) parts.push(r.distribution);
  if (parts.length === 0 && r.owner) parts.push(r.owner);
  return parts.join(" · ") || "LISTING";
}

export function formatAvailableListingSubtitle(
  r: Pick<listing.AvailableListingRow, "profile" | "globalName" | "isApplication" | "isPrivate">,
): string {
  const parts: string[] = [];
  if (r.profile) parts.push(r.profile);
  if (r.isApplication) parts.push("App");
  if (r.isPrivate) parts.push("Private");
  if (r.globalName) parts.push(r.globalName);
  return parts.join(" · ");
}

export function formatPostgresInstanceSubtitle(
  r: Pick<postgresinstance.PostgresInstanceRow, "computeFamily" | "storageSizeGb" | "postgresVersion">,
): string {
  const parts: string[] = [];
  if (r.computeFamily) parts.push(r.computeFamily);
  if (r.storageSizeGb) parts.push(`${r.storageSizeGb} GB`);
  if (r.postgresVersion) parts.push(`PG ${r.postgresVersion}`);
  return parts.join(" · ") || "POSTGRES";
}

export function extractProvisionedThroughputState(
  pairs: ReadonlyArray<{ key: string; value: string }>,
): string {
  for (const p of pairs) {
    const k = p.key.trim().toLowerCase();
    if ((k === "state" || k === "status") && p.value.trim()) {
      return p.value.trim();
    }
  }
  return "";
}

export function extractProvisionedThroughputDefaults(
  name: string,
  pairs: ReadonlyArray<{ key: string; value: string }>,
): Partial<provisionedthroughput.CreateParams> {
  const map = new Map<string, string>();
  for (const p of pairs) {
    const k = p.key.trim().toLowerCase();
    if (k && !map.has(k)) {
      map.set(k, p.value.trim());
    }
  }
  // `name` is already the Snowflake SQL reference that DESCRIBE succeeded with:
  // bare unquoted identifiers (e.g. `cortex_prod`) resolve via case-folding,
  // while case-sensitive or special names are already quoted (e.g. `"myPtu"`).
  // Keep `caseSensitive: false` so replacing a lowercase typed name targets the
  // folded object rather than creating a second quoted reservation.
  return {
    name: name.trim(),
    orReplace: true,
    caseSensitive: false,
    cloudProvider: (map.get("cloud_provider") || map.get("cloud_service_provider") || "aws").toLowerCase(),
    model: map.get("model") || map.get("model_name") || "",
    ptus: map.get("ptus") || map.get("ptu_count") || "",
    termStart: map.get("term_start") || map.get("term_start_date") || "",
    termEnd: map.get("term_end") || map.get("term_end_date") || "",
  };
}

export const ACCOUNT_POLICY_KINDS = [
  "NETWORK",
  "AUTHENTICATION",
  "SESSION",
  "PASSWORD",
  "PACKAGES",
  "FEATURE",
  "MAINTENANCE",
] as const;

export function accountPolicyKindLabel(kind: string): string {
  switch (kind.toUpperCase()) {
    case "NETWORK":        return "Network";
    case "AUTHENTICATION": return "Authentication";
    case "SESSION":        return "Session";
    case "PASSWORD":       return "Password";
    case "PACKAGES":       return "Packages";
    case "FEATURE":        return "Feature";
    case "MAINTENANCE":    return "Maintenance";
    default:               return kind;
  }
}

export function formatAccountExportSummary(res: ddl.AccountExportResult): string {
  const entries: Array<[number, string, string]> = [
    [res.roles, "role", "roles"],
    [res.warehouses, "warehouse", "warehouses"],
    [res.users, "user", "users"],
    [res.resourceMonitors, "resource monitor", "resource monitors"],
    [res.networkPolicies, "network policy", "network policies"],
    [res.externalVolumes, "external volume", "external volumes"],
    [res.integrations, "integration", "integrations"],
    [res.failoverGroups, "failover group", "failover groups"],
    [res.replicationGroups, "replication group", "replication groups"],
    [res.connections, "connection", "connections"],
    [res.applicationPackages, "application package", "application packages"],
    [res.postgresInstances, "Postgres instance", "Postgres instances"],
  ];
  const parts = entries
    .filter(([count]) => count > 0)
    .map(([count, singular, plural]) => `${count} ${count === 1 ? singular : plural}`);
  if (parts.length === 0) {
    return "0 account objects exported.";
  }
  return `${parts.join(", ")} exported.`;
}
