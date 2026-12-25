// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useLayoutEffect, useRef } from "react";
import { App as AntApp, Button, Modal, Space, Spin, Tag, Typography, message } from "antd";
import {
  CaretDownFilled,
  CaretRightFilled,
  CopyOutlined,
  DeleteOutlined,
  FileOutlined,
  PlusOutlined,
  ReloadOutlined,
  UsergroupAddOutlined,
} from "@ant-design/icons";
import {
  DropManagedAccount,
  ListManagedAccounts,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as managedaccount from "../../../bindings/thaw/internal/managedaccount/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import { formatManagedAccountSubtitle } from "./accountObjectUtils";
import CreateManagedAccountModal from "./CreateManagedAccountModal";

const { Text } = Typography;

interface CtxMenu {
  x: number;
  y: number;
  kind: "header" | "item";
  row?: managedaccount.ManagedAccountRow;
}

export default function ManagedAccountsPanel() {
  const { modal } = AntApp.useApp();

  const [expanded, setExpanded] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [rows, setRows] = useState<managedaccount.ManagedAccountRow[]>([]);

  const [ctxMenu, setCtxMenu] = useState<CtxMenu | null>(null);
  const ctxRef = useRef<HTMLDivElement>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [detailRow, setDetailRow] = useState<managedaccount.ManagedAccountRow | null>(null);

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
      const data = await ListManagedAccounts();
      setRows((data ?? []).sort((a, b) => a.accountName.localeCompare(b.accountName)));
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

  const handleCopy = async (label: string, value: string) => {
    setCtxMenu(null);
    if (!value) return;
    await ClipboardSetText(value);
    message.success(`${label} copied`);
  };

  const handleDrop = (name: string) => {
    setCtxMenu(null);
    modal.confirm({
      title: `Drop managed account "${name}"?`,
      content: "This permanently drops the reader account and cannot be undone.",
      okText: "Drop",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await DropManagedAccount(name);
          message.success(`Managed account "${name}" dropped`);
          if (detailRow?.accountName === name) setDetailRow(null);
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
          <UsergroupAddOutlined style={{ color: "var(--text)", fontSize: 13 }} />
          <Text style={{ fontSize: 11, color: "var(--text)", textTransform: "uppercase", letterSpacing: "0.08em" }}>
            Managed Accounts{loaded ? ` (${rows.length})` : ""}
          </Text>
        </div>
        <Button
          size="small"
          type="text"
          icon={<PlusOutlined style={{ fontSize: 11 }} />}
          title="Create Reader Account…"
          onClick={(e) => { e.stopPropagation(); setCreateOpen(true); }}
          style={{ height: 20, padding: "0 4px", minWidth: 0 }}
        />
        <Button
          size="small"
          type="text"
          icon={<ReloadOutlined style={{ fontSize: 11 }} />}
          loading={loading}
          title="Reload managed accounts"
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
              No managed accounts found.
            </Text>
          )}
          {!loading && !error && rows.map((r) => (
            <div
              key={r.accountName}
              style={{
                display: "flex",
                flexDirection: "column",
                padding: "4px 6px",
                borderRadius: 4,
                cursor: "pointer",
                fontSize: 12,
                color: "var(--text)",
              }}
              onClick={() => setDetailRow(r)}
              onContextMenu={(e) => {
                e.preventDefault();
                setCtxMenu({ x: e.clientX, y: e.clientY, kind: "item", row: r });
              }}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
              title={r.accountUrl ? `${r.accountName} — ${r.accountUrl}` : r.accountName}
            >
              <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                <UsergroupAddOutlined style={{ color: "var(--text-muted)", fontSize: 11, flexShrink: 0 }} />
                <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1 }}>
                  {r.accountName}
                </span>
                <Tag style={{ margin: 0, fontSize: 9, lineHeight: "14px", padding: "0 4px" }}>READER</Tag>
              </div>
              <div style={{ fontSize: 10, color: "var(--text-muted)", paddingLeft: 17, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                {formatManagedAccountSubtitle(r)}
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
            minWidth: 195,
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
              Create Reader Account…
            </div>
          ) : ctxMenu.row && (
            <>
              <div
                style={itemStyle}
                onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                onClick={() => { const r = ctxMenu.row; setCtxMenu(null); if (r) setDetailRow(r); }}
              >
                <FileOutlined style={{ fontSize: 12 }} />
                Details…
              </div>
              {ctxMenu.row.accountUrl && (
                <div
                  style={itemStyle}
                  onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                  onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                  onClick={() => handleCopy("Account URL", ctxMenu.row!.accountUrl)}
                >
                  <CopyOutlined style={{ fontSize: 12 }} />
                  Copy Account URL
                </div>
              )}
              <div
                style={{ ...itemStyle, color: "#f85149" }}
                onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                onClick={() => handleDrop(ctxMenu.row!.accountName)}
              >
                <DeleteOutlined style={{ fontSize: 12 }} />
                Drop
              </div>
            </>
          )}
        </div>
      )}

      {createOpen && (
        <CreateManagedAccountModal
          onClose={() => setCreateOpen(false)}
          onSuccess={() => { setExpanded(true); load(); }}
        />
      )}

      {detailRow && (
        <Modal
          open
          title={
            <Space size={6}>
              <UsergroupAddOutlined style={{ color: "var(--link)" }} />
              <span>Managed Account: {detailRow.accountName}</span>
              <Tag style={{ margin: 0 }}>READER</Tag>
            </Space>
          }
          onCancel={() => setDetailRow(null)}
          width={620}
          footer={[
            <Button
              key="drop"
              danger
              icon={<DeleteOutlined />}
              onClick={() => handleDrop(detailRow.accountName)}
            >
              Drop Account…
            </Button>,
            <Button key="close" onClick={() => setDetailRow(null)}>Close</Button>,
          ]}
        >
          {detailRow.accountUrl && (
            <div
              style={{
                display: "flex",
                alignItems: "center",
                gap: 8,
                padding: "8px 10px",
                marginBottom: 10,
                border: "1px solid var(--border)",
                borderRadius: 6,
                background: "var(--bg)",
              }}
            >
              <Text type="secondary" style={{ fontSize: 11, flexShrink: 0 }}>Account URL</Text>
              <Text
                style={{
                  fontFamily: "monospace",
                  fontSize: 12,
                  flex: 1,
                  overflow: "hidden",
                  textOverflow: "ellipsis",
                  userSelect: "text",
                  WebkitUserSelect: "text",
                } as React.CSSProperties}
              >
                {detailRow.accountUrl}
              </Text>
              <Button size="small" icon={<CopyOutlined />} onClick={() => handleCopy("Account URL", detailRow.accountUrl)}>
                Copy
              </Button>
            </div>
          )}

          {detailRow.accountLocatorUrl && (
            <div
              style={{
                display: "flex",
                alignItems: "center",
                gap: 8,
                padding: "8px 10px",
                marginBottom: 12,
                border: "1px solid var(--border)",
                borderRadius: 6,
                background: "var(--bg)",
              }}
            >
              <Text type="secondary" style={{ fontSize: 11, flexShrink: 0 }}>Locator URL</Text>
              <Text
                style={{
                  fontFamily: "monospace",
                  fontSize: 12,
                  flex: 1,
                  overflow: "hidden",
                  textOverflow: "ellipsis",
                  userSelect: "text",
                  WebkitUserSelect: "text",
                } as React.CSSProperties}
              >
                {detailRow.accountLocatorUrl}
              </Text>
              <Button size="small" icon={<CopyOutlined />} onClick={() => handleCopy("Locator URL", detailRow.accountLocatorUrl)}>
                Copy
              </Button>
            </div>
          )}

          <div style={SECTION_HEAD}>Details</div>
          <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 12 }}>
            <tbody>
              <InfoRow label="account_name" value={detailRow.accountName} />
              <InfoRow label="account_locator" value={detailRow.accountLocator} />
              <InfoRow label="cloud" value={detailRow.cloud} />
              <InfoRow label="region" value={detailRow.region} />
              <InfoRow label="created_on" value={detailRow.createdOn} />
              <InfoRow label="comment" value={detailRow.comment} />
            </tbody>
          </table>
        </Modal>
      )}
    </div>
  );
}
