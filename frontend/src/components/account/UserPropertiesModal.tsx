// SPDX-License-Identifier: GPL-3.0-or-later

import { useState, useEffect, useCallback } from "react";
import { App as AntApp, Modal, Spin, Button, Input, Space, Typography, Alert, Checkbox, Select, Tag, Table, Empty, message } from "antd";
import { UserOutlined, CheckOutlined, SearchOutlined, KeyOutlined, DeleteOutlined, TagsOutlined, SafetyOutlined, ApiOutlined, PlusOutlined, TeamOutlined } from "@ant-design/icons";
import { GetObjectProperties } from "../../../bindings/thaw/internal/app/objectsservice";
import {
  AlterUserProperty,
  SetUserPolicy,
  UnsetUserPolicy,
  SetUserTags,
  UnsetUserTags,
  ListUserMfaMethods,
  RemoveUserMfaMethod,
  AddUserDelegatedAuth,
  RemoveUserDelegatedAuth,
  ListSecurityIntegrations,
  ListNetworkPolicies,
  GetUserTagReferences,
  GetUserPolicyReferences,
  ListGrantsToUser,
} from "../../../bindings/thaw/internal/app/accountservice";
import {
  ParseSecondaryRoles,
  ListAccountAuthenticationPolicies,
  ListAccountPasswordPolicies,
  ListAccountSessionPolicies,
  ListAccountTags,
} from "../../../bindings/thaw/internal/app/policyservice";
import { ListWarehouses, ListRoles } from "../../../bindings/thaw/internal/app/connectionservice";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import type * as grants from "../../../bindings/thaw/internal/grants/models";
import { EditRow, InfoRow, SECTION_HEAD, LABEL_TD, friendlyError } from "../common/PropertyRows";
import SnowflakeErrorAlert from "../common/SnowflakeErrorAlert";
import { isNoActiveWarehouseError } from "../common/errors";
import TagsRow, { type EditableTag } from "../shared/TagsRow";
import KeyPairAuthModal, { type KeySlot, SLOT_PROPERTY } from "./KeyPairAuthModal";
import GrantRoleModal from "./GrantRoleModal";
import RevokeGrantModal, { type RevokeRequest } from "./RevokeGrantModal";
import { formatGrantTime, userHasGrantedRole } from "./grantUtils";
import {
  type NameOption, type MfaMethod, type PolicyKind, type PolicyRef,
  PolicyKindLabel, nameOptionsFromShow, userTagsToEditable, parseMfaMethods, parsePolicyReferences,
} from "./userPropertyUtils";

const { Text } = Typography;

// ─── Helper: RSA public-key slot row ─────────────────────────────────────────

/**
 * One row per RSA public-key slot (Key 1 / Key 2). Shows the current
 * fingerprint and last-set time from DESCRIBE USER, or "not set" — and, when the
 * role can't DESCRIBE USER (degraded), a caveat instead of implying "not set".
 * Set/Replace opens KeyPairAuthModal targeting this slot; Remove UNSETs it.
 */
function KeyPairSlotRow({
  name, slot, label, fp, lastSet, degraded, onReload, onOpen, search,
}: {
  name: string;
  slot: KeySlot;
  label: string;
  fp: string;
  lastSet: string;
  degraded: boolean;
  onReload: () => Promise<void>;
  onOpen: () => void;
  search?: string;
}) {
  // Hook-based modal instance — static Modal.* renders outside <ConfigProvider>
  // and would ignore the dark theme. See frontend/src/components/README.md.
  const { modal } = AntApp.useApp();
  const [removing, setRemoving] = useState(false);
  const hay = `${label} rsa public key fingerprint`.toLowerCase();
  if (search && !hay.includes(search.toLowerCase())) return null;

  const hasKey = fp.trim() !== "";
  // In DESCRIBE-degraded mode fp is always "" — a key may still be set, we just
  // can't see it. Treat the slot as possibly-occupied so the "Replace…" label
  // and the overwrite confirmation are never silently skipped (locking out the
  // old private key without warning). We deliberately don't lean on the
  // aggregate SHOW USERS HAS_RSA_PUBLIC_KEY here: it doesn't say which slot, so
  // trusting it could still skip the confirmation for a genuinely-set slot.
  const mayHaveKey = hasKey || degraded;

  const remove = () => {
    modal.confirm({
      title: `Remove ${label} from ${name}?`,
      content: "This UNSETs the RSA public key in this slot. Anyone still " +
        "authenticating with the matching private key will be locked out.",
      okText: "Remove",
      okButtonProps: { danger: true },
      onOk: async () => {
        setRemoving(true);
        try {
          await AlterUserProperty(name, SLOT_PROPERTY[slot], "");
          message.success(`Removed ${label} from ${name}`);
          await onReload();
        } catch (e) {
          message.error(friendlyError(e), 6);
        } finally {
          setRemoving(false);
        }
      },
    });
  };

  return (
    <tr style={{ borderBottom: "1px solid var(--border)" }}>
      <td style={LABEL_TD}>{label}</td>
      <td style={{ padding: "6px 0", verticalAlign: "middle" }}>
        <div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
          <div style={{ flex: 1, minWidth: 200 }}>
            {degraded && !hasKey ? (
              <span style={{ fontSize: 11, fontStyle: "italic", color: "var(--text-faint)" }}>
                unknown — your role can't DESCRIBE USER
              </span>
            ) : hasKey ? (
              <div style={{ display: "flex", flexDirection: "column", gap: 1 }}>
                <span style={{ fontFamily: "monospace", fontSize: 11, wordBreak: "break-all", color: "var(--text)" }}>
                  {fp}
                </span>
                {lastSet && (
                  <span style={{ fontSize: 10, color: "var(--text-muted)" }}>set {lastSet}</span>
                )}
              </div>
            ) : (
              <span style={{ fontSize: 12, fontStyle: "italic", color: "var(--text-faint)" }}>not set</span>
            )}
          </div>
          <Space size={4}>
            <Button size="small" icon={<KeyOutlined />} onClick={onOpen}>
              {mayHaveKey ? "Replace…" : "Set…"}
            </Button>
            {/* Also offered when degraded: the role can't DESCRIBE USER, so a
                key may be set even though the fingerprint reads "unknown" —
                let the admin UNSET defensively rather than hiding the option. */}
            {mayHaveKey && (
              <Button size="small" danger icon={<DeleteOutlined />} loading={removing} onClick={remove}>
                Remove
              </Button>
            )}
          </Space>
        </div>
      </td>
    </tr>
  );
}

