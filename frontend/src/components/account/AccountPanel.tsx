// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: Object Browser & Administration

import { useState, useLayoutEffect, useRef, lazy, Suspense } from "react";
import { App as AntApp, Button, Typography, Tree, Spin, Modal, message } from "antd";
import {
  TeamOutlined,
  ThunderboltOutlined,
  CaretRightFilled,
  CaretDownFilled,
  ReloadOutlined,
  ExportOutlined,
  CopyOutlined,
  FileOutlined,
  DiffOutlined,
  HistoryOutlined,
  BarChartOutlined,
  DisconnectOutlined,
  PlusOutlined,
  DeleteOutlined,
  SafetyCertificateOutlined,
  SafetyOutlined,
  ApartmentOutlined,
} from "@ant-design/icons";
import type { DataNode } from "antd/es/tree";
import type { Key } from "react";
import {
  DropRole,
  DropWarehouse,
  GetRoleDDL,
  GetWarehouseDDL,
} from "../../../bindings/thaw/internal/app/accountservice";
import { ExportAccountObjectsDDL } from "../../../bindings/thaw/internal/app/ddlservice";
import { ListRoles, ListWarehouses } from "../../../bindings/thaw/internal/app/connectionservice";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { useGitStore } from "../../store/gitStore";
import { useDiffStore } from "../../store/diffStore";
import { useConnectionStore } from "../../store/connectionStore";
import { useFeatureFlagsStore } from "../../store/featureFlagsStore";
import { useDeepLinkStore } from "../../store/deepLinkStore";
import { friendlyError } from "../common/PropertyRows";
import UserManagementPanel from "./UserManagementPanel";
import WarehousePropertiesModal from "./WarehousePropertiesModal";
import CreateWarehouseModal from "./CreateWarehouseModal";
import CreateRoleModal from "./CreateRoleModal";
import RolePropertiesModal, { type RoleModalTab } from "./RolePropertiesModal";
import GrantRoleModal from "./GrantRoleModal";
import ObjectGrantsModal from "./ObjectGrantsModal";
import type * as grants from "../../../bindings/thaw/internal/grants/models";
// Lazy — pulls in recharts (+ its d3 deps) only when the metering chart opens.
const WarehouseMeteringModal = lazy(() => import("./WarehouseMeteringModal"));
import BackupPoliciesPanel from "../backup/BackupPoliciesPanel";
import IntegrationsPanel from "./IntegrationsPanel";
import ExternalVolumesPanel from "./ExternalVolumesPanel";
import ResourceMonitorsPanel from "./ResourceMonitorsPanel";
import NetworkPoliciesPanel from "./NetworkPoliciesPanel";
import FailoverGroupsPanel from "./FailoverGroupsPanel";
import ReplicationGroupsPanel from "./ReplicationGroupsPanel";
import ConnectionsPanel from "./ConnectionsPanel";
import ManagedAccountsPanel from "./ManagedAccountsPanel";
import AccountPoliciesPanel from "./AccountPoliciesPanel";
import ApplicationsPanel from "./ApplicationsPanel";
import ListingsPanel from "./ListingsPanel";
import PostgresInstancesPanel from "./PostgresInstancesPanel";
import ProvisionedThroughputPanel from "./ProvisionedThroughputPanel";
import { formatAccountExportSummary } from "./accountObjectUtils";

const { Text } = Typography;
const CLR_SECONDARY = "var(--text-muted)";

interface DdlModal {
  title: string;
  src: string;
  loading: boolean;
  error: string | null;
}

interface AccountCtxMenu {
  x: number;
  y: number;
  kind: "role" | "warehouse" | "group:roles" | "group:warehouses";
  name: string;
}

function buildTree(roles: string[], warehouses: string[]): DataNode[] {
  return [
    {
      key:      "group:roles",
      title:    `Roles (${roles.length})`,
      icon:     <TeamOutlined style={{ color: CLR_SECONDARY }} />,
      isLeaf:   false,
      children: roles.map((name) => ({
        key:    `role:${name}`,
        title:  name,
        icon:   <TeamOutlined style={{ color: CLR_SECONDARY, fontSize: 11 }} />,
        isLeaf: true,
      })),
    },
    {
      key:      "group:warehouses",
      title:    `Warehouses (${warehouses.length})`,
      icon:     <ThunderboltOutlined style={{ color: CLR_SECONDARY }} />,
      isLeaf:   false,
      children: warehouses.map((name) => ({
        key:    `warehouse:${name}`,
        title:  name,
        icon:   <ThunderboltOutlined style={{ color: CLR_SECONDARY, fontSize: 11 }} />,
        isLeaf: true,
      })),
    },
  ];
}

