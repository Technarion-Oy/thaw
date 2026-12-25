// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useLayoutEffect, useRef } from "react";
import { App as AntApp, Button, Input, Typography } from "antd";
import {
  CaretDownFilled,
  CaretRightFilled,
  DashboardOutlined,
  DeleteOutlined,
  FileOutlined,
  PlusOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import { DropProvisionedThroughput } from "../../../bindings/thaw/internal/app/accountservice";
import { friendlyError } from "../common/PropertyRows";
import AccountCtxMenuItem from "./AccountCtxMenuItem";
import CreateProvisionedThroughputModal from "./CreateProvisionedThroughputModal";
import ProvisionedThroughputPropertiesModal from "./ProvisionedThroughputPropertiesModal";

const { Text } = Typography;

interface CtxMenu {
  x: number;
  y: number;
  kind: "header" | "item";
  name?: string;
}

export default function ProvisionedThroughputPanel() {
  const { modal, message } = AntApp.useApp();

  const [expanded, setExpanded] = useState(false);
  const [lookupName, setLookupName] = useState("");
  const [recentNames, setRecentNames] = useState<string[]>([]);

  const [ctxMenu, setCtxMenu] = useState<CtxMenu | null>(null);
  const ctxRef = useRef<HTMLDivElement>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [inspectName, setInspectName] = useState<string | null>(null);

  useLayoutEffect(() => {
    if (!ctxMenu || !ctxRef.current) return;
    const el = ctxRef.current;
    const { width, height } = el.getBoundingClientRect();
    const pad = 8;
    el.style.left = `${Math.max(pad, Math.min(ctxMenu.x, window.innerWidth - width - pad))}px`;
    el.style.top = `${Math.max(pad, Math.min(ctxMenu.y, window.innerHeight - height - pad))}px`;
  }, [ctxMenu]);

  const rememberName = (name: string) => {
    const trimmed = name.trim();
    if (!trimmed) return;
    setRecentNames((prev) => [trimmed, ...prev.filter((n) => n !== trimmed)]);
  };

  const handleInspect = (rawName: string) => {
    const trimmed = rawName.trim();
    if (!trimmed) return;
    setCtxMenu(null);
    setInspectName(trimmed);
  };

  const handleDrop = (rawName: string) => {
    const trimmed = rawName.trim();
    if (!trimmed) return;
    setCtxMenu(null);
    modal.confirm({
      title: `Drop provisioned throughput "${trimmed}"?`,
      content: "This removes the provisioned throughput reservation and cannot be undone.",
      okText: "Drop",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await DropProvisionedThroughput(trimmed);
          message.success(`Provisioned throughput "${trimmed}" dropped`);
          setRecentNames((prev) => prev.filter((n) => n !== trimmed));
          if (lookupName.trim() === trimmed) {
            setLookupName("");
          }
        } catch (e) {
          message.error(friendlyError(e));
        }
      },
    });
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
          onClick={() => setExpanded((v) => !v)}
          onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
          onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
        >
          {expanded
            ? <CaretDownFilled style={{ fontSize: 9, color: "var(--text-muted)" }} />
            : <CaretRightFilled style={{ fontSize: 9, color: "var(--text-muted)" }} />}
          <DashboardOutlined style={{ color: "var(--text)", fontSize: 13 }} />
          <Text style={{ fontSize: 11, color: "var(--text)", textTransform: "uppercase", letterSpacing: "0.08em" }}>
            Provisioned Throughput
          </Text>
        </div>
        <Button
          size="small"
          type="text"
          icon={<PlusOutlined style={{ fontSize: 11 }} />}
          title="Create Provisioned Throughput…"
          onClick={(e) => { e.stopPropagation(); setCreateOpen(true); }}
          style={{ height: 20, padding: "0 4px", minWidth: 0 }}
        />
      </div>

      {expanded && (
        <div style={{ padding: "0 8px 4px" }} onClick={() => ctxMenu && setCtxMenu(null)}>
          <Text type="secondary" style={{ fontSize: 11, display: "block", padding: "2px 2px 6px" }}>
            Snowflake has no SHOW command to list provisioned throughput reservations. Create a reservation or look one up by name.
          </Text>
          <div style={{ display: "flex", alignItems: "center", gap: 4, marginBottom: recentNames.length > 0 ? 6 : 2 }}>
            <Input
              size="small"
              value={lookupName}
              onChange={(e) => setLookupName(e.target.value)}
              onPressEnter={() => handleInspect(lookupName)}
              placeholder="name or DB.SCHEMA.NAME"
              style={{ fontSize: 11 }}
            />
            <Button
              size="small"
              icon={<SearchOutlined style={{ fontSize: 11 }} />}
              title="Describe provisioned throughput"
              disabled={!lookupName.trim()}
              onClick={() => handleInspect(lookupName)}
            />
            <Button
              size="small"
              danger
              icon={<DeleteOutlined style={{ fontSize: 11 }} />}
              title="Drop provisioned throughput"
              disabled={!lookupName.trim()}
              onClick={() => handleDrop(lookupName)}
            />
          </div>

          {recentNames.map((name) => (
            <div
              key={name}
              style={{ display: "flex", alignItems: "center", gap: 4, padding: "4px 6px", borderRadius: 4, cursor: "pointer", fontSize: 12, color: "var(--text)" }}
              onClick={() => handleInspect(name)}
              onContextMenu={(e) => {
                e.preventDefault();
                setCtxMenu({ x: e.clientX, y: e.clientY, kind: "item", name });
              }}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
              title={name}
            >
              <DashboardOutlined style={{ color: "var(--text-muted)", fontSize: 11, flexShrink: 0 }} />
              <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1 }}>
                {name}
              </span>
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
              label="Create Provisioned Throughput…"
              onClick={() => { setCtxMenu(null); setCreateOpen(true); }}
            />
          ) : ctxMenu.name && (
            <>
              <AccountCtxMenuItem
                icon={<FileOutlined style={{ fontSize: 12 }} />}
                label="Properties / Replace…"
                onClick={() => handleInspect(ctxMenu.name!)}
              />
              <AccountCtxMenuItem
                icon={<DeleteOutlined style={{ fontSize: 12 }} />}
                label="Drop"
                danger
                onClick={() => handleDrop(ctxMenu.name!)}
              />
            </>
          )}
        </div>
      )}

      {createOpen && (
        <CreateProvisionedThroughputModal
          onClose={() => setCreateOpen(false)}
          onSuccess={(createdName) => {
            setExpanded(true);
            rememberName(createdName);
          }}
        />
      )}

      {inspectName && (
        <ProvisionedThroughputPropertiesModal
          name={inspectName}
          onDescribed={() => rememberName(inspectName)}
          onReplaced={(renderedName) => rememberName(renderedName)}
          onClose={() => setInspectName(null)}
        />
      )}
    </div>
  );
}