// ─── Helper: password reset row ──────────────────────────────────────────────

function PasswordRow({ onSave, search }: { onSave: (val: string) => Promise<void>; search?: string }) {
  const [val, setVal]       = useState("");
  const [saving, setSaving] = useState(false);
  if (search && !"password".includes(search.toLowerCase())) return null;

  const save = async () => {
    setSaving(true);
    try {
      await onSave(val);
      setVal("");
      message.success("Password updated");
    } catch (e) {
      message.error(friendlyError(e), 6);
    } finally {
      setSaving(false);
    }
  };

  return (
    <tr style={{ borderBottom: "1px solid var(--border)" }}>
      <td style={LABEL_TD}>Password</td>
      <td style={{ padding: "4px 0", verticalAlign: "middle" }}>
        <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
          <Input.Password
            size="small"
            value={val}
            onChange={(e) => setVal(e.target.value)}
            placeholder="new password"
            autoComplete="new-password"
            style={{ maxWidth: 220 }}
            onPressEnter={save}
          />
          <Button size="small" type="primary" icon={<CheckOutlined />} loading={saving} disabled={!val.trim()} onClick={save}>
            Set
          </Button>
        </div>
      </td>
    </tr>
  );
}

// ─── Helper: access-policy manager ───────────────────────────────────────────

const POLICY_KINDS: PolicyKind[] = ["AUTHENTICATION", "PASSWORD", "SESSION"];

/**
 * Access-policy manager modelled on the tag editor: the policies currently
 * attached to the user (`GetUserPolicyReferences` → INFORMATION_SCHEMA.
 * POLICY_REFERENCES, since DESCRIBE USER omits them) render as removable chips,
 * and an add row picks a kind + a policy (from `ListAccount*Policies`, value =
 * quoted FQN) with an optional FORCE. Each kind allows at most one policy, so
 * adding with a kind that's already attached needs FORCE (or first remove the
 * chip). Routes through SetUserPolicy / UnsetUserPolicy.
 */
function PolicyManager({
  name, refs, optionsByKind, onReload,
}: {
  name: string;
  refs: PolicyRef[];
  optionsByKind: Record<PolicyKind, { value: string; label: string }[]>;
  onReload: () => Promise<void>;
}) {
  const { modal } = AntApp.useApp();
  const [kind, setKind]   = useState<PolicyKind>("AUTHENTICATION");
  const [pol, setPol]     = useState("");
  const [force, setForce] = useState(false);
  const [busy, setBusy]   = useState<string>("");

  const add = async () => {
    setBusy("add");
    try {
      await SetUserPolicy(name, kind, pol, force);
      message.success(`${PolicyKindLabel[kind]} policy set on ${name}`);
      setPol("");
      await onReload();
    } catch (e) {
      message.error(friendlyError(e), 6);
    } finally {
      setBusy("");
    }
  };

  const remove = (ref: PolicyRef) => {
    modal.confirm({
      title: `Unset ${PolicyKindLabel[ref.kind].toLowerCase()} policy on ${name}?`,
      content: `This detaches ${ref.label} from the user.`,
      okText: "Unset",
      okButtonProps: { danger: true },
      onOk: async () => {
        setBusy(ref.kind);
        try {
          await UnsetUserPolicy(name, ref.kind);
          message.success(`${PolicyKindLabel[ref.kind]} policy unset on ${name}`);
          await onReload();
        } catch (e) {
          message.error(friendlyError(e), 6);
        } finally {
          setBusy("");
        }
      },
    });
  };

  const opts = optionsByKind[kind] ?? [];

  return (
    <div style={{ padding: "2px 0 6px" }}>
      <div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginBottom: 8 }}>
        {refs.length === 0 && <Text type="secondary" style={{ fontSize: 12 }}>(none attached)</Text>}
        {refs.map((r) => (
          <Tag key={`${r.kind}:${r.fqn}`} closable onClose={(e) => { e.preventDefault(); remove(r); }}>
            {PolicyKindLabel[r.kind]}: {r.label}
          </Tag>
        ))}
      </div>
      <Space wrap size={6}>
        <Select
          size="small" value={kind} onChange={(v) => { setKind(v); setPol(""); }}
          options={POLICY_KINDS.map((k) => ({ value: k, label: PolicyKindLabel[k] }))} style={{ width: 130 }}
        />
        <Select
          size="small" showSearch allowClear value={pol || undefined} onChange={(v) => setPol(v ?? "")}
          placeholder={opts.length ? "select policy…" : "no policies visible"} options={opts}
          filterOption={(input, opt) => (opt?.label ?? "").toLowerCase().includes(input.toLowerCase())}
          style={{ width: 170 }}
        />
        <Checkbox checked={force} onChange={(e) => setForce(e.target.checked)} style={{ fontSize: 12 }}>
          FORCE
        </Checkbox>
        <Button size="small" type="primary" icon={<PlusOutlined />} loading={busy === "add"} disabled={!pol.trim()} onClick={add}>
          Add
        </Button>
      </Space>
    </div>
  );
}

