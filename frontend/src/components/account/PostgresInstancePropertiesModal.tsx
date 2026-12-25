// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useRef } from "react";
import {
  Alert,
  App as AntApp,
  Button,
  Input,
  Modal,
  Select,
  Space,
  Spin,
  Tag,
  Typography,
} from "antd";
import {
  CheckOutlined,
  CloseOutlined,
  CopyOutlined,
  DatabaseOutlined,
  FontSizeOutlined,
  KeyOutlined,
  PauseCircleOutlined,
  PlayCircleOutlined,
  SearchOutlined,
  TagsOutlined,
} from "@ant-design/icons";
import {
  AlterPostgresInstance,
  AlterPostgresInstanceProperty,
  DescribePostgresInstance,
  ListIntegrations,
  ListNetworkPolicies,
  RenamePostgresInstance,
  ResetPostgresInstanceAccess,
  ResumePostgresInstance,
  SuspendPostgresInstance,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as postgresinstance from "../../../bindings/thaw/internal/postgresinstance/models";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { EditRow, InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import TagsRow from "../shared/TagsRow";
import { useQuotedIdentifiers } from "../shared/createModalHooks";
import { useObjectTags } from "../shared/useObjectTags";
import { POSTGRES_APPLY_PROPERTIES, resolvedIdentName } from "./accountObjectUtils";

const { Text } = Typography;

interface Props {
  initialRow: postgresinstance.PostgresInstanceRow;
  onClose: (changed: boolean) => void;
}

const COMPUTE_FAMILIES = [
  "BURST_XS", "BURST_S", "BURST_M",
  "STANDARD_M", "STANDARD_L", "STANDARD_XL", "STANDARD_2XL", "STANDARD_4XL",
  "HIGHMEM_L", "HIGHMEM_XL", "HIGHMEM_2XL", "HIGHMEM_4XL",
];

export default function PostgresInstancePropertiesModal({ initialRow, onClose }: Props) {
  const { modal, message } = AntApp.useApp();
  const quotedIgnoreCase = useQuotedIdentifiers();

  const [name, setName] = useState(initialRow.name);
  const [rows, setRows] = useState<snowflake.PropertyPair[] | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [actionErr, setActionErr] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [applyMode, setApplyMode] = useState<"" | "IMMEDIATELY" | "ON">("");
  const [applyOnTime, setApplyOnTime] = useState("");
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const changed = useRef(false);

  const [renaming, setRenaming] = useState(false);
  const [renameVal, setRenameVal] = useState("");
  const [renameCS, setRenameCS] = useState(false);
  const [renameSaving, setRenameSaving] = useState(false);
  const [renameErr, setRenameErr] = useState<string | null>(null);

  const [npNames, setNpNames] = useState<string[]>([]);
  const [siNames, setSiNames] = useState<string[]>([]);

  const load = useCallback(async (instName: string) => {
    setRows(null);
    setLoadError(null);
    try {
      const propRows = await DescribePostgresInstance(instName);
      setRows(propRows ?? []);
    } catch (e) {
      setLoadError(friendlyError(e));
    }
  }, []);

  useEffect(() => { load(name); }, [name, load]);

  useEffect(() => {
    let active = true;
    ListNetworkPolicies()
      .then((res) => { if (active) setNpNames((res ?? []).map((r) => r.name)); })
      .catch(() => {});
    ListIntegrations("STORAGE")
      .then((res) => { if (active) setSiNames((res ?? []).map((r) => r.name)); })
      .catch(() => {});
    return () => { active = false; };
  }, []);

  const objTags = useObjectTags({
    kind: "POSTGRES INSTANCE",
    db: "",
    schema: "",
    name,
    alter: (clause) => AlterPostgresInstance(name, clause),
  });

  const get = (key: string, fallback = "") => {
    const found = rows?.find((r) => r.key.toLowerCase() === key.toLowerCase());
    return found ? found.value : fallback;
  };

  const saveProp = async (property: string, value: string) => {
    const useApply = POSTGRES_APPLY_PROPERTIES.has(property);
    await AlterPostgresInstanceProperty({
      name,
      property,
      value,
      applyMode: useApply ? applyMode : "",
      applyOnTime: useApply ? applyOnTime.trim() : "",
    });
    changed.current = true;
    message.success("Postgres instance updated");
    await load(name);
  };

  const saveRename = async () => {
    const trimmed = renameVal.trim();
    if (!trimmed || trimmed === name) {
      setRenaming(false);
      return;
    }
    setRenameSaving(true);
    setRenameErr(null);
    try {
      await RenamePostgresInstance(name, trimmed, renameCS);
      const nextName = resolvedIdentName(trimmed, renameCS);
      changed.current = true;
      setName(nextName);
      setRenaming(false);
      message.success(`Renamed Postgres instance to ${nextName}`);
    } catch (e) {
      setRenameErr(friendlyError(e));
    } finally {
      setRenameSaving(false);
    }
  };

  const handleLifecycle = async (action: "suspend" | "resume") => {
    setBusyAction(action);
    setActionErr(null);
    try {
      if (action === "suspend") await SuspendPostgresInstance(name);
      else await ResumePostgresInstance(name);
      changed.current = true;
      message.success(`Postgres instance "${name}": ${action} requested`);
      await load(name);
    } catch (e) {
      setActionErr(friendlyError(e));
    } finally {
      setBusyAction(null);
    }
  };

  const handleResetAccess = (role: "snowflake_admin" | "application") => {
    modal.confirm({
      title: `Reset '${role}' access on "${name}"?`,
      content: `Runs ALTER POSTGRES INSTANCE "${name}" RESET ACCESS FOR '${role}'. Existing credentials for this role will be rotated.`,
      okText: "Reset Access",
      okButtonProps: { danger: true },
      onOk: async () => {
        setActionErr(null);
        try {
          const out = await ResetPostgresInstanceAccess(name, role);
          changed.current = true;
          modal.info({
            title: `New '${role}' Credentials`,
            width: 560,
            content: (
              <pre
                style={{
                  background: "var(--bg)",
                  padding: 10,
                  borderRadius: 6,
                  fontSize: 11,
                  fontFamily: "monospace",
                  whiteSpace: "pre-wrap",
                  wordBreak: "break-all",
                  userSelect: "text",
                  WebkitUserSelect: "text",
                } as React.CSSProperties}
              >
                {out || "Access reset completed."}
              </pre>
            ),
            okText: "Copy & Close",
            onOk: () => out ? ClipboardSetText(out).then(() => message.success("Copied")) : undefined,
          });
        } catch (e) {
          setActionErr(friendlyError(e));
        }
      },
    });
  };

  const copyAll = () => {
    if (!rows) return;
    const text = rows.map((r) => `${r.key}: ${r.value}`).join("\n");
    ClipboardSetText(text).then(() => message.success("Copied to clipboard"));
  };

  const host = get("host") || initialRow.host;
  const plId = get("privatelink_service_identifier") || initialRow.privatelinkServiceIdentifier;
  const state = get("state") || initialRow.state;

  const editableKeys = new Set([
    "comment",
    "compute_family",
    "storage_size_gb",
    "authentication_authority",
    "postgres_version",
    "high_availability",
    "network_policy",
    "storage_integration",
    "maintenance_window_start",
    "postgres_settings",
  ]);
  const infoRows = (rows ?? []).filter((r) => !editableKeys.has(r.key.toLowerCase()));
  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <DatabaseOutlined style={{ color: "var(--link)" }} />
          <span>Postgres Instance: {name}</span>
          {state && <Tag color={state.toUpperCase() === "READY" ? "green" : "default"} style={{ margin: 0 }}>{state}</Tag>}
        </Space>
      }
      onCancel={() => onClose(changed.current)}
      width={720}
      styles={{ body: { maxHeight: "78vh", overflowY: "auto" } }}
      footer={[
        <Button key="copy" icon={<CopyOutlined />} disabled={!rows} onClick={copyAll}>Copy</Button>,
        <Button key="close" onClick={() => onClose(changed.current)}>Close</Button>,
      ]}
    >
      <div style={{ display: "flex", gap: 6, flexWrap: "wrap", marginBottom: 10 }}>
        <Button size="small" icon={<PauseCircleOutlined />} loading={busyAction === "suspend"} onClick={() => handleLifecycle("suspend")}>
          Suspend
        </Button>
        <Button size="small" icon={<PlayCircleOutlined />} loading={busyAction === "resume"} onClick={() => handleLifecycle("resume")}>
          Resume
        </Button>
        <Button size="small" icon={<KeyOutlined />} onClick={() => handleResetAccess("snowflake_admin")}>
          Reset snowflake_admin…
        </Button>
        <Button size="small" icon={<KeyOutlined />} onClick={() => handleResetAccess("application")}>
          Reset application…
        </Button>
        <Button
          size="small"
          icon={<FontSizeOutlined />}
          onClick={() => { setRenaming((v) => !v); setRenameVal(name); setRenameCS(false); setRenameErr(null); }}
        >
          Rename
        </Button>
      </div>

      {renaming && (
        <div style={{ marginBottom: 12, padding: 10, border: "1px solid var(--border)", borderRadius: 6 }}>
          <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
            <Input
              size="small"
              value={renameVal}
              onChange={(e) => { setRenameVal(e.target.value); setRenameErr(null); }}
              onPressEnter={saveRename}
              autoFocus
              addonBefore="New name:"
              style={{ maxWidth: 320, fontFamily: "monospace", fontSize: 12 }}
              status={renameErr ? "error" : undefined}
            />
            <Button size="small" type="primary" icon={<CheckOutlined />} loading={renameSaving} onClick={saveRename} />
            <Button size="small" icon={<CloseOutlined />} disabled={renameSaving} onClick={() => setRenaming(false)} />
          </div>
          <ObjectNameCaseControl
            name={renameVal}
            caseSensitive={renameCS}
            onCaseSensitiveChange={setRenameCS}
            quotedIdentifiersIgnoreCase={quotedIgnoreCase}
          />
          {renameErr && (
            <div style={{ color: "#f85149", fontSize: 11, fontFamily: "monospace", marginTop: 4 }}>{renameErr}</div>
          )}
        </div>
      )}

      {actionErr && (
        <Alert type="error" showIcon closable onClose={() => setActionErr(null)} message={actionErr} style={{ marginBottom: 10 }} />
      )}
      {loadError && (
        <Alert type="error" showIcon message={loadError} style={{ marginBottom: 10 }} />
      )}

      {host && (
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 8,
            padding: "6px 10px",
            marginBottom: 8,
            border: "1px solid var(--border)",
            borderRadius: 6,
            background: "var(--bg)",
          }}
        >
          <Text type="secondary" style={{ fontSize: 11, flexShrink: 0 }}>Host</Text>
          <Text style={{ fontFamily: "monospace", fontSize: 12, flex: 1, userSelect: "text", WebkitUserSelect: "text" } as React.CSSProperties}>
            {host}
          </Text>
          <Button size="small" icon={<CopyOutlined />} onClick={() => ClipboardSetText(host).then(() => message.success("Host copied"))}>
            Copy
          </Button>
        </div>
      )}

      {plId && (
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 8,
            padding: "6px 10px",
            marginBottom: 10,
            border: "1px solid var(--border)",
            borderRadius: 6,
            background: "var(--bg)",
          }}
        >
          <Text type="secondary" style={{ fontSize: 11, flexShrink: 0 }}>PrivateLink</Text>
          <Text style={{ fontFamily: "monospace", fontSize: 12, flex: 1, userSelect: "text", WebkitUserSelect: "text" } as React.CSSProperties}>
            {plId}
          </Text>
          <Button size="small" icon={<CopyOutlined />} onClick={() => ClipboardSetText(plId).then(() => message.success("PrivateLink ID copied"))}>
            Copy
          </Button>
        </div>
      )}

      {!rows && !loadError && (
        <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>
      )}

      {rows && (
        <>
          <div style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 10, flexWrap: "wrap" }}>
            <Input
              prefix={<SearchOutlined style={{ color: "var(--text-faint)" }} />}
              placeholder="Search properties…"
              allowClear
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              style={{ flex: 1, minWidth: 180 }}
            />
            <Select
              size="small"
              value={applyMode}
              onChange={(v) => setApplyMode(v)}
              style={{ width: 220 }}
              title="Applies to COMPUTE_FAMILY, STORAGE_SIZE_GB, POSTGRES_VERSION, and POSTGRES_SETTINGS"
              options={[
                { value: "", label: "Maintenance Apply: Default" },
                { value: "IMMEDIATELY", label: "APPLY IMMEDIATELY" },
                { value: "ON", label: "APPLY ON timestamp" },
              ]}
            />
            {applyMode === "ON" && (
              <Input
                size="small"
                placeholder="YYYY-MM-DD HH:MM:SS"
                value={applyOnTime}
                onChange={(e) => setApplyOnTime(e.target.value)}
                style={{ width: 180, fontFamily: "monospace" }}
              />
            )}
          </div>

          <div style={SECTION_HEAD}>Configuration</div>
          <table style={tableStyle}>
            <tbody>
              <EditRow
                search={search}
                label="COMPUTE_FAMILY"
                value={get("compute_family") || initialRow.computeFamily}
                type="select"
                options={COMPUTE_FAMILIES.map((f) => ({ value: f, label: f }))}
                onSave={(v) => saveProp("computeFamily", v)}
              />
              <EditRow
                search={search}
                label="STORAGE_SIZE_GB"
                value={get("storage_size_gb") || initialRow.storageSizeGb}
                type="number"
                onSave={(v) => saveProp("storageSizeGb", v)}
              />
              <EditRow
                search={search}
                label="HIGH_AVAILABILITY"
                value={get("high_availability") || (initialRow.highAvailability ? "TRUE" : "FALSE")}
                type="boolean"
                onSave={(v) => saveProp("highAvailability", v)}
              />
              <EditRow
                search={search}
                label="POSTGRES_VERSION"
                value={get("postgres_version") || initialRow.postgresVersion}
                type="select"
                options={[
                  { value: "16", label: "16" },
                  { value: "17", label: "17" },
                  { value: "18", label: "18" },
                ]}
                onSave={(v) => saveProp("postgresVersion", v)}
              />
              <EditRow
                search={search}
                label="AUTHENTICATION_AUTHORITY"
                value={get("authentication_authority")}
                type="select"
                options={[
                  { value: "POSTGRES", label: "POSTGRES" },
                  { value: "POSTGRES_OR_SNOWFLAKE", label: "POSTGRES_OR_SNOWFLAKE" },
                ]}
                onSave={(v) => saveProp("authenticationAuthority", v)}
              />
              <EditRow
                search={search}
                label="NETWORK_POLICY"
                value={get("network_policy")}
                type="select"
                options={npNames.map((n) => ({ value: n, label: n }))}
                hint="Clear to unset"
                onSave={(v) => saveProp("networkPolicy", v)}
              />
              <EditRow
                search={search}
                label="STORAGE_INTEGRATION"
                value={get("storage_integration")}
                type="select"
                options={siNames.map((n) => ({ value: n, label: n }))}
                hint="Clear to unset"
                onSave={(v) => saveProp("storageIntegration", v)}
              />
              <EditRow
                search={search}
                label="MAINTENANCE_WINDOW_START"
                value={get("maintenance_window_start")}
                type="number"
                hint="Hour 0–23 UTC; clear to unset"
                onSave={(v) => saveProp("maintenanceWindowStart", v)}
              />
              <EditRow
                search={search}
                label="POSTGRES_SETTINGS"
                value={get("postgres_settings")}
                type="text"
                hint="JSON object; clear to unset"
                onSave={(v) => saveProp("postgresSettings", v)}
              />
              <EditRow
                search={search}
                label="Comment"
                value={get("comment", initialRow.comment)}
                type="text"
                hint="Clear to unset"
                onSave={(v) => saveProp("comment", v)}
              />
            </tbody>
          </table>

          {(!search || "tags".includes(search.toLowerCase())) && (
            <>
              <div style={SECTION_HEAD}><Space size={6}><TagsOutlined />Tags</Space></div>
              <table style={tableStyle}>
                <tbody>
                  <TagsRow
                    hideLabel
                    tags={objTags.tags}
                    nameOptions={objTags.nameOptions}
                    onSetTag={objTags.setTag}
                    onUnsetTag={objTags.unsetTag}
                  />
                </tbody>
              </table>
            </>
          )}

          <div style={SECTION_HEAD}>DESCRIBE POSTGRES INSTANCE</div>
          <table style={tableStyle}>
            <tbody>
              {infoRows.map((r) => (
                <InfoRow key={r.key} label={r.key} value={r.value} search={search} />
              ))}
            </tbody>
          </table>
        </>
      )}
    </Modal>
  );
}
