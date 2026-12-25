// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useLayoutEffect, useRef } from "react";
import { App as AntApp, Button, Spin, Tag, Typography, message } from "antd";
import {
  CaretDownFilled,
  CaretRightFilled,
  CopyOutlined,
  DeleteOutlined,
  FileOutlined,
  GlobalOutlined,
  PlusOutlined,
  ReloadOutlined,
  SwapOutlined,
} from "@ant-design/icons";
import {
  DropSnowflakeConnection,
  ListSnowflakeConnections,
  PromoteSnowflakeConnectionPrimary,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as sfconnection from "../../../bindings/thaw/internal/sfconnection/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { friendlyError } from "../common/PropertyRows";
import { connectionRowKey, formatConnectionSubtitle } from "./accountObjectUtils";
import CreateConnectionModal from "./CreateConnectionModal";
import ConnectionPropertiesModal from "./ConnectionPropertiesModal";

const { Text } = Typography;

interface CtxMenu {
  x: number;
  y: number;
  kind: "header" | "item";
  row?: sfconnection.ConnectionRow;
}

export default function ConnectionsPanel() {
  const { modal } = AntApp.useApp();

  const [expanded, setExpanded] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [rows, setRows] = useState<sfconnection.ConnectionRow[]>([]);

  const [ctxMenu, setCtxMenu] = useState<CtxMenu | null>(null);
  const ctxRef = useRef<HTMLDivElement>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [propsRow, setPropsRow] = useState<sfconnection.ConnectionRow | null>(null);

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
      const data = await ListSnowflakeConnections();
      setRows((data ?? []).sort((a, b) => a.name.localeCompare(b.name) || a.accountName.localeCompare(b.accountName)));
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

  const handleCopyUrl = async (url: string) => {
    setCtxMenu(null);
    if (!url) return;
    await ClipboardSetText(url);
    message.success("Connection URL copied");
  };

  const handlePromote = (name: string) => {
    setCtxMenu(null);
    modal.confirm({
      title: `Promote connection "${name}" to PRIMARY?`,
      content: "Client Redirect traffic for this connection URL will route to the current account.",
      okText: "Promote to Primary",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await PromoteSnowflakeConnectionPrimary(name);
          message.success(`Connection "${name}" promoted to PRIMARY`);
          await load();
        } catch (e) {
          message.error(friendlyError(e));
          throw e;
        }
      },
    });
  };

  const handleDrop = (name: string) => {
    setCtxMenu(null);
    modal.confirm({
      title: `Drop connection "${name}"?`,
      content: "This action cannot be undone.",
      okText: "Drop",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await DropSnowflakeConnection(name);
          message.success(`Connection "${name}" dropped`);
          await load();
        } catch (e) {
          message.error(friendlyError(e));
          throw e;
        }
      },
    });
  };

  const itemStyle: React.CSSProperties = {
    display: "flex",
    alignItems: "center",
    gap: 8,
    padding: "6px 14px",
    fontSize: 13,
    cursor: "pointer",
    color: "var(--text)",
  };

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
          <GlobalOutlined style={{ color: "var(--text)", fontSize: 13 }} />
          <Text style={{ fontSize: 11, color: "var(--text)", textTransform: "uppercase", letterSpacing: "0.08em" }}>
            Connections{loaded ? ` (${rows.length})` : ""}
          </Text>
        </div>
        <Button
          size="small"
          type="text"
          icon={<PlusOutlined style={{ fontSize: 11 }} />}
          title="Create Connection…"
          onClick={(e) => { e.stopPropagation(); setCreateOpen(true); }}
          style={{ height: 20, padding: "0 4px", minWidth: 0 }}
        />
        <Button
          size="small"
          type="text"
          icon={<ReloadOutlined style={{ fontSize: 11 }} />}
          loading={loading}
          title="Reload connections"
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
              No connections found.
            </Text>
          )}
          {!loading && !error && rows.map((r) => (
            <div
              key={connectionRowKey(r)}
              style={{
                display: "flex",
                flexDirection: "column",
                padding: "4px 6px",
                borderRadius: 4,
                cursor: "pointer",
                fontSize: 12,
                color: "var(--text)",
              }}
              onClick={() => setPropsRow(r)}
              onContextMenu={(e) => {
                e.preventDefault();
                setCtxMenu({ x: e.clientX, y: e.clientY, kind: "item", row: r });
              }}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
              title={r.connectionUrl ? `${r.name} — ${r.connectionUrl}` : r.name}
            >
              <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                <GlobalOutlined style={{ color: "var(--text-muted)", fontSize: 11, flexShrink: 0 }} />
                <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1 }}>
                  {r.name}
                </span>
                <Tag
                  color={r.isPrimary ? "blue" : "default"}
                  style={{ margin: 0, fontSize: 9, lineHeight: "14px", padding: "0 4px" }}
                >
                  {r.isPrimary ? "PRI" : "SEC"}
                </Tag>
              </div>
              <div style={{ fontSize: 10, color: "var(--text-muted)", paddingLeft: 17, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                {formatConnectionSubtitle(r)}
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
            <div
              style={itemStyle}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
              onClick={() => { setCtxMenu(null); setCreateOpen(true); }}
            >
              <PlusOutlined style={{ fontSize: 12 }} />
              Create Connection…
            </div>
          ) : ctxMenu.row && (
            <>
              <div
                style={itemStyle}
                onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                onClick={() => { const r = ctxMenu.row; setCtxMenu(null); if (r) setPropsRow(r); }}
              >
                <FileOutlined style={{ fontSize: 12 }} />
                Properties…
              </div>
              {ctxMenu.row.connectionUrl && (
                <div
                  style={itemStyle}
                  onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                  onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                  onClick={() => handleCopyUrl(ctxMenu.row!.connectionUrl)}
                >
                  <CopyOutlined style={{ fontSize: 12 }} />
                  Copy Connection URL
                </div>
              )}
              {!ctxMenu.row.isPrimary && (
                <div
                  style={{ ...itemStyle, color: "#f85149" }}
                  onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                  onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                  onClick={() => handlePromote(ctxMenu.row!.name)}
                >
                  <SwapOutlined style={{ fontSize: 12 }} />
                  Promote to Primary…
                </div>
              )}
              <div
                style={{ ...itemStyle, color: "#f85149" }}
                onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                onClick={() => handleDrop(ctxMenu.row!.name)}
              >
                <DeleteOutlined style={{ fontSize: 12 }} />
                Drop
              </div>
            </>
          )}
        </div>
      )}

      {createOpen && (
        <CreateConnectionModal
          onClose={() => setCreateOpen(false)}
          onSuccess={() => { setExpanded(true); load(); }}
        />
      )}

      {propsRow && (
        <ConnectionPropertiesModal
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
