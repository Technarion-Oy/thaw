// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useLayoutEffect, useRef } from "react";
import { Alert, App as AntApp, Button, Checkbox, Dropdown, Spin, Tag, Typography } from "antd";
import {
  AppstoreOutlined,
  CaretDownFilled,
  CaretRightFilled,
  CloudUploadOutlined,
  DeleteOutlined,
  FileOutlined,
  InboxOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import {
  DropApplication,
  DropApplicationPackage,
  ListApplicationPackages,
  ListApplications,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as nativeapp from "../../../bindings/thaw/internal/nativeapp/models";
import { friendlyError } from "../common/PropertyRows";
import AccountCtxMenuItem from "./AccountCtxMenuItem";
import { formatApplicationSubtitle, formatApplicationPackageSubtitle } from "./accountObjectUtils";
import { quoteIdent } from "./userPropertyUtils";
import CreateApplicationModal from "./CreateApplicationModal";
import ApplicationPropertiesModal from "./ApplicationPropertiesModal";
import CreateApplicationPackageModal from "./CreateApplicationPackageModal";
import ApplicationPackagePropertiesModal from "./ApplicationPackagePropertiesModal";

const { Text } = Typography;

interface CtxMenu {
  x: number;
  y: number;
  kind: "header" | "app" | "package";
  appRow?: nativeapp.ApplicationRow;
  pkgRow?: nativeapp.ApplicationPackageRow;
}

export default function ApplicationsPanel() {
  const { modal, message } = AntApp.useApp();

  const [expanded, setExpanded] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [partialWarning, setPartialWarning] = useState<string | null>(null);
  const [apps, setApps] = useState<nativeapp.ApplicationRow[]>([]);
  const [packages, setPackages] = useState<nativeapp.ApplicationPackageRow[]>([]);

  const [ctxMenu, setCtxMenu] = useState<CtxMenu | null>(null);
  const ctxRef = useRef<HTMLDivElement>(null);

  const [createAppOpen, setCreateAppOpen] = useState(false);
  const [createAppInitialPkg, setCreateAppInitialPkg] = useState<string | undefined>(undefined);
  const [createPkgOpen, setCreatePkgOpen] = useState(false);
  const [appPropsRow, setAppPropsRow] = useState<nativeapp.ApplicationRow | null>(null);
  const [pkgPropsRow, setPkgPropsRow] = useState<nativeapp.ApplicationPackageRow | null>(null);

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
    setPartialWarning(null);
    const [appsRes, pkgsRes] = await Promise.allSettled([
      ListApplications(),
      ListApplicationPackages(),
    ]);
    setApps(appsRes.status === "fulfilled" ? (appsRes.value ?? []) : []);
    setPackages(pkgsRes.status === "fulfilled" ? (pkgsRes.value ?? []) : []);
    if (appsRes.status === "rejected" && pkgsRes.status === "rejected") {
      setError(`Applications: ${friendlyError(appsRes.reason)} · Packages: ${friendlyError(pkgsRes.reason)}`);
    } else if (appsRes.status === "rejected") {
      setPartialWarning(`Could not load applications: ${friendlyError(appsRes.reason)}`);
    } else if (pkgsRes.status === "rejected") {
      setPartialWarning(`Could not load application packages: ${friendlyError(pkgsRes.reason)}`);
    }
    setLoaded(true);
    setLoading(false);
  };

  const toggle = () => {
    const next = !expanded;
    setExpanded(next);
    if (next && !loaded && !loading) load();
  };

  const handleDropApp = (name: string) => {
    setCtxMenu(null);
    let cascade = false;
    modal.confirm({
      title: `Drop application "${name}"?`,
      content: (
        <div>
          <div style={{ marginBottom: 8 }}>This permanently drops the installed application.</div>
          <Checkbox onChange={(e) => { cascade = e.target.checked; }}>
            CASCADE (also drop objects owned by the application)
          </Checkbox>
        </div>
      ),
      okText: "Drop",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await DropApplication(name, cascade);
          message.success(`Application "${name}" dropped`);
          await load();
        } catch (e) {
          message.error(friendlyError(e));
        }
      },
    });
  };

  const handleDropPkg = (name: string) => {
    setCtxMenu(null);
    modal.confirm({
      title: `Drop application package "${name}"?`,
      content: "This drops the application package and cannot be undone.",
      okText: "Drop",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await DropApplicationPackage(name);
          message.success(`Application package "${name}" dropped`);
          await load();
        } catch (e) {
          message.error(friendlyError(e));
        }
      },
    });
  };

  const totalCount = apps.length + packages.length;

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
          <AppstoreOutlined style={{ color: "var(--text)", fontSize: 13 }} />
          <Text style={{ fontSize: 11, color: "var(--text)", textTransform: "uppercase", letterSpacing: "0.08em" }}>
            Applications{loaded ? ` (${totalCount})` : ""}
          </Text>
        </div>
        <Dropdown
          trigger={["click"]}
          menu={{
            items: [
              {
                key: "app",
                icon: <AppstoreOutlined />,
                label: "Create Application…",
                onClick: () => { setCreateAppInitialPkg(undefined); setCreateAppOpen(true); },
              },
              {
                key: "pkg",
                icon: <InboxOutlined />,
                label: "Create Application Package…",
                onClick: () => setCreatePkgOpen(true),
              },
            ],
          }}
        >
          <Button
            size="small"
            type="text"
            icon={<PlusOutlined style={{ fontSize: 11 }} />}
            title="Create Application or Package…"
            onClick={(e) => e.stopPropagation()}
            style={{ height: 20, padding: "0 4px", minWidth: 0 }}
          />
        </Dropdown>
        <Button
          size="small"
          type="text"
          icon={<ReloadOutlined style={{ fontSize: 11 }} />}
          loading={loading}
          title="Reload applications & packages"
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
          {!loading && !error && partialWarning && (
            <Alert type="warning" showIcon message={partialWarning} style={{ marginBottom: 6, fontSize: 11, padding: "4px 8px" }} />
          )}
          {!loading && !error && loaded && totalCount === 0 && !partialWarning && (
            <Text type="secondary" style={{ fontSize: 11, display: "block", padding: "2px 4px" }}>
              No applications or packages found.
            </Text>
          )}

          {!loading && !error && apps.length > 0 && (
            <div style={{ marginBottom: packages.length > 0 ? 6 : 0 }}>
              <div style={{ fontSize: 10, color: "var(--text-muted)", textTransform: "uppercase", letterSpacing: "0.06em", padding: "2px 4px" }}>
                Installed Applications ({apps.length})
              </div>
              {apps.map((r) => (
                <div
                  key={`app:${r.name}`}
                  style={{ display: "flex", flexDirection: "column", padding: "4px 6px", borderRadius: 4, cursor: "pointer", fontSize: 12, color: "var(--text)" }}
                  onClick={() => setAppPropsRow(r)}
                  onContextMenu={(e) => {
                    e.preventDefault();
                    setCtxMenu({ x: e.clientX, y: e.clientY, kind: "app", appRow: r });
                  }}
                  onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                  onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                  title={r.comment || r.name}
                >
                  <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
                    <AppstoreOutlined style={{ color: "var(--text-muted)", fontSize: 11, flexShrink: 0 }} />
                    <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1 }}>
                      {r.name}
                    </span>
                    {r.version && (
                      <Tag color="blue" style={{ margin: 0, fontSize: 9, lineHeight: "14px", padding: "0 4px" }}>
                        {r.version}{r.patch ? `.${r.patch}` : ""}
                      </Tag>
                    )}
                  </div>
                  <div style={{ fontSize: 10, color: "var(--text-muted)", paddingLeft: 15, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                    {formatApplicationSubtitle(r)}
                  </div>
                </div>
              ))}
            </div>
          )}

          {!loading && !error && packages.length > 0 && (
            <div>
              <div style={{ fontSize: 10, color: "var(--text-muted)", textTransform: "uppercase", letterSpacing: "0.06em", padding: "2px 4px" }}>
                Application Packages ({packages.length})
              </div>
              {packages.map((r) => (
                <div
                  key={`pkg:${r.name}`}
                  style={{ display: "flex", flexDirection: "column", padding: "4px 6px", borderRadius: 4, cursor: "pointer", fontSize: 12, color: "var(--text)" }}
                  onClick={() => setPkgPropsRow(r)}
                  onContextMenu={(e) => {
                    e.preventDefault();
                    setCtxMenu({ x: e.clientX, y: e.clientY, kind: "package", pkgRow: r });
                  }}
                  onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
                  onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
                  title={r.comment || r.name}
                >
                  <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
                    <InboxOutlined style={{ color: "var(--text-muted)", fontSize: 11, flexShrink: 0 }} />
                    <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1 }}>
                      {r.name}
                    </span>
                    {r.distribution && (
                      <Tag style={{ margin: 0, fontSize: 9, lineHeight: "14px", padding: "0 4px" }}>
                        {r.distribution}
                      </Tag>
                    )}
                  </div>
                  <div style={{ fontSize: 10, color: "var(--text-muted)", paddingLeft: 15, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                    {formatApplicationPackageSubtitle(r)}
                  </div>
                </div>
              ))}
            </div>
          )}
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
            minWidth: 210,
            padding: "4px 0",
          }}
          onClick={(e) => e.stopPropagation()}
          onMouseLeave={() => setCtxMenu(null)}
        >
          {ctxMenu.kind === "header" && (
            <>
              <AccountCtxMenuItem
                icon={<AppstoreOutlined style={{ fontSize: 12 }} />}
                label="Create Application…"
                onClick={() => { setCtxMenu(null); setCreateAppInitialPkg(undefined); setCreateAppOpen(true); }}
              />
              <AccountCtxMenuItem
                icon={<InboxOutlined style={{ fontSize: 12 }} />}
                label="Create Application Package…"
                onClick={() => { setCtxMenu(null); setCreatePkgOpen(true); }}
              />
            </>
          )}
          {ctxMenu.kind === "app" && ctxMenu.appRow && (
            <>
              <AccountCtxMenuItem
                icon={<FileOutlined style={{ fontSize: 12 }} />}
                label="Properties / Upgrade…"
                onClick={() => { const r = ctxMenu.appRow; setCtxMenu(null); if (r) setAppPropsRow(r); }}
              />
              <AccountCtxMenuItem
                icon={<DeleteOutlined style={{ fontSize: 12 }} />}
                label="Drop…"
                danger
                onClick={() => handleDropApp(ctxMenu.appRow!.name)}
              />
            </>
          )}
          {ctxMenu.kind === "package" && ctxMenu.pkgRow && (
            <>
              <AccountCtxMenuItem
                icon={<FileOutlined style={{ fontSize: 12 }} />}
                label="Properties…"
                onClick={() => { const r = ctxMenu.pkgRow; setCtxMenu(null); if (r) setPkgPropsRow(r); }}
              />
              <AccountCtxMenuItem
                icon={<CloudUploadOutlined style={{ fontSize: 12 }} />}
                label="Install Application from Package…"
                onClick={() => {
                  const pkgName = quoteIdent(ctxMenu.pkgRow!.name);
                  setCtxMenu(null);
                  setCreateAppInitialPkg(pkgName);
                  setCreateAppOpen(true);
                }}
              />
              <AccountCtxMenuItem
                icon={<DeleteOutlined style={{ fontSize: 12 }} />}
                label="Drop"
                danger
                onClick={() => handleDropPkg(ctxMenu.pkgRow!.name)}
              />
            </>
          )}
        </div>
      )}

      {createAppOpen && (
        <CreateApplicationModal
          initialPackageName={createAppInitialPkg}
          onClose={() => setCreateAppOpen(false)}
          onSuccess={() => { setExpanded(true); load(); }}
        />
      )}

      {createPkgOpen && (
        <CreateApplicationPackageModal
          onClose={() => setCreatePkgOpen(false)}
          onSuccess={() => { setExpanded(true); load(); }}
        />
      )}

      {appPropsRow && (
        <ApplicationPropertiesModal
          initialRow={appPropsRow}
          onClose={(changed) => {
            setAppPropsRow(null);
            if (changed) load();
          }}
        />
      )}

      {pkgPropsRow && (
        <ApplicationPackagePropertiesModal
          initialRow={pkgPropsRow}
          onClose={(changed) => {
            setPkgPropsRow(null);
            if (changed) load();
          }}
        />
      )}
    </div>
  );
}
