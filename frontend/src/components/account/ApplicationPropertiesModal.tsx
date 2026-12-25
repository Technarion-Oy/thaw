// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useRef } from "react";
import {
  Alert,
  App as AntApp,
  Button,
  Checkbox,
  Input,
  Modal,
  Select,
  Space,
  Spin,
  Tag,
} from "antd";
import {
  AppstoreOutlined,
  CheckOutlined,
  CloseOutlined,
  CopyOutlined,
  FontSizeOutlined,
  SafetyOutlined,
  SearchOutlined,
  TagsOutlined,
  VerticalAlignTopOutlined,
} from "@ant-design/icons";
import {
  AlterApplication,
  AlterApplicationProperty,
  DescribeApplication,
  RenameApplication,
  SetApplicationPolicy,
  UnsetApplicationPolicy,
  UpgradeApplication,
} from "../../../bindings/thaw/internal/app/accountservice";
import {
  ListAccountFeaturePolicies,
  ListAccountMaintenancePolicies,
} from "../../../bindings/thaw/internal/app/policyservice";
import type * as nativeapp from "../../../bindings/thaw/internal/nativeapp/models";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { EditRow, InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import TagsRow from "../shared/TagsRow";
import { useQuotedIdentifiers } from "../shared/createModalHooks";
import { useObjectTags } from "../shared/useObjectTags";
import { resolvedIdentName } from "./accountObjectUtils";
import { nameOptionsFromShow } from "./userPropertyUtils";

interface Props {
  initialRow: nativeapp.ApplicationRow;
  onClose: (changed: boolean) => void;
}

export default function ApplicationPropertiesModal({ initialRow, onClose }: Props) {
  const { modal, message } = AntApp.useApp();
  const quotedIgnoreCase = useQuotedIdentifiers();

  const [name, setName] = useState(initialRow.name);
  const [rows, setRows] = useState<snowflake.PropertyPair[] | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [actionErr, setActionErr] = useState<string | null>(null);
  const changed = useRef(false);

  // Rename
  const [renaming, setRenaming] = useState(false);
  const [renameVal, setRenameVal] = useState("");
  const [renameCS, setRenameCS] = useState(false);
  const [renameSaving, setRenameSaving] = useState(false);
  const [renameErr, setRenameErr] = useState<string | null>(null);

  // Upgrade
  const [upgradeOpen, setUpgradeOpen] = useState(false);
  const [upgradeMode, setUpgradeMode] = useState<"DEFAULT" | "VERSION" | "STAGE_PATH">("DEFAULT");
  const [upgradeVersion, setUpgradeVersion] = useState("");
  const [upgradePatch, setUpgradePatch] = useState("");
  const [upgradeStagePath, setUpgradeStagePath] = useState("");
  const [upgrading, setUpgrading] = useState(false);

  // Policies
  const [policyKind, setPolicyKind] = useState<"FEATURE" | "MAINTENANCE">("FEATURE");
  const [policyName, setPolicyName] = useState("");
  const [policyForce, setPolicyForce] = useState(false);
  const [policyBusy, setPolicyBusy] = useState(false);
  const [featureOpts, setFeatureOpts] = useState<{ value: string; label: string }[]>([]);
  const [maintOpts, setMaintOpts] = useState<{ value: string; label: string }[]>([]);

  const load = useCallback(async (appName: string) => {
    setRows(null);
    setLoadError(null);
    try {
      const propRows = await DescribeApplication(appName);
      setRows(propRows ?? []);
    } catch (e) {
      setLoadError(friendlyError(e));
    }
  }, []);

  useEffect(() => { load(name); }, [name, load]);

  useEffect(() => {
    let active = true;
    ListAccountFeaturePolicies()
      .then((res) => { if (active) setFeatureOpts(nameOptionsFromShow(res).map((o) => ({ value: o.value, label: o.label }))); })
      .catch(() => {});
    ListAccountMaintenancePolicies()
      .then((res) => { if (active) setMaintOpts(nameOptionsFromShow(res).map((o) => ({ value: o.value, label: o.label }))); })
      .catch(() => {});
    return () => { active = false; };
  }, []);

  const objTags = useObjectTags({
    kind: "APPLICATION",
    db: "",
    schema: "",
    name,
    alter: (clause) => AlterApplication(name, clause),
  });

  const get = (key: string, fallback = "") => {
    const found = rows?.find((r) => r.key.toLowerCase() === key.toLowerCase());
    return found ? found.value : fallback;
  };

  const saveProp = async (prop: string, val: string) => {
    await AlterApplicationProperty(name, prop, val);
    changed.current = true;
    message.success("Application updated");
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
      await RenameApplication(name, trimmed, renameCS);
      const nextName = resolvedIdentName(trimmed, renameCS);
      changed.current = true;
      setName(nextName);
      setRenaming(false);
      message.success(`Renamed application to ${nextName}`);
    } catch (e) {
      setRenameErr(friendlyError(e));
    } finally {
      setRenameSaving(false);
    }
  };

  const handleUpgrade = async () => {
    setUpgrading(true);
    setActionErr(null);
    try {
      await UpgradeApplication({
        name,
        mode: upgradeMode,
        version: upgradeVersion.trim(),
        patch: upgradePatch.trim(),
        stagePath: upgradeStagePath.trim(),
      });
      changed.current = true;
      setUpgradeOpen(false);
      message.success(`Application "${name}" upgraded`);
      await load(name);
    } catch (e) {
      setActionErr(friendlyError(e));
    } finally {
      setUpgrading(false);
    }
  };

  const handleSetPolicy = async () => {
    if (!policyName.trim()) return;
    setPolicyBusy(true);
    setActionErr(null);
    try {
      await SetApplicationPolicy(name, policyKind, policyName.trim(), policyForce);
      changed.current = true;
      setPolicyName("");
      message.success(`${policyKind} policy attached to "${name}"`);
      await load(name);
    } catch (e) {
      setActionErr(friendlyError(e));
    } finally {
      setPolicyBusy(false);
    }
  };

  const handleUnsetPolicy = (kind: "FEATURE" | "MAINTENANCE") => {
    modal.confirm({
      title: `Unset ${kind.toLowerCase()} policy on "${name}"?`,
      content: `Runs ALTER APPLICATION "${name}" UNSET ${kind} POLICY.`,
      okText: "Unset",
      okButtonProps: { danger: true },
      onOk: async () => {
        setActionErr(null);
        try {
          await UnsetApplicationPolicy(name, kind);
          changed.current = true;
          message.success(`${kind} policy unset`);
          await load(name);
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

  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };
  const editableKeys = new Set([
    "comment",
    "debug_mode",
    "share_events_with_provider",
    "authorize_telemetry_event_sharing",
  ]);
  const infoRows = (rows ?? []).filter((r) => !editableKeys.has(r.key.toLowerCase()));

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <AppstoreOutlined style={{ color: "var(--link)" }} />
          <span>Application: {name}</span>
          {initialRow.version && <Tag color="blue" style={{ margin: 0 }}>{initialRow.version}</Tag>}
        </Space>
      }
      onCancel={() => onClose(changed.current)}
      width={680}
      styles={{ body: { maxHeight: "76vh", overflowY: "auto" } }}
      footer={[
        <Button key="copy" icon={<CopyOutlined />} disabled={!rows} onClick={copyAll}>Copy</Button>,
        <Button key="close" onClick={() => onClose(changed.current)}>Close</Button>,
      ]}
    >
      {!rows && !loadError && (
        <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>
      )}
      {loadError && (
        <Alert type="error" showIcon message={loadError} style={{ marginBottom: 12 }} />
      )}
      {actionErr && (
        <Alert type="error" showIcon closable onClose={() => setActionErr(null)} message={actionErr} style={{ marginBottom: 10 }} />
      )}

      <div style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 12 }}>
        <Input
          prefix={<SearchOutlined style={{ color: "var(--text-faint)" }} />}
          placeholder="Search properties…"
          allowClear
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          style={{ flex: 1 }}
        />
        <Button
          size="small"
          icon={<VerticalAlignTopOutlined />}
          onClick={() => setUpgradeOpen((v) => !v)}
        >
          Upgrade…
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

      {upgradeOpen && (
        <div style={{ marginBottom: 12, padding: 10, border: "1px solid var(--border)", borderRadius: 6 }}>
          <div style={{ fontSize: 12, fontWeight: 500, marginBottom: 8 }}>Upgrade Application</div>
          <Space direction="vertical" size={8} style={{ width: "100%" }}>
            <Select
              size="small"
              value={upgradeMode}
              onChange={(v) => setUpgradeMode(v)}
              style={{ width: "100%" }}
              options={[
                { value: "DEFAULT", label: "Default (ALTER APPLICATION … UPGRADE)" },
                { value: "VERSION", label: "Specific VERSION [PATCH]" },
                { value: "STAGE_PATH", label: "Stage Path (@pkg.schema.stage/path)" },
              ]}
            />
            {upgradeMode === "VERSION" && (
              <Space>
                <Input size="small" placeholder="Version (e.g. v2_0)" value={upgradeVersion} onChange={(e) => setUpgradeVersion(e.target.value)} />
                <Input size="small" placeholder="Patch (optional)" value={upgradePatch} onChange={(e) => setUpgradePatch(e.target.value)} style={{ width: 120 }} />
              </Space>
            )}
            {upgradeMode === "STAGE_PATH" && (
              <Input
                size="small"
                placeholder="@pkg.schema.stage/v2"
                value={upgradeStagePath}
                onChange={(e) => setUpgradeStagePath(e.target.value)}
                style={{ fontFamily: "monospace" }}
              />
            )}
            <Space>
              <Button size="small" type="primary" loading={upgrading} onClick={handleUpgrade}>
                Run Upgrade
              </Button>
              <Button size="small" onClick={() => setUpgradeOpen(false)}>Cancel</Button>
            </Space>
          </Space>
        </div>
      )}

      {rows && (
        <>
          <div style={SECTION_HEAD}>Settings</div>
          <table style={tableStyle}>
            <tbody>
              <EditRow
                search={search}
                label="Comment"
                value={get("comment", initialRow.comment)}
                type="text"
                hint="Clear to unset"
                onSave={(v) => saveProp("comment", v)}
              />
              <EditRow
                search={search}
                label="DEBUG_MODE"
                value={get("debug_mode") || "FALSE"}
                type="boolean"
                onSave={(v) => saveProp("debugMode", v)}
              />
              <EditRow
                search={search}
                label="SHARE_EVENTS_WITH_PROVIDER"
                value={get("share_events_with_provider") || "FALSE"}
                type="boolean"
                onSave={(v) => saveProp("shareEventsWithProvider", v)}
              />
              <EditRow
                search={search}
                label="AUTHORIZE_TELEMETRY_EVENT_SHARING"
                value={get("authorize_telemetry_event_sharing") || "FALSE"}
                type="boolean"
                onSave={(v) => saveProp("authorizeTelemetryEventSharing", v)}
              />
            </tbody>
          </table>

          {(!search || "policy feature maintenance".includes(search.toLowerCase())) && (
            <>
              <div style={SECTION_HEAD}><Space size={6}><SafetyOutlined />Policies</Space></div>
              <div style={{ padding: "4px 0 8px" }}>
                <Space wrap size={6}>
                  <Select
                    size="small"
                    value={policyKind}
                    onChange={(v) => { setPolicyKind(v); setPolicyName(""); }}
                    style={{ width: 140 }}
                    options={[
                      { value: "FEATURE", label: "Feature Policy" },
                      { value: "MAINTENANCE", label: "Maintenance Policy" },
                    ]}
                  />
                  <Select
                    size="small"
                    showSearch
                    allowClear
                    value={policyName || undefined}
                    onChange={(v) => setPolicyName(v ?? "")}
                    options={policyKind === "FEATURE" ? featureOpts : maintOpts}
                    placeholder="Select policy…"
                    style={{ width: 220 }}
                    filterOption={(input, opt) => (opt?.label ?? "").toLowerCase().includes(input.toLowerCase())}
                  />
                  <Checkbox checked={policyForce} onChange={(e) => setPolicyForce(e.target.checked)} style={{ fontSize: 12 }}>
                    FORCE
                  </Checkbox>
                  <Button size="small" type="primary" loading={policyBusy} disabled={!policyName.trim()} onClick={handleSetPolicy}>
                    Set
                  </Button>
                  <Button size="small" danger onClick={() => handleUnsetPolicy(policyKind)}>
                    Unset {policyKind === "FEATURE" ? "Feature" : "Maintenance"}
                  </Button>
                </Space>
              </div>
            </>
          )}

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

          <div style={SECTION_HEAD}>DESCRIBE APPLICATION</div>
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