// ─── Helper: MFA method removal row ──────────────────────────────────────────

/**
 * Lists the user's enrolled MFA methods (`SHOW MFA METHODS FOR USER`) as
 * removable rows, and removes one (`ALTER USER … REMOVE MFA METHOD <name>`) so
 * the user can re-enroll. The removal identifier is the system-generated `name`
 * column — not the factor `type` (which is display-only) — so a fixed
 * TOTP/PASSKEY/DUO button set would target the wrong thing. Bypass windows are
 * still set via MINS_TO_BYPASS_MFA in the Security section; this is the
 * destructive per-factor removal. SHOW MFA METHODS FOR USER needs ACCOUNTADMIN,
 * so a load failure is shown as a faint caveat rather than a loud error.
 */
function MfaRemoveRow({ name, search }: { name: string; search?: string }) {
  const { modal } = AntApp.useApp();
  const [methods, setMethods] = useState<MfaMethod[] | null>(null);
  const [loadErr, setLoadErr] = useState<string | null>(null);
  const [busy, setBusy]       = useState<string>("");

  const reload = useCallback(async () => {
    setLoadErr(null);
    try {
      setMethods(parseMfaMethods(await ListUserMfaMethods(name)));
    } catch (e) {
      setMethods([]);
      setLoadErr(friendlyError(e));
    }
  }, [name]);
  useEffect(() => { reload(); }, [reload]);

  if (search && !"mfa methods".includes(search.toLowerCase())) return null;

  const remove = (m: MfaMethod) => {
    modal.confirm({
      title: `Remove ${m.type || "MFA"} method from ${name}?`,
      content: "The user loses this factor and must re-enroll it.",
      okText: "Remove",
      okButtonProps: { danger: true },
      onOk: async () => {
        setBusy(m.name);
        try {
          await RemoveUserMfaMethod(name, m.name);
          message.success(`Removed ${m.type || "MFA method"} from ${name}`);
          await reload();
        } catch (e) {
          message.error(friendlyError(e), 6);
        } finally {
          setBusy("");
        }
      },
    });
  };

  return (
    <tr style={{ borderBottom: "1px solid var(--border)" }}>
      <td style={LABEL_TD}>MFA methods</td>
      <td style={{ padding: "6px 0", verticalAlign: "middle" }}>
        {methods === null ? (
          <Spin size="small" />
        ) : loadErr ? (
          <span style={{ fontSize: 11, fontStyle: "italic", color: "var(--text-faint)" }}>
            unavailable — {loadErr}
          </span>
        ) : methods.length === 0 ? (
          <span style={{ fontSize: 12, fontStyle: "italic", color: "var(--text-faint)" }}>no enrolled methods</span>
        ) : (
          <Space direction="vertical" size={4} style={{ width: "100%" }}>
            {methods.map((m) => (
              <div key={m.name} style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
                <Tag style={{ margin: 0 }}>{m.type || "MFA"}</Tag>
                {m.comment && <span style={{ fontSize: 12, color: "var(--text)" }}>{m.comment}</span>}
                {m.lastUsed && <span style={{ fontSize: 10, color: "var(--text-muted)" }}>last used {m.lastUsed}</span>}
                <Button size="small" danger icon={<DeleteOutlined />} loading={busy === m.name} onClick={() => remove(m)}>
                  Remove
                </Button>
              </div>
            ))}
          </Space>
        )}
      </td>
    </tr>
  );
}

// ─── Helper: delegated-authorization rows ────────────────────────────────────

/**
 * Manages delegated authorizations that let a security integration act on the
 * user's behalf for a role. Add attaches ROLE→INTEGRATION; Remove detaches one
 * role (or, with the role left blank, every delegated authorization for the
 * integration). Routes through Add/RemoveUserDelegatedAuth →
 * users.Build{Add,Remove}DelegatedAuthSQL.
 */
