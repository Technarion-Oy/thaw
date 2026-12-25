// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useLayoutEffect, useRef } from "react";
import { App as AntApp, Button, Spin, Tag, Typography, message } from "antd";
import {
  CaretDownFilled,
  CaretRightFilled,
  ClusterOutlined,
  DeleteOutlined,
  FileOutlined,
  PauseCircleOutlined,
  PlayCircleOutlined,
  PlusOutlined,
  ReloadOutlined,
  SwapOutlined,
  SyncOutlined,
} from "@ant-design/icons";
import {
  DropFailoverGroup,
  ListFailoverGroups,
  PromoteFailoverGroupPrimary,
  RefreshFailoverGroup,
  ResumeFailoverGroup,
  SuspendFailoverGroup,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as failovergroup from "../../../bindings/thaw/internal/failovergroup/models";
import { friendlyError } from "../common/PropertyRows";
import AccountCtxMenuItem from "./AccountCtxMenuItem";
import {
  failoverGroupActions,
  formatGroupSubtitle,
  groupRowKey,
  sortTopologyRows,
} from "./accountObjectUtils";
import CreateFailoverGroupModal from "./CreateFailoverGroupModal";
import FailoverGroupPropertiesModal from "./FailoverGroupPropertiesModal";

const { Text } = Typography;

interface CtxMenu {
  x: number;
  y: number;
  kind: "header" | "item";
  row?: failovergroup.FailoverGroupRow;
}

export default function FailoverGroupsPanel() {
  const { modal } = AntApp.useApp();

  const [expanded, setExpanded] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [rows, setRows] = useState<failovergroup.FailoverGroupRow[]>([]);

  const [ctxMenu, setCtxMenu] = useState<CtxMenu | null>(null);
  const ctxRef = useRef<HTMLDivElement>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [propsRow, setPropsRow] = useState<failovergroup.FailoverGroupRow | null>(null);

  useLayoutEffect(() => {
    if (!ctxMenu || !ctxRef.current) return;
    const el = ctxRef.current;
    const { width, height } = el.getBoundingClientRect();
    const pad = 8;
    el.style.left = `${Math.max(pad, Math.min(ctxMenu.x, window.innerWidth - width - pad))}px`;
    el.style.top = `${Math.max(pad, Math.min(ctxMenu.y, window.innerHeight - height - pad))}px`;
  }, [ctxMenu]);

  const load = async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await ListFailoverGroups();
      setRows(sortTopologyRows(data ?? []));
      setLoaded(true);
    } catch (e) {
      setError(friendlyError(e));
    } finally {
      setLoading(false);
    }
  };

  const toggle = () => {
    const next = !expanded;
    setExpanded(next);
    if (next && !loaded && !loading) load();
  };

  const handleRefresh = async (name: string) => {
    setCtxMenu(null);
    try {
      await RefreshFailoverGroup(name);
      message.success(`Failover group "${name}" refreshed`);
      await load();
    } catch (e) {
      message.error(friendlyError(e));
    }
  };

  const handleSuspend = async (name: string, immediate: boolean) => {
    setCtxMenu(null);
    try {
      await SuspendFailoverGroup(name, immediate);
      message.success(`Failover group "${name}" suspended${immediate ? " immediately" : ""}`);
      await load();
    } catch (e) {
      message.error(friendlyError(e));
    }
  };

  const handleResume = async (name: string) => {
    setCtxMenu(null);
    try {
      await ResumeFailoverGroup(name);
      message.success(`Failover group "${name}" resumed`);
      await load();
    } catch (e) {
      message.error(friendlyError(e));
    }
  };

  const handlePromote = (name: string) => {
    setCtxMenu(null);
    modal.confirm({
      title: `Promote failover group "${name}" to PRIMARY?`,
      content: "This promotes the secondary failover group in the current account to primary and demotes the previous primary.",
      okText: "Promote to Primary",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await PromoteFailoverGroupPrimary(name);
          message.success(`Failover group "${name}" promoted to PRIMARY`);
          await load();
        } catch (e) {
          message.error(friendlyError(e));
        }
      },
    });
  };

  const handleDrop = (name: string) => {
    setCtxMenu(null);
    modal.confirm({
      title: `Drop failover group "${name}"?`,
      content: "This drops the failover group in the current account and cannot be undone.",
      okText: "Drop",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await DropFailoverGroup(name);
          message.success(`Failover group "${name}" dropped`);
          await load();
        } catch (e) {
          message.error(friendlyError(e));
        }
      },
    });
  };

  const ctxActions = ctxMenu?.row ? failoverGroupActions(ctxMenu.row) : null;

  return (
    <div style={{ borderTop: "1px solid var(--border)", padding: "4px 4px" }}>
      <div
        style={{ display: "flex", alignItems: "center", padding: "0 4px 0 8px", marginBottom: expanded ? 4 : 0, gap: 2 }}
        onContextMenu={(e) => {
          e.preventDefault();
          setCtxMenu({ x: e.clientX, y: e.clientY, kind: "header" });
        }}
      >
        <div
          style={{ display: "flex", alignItems: "center", gap: 4, cursor: "pointer", flex: 1, padding: "2px 4px", borderRadius: 4 }}
          onClick={toggle}
          onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
          onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
        >
          {expanded
            ? <CaretDownFilled style={{ fontSize: 9, color: "var(--text-muted)" }} />
            : <CaretRightFilled style={{ fontSize: 9, color: "var(--text-muted)" }} />}
          <ClusterOutlined style={{ color: "var(--text)", fontSize: 13 }} />
          <Text style={{ fontSize: 11, color: "var(--text)", textTransform: "uppercase", letterSpacing: "0.08em" }}>
            Failover Groups{loaded ? ` (${rows.length})` : ""}
          </Text>
        </div>
        <Button
          size="small"
          type="text"
          icon={<PlusOutlined style={{ fontSize: 11 }} />}
          title="Create Failover Group…"
          onClick={(e) => { e.stopPropagation(); setCreateOpen(true); }}
          style={{ height: 20, padding: "0 4px", minWidth: 0 }}
        />
        <Button
          size="small"
          type="text"
          icon={<ReloadOutlined style={{ fontSize: 11 }} />}
          loading={loading}
          title="Reload failover groups"
          onClick={(e) => { e.stopPropagation(); setExpanded(true); load(); }}
          style={{ height: 20, padding: "0 4px", minWidth: 0 }}
        />
      </div>

      {expanded && (
        <div style={{ padding: "0 8px 4px" }} onClick={() => ctxMenu && setCtxMenu(null)}>
          {loading && <Spin size="small" style={{ display: "block", margin: "8px auto" }} />}
          {!loading && error && (
            <Text style={{ fontSize: 11, color: "#f85149", display: "block", padding: "2px 4px" }}>{error}</Text>
          )}
          {!loading && !error && loaded && rows.length === 0 && (
            <Text type="secondary" style={{ fontSize: 11, display: "block", padding: "2px 4px" }}>
              No failover groups found.
            </Text>
          )}
          {!loading && !error && rows.map((r) => (
            <div
              key={groupRowKey(r)}
              style={{
                display: "flex",
                flexDirection: "column",
                padding: "4px 6px",
                borderRadius: 4,
                cursor: "pointer",
                fontSize: 12,
                color: r.isLocal ? "var(--text)" : "var(--text-muted)",
              }}
              onClick={() => setPropsRow(r)}
              onContextMenu={(e) => {
                e.preventDefault();
                setCtxMenu({ x: e.clientX, y: e.clientY, kind: "item", row: r });
              }}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
              title={`${r.name} (${r.accountName || "unknown account"}${r.isLocal ? " — local" : " — remote, read-only"})${r.comment ? ` — ${r.comment}` : ""}`}
            >
              <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
                <ClusterOutlined style={{ color: "var(--text-muted)", fontSize: 11, flexShrink: 0 }} />
                <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1 }}>
                  {r.name}
                </span>
                {!r.isLocal && (
                  <Tag style={{ margin: 0, fontSize: 9, lineHeight: "14px", padding: "0 4px" }}>
                    REMOTE
                  </Tag>
                )}
                <Tag
                  color={r.isPrimary ? "blue" : "default"}
                  style={{ margin: 0, fontSize: 9, lineHeight: "14px", padding: "0 4px" }}
                >
                  {r.isPrimary ? "PRI" : "SEC"}
                </Tag>
              </div>
              <div style={{ fontSize: 10, color: "var(--text-muted)", paddingLeft: 15, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                {formatGroupSubtitle(r)}
              </div>
            </div>
          ))}
        </div>
      )}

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
            minWidth: 200,
            padding: "4px 0",
          }}
          onClick={(e) => e.stopPropagation()}
          onMouseLeave={() => setCtxMenu(null)}
        >
          {ctxMenu.kind === "header" ? (
            <AccountCtxMenuItem
              icon={<PlusOutlined style={{ fontSize: 12 }} />}
              label="Create Failover Group…"
              onClick={() => { setCtxMenu(null); setCreateOpen(true); }}
            />
          ) : ctxMenu.row && ctxActions && (
            <>
              <AccountCtxMenuItem
                icon={<FileOutlined style={{ fontSize: 12 }} />}
                label={ctxMenu.row.isLocal ? "Properties…" : "View Details…"}
                onClick={() => { const r = ctxMenu.row; setCtxMenu(null); if (r) setPropsRow(r); }}
              />
              {ctxActions.canRefresh && (
                <AccountCtxMenuItem
                  icon={<SyncOutlined style={{ fontSize: 12 }} />}
                  label="Refresh Now"
                  onClick={() => handleRefresh(ctxMenu.row!.name)}
                />
              )}
              {ctxActions.canSuspendResume && (
                <>
                  <AccountCtxMenuItem
                    icon={<PauseCircleOutlined style={{ fontSize: 12 }} />}
                    label="Suspend"
                    onClick={() => handleSuspend(ctxMenu.row!.name, false)}
                  />
                  <AccountCtxMenuItem
                    icon={<PlayCircleOutlined style={{ fontSize: 12 }} />}
                    label="Resume"
                    onClick={() => handleResume(ctxMenu.row!.name)}
                  />
                </>
              )}
              {ctxActions.canPromote && (
                <AccountCtxMenuItem
                  icon={<SwapOutlined style={{ fontSize: 12 }} />}
                  label="Promote to Primary…"
                  danger
                  onClick={() => handlePromote(ctxMenu.row!.name)}
                />
              )}
              {ctxActions.canDrop && (
                <AccountCtxMenuItem
                  icon={<DeleteOutlined style={{ fontSize: 12 }} />}
                  label="Drop"
                  danger
                  onClick={() => handleDrop(ctxMenu.row!.name)}
                />
              )}
            </>
          )}
        </div>
      )}

      {createOpen && (
        <CreateFailoverGroupModal
          onClose={() => setCreateOpen(false)}
          onSuccess={() => { setExpanded(true); load(); }}
        />
      )}

      {propsRow && (
        <FailoverGroupPropertiesModal
          initialRow={propsRow}
          onClose={(changed) => {
            setPropsRow(null);
            if (changed) load();
          }}
        />
      )}
    </div>
  );
}
