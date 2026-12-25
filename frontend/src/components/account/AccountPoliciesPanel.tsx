// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useLayoutEffect, useRef } from "react";
import { Alert, App as AntApp, Button, Select, Spin, Tag, Typography } from "antd";
import {
  CaretDownFilled,
  CaretRightFilled,
  DisconnectOutlined,
  PlusOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
} from "@ant-design/icons";
import {
  ListAccountPolicies,
  UnsetAccountPolicy,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as accountpolicy from "../../../bindings/thaw/internal/accountpolicy/models";
import { friendlyError } from "../common/PropertyRows";
import AccountCtxMenuItem from "./AccountCtxMenuItem";
import { accountPolicyKindLabel } from "./accountObjectUtils";
import AttachAccountPolicyModal from "./AttachAccountPolicyModal";

const { Text } = Typography;

interface CtxMenu {
  x: number;
  y: number;
  kind: "header" | "item";
  row?: accountpolicy.AttachedPolicy;
}

export default function AccountPoliciesPanel() {
  const { modal, message } = AntApp.useApp();

  const [expanded, setExpanded] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string>("");
  const [warnings, setWarnings] = useState<string[]>([]);
  const [rows, setRows] = useState<accountpolicy.AttachedPolicy[]>([]);

  const [ctxMenu, setCtxMenu] = useState<CtxMenu | null>(null);
  const ctxRef = useRef<HTMLDivElement>(null);

  const [attachOpen, setAttachOpen] = useState(false);
  const [attachInitialMode, setAttachInitialMode] = useState<"set" | "unset">("set");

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
    setNotice("");
    setWarnings([]);
    try {
      const data = await ListAccountPolicies();
      setRows(data?.policies ?? []);
      setWarnings(data?.warnings ?? []);
      setNotice(data?.notice ?? "");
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

  const handleUnset = (row: accountpolicy.AttachedPolicy) => {
    setCtxMenu(null);
    const kindLabel = accountPolicyKindLabel(row.kind);
    const supportsScope = row.kind === "AUTHENTICATION" || row.kind === "SESSION";
    let selectedScope = "";

    modal.confirm({
      title: `Detach ${kindLabel} policy "${row.policyName}" from account?`,
      content: supportsScope ? (
        <div>
          <div style={{ marginBottom: 8, fontSize: 12 }}>
            Snowflake&apos;s POLICY_REFERENCES view does not report whether this policy is attached account-wide or to a specific user scope. Select the scope to unset:
          </div>
          <Select
            size="small"
            defaultValue=""
            onChange={(v) => { selectedScope = v; }}
            style={{ width: "100%" }}
            options={[
              { value: "", label: "Account default (no user scope)" },
              { value: "PERSON", label: "FOR ALL PERSON USERS" },
              { value: "SERVICE", label: "FOR ALL SERVICE USERS" },
            ]}
          />
        </div>
      ) : `Runs ALTER ACCOUNT UNSET for the ${kindLabel.toLowerCase()} policy.`,
      okText: "Detach",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await UnsetAccountPolicy({ kind: row.kind, userScope: supportsScope ? selectedScope : "" });
          message.success(`${kindLabel} policy detached from account`);
          await load();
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
          onClick={toggle}
          onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
          onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
        >
          {expanded
            ? <CaretDownFilled style={{ fontSize: 9, color: "var(--text-muted)" }} />
            : <CaretRightFilled style={{ fontSize: 9, color: "var(--text-muted)" }} />}
          <SafetyCertificateOutlined style={{ color: "var(--text)", fontSize: 13 }} />
          <Text style={{ fontSize: 11, color: "var(--text)", textTransform: "uppercase", letterSpacing: "0.08em" }}>
            Account Policies{loaded ? ` (${rows.length})` : ""}
          </Text>
        </div>
        <Button
          size="small"
          type="text"
          icon={<PlusOutlined style={{ fontSize: 11 }} />}
          title="Attach / Detach Account Policy…"
          onClick={(e) => { e.stopPropagation(); setAttachInitialMode("set"); setAttachOpen(true); }}
          style={{ height: 20, padding: "0 4px", minWidth: 0 }}
        />
        <Button
          size="small"
          type="text"
          icon={<ReloadOutlined style={{ fontSize: 11 }} />}
          loading={loading}
          title="Reload account policies"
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
          {!loading && !error && notice && (
            <Alert
              type="info"
              showIcon
              message={notice}
              style={{ marginBottom: 6, fontSize: 11, padding: "4px 8px" }}
            />
          )}
          {!loading && !error && warnings.length > 0 && (
            <Alert
              type="warning"
              showIcon
              message={warnings.join(" ")}
              style={{ marginBottom: 6, fontSize: 11, padding: "4px 8px" }}
            />
          )}
          {!loading && !error && loaded && rows.length === 0 && warnings.length === 0 && (
            <Text type="secondary" style={{ fontSize: 11, display: "block", padding: "2px 4px" }}>
              {notice ? "No account-level policies found in Account Usage." : "No account-level policies attached."}
            </Text>
          )}
          {!loading && !error && rows.map((r, idx) => (
            <div
              key={`${r.kind}:${r.policyName}:${r.scope}:${idx}`}
              style={{ display: "flex", flexDirection: "column", padding: "4px 6px", borderRadius: 4, cursor: "pointer", fontSize: 12, color: "var(--text)" }}
              onContextMenu={(e) => {
                e.preventDefault();
                setCtxMenu({ x: e.clientX, y: e.clientY, kind: "item", row: r });
              }}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
              title={`${accountPolicyKindLabel(r.kind)}: ${r.policyName}`}
            >
              <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
                <Tag color="blue" style={{ margin: 0, fontSize: 9, lineHeight: "14px", padding: "0 4px" }}>
                  {accountPolicyKindLabel(r.kind)}
                </Tag>
                <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1 }}>
                  {r.policyName}
                </span>
              </div>
              {(r.scope || r.status) && (
                <div style={{ fontSize: 10, color: "var(--text-muted)", paddingLeft: 4, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                  {[r.scope, r.status].filter(Boolean).join(" · ")}
                </div>
              )}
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
            <>
              <AccountCtxMenuItem
                icon={<PlusOutlined style={{ fontSize: 12 }} />}
                label="Attach Account Policy…"
                onClick={() => { setCtxMenu(null); setAttachInitialMode("set"); setAttachOpen(true); }}
              />
              <AccountCtxMenuItem
                icon={<DisconnectOutlined style={{ fontSize: 12 }} />}
                label="Detach Account Policy…"
                danger
                onClick={() => { setCtxMenu(null); setAttachInitialMode("unset"); setAttachOpen(true); }}
              />
            </>
          ) : ctxMenu.row && (
            <AccountCtxMenuItem
              icon={<DisconnectOutlined style={{ fontSize: 12 }} />}
              label="Detach from Account…"
              danger
              onClick={() => handleUnset(ctxMenu.row!)}
            />
          )}
        </div>
      )}

      {attachOpen && (
        <AttachAccountPolicyModal
          initialMode={attachInitialMode}
          onClose={() => setAttachOpen(false)}
          onSuccess={() => { setExpanded(true); load(); }}
        />
      )}
    </div>
  );
}