function DelegatedAuthRows({ name, roleOptions, integrationOptions, onReload, search }: {
  name: string;
  roleOptions: string[];
  integrationOptions: string[];
  onReload: () => Promise<void>;
  search?: string;
}) {
  const { modal } = AntApp.useApp();
  const [role, setRole]       = useState("");
  const [integration, setInt] = useState("");
  const [busy, setBusy]       = useState<string>("");
  if (search && !"delegated authorization role security integration".includes(search.toLowerCase())) return null;

  const add = async () => {
    setBusy("add");
    try {
      await AddUserDelegatedAuth(name, role, integration);
      message.success(`Delegated authorization added for ${name}`);
      await onReload();
    } catch (e) {
      message.error(friendlyError(e), 6);
    } finally {
      setBusy("");
    }
  };

  // Remove is confirmed like the other destructive actions — and with the role
  // left blank the statement detaches EVERY delegated authorization for the
  // integration (across all roles), so the copy calls that out explicitly.
  const remove = () => {
    const all = !role.trim();
    modal.confirm({
      title: all
        ? `Remove all delegated authorizations for ${integration}?`
        : `Remove delegated authorization of ${role} for ${integration}?`,
      content: all
        ? `This detaches every delegated authorization for security integration ${integration}, across all roles — not just this user.`
        : `This detaches ${role}'s delegated authorization from security integration ${integration}.`,
      okText: "Remove",
      okButtonProps: { danger: true },
      onOk: async () => {
        setBusy("remove");
        try {
          await RemoveUserDelegatedAuth(name, role, integration);
          message.success(`Delegated authorization removed for ${name}`);
          await onReload();
        } catch (e) {
          message.error(friendlyError(e), 6);
        } finally {
          setBusy("");
        }
      },
    });
  };

  const roleOpts = roleOptions.map((r) => ({ value: r, label: r }));
  const intOpts  = integrationOptions.map((i) => ({ value: i, label: i }));
  const filterByLabel = (input: string, opt?: { label?: string }) =>
    (opt?.label ?? "").toLowerCase().includes(input.toLowerCase());

  return (
    <>
      <tr>
        <td style={LABEL_TD}>Role</td>
        <td style={{ padding: "6px 0" }}>
          <Select
            size="small" showSearch allowClear value={role || undefined}
            onChange={(v) => setRole(v ?? "")} options={roleOpts} filterOption={filterByLabel}
            placeholder="role (leave empty to remove all)" style={{ minWidth: 260 }}
          />
        </td>
      </tr>
      <tr style={{ borderBottom: "1px solid var(--border)" }}>
        <td style={LABEL_TD}>Security integration</td>
        <td style={{ padding: "6px 0", verticalAlign: "middle" }}>
          <div style={{ display: "flex", gap: 6, alignItems: "center", flexWrap: "wrap" }}>
            <Select
              size="small" showSearch allowClear value={integration || undefined}
              onChange={(v) => setInt(v ?? "")} options={intOpts} filterOption={filterByLabel}
              placeholder={intOpts.length ? "select integration…" : "no integrations visible"}
              style={{ minWidth: 200 }}
            />
            <Button size="small" type="primary" loading={busy === "add"} disabled={!role.trim() || !integration.trim()} onClick={add}>
              Add
            </Button>
            <Button size="small" danger loading={busy === "remove"} disabled={!integration.trim()} onClick={remove}>
              Remove
            </Button>
          </div>
        </td>
      </tr>
    </>
  );
}

// ─── Main component ──────────────────────────────────────────────────────────

interface Props {
  name:    string;
  onClose: () => void;
}

/**
 * Properties: USER modal — the same per-property inline-edit pattern as
 * WarehousePropertiesModal and the object *PropertiesModals: every settable
 * ALTER USER property is a typed EditRow that saves independently through the
 * AlterUserProperty IPC (backed by users.BuildAlterUserPropertySQL), then the
 * property list reloads. Values come from SHOW USERS via GetObjectProperties.
 */
