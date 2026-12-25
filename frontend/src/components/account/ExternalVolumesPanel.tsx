// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useLayoutEffect, useRef } from "react";
import { App as AntApp, Button, Form, Input, Modal, Spin, Tag, Typography, message } from "antd";
import {
  CaretDownFilled,
  CaretRightFilled,
  CloudOutlined,
  DeleteOutlined,
  FileOutlined,
  PlusOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
  UndoOutlined,
} from "@ant-design/icons";
import {
  DropExternalVolume,
  ListExternalVolumesDetailed,
  UndropExternalVolume,
  VerifyExternalVolume,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as externalvolume from "../../../bindings/thaw/internal/externalvolume/models";
import { friendlyError } from "../common/PropertyRows";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import { useQuotedIdentifiers } from "../shared/createModalHooks";
import CreateExternalVolumeModal from "./CreateExternalVolumeModal";
import ExternalVolumePropertiesModal from "./ExternalVolumePropertiesModal";

const { Text } = Typography;

interface CtxMenu {
  x: number;
  y: number;
  kind: "header" | "item";
  name?: string;
}

export default function ExternalVolumesPanel() {
  const { modal } = AntApp.useApp();
  const quotedIgnoreCase = useQuotedIdentifiers();

  const [expanded, setExpanded] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [rows, setRows] = useState<externalvolume.ExternalVolumeRow[]>([]);

  const [ctxMenu, setCtxMenu] = useState<CtxMenu | null>(null);
  const ctxRef = useRef<HTMLDivElement>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [propsName, setPropsName] = useState<string | null>(null);
  const [undropOpen, setUndropOpen] = useState(false);
  const [undropName, setUndropName] = useState("");
  const [undropCS, setUndropCS] = useState(false);
  const [undropping, setUndropping] = useState(false);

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
      const data = await ListExternalVolumesDetailed();
      setRows((data ?? []).sort((a, b) => a.name.localeCompare(b.name)));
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

  const handleVerify = async (name: string) => {
    setCtxMenu(null);
    const hide = message.loading(`Verifying ${name}…`, 0);
    try {
      const res = await VerifyExternalVolume(name);
      hide();
      if (res.success) {
        modal.success({
          title: `External Volume Verified: ${name}`,
          content: (
            <div style={{ fontSize: 12 }}>
              {res.storageLocation && <div><b>Storage location:</b> <code>{res.storageLocation}</code></div>}
              {res.message && <div style={{ marginTop: 4 }}>{res.message}</div>}
            </div>
          ),
        });
      } else {
        modal.error({
          title: `Verification Failed: ${name}`,
          content: (
            <div style={{ fontSize: 12 }}>
              {res.errorCode && <div><b>Error code:</b> <code>{res.errorCode}</code></div>}
              {res.storageLocation && <div><b>Storage location:</b> <code>{res.storageLocation}</code></div>}
              <div style={{ marginTop: 4 }}>{res.message || res.rawJson || "Verification returned success=false"}</div>
            </div>
          ),
        });
      }
    } catch (e) {
      hide();
      message.error(friendlyError(e));
    }
  };

  const handleDrop = (name: string) => {
    setCtxMenu(null);
    modal.confirm({
      title: `Drop external volume "${name}"?`,
      content: "Dropped external volumes can be restored within the retention period using Undrop.",
      okText: "Drop",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await DropExternalVolume(name);
          message.success(`External volume "${name}" dropped`);
          await load();
        } catch (e) {
          message.error(friendlyError(e));
          throw e;
        }
      },
    });
  };

  const handleUndrop = async () => {
    const n = undropName.trim();
    if (!n) return;
    setUndropping(true);
    try {
      await UndropExternalVolume(n, undropCS);
      message.success(`Restored external volume "${n}"`);
      setUndropOpen(false);
      setUndropName("");
      setUndropCS(false);
      await load();
    } catch (e) {
      message.error(friendlyError(e));
    } finally {
      setUndropping(false);
    }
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
          <CloudOutlined style={{ color: "var(--text)", fontSize: 13 }} />
          <Text style={{ fontSize: 11, color: "var(--text)", textTransform: "uppercase", letterSpacing: "0.08em" }}>
            External Volumes{loaded ? ` (${rows.length})` : ""}
          </Text>
        </div>
        <Button
          size="small"
          type="text"
          icon={<PlusOutlined style={{ fontSize: 11 }} />}
          title="Create External Volume…"
          onClick={(e) => { e.stopPropagation(); setCreateOpen(true); }}
          style={{ height: 20, padding: "0 4px", minWidth: 0 }}
        />
        <Button
          size="small"
          type="text"
          icon={<UndoOutlined style={{ fontSize: 11 }} />}
          title="Undrop External Volume…"
          onClick={(e) => { e.stopPropagation(); setUndropOpen(true); }}
          style={{ height: 20, padding: "0 4px", minWidth: 0 }}
        />
        <Button
          size="small"
          type="text"
          icon={<ReloadOutlined style={{ fontSize: 11 }} />}
          loading={loading}
          title="Reload external volumes"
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
              No external volumes found.
            </Text>
          )}
          {!loading && !error && rows.map((r) => (
            <div
              key={r.name}
              style={{
                display: "flex",
                alignItems: "center",
                gap: 6,
                padding: "3px 6px",
                borderRadius: 4,
                cursor: "pointer",
                fontSize: 12,
                color: "var(--text)",
              }}
              onClick={() => setPropsName(r.name)}
              onContextMenu={(e) => {
                e.preventDefault();
                setCtxMenu({ x: e.clientX, y: e.clientY, kind: "item", name: r.name });
              }}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
              title={r.comment || r.name}
            >
              <CloudOutlined style={{ color: "var(--text-muted)", fontSize: 11, flexShrink: 0 }} />
              <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1 }}>
                {r.name}
              </span>
              {!r.allowWrites && <Tag style={{ fontSize: 10, margin: 0, lineHeight: "16px" }}>RO</Tag>}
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
            minWidth: 185,
            padding: "4px 0",
          }}
          onClick={(e) => e.stopPropagation()}
          onMouseLeave={() => setCtxMenu(null)}
        >
          {ctxMenu.kind === "header" ? (
            <>
              <div
                style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
                onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                onClick={() => { setCtxMenu(null); setCreateOpen(true); }}
              >
                <PlusOutlined style={{ fontSize: 12 }} />
                Create External Volume…
              </div>
              <div
                style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
                onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                onClick={() => { setCtxMenu(null); setUndropOpen(true); }}
              >
                <UndoOutlined style={{ fontSize: 12 }} />
                Undrop External Volume…
              </div>
            </>
          ) : (
            <>
              <div
                style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
                onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                onClick={() => { const n = ctxMenu.name; setCtxMenu(null); if (n) setPropsName(n); }}
              >
                <FileOutlined style={{ fontSize: 12 }} />
                Properties…
              </div>
              <div
                style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "var(--text)" }}
                onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                onClick={() => { if (ctxMenu.name) handleVerify(ctxMenu.name); }}
              >
                <SafetyCertificateOutlined style={{ fontSize: 12 }} />
                Verify…
              </div>
              <div
                style={{ display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13, cursor: "pointer", color: "#f85149" }}
                onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                onClick={() => { if (ctxMenu.name) handleDrop(ctxMenu.name); }}
              >
                <DeleteOutlined style={{ fontSize: 12 }} />
                Drop
              </div>
            </>
          )}
        </div>
      )}

      {createOpen && (
        <CreateExternalVolumeModal
          onClose={() => setCreateOpen(false)}
          onSuccess={() => { setExpanded(true); load(); }}
        />
      )}

      {propsName && (
        <ExternalVolumePropertiesModal
          name={propsName}
          onClose={(changed) => {
            setPropsName(null);
            if (changed) load();
          }}
        />
      )}

      {undropOpen && (
        <Modal
          open
          title="Undrop External Volume"
          onCancel={() => { setUndropOpen(false); setUndropName(""); setUndropCS(false); }}
          onOk={handleUndrop}
          confirmLoading={undropping}
          okText="Undrop"
          okButtonProps={{ disabled: !undropName.trim() }}
          width={480}
        >
          <Form layout="vertical" style={{ marginTop: 8 }}>
            <Form.Item label="Dropped External Volume Name" required style={{ marginBottom: 4 }}>
              <Input
                value={undropName}
                onChange={(e) => setUndropName(e.target.value)}
                onPressEnter={handleUndrop}
                placeholder="my_ext_vol"
                autoFocus
              />
            </Form.Item>
            <Form.Item style={{ marginBottom: 0 }}>
              <ObjectNameCaseControl
                name={undropName}
                caseSensitive={undropCS}
                onCaseSensitiveChange={setUndropCS}
                quotedIdentifiersIgnoreCase={quotedIgnoreCase}
              />
            </Form.Item>
          </Form>
        </Modal>
      )}
    </div>
  );
}