export default function AccountPanel() {
  const { modal } = AntApp.useApp();
  const exportDir = useGitStore((s) => s.exportDir);
  const isConnected = useConnectionStore((s) => s.isConnected);
  const featureFlags = useFeatureFlagsStore((s) => s.flags);

  const [expanded,   setExpanded]   = useState(false);
  const [loaded,     setLoaded]     = useState(false);
  const [loading,    setLoading]    = useState(false);
  const [error,      setError]      = useState<string | null>(null);
  const [roles,      setRoles]      = useState<string[]>([]);
  const [warehouses, setWarehouses] = useState<string[]>([]);
  const [exporting,  setExporting]  = useState(false);
  const [ddlModal,   setDdlModal]   = useState<DdlModal | null>(null);
  const [ctxMenu,    setCtxMenu]    = useState<AccountCtxMenu | null>(null);
  const [roleProps, setRoleProps] = useState<{ name: string; tab: RoleModalTab } | null>(null);
  const [grantRoleTarget, setGrantRoleTarget] = useState<string | null>(null);
  const [objectGrantsTarget, setObjectGrantsTarget] = useState<grants.ObjectTarget | null>(null);
  const [whPropsName,  setWhPropsName]  = useState<string | null>(null);
  const [createWhOpen, setCreateWhOpen] = useState(false);
  const [createRoleOpen, setCreateRoleOpen] = useState(false);
  const [meteringOpen,       setMeteringOpen]       = useState(false);
  const ctxRef = useRef<HTMLDivElement>(null);

  const pendingDiff   = useDiffStore((s) => s.pending);
  const selectForComp = useDiffStore((s) => s.selectForComparison);
  const compareWith   = useDiffStore((s) => s.compareWith);

  // ── Loading ──────────────────────────────────────────────────────────────

  const fetchData = async () => {
    setLoading(true);
    setError(null);
    const [rolesRes, whRes] = await Promise.allSettled([ListRoles(), ListWarehouses()]);
    setRoles(rolesRes.status      === "fulfilled" ? (rolesRes.value ?? []) : []);
    setWarehouses(whRes.status    === "fulfilled" ? (whRes.value   ?? []) : []);
    if (rolesRes.status === "rejected" && whRes.status === "rejected") {
      setError(String(rolesRes.reason));
    }
    setLoaded(true);
    setLoading(false);
  };

  const loadIfNeeded = () => {
    if (!loaded && !loading) fetchData();
  };

  const refresh = () => {
    setLoaded(false);
    setRoles([]);
    setWarehouses([]);
    setError(null);
    fetchData();
  };

  // ── Context menu ─────────────────────────────────────────────────────────

  const onRightClick = ({ event, node }: { event: React.MouseEvent; node: DataNode }) => {
    event.preventDefault();
    const key = String(node.key);
    if (key === "group:roles") {
      if (featureFlags.userRoleManagement) {
        setCtxMenu({ x: event.clientX, y: event.clientY, kind: "group:roles", name: "" });
      }
    } else if (key === "group:warehouses") {
      if (featureFlags.warehouseManagement) {
        setCtxMenu({ x: event.clientX, y: event.clientY, kind: "group:warehouses", name: "" });
      }
    } else if (key.startsWith("role:")) {
      setCtxMenu({ x: event.clientX, y: event.clientY, kind: "role", name: key.slice("role:".length) });
    } else if (key.startsWith("warehouse:")) {
      setCtxMenu({ x: event.clientX, y: event.clientY, kind: "warehouse", name: key.slice("warehouse:".length) });
    }
  };

  // Clamp context menu inside the viewport (runs before browser paint — no flash).
  useLayoutEffect(() => {
    if (!ctxMenu || !ctxRef.current) return;
    const el = ctxRef.current;
    const { width, height } = el.getBoundingClientRect();
    const pad = 8;
    const left = Math.max(pad, Math.min(ctxMenu.x, window.innerWidth  - width  - pad));
    const top  = Math.max(pad, Math.min(ctxMenu.y, window.innerHeight - height - pad));
    el.style.left = `${left}px`;
    el.style.top  = `${top}px`;
  }, [ctxMenu]);

  const openProperties = (kind: "role" | "warehouse", name: string) => {
    setCtxMenu(null);
    if (kind === "warehouse") {
      setWhPropsName(name);
      return;
    }
    setRoleProps({ name, tab: "overview" });
  };

  const handleDropObject = (kind: "role" | "warehouse", name: string) => {
    setCtxMenu(null);
    const label = kind === "warehouse" ? "warehouse" : "role";
    modal.confirm({
      title: `Drop ${label} "${name}"?`,
      content: "This action cannot be undone.",
      okText: "Drop",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          if (kind === "warehouse") {
            await DropWarehouse(name);
          } else {
            await DropRole(name);
          }
          message.success(`${label.charAt(0).toUpperCase() + label.slice(1)} "${name}" dropped`);
          refresh();
        } catch (e) {
          message.error(friendlyError(e));
          throw e;
        }
      },
    });
  };

  const selectForComparison = () => {
    if (!ctxMenu || (ctxMenu.kind !== "role" && ctxMenu.kind !== "warehouse")) return;
    const { kind, name } = ctxMenu;
    setCtxMenu(null);
    selectForComp({
      category: kind,
      label:    `${kind.toUpperCase()}: ${name}`,
      name,
    });
    message.success(`Selected for comparison: ${name}`);
  };

  const compareWithSelected = () => {
    if (!ctxMenu || (ctxMenu.kind !== "role" && ctxMenu.kind !== "warehouse")) return;
    const { kind, name } = ctxMenu;
    setCtxMenu(null);
    compareWith({
      category: kind,
      label:    `${kind.toUpperCase()}: ${name}`,
      name,
    });
  };

  // ── DDL view ─────────────────────────────────────────────────────────────

  const onSelect = async (_keys: Key[], info: { node: DataNode }) => {
    const key = String(info.node.key);

    if (key.startsWith("role:")) {
      const name = key.slice("role:".length);
      setDdlModal({ title: `ROLE: ${name}`, src: "", loading: true, error: null });
      try {
        const src = await GetRoleDDL(name);
        setDdlModal((prev) => prev ? { ...prev, src, loading: false } : null);
      } catch (e) {
        setDdlModal((prev) => prev ? { ...prev, error: String(e), loading: false } : null);
      }
    } else if (key.startsWith("warehouse:")) {
      const name = key.slice("warehouse:".length);
      setDdlModal({ title: `WAREHOUSE: ${name}`, src: "", loading: true, error: null });
      try {
        const src = await GetWarehouseDDL(name);
        setDdlModal((prev) => prev ? { ...prev, src, loading: false } : null);
      } catch (e) {
        setDdlModal((prev) => prev ? { ...prev, error: String(e), loading: false } : null);
      }
    }
  };

  // ── Export ───────────────────────────────────────────────────────────────

  const exportAll = async (e: React.MouseEvent) => {
    e.stopPropagation();
    if (!exportDir) {
      message.warning("Set a working directory in the Git section below.");
      return;
    }
    setExporting(true);
    try {
      const result = await ExportAccountObjectsDDL(exportDir);
      const errs   = result.errors?.length ?? 0;
      const summary = formatAccountExportSummary(result);
      if (errs > 0) {
        message.warning(`${summary} ${errs} error(s).`);
      } else {
        message.success(summary);
      }
      window.dispatchEvent(new CustomEvent("thaw:export-complete"));
    } catch (err) {
      message.error(String(err));
    } finally {
      setExporting(false);
    }
  };

  // ── Render ───────────────────────────────────────────────────────────────

  const treeData = buildTree(roles, warehouses);

  return (
    <div style={{ padding: "4px 4px" }}>
      {!isConnected ? (
        <div style={{ padding: "24px 16px", textAlign: "center", color: "var(--text-muted)" }}>
          <DisconnectOutlined style={{ fontSize: 24, display: "block", margin: "0 auto 8px" }} />
          <div style={{ fontSize: 13, marginBottom: 12 }}>Not connected to Snowflake</div>
          <Button size="small" type="primary" onClick={() => window.dispatchEvent(new Event("thaw:connect"))}>
            Connect to browse objects
          </Button>
        </div>
      ) : (
      <>
        {/* Header */}
        <div style={{ display: "flex", alignItems: "center", padding: "0 2px 0 4px", marginBottom: expanded ? 4 : 0, gap: 1, minWidth: 0 }}>
          <div
            title="Administration"
            style={{ display: "flex", alignItems: "center", gap: 4, cursor: "pointer", flex: 1, minWidth: 0, overflow: "hidden", padding: "2px 4px", borderRadius: 4 }}
            onClick={() => { setExpanded((v) => !v); if (!expanded) loadIfNeeded(); }}
            onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
            onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
          >
            {expanded
              ? <CaretDownFilled style={{ fontSize: 9, color: "var(--text-muted)", flexShrink: 0 }} />
              : <CaretRightFilled style={{ fontSize: 9, color: "var(--text-muted)", flexShrink: 0 }} />
            }
            <TeamOutlined style={{ color: "var(--text)", fontSize: 13, flexShrink: 0 }} />
            <Text
              style={{
                fontSize: 11,
                color: "var(--text)",
                textTransform: "uppercase",
                letterSpacing: "0.05em",
                whiteSpace: "nowrap",
                overflow: "hidden",
                textOverflow: "ellipsis",
                minWidth: 0,
              }}
            >
              Administration
            </Text>
          </div>
          <div style={{ display: "flex", alignItems: "center", gap: 1, flexShrink: 0 }}>
            {featureFlags.userRoleManagement && (
              <Button
                size="small"
                type="text"
                icon={<SafetyCertificateOutlined style={{ fontSize: 11 }} />}
                title="Account Grants & Privileges"
                onClick={() =>
                  setObjectGrantsTarget({
                    objectType: "ACCOUNT",
                    database: "",
                    schema: "",
                    name: "",
                    args: "",
                    rawName: "",
                  })
                }
                style={{ height: 20, width: 20, padding: 0, minWidth: 0 }}
              />
            )}
            {featureFlags.queryActivityHistory && (
              <Button
                size="small"
                type="text"
                icon={<HistoryOutlined style={{ fontSize: 11 }} />}
                title="Query Activity"
                onClick={() => useDeepLinkStore.getState().openQueryHistory()}
                style={{ height: 20, width: 20, padding: 0, minWidth: 0 }}
              />
            )}
            {featureFlags.warehouseCreditUsage && (
              <Button
                size="small"
                type="text"
                icon={<BarChartOutlined style={{ fontSize: 11 }} />}
                title="Warehouse Credit Usage"
                onClick={() => setMeteringOpen(true)}
                style={{ height: 20, width: 20, padding: 0, minWidth: 0 }}
              />
            )}
            {loaded && <>
              <Button
                size="small"
                type="text"
                icon={<ExportOutlined style={{ fontSize: 11 }} />}
                loading={exporting}
                title="Export account objects to files"
                onClick={exportAll}
                style={{ height: 20, width: 20, padding: 0, minWidth: 0 }}
              />
              <Button
                size="small"
                type="text"
                icon={<ReloadOutlined style={{ fontSize: 11 }} />}
                loading={loading}
                onClick={(e) => { e.stopPropagation(); refresh(); }}
                style={{ height: 20, width: 20, padding: 0, minWidth: 0 }}
              />
            </>}
          </div>
        </div>

        {/* Content */}
        {expanded && (
          <div style={{ padding: "0 4px" }}>
            {loading && (
              <Spin size="small" style={{ display: "block", margin: "8px auto" }} />
            )}

            {!loading && error && (
              <Text style={{ fontSize: 11, color: "#f85149", display: "block", padding: "0 8px" }}>
                {error}
              </Text>
            )}

            {!loading && loaded && (
              <div style={{ overflow: "hidden" }}>
                <Tree
                  treeData={treeData}
                  onSelect={onSelect as any}
                  onRightClick={onRightClick as any}
                  defaultExpandAll
                  showIcon
                  blockNode
                  style={{ background: "transparent", color: "var(--text)", fontSize: 12 }}
                />
              </div>
            )}

            {loaded && featureFlags.userRoleManagement && <UserManagementPanel />}
            {loaded && featureFlags.backupPoliciesAndSets && <BackupPoliciesPanel />}
            {loaded && featureFlags.integrationsManagement && <IntegrationsPanel />}
            {loaded && featureFlags.integrationsManagement && <ExternalVolumesPanel />}
            {loaded && featureFlags.warehouseManagement && <ResourceMonitorsPanel />}
            {loaded && featureFlags.userRoleManagement && <NetworkPoliciesPanel />}
            {loaded && featureFlags.userRoleManagement && <AccountPoliciesPanel />}
            {loaded && <FailoverGroupsPanel />}
            {loaded && <ReplicationGroupsPanel />}
            {loaded && <ConnectionsPanel />}
            {loaded && <ManagedAccountsPanel />}
            {loaded && <ApplicationsPanel />}
            {loaded && <ListingsPanel />}
            {loaded && <PostgresInstancesPanel />}
            {loaded && <ProvisionedThroughputPanel />}
          </div>
        )}
      </>
      )}

      {/* Account object context menu */}
      {ctxMenu && (
        <div
          ref={ctxRef}
          style={{
            position: "fixed",
            top: ctxMenu.y,
            left: ctxMenu.x,
            zIndex: 9999,
            background: "var(--bg-overlay)",
            border: "1px solid var(--border)",
            borderRadius: 6,
            boxShadow: "0 4px 16px rgba(0,0,0,0.5)",
            minWidth: 160,
            padding: "4px 0",
          }}
          onClick={(e) => e.stopPropagation()}
          onMouseLeave={() => setCtxMenu(null)}
        >
          {ctxMenu.kind === "group:roles" ? (
            <div
              style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
              onClick={() => { setCtxMenu(null); setCreateRoleOpen(true); }}
            >
              <PlusOutlined style={{ fontSize: 12 }} />
              Create Role…
            </div>
          ) : ctxMenu.kind === "group:warehouses" ? (
            <div
              style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
              onClick={() => { setCtxMenu(null); setCreateWhOpen(true); }}
            >
              <PlusOutlined style={{ fontSize: 12 }} />
              Create Warehouse…
            </div>
          ) : (
            <>
              <div
                style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
                onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                onClick={() => openProperties(ctxMenu.kind as "role" | "warehouse", ctxMenu.name)}
              >
                <FileOutlined style={{ fontSize: 12 }} />
                Properties
              </div>
              {ctxMenu.kind === "role" && (
                <>
                  <div
                    style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
                    onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                    onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                    onClick={() => {
                      const roleName = ctxMenu.name;
                      setCtxMenu(null);
                      setRoleProps({ name: roleName, tab: "hierarchy" });
                    }}
                  >
                    <ApartmentOutlined style={{ fontSize: 12 }} />
                    Grants &amp; Hierarchy…
                  </div>
                  <div
                    style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
                    onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                    onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                    onClick={() => {
                      const roleName = ctxMenu.name;
                      setCtxMenu(null);
                      setGrantRoleTarget(roleName);
                    }}
                  >
                    <SafetyOutlined style={{ fontSize: 12 }} />
                    Grant Role…
                  </div>
                </>
              )}
              {ctxMenu.kind === "warehouse" && (
                <div
                  style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
                  onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                  onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                  onClick={() => {
                    const whName = ctxMenu.name;
                    setCtxMenu(null);
                    setObjectGrantsTarget({
                      objectType: "WAREHOUSE",
                      database: "",
                      schema: "",
                      name: whName,
                      args: "",
                      rawName: "",
                    });
                  }}
                >
                  <SafetyCertificateOutlined style={{ fontSize: 12 }} />
                  Grants &amp; Privileges…
                </div>
              )}
              <div
                style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
                onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                onClick={selectForComparison}
              >
                <DiffOutlined style={{ fontSize: 12 }} />
                Select for Comparison
              </div>
              {pendingDiff !== null && (
                <div
                  style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
                  onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                  onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                  onClick={compareWithSelected}
                >
                  <DiffOutlined style={{ fontSize: 12, color: "var(--accent)" }} />
                  {`Compare with: ${pendingDiff.label}`}
                </div>
              )}
              {((ctxMenu.kind === "role" && featureFlags.userRoleManagement) ||
                (ctxMenu.kind === "warehouse" && featureFlags.warehouseManagement)) && (
                <div
                  style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "#f85149" }}
                  onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                  onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                  onClick={() => handleDropObject(ctxMenu.kind as "role" | "warehouse", ctxMenu.name)}
                >
                  <DeleteOutlined style={{ fontSize: 12 }} />
                  Drop
                </div>
              )}
            </>
          )}
        </div>
      )}

      {/* Warehouse metering modal */}
      {meteringOpen && (
        <Suspense fallback={null}>
          <WarehouseMeteringModal onClose={() => setMeteringOpen(false)} />
        </Suspense>
      )}

      {/* Warehouse properties modal (editable) */}
      {whPropsName && (
        <WarehousePropertiesModal
          name={whPropsName}
          onClose={() => setWhPropsName(null)}
          onRename={(newName) => {
            setWarehouses((prev) => prev.map((w) => (w === whPropsName ? newName : w)));
            setWhPropsName(newName);
          }}
        />
      )}

      {/* Create warehouse modal */}
      {createWhOpen && (
        <CreateWarehouseModal
          onClose={() => setCreateWhOpen(false)}
          onSuccess={refresh}
        />
      )}

      {/* Create role modal */}
      {createRoleOpen && (
        <CreateRoleModal
          onClose={() => setCreateRoleOpen(false)}
          onSuccess={refresh}
        />
      )}

      {/* Role properties modal (editable + hierarchy & privileges) */}
      {roleProps && (
        <RolePropertiesModal
          name={roleProps.name}
          initialTab={roleProps.tab}
          onClose={() => setRoleProps(null)}
          onRename={(newName) => {
            setRoles((prev) => prev.map((r) => (r === roleProps.name ? newName : r)));
            setRoleProps((prev) => (prev ? { ...prev, name: newName } : null));
          }}
        />
      )}

      {/* Quick Grant Role modal from role context menu */}
      {grantRoleTarget && (
        <GrantRoleModal
          initialRole={grantRoleTarget}
          lockRole
          onClose={() => setGrantRoleTarget(null)}
          onSuccess={refresh}
        />
      )}

      {/* Account / Warehouse Grants & Privileges modal */}
      {objectGrantsTarget && (
        <ObjectGrantsModal
          target={objectGrantsTarget}
          onClose={() => setObjectGrantsTarget(null)}
        />
      )}

      {/* DDL modal */}
      <Modal
        open={ddlModal !== null}
        title={ddlModal?.title}
        onCancel={() => setDdlModal(null)}
        footer={null}
        width={780}
        styles={{ body: { padding: 0 } }}
      >
        {ddlModal?.loading && (
          <div style={{ padding: 32, textAlign: "center" }}>
            <Spin />
          </div>
        )}
        {ddlModal?.error && (
          <div style={{ padding: 16, color: "#f85149", fontFamily: "monospace", fontSize: 12 }}>
            {ddlModal.error}
          </div>
        )}
        {!ddlModal?.loading && !ddlModal?.error && ddlModal?.src && (
          <div style={{ position: "relative" }}>
            {/* Copy button */}
            <Button
              size="small"
              icon={<CopyOutlined />}
              title="Copy to clipboard"
              style={{
                position: "absolute",
                top: 10,
                right: 10,
                zIndex: 1,
                background: "var(--border)",
                border: "1px solid var(--text-faint)",
                color: "var(--text)",
              }}
              onClick={async () => {
                await ClipboardSetText(ddlModal.src);
                message.success("Copied to clipboard");
              }}
            />
            {/* DDL text — userSelect overrides Wails' global user-select:none */}
            <pre
              style={{
                margin: 0,
                padding: 16,
                background: "var(--bg)",
                color: "var(--text)",
                fontFamily: "'JetBrains Mono', 'Cascadia Code', monospace",
                fontSize: 12,
                lineHeight: 1.6,
                overflowX: "auto",
                maxHeight: "60vh",
                overflowY: "auto",
                borderRadius: "0 0 6px 6px",
                userSelect: "text",
                WebkitUserSelect: "text",
              } as React.CSSProperties}
              onContextMenu={async (e) => {
                e.preventDefault();
                const selection = window.getSelection()?.toString().trim();
                const text = selection || ddlModal.src;
                await ClipboardSetText(text);
                message.success(selection ? "Selection copied" : "Copied to clipboard");
              }}
            >
              {ddlModal.src}
            </pre>
          </div>
        )}
      </Modal>
    </div>
  );
}