export default function UserPropertiesModal({ name, onClose }: Props) {
  const [rows, setRows]           = useState<snowflake.PropertyPair[] | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [search, setSearch]       = useState("");
  // "ALL" | "NONE" | "" (unset) — derived from DEFAULT_SECONDARY_ROLES via the
  // backend's tested ParseSecondaryRoles rather than a bespoke regex.
  const [dsr, setDsr]             = useState("");
  // Which RSA public-key slot's KeyPairAuthModal is open (null = none).
  const [keyModal, setKeyModal]   = useState<KeySlot | null>(null);
  // Picker lists for the policy / delegated-auth / tag dropdowns and the current
  // user-tag chips — all best-effort (empty on failure; the actions still work).
  const [roleNames, setRoleNames]       = useState<string[]>([]);
  const [integrationNames, setIntNames] = useState<string[]>([]);
  const [authPolicyOpts, setAuthPolicyOpts]       = useState<{ value: string; label: string }[]>([]);
  const [pwPolicyOpts, setPwPolicyOpts]           = useState<{ value: string; label: string }[]>([]);
  const [sessionPolicyOpts, setSessionPolicyOpts] = useState<{ value: string; label: string }[]>([]);
  const [tagNameOpts, setTagNameOpts]   = useState<NameOption[]>([]);
  const [userTags, setUserTags]         = useState<EditableTag[]>([]);
  const [policyRefs, setPolicyRefs]     = useState<PolicyRef[]>([]);
  const [roleGrants, setRoleGrants]     = useState<grants.RoleGrant[] | null>(null);
  const [roleGrantsErr, setRoleGrantsErr] = useState<string | null>(null);
  const [grantRoleOpen, setGrantRoleOpen] = useState<{ initialRole?: string } | null>(null);
  const [revokeReq, setRevokeReq]       = useState<RevokeRequest | null>(null);

  const [govWarehouseErr, setGovWarehouseErr] = useState<string | null>(null);

  // Reload roles granted to this user via SHOW GRANTS TO USER.
  const reloadRoleGrants = useCallback(async () => {
    setRoleGrantsErr(null);
    try {
      const res = await ListGrantsToUser(name);
      setRoleGrants(res ?? []);
    } catch (e) {
      setRoleGrants(null);
      setRoleGrantsErr(String(e));
    }
  }, [name]);

  // Reload the tags currently applied to the user (removable chips). Best-effort:
  // account-level TAG_REFERENCES needs a current database, so this may return
  // nothing — SET/UNSET still work regardless.
  const reloadTags = useCallback(async () => {
    try {
      setUserTags(userTagsToEditable(await GetUserTagReferences(name)));
      setGovWarehouseErr(null);
    } catch (e) {
      setUserTags([]);
      if (isNoActiveWarehouseError(e)) setGovWarehouseErr(String(e));
    }
  }, [name]);

  // Reload the policies attached to the user (removable chips) via
  // POLICY_REFERENCES — DESCRIBE USER omits them. Best-effort, same as tags.
  const reloadPolicies = useCallback(async () => {
    try {
      setPolicyRefs(parsePolicyReferences(await GetUserPolicyReferences(name)));
      setGovWarehouseErr(null);
    } catch (e) {
      setPolicyRefs([]);
      if (isNoActiveWarehouseError(e)) setGovWarehouseErr(String(e));
    }
  }, [name]);

  const load = useCallback(async () => {
    setLoadError(null);
    try {
      const r = await GetObjectProperties("", "", "USER", name);
      setRows(r ?? []);
      const raw = (r ?? []).find((p) => p.key.toUpperCase() === "DEFAULT_SECONDARY_ROLES")?.value ?? "";
      if (!raw.trim() || raw.trim() === "null") {
        setDsr("");
      } else {
        // On parse failure keep the raw value: the select then displays it
        // verbatim (an unknown option) instead of masquerading as "— unset —",
        // and the no-op guard prevents a save from that state.
        const roles = await ParseSecondaryRoles(raw).catch(() => null);
        setDsr(roles === null ? raw.trim() : roles.some((x) => x.toUpperCase() === "ALL") ? "ALL" : "NONE");
      }
    } catch (e) {
      setRows([]);
      setLoadError(friendlyError(e));
    }
  }, [name]);

  useEffect(() => { load(); }, [load]);
  useEffect(() => { reloadRoleGrants(); }, [reloadRoleGrants]);
  useEffect(() => { reloadTags(); }, [reloadTags]);
  useEffect(() => { reloadPolicies(); }, [reloadPolicies]);
  // Populate the picker lists once per open — all best-effort.
  useEffect(() => {
    ListRoles().then((r) => setRoleNames(r ?? [])).catch(() => setRoleNames([]));
    ListSecurityIntegrations()
      .then((i) => setIntNames((i ?? []).map((x) => x.name))).catch(() => setIntNames([]));
    ListAccountAuthenticationPolicies().then((r) => setAuthPolicyOpts(nameOptionsFromShow(r))).catch(() => setAuthPolicyOpts([]));
    ListAccountPasswordPolicies().then((r) => setPwPolicyOpts(nameOptionsFromShow(r))).catch(() => setPwPolicyOpts([]));
    ListAccountSessionPolicies().then((r) => setSessionPolicyOpts(nameOptionsFromShow(r))).catch(() => setSessionPolicyOpts([]));
    ListAccountTags().then((r) => setTagNameOpts(nameOptionsFromShow(r))).catch(() => setTagNameOpts([]));
  }, [name]);

  // Lazy option loaders for the warehouse/role dropdowns — fetched by EditRow
  // the first time the row enters edit mode, not on every modal open.
  const noneOpt = { value: "", label: "— none —" };
  const warehouseOptions = () =>
    ListWarehouses().then((w) => [noneOpt, ...(w ?? []).map((x) => ({ value: x, label: x }))]);
  const roleOptions = () =>
    ListRoles().then((r) => [noneOpt, ...(r ?? []).map((x) => ({ value: x, label: x }))]);
  const networkPolicyOptions = () =>
    ListNetworkPolicies().then((ps) => [noneOpt, ...(ps ?? []).map((p) => ({ value: p.name, label: p.name }))]);

  // SHOW USERS column → value, keys uppercased.
  const m: Record<string, string> = {};
  for (const p of rows ?? []) m[p.key.toUpperCase()] = p.value;
  const val = (key: string) => {
    const v = (m[key] ?? "").trim();
    return v === "null" ? "" : v;
  };
  const numVal = (key: string) => (/^\d+$/.test(val(key)) ? val(key) : "");

  const save = (property: string) => async (v: string) => {
    await AlterUserProperty(name, property, v);
    await load();
  };

  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };

  // Search visibility for the Roles and side-by-side Access policies / Tags sections.
  const showRoles    = !search || "roles granted grant revoke".includes(search.toLowerCase()) ||
    (roleGrants ?? []).some((g) => g.role.toLowerCase().includes(search.toLowerCase()));
  const showPolicies = !search || "access policies authentication password session".includes(search.toLowerCase());
  const showTags     = !search || "tags".includes(search.toLowerCase());
  const currentDefaultRole = val("DEFAULT_ROLE");
  const defaultRoleNotGranted = Boolean(
    currentDefaultRole && roleGrants !== null && !roleGrantsErr && !userHasGrantedRole(roleGrants, currentDefaultRole),
  );

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <UserOutlined style={{ color: "var(--link)" }} />
          <span>Properties: USER</span>
          <Text type="secondary" style={{ fontSize: 12, fontWeight: 400 }}>{name}</Text>
        </Space>
      }
      onCancel={onClose}
      footer={<Button onClick={onClose}>Close</Button>}
      width={760}
      styles={{ body: { paddingTop: 12, maxHeight: "72vh", overflowY: "auto" } }}
    >
      {loadError && (
        <div style={{ color: "#f85149", fontFamily: "monospace", fontSize: 12, padding: 8 }}>{loadError}</div>
      )}
      {rows === null && !loadError && (
        <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>
      )}

      {rows !== null && !loadError && (
        <>
          {/* Backend marker: DESCRIBE USER was denied for this role, so
              DESCRIBE-only fields below may be hidden rather than unset. */}
          {m["__DESCRIBE_DEGRADED__"] === "1" && (
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 8 }}
              message={<span style={{ fontSize: 12 }}>
                Some properties (network policy, middle name, …) may be hidden — your role
                lacks DESCRIBE USER on this user, so blank fields below are not necessarily unset.
              </span>}
            />
          )}
          <Input
            prefix={<SearchOutlined style={{ color: "var(--text-faint)" }} />}
            placeholder="Search properties…"
            allowClear
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            style={{ marginBottom: 4 }}
          />

          <div style={SECTION_HEAD}>Identity</div>
          <table style={tableStyle}><tbody>
            <EditRow label="Login name"   value={val("LOGIN_NAME")}   type="text" search={search} onSave={save("loginName")} />
            <EditRow label="Display name" value={val("DISPLAY_NAME")} type="text" search={search} onSave={save("displayName")} />
            <EditRow label="First name"   value={val("FIRST_NAME")}   type="text" search={search} onSave={save("firstName")} />
            <EditRow label="Middle name"  value={val("MIDDLE_NAME")}  type="text" search={search} onSave={save("middleName")} />
            <EditRow label="Last name"    value={val("LAST_NAME")}    type="text" search={search} onSave={save("lastName")} />
            <EditRow label="Email"        value={val("EMAIL")}        type="text" search={search} onSave={save("email")} />
            <EditRow label="Comment"      value={val("COMMENT")}      type="text" search={search} onSave={save("comment")} />
            <EditRow
              label="Type" value={val("TYPE").toUpperCase()} type="select" search={search}
              options={[
                { value: "", label: "— unset —" },
                { value: "PERSON", label: "PERSON" },
                { value: "SERVICE", label: "SERVICE" },
                { value: "LEGACY_SERVICE", label: "LEGACY_SERVICE" },
              ]}
              onSave={save("type")}
            />
          </tbody></table>

          <div style={SECTION_HEAD}>Defaults</div>
          <table style={tableStyle}><tbody>
            <EditRow
              label="Default warehouse" value={val("DEFAULT_WAREHOUSE")} type="select" search={search}
              loadOptions={warehouseOptions}
              onSave={save("defaultWarehouse")}
            />
            <EditRow
              label="Default role" value={val("DEFAULT_ROLE")} type="select" search={search}
              loadOptions={roleOptions}
              onSave={save("defaultRole")}
            />
            {defaultRoleNotGranted && (!search || "default role".includes(search.toLowerCase())) && (
              <tr style={{ borderBottom: "1px solid var(--border)" }}>
                <td style={LABEL_TD} />
                <td style={{ padding: "4px 0 8px" }}>
                  <Alert
                    type="warning"
                    showIcon
                    message={
                      <span style={{ fontSize: 11 }}>
                        Default role <code>{currentDefaultRole}</code> is not granted to this user.{" "}
                        <Button
                          type="link"
                          size="small"
                          style={{ padding: 0, height: "auto", fontSize: 11 }}
                          onClick={() => setGrantRoleOpen({ initialRole: currentDefaultRole })}
                        >
                          Grant {currentDefaultRole}…
                        </Button>
                      </span>
                    }
                  />
                </td>
              </tr>
            )}
            <EditRow
              label="Default namespace" value={val("DEFAULT_NAMESPACE")} type="text" search={search}
              hint="DATABASE or DATABASE.SCHEMA — clear to unset"
              onSave={save("defaultNamespace")}
            />
            <EditRow
              label="Default secondary roles" value={dsr} type="select" search={search}
              options={[{ value: "", label: "— unset —" }, { value: "ALL", label: "All" }, { value: "NONE", label: "None" }]}
              onSave={save("defaultSecondaryRoles")}
            />
            <EditRow
              label="Network policy" value={val("NETWORK_POLICY")} type="select" search={search}
              loadOptions={networkPolicyOptions}
              onSave={save("networkPolicy")}
            />
          </tbody></table>

          {showRoles && (
            <>
              <div style={{ ...SECTION_HEAD, display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                <Space size={6}>
                  <TeamOutlined />
                  <span>Roles ({roleGrants ? roleGrants.length : "…"})</span>
                </Space>
                <Button
                  size="small"
                  type="primary"
                  icon={<PlusOutlined />}
                  onClick={() => setGrantRoleOpen({})}
                >
                  Grant Role…
                </Button>
              </div>
              {roleGrantsErr ? (
                <Alert
                  type="warning"
                  showIcon
                  style={{ marginBottom: 8 }}
                  message="Could not list granted roles (SHOW GRANTS TO USER)"
                  description={roleGrantsErr}
                />
              ) : roleGrants === null ? (
                <div style={{ padding: "10px 0", textAlign: "center" }}><Spin size="small" /></div>
              ) : roleGrants.length === 0 ? (
                <Empty
                  image={Empty.PRESENTED_IMAGE_SIMPLE}
                  description="No roles granted to this user"
                  style={{ margin: "8px 0" }}
                />
              ) : (
                <Table<grants.RoleGrant>
                  size="small"
                  rowKey={(r, i) => `${r.role}:${i}`}
                  dataSource={
                    search
                      ? roleGrants.filter(
                          (g) =>
                            "roles granted grant revoke".includes(search.toLowerCase()) ||
                            g.role.toLowerCase().includes(search.toLowerCase()),
                        )
                      : roleGrants
                  }
                  pagination={roleGrants.length > 8 ? { pageSize: 8, size: "small" } : false}
                  style={{ marginBottom: 8 }}
                  columns={[
                    {
                      title: "Role",
                      dataIndex: "role",
                      key: "role",
                      render: (v: string) => <span style={{ fontFamily: "monospace", fontSize: 12 }}>{v}</span>,
                    },
                    {
                      title: "Granted By",
                      dataIndex: "grantedBy",
                      key: "grantedBy",
                      width: 150,
                      render: (v: string) => <span style={{ fontFamily: "monospace", fontSize: 11, color: "var(--text-muted)" }}>{v}</span>,
                    },
                    {
                      title: "Created",
                      dataIndex: "createdOn",
                      key: "createdOn",
                      width: 130,
                      render: (v: string) => <span style={{ fontSize: 11, color: "var(--text-muted)" }}>{formatGrantTime(v)}</span>,
                    },
                    {
                      title: "",
                      key: "actions",
                      width: 82,
                      align: "right",
                      render: (_v, g) => (
                        <Button
                          size="small"
                          type="text"
                          danger
                          icon={<DeleteOutlined />}
                          onClick={() =>
                            setRevokeReq({
                              kind: "role",
                              params: { role: g.role, granteeKind: "USER", granteeName: name },
                              summary: `Revoke role ${g.role} from user ${name}?`,
                            })
                          }
                        >
                          Revoke
                        </Button>
                      ),
                    },
                  ]}
                />
              )}
            </>
          )}

          <div style={SECTION_HEAD}>Security</div>
          <table style={tableStyle}><tbody>
            <EditRow label="Disabled"             value={val("DISABLED")}             type="boolean" search={search} onSave={save("disabled")} />
            <EditRow label="Must change password" value={val("MUST_CHANGE_PASSWORD")} type="boolean" search={search} onSave={save("mustChangePassword")} />
            <EditRow label="Days to expiry"     value={numVal("DAYS_TO_EXPIRY")}     type="number" allowEmpty search={search} hint="Clear to remove expiry"       onSave={save("daysToExpiry")} />
            <EditRow label="Mins to unlock"     value={numVal("MINS_TO_UNLOCK")}     type="number" allowEmpty search={search} hint="Clear to reset"               onSave={save("minsToUnlock")} />
            <EditRow label="Mins to bypass MFA" value={numVal("MINS_TO_BYPASS_MFA")} type="number" allowEmpty search={search} hint="Requires MFA enrolment; clear to reset" onSave={save("minsToBypassMfa")} />
            <PasswordRow search={search} onSave={async (v) => { await AlterUserProperty(name, "password", v); await load(); }} />
            <MfaRemoveRow name={name} search={search} />
          </tbody></table>

          <div style={SECTION_HEAD}>Key pair authentication</div>
          {!search && (
            <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 6, lineHeight: 1.5 }}>
              Two slots enable zero-downtime rotation: set <b>Key 2</b>, migrate every
              client to the new private key, then remove <b>Key 1</b>.
            </div>
          )}
          {/* _FP and _LAST_SET_TIME (both slots) are real DESCRIBE USER
              properties, merged into the map by GetObjectProperties; when the
              role can't DESCRIBE USER they're absent and the rows fall back to
              the degraded / "not set" states. */}
          <table style={tableStyle}><tbody>
            <KeyPairSlotRow
              name={name} slot="RSA_PUBLIC_KEY" label="Key 1" search={search}
              fp={val("RSA_PUBLIC_KEY_FP")} lastSet={val("RSA_PUBLIC_KEY_LAST_SET_TIME")}
              degraded={m["__DESCRIBE_DEGRADED__"] === "1"}
              onReload={load} onOpen={() => setKeyModal("RSA_PUBLIC_KEY")}
            />
            <KeyPairSlotRow
              name={name} slot="RSA_PUBLIC_KEY_2" label="Key 2" search={search}
              fp={val("RSA_PUBLIC_KEY_2_FP")} lastSet={val("RSA_PUBLIC_KEY_2_LAST_SET_TIME")}
              degraded={m["__DESCRIBE_DEGRADED__"] === "1"}
              onReload={load} onOpen={() => setKeyModal("RSA_PUBLIC_KEY_2")}
            />
          </tbody></table>

          {/* Access policies and Tags share a row — both are chip editors, and
              stacking them full-width wasted horizontal space. Each column
              collapses out when a search filters it away. */}
          {(showPolicies || showTags) && (
            <>
              <SnowflakeErrorAlert
                error={govWarehouseErr}
                onRetry={() => {
                  setGovWarehouseErr(null);
                  void reloadPolicies();
                  void reloadTags();
                }}
                autoRetryOnWarehouseChange
                style={{ marginTop: 12, marginBottom: 4 }}
              />
              <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 20, alignItems: "start" }}>
              {showPolicies && (
                <div>
                  <div style={SECTION_HEAD}><Space size={6}><SafetyOutlined />Access policies</Space></div>
                  {!search && (
                    <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 6, lineHeight: 1.5 }}>
                      Attached policies show as chips — click × to detach. Add one per kind;
                      use <b>FORCE</b> to replace. Read live from <code>POLICY_REFERENCES</code>.
                    </div>
                  )}
                  <PolicyManager
                    name={name}
                    refs={policyRefs}
                    optionsByKind={{ AUTHENTICATION: authPolicyOpts, PASSWORD: pwPolicyOpts, SESSION: sessionPolicyOpts }}
                    onReload={reloadPolicies}
                  />
                </div>
              )}
              {showTags && (
                <div>
                  <div style={SECTION_HEAD}><Space size={6}><TagsOutlined />Tags</Space></div>
                  {/* Shared object-store tag editor (label hidden — the section
                      header already labels it): chips + account-tag dropdown. */}
                  <table style={tableStyle}><tbody>
                    <TagsRow
                      hideLabel
                      tags={userTags}
                      nameOptions={tagNameOpts}
                      onSetTag={async (tagName, tagValue) => { await SetUserTags(name, [{ name: tagName, value: tagValue }]); await reloadTags(); }}
                      onUnsetTag={async (key) => { await UnsetUserTags(name, [key]); await reloadTags(); }}
                    />
                  </tbody></table>
                </div>
              )}
              </div>
            </>
          )}

          <div style={SECTION_HEAD}><Space size={6}><ApiOutlined />Delegated authorization</Space></div>
          {!search && (
            <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 6, lineHeight: 1.5 }}>
              Let a security integration act on the user's behalf for a role. Leave the role blank
              and click <b>Remove</b> to detach every delegated authorization for the integration.
            </div>
          )}
          <table style={tableStyle}><tbody>
            <DelegatedAuthRows name={name} roleOptions={roleNames} integrationOptions={integrationNames} onReload={load} search={search} />
          </tbody></table>

          <div style={SECTION_HEAD}>Info</div>
          <table style={tableStyle}><tbody>
            <InfoRow label="Owner"              value={val("OWNER")}              search={search} />
            <InfoRow label="Created on"         value={val("CREATED_ON")}         search={search} />
            <InfoRow label="Last success login" value={val("LAST_SUCCESS_LOGIN")} search={search} />
            <InfoRow label="Has password"       value={val("HAS_PASSWORD")}       search={search} />
            {/* RSA slots are set/removed above; this SHOW USERS boolean is kept
                because it survives DESCRIBE-degraded mode (when the per-slot
                fingerprints read "unknown"), so a lower-privileged admin can
                still tell whether any key is set. */}
            <InfoRow label="Has RSA public key" value={val("HAS_RSA_PUBLIC_KEY")} search={search} />
            {/* Read-only: MFA is managed via Mins to bypass MFA above or
                ALTER USER … REMOVE MFA METHOD in the SQL editor. */}
            <InfoRow label="MFA (Duo)" value={val("EXT_AUTHN_DUO")} search={search} />
          </tbody></table>
        </>
      )}

      {keyModal && (
        <KeyPairAuthModal
          username={name}
          slot={keyModal}
          // hasKey || degraded: mirror KeyPairSlotRow — when the role can't
          // DESCRIBE USER the fingerprint is blank but a key may be set, so
          // treat the slot as occupied and force the overwrite confirmation.
          slotHasKey={
            val(keyModal === "RSA_PUBLIC_KEY" ? "RSA_PUBLIC_KEY_FP" : "RSA_PUBLIC_KEY_2_FP").trim() !== "" ||
            m["__DESCRIBE_DEGRADED__"] === "1"
          }
          onApplied={load}
          onClose={() => setKeyModal(null)}
        />
      )}

      {grantRoleOpen && (
        <GrantRoleModal
          initialRole={grantRoleOpen.initialRole}
          initialGranteeKind="USER"
          lockGranteeKind
          initialGranteeName={name}
          lockGrantee
          onClose={() => setGrantRoleOpen(null)}
          onSuccess={reloadRoleGrants}
        />
      )}

      {revokeReq && (
        <RevokeGrantModal
          request={revokeReq}
          onClose={() => setRevokeReq(null)}
          onSuccess={reloadRoleGrants}
        />
      )}
    </Modal>
  );
}
