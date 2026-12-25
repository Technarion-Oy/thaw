// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useLayoutEffect, useRef } from "react";
import { App as AntApp, Button, Segmented, Select, Spin, Tag, Typography } from "antd";
import {
  CaretDownFilled,
  CaretRightFilled,
  CheckCircleOutlined,
  DeleteOutlined,
  FileOutlined,
  PlusOutlined,
  ReloadOutlined,
  ShopOutlined,
  StopOutlined,
} from "@ant-design/icons";
import {
  AlterListingAction,
  DropListing,
  ListAvailableListings,
  ListListings,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as listing from "../../../bindings/thaw/internal/listing/models";
import { friendlyError } from "../common/PropertyRows";
import AccountCtxMenuItem from "./AccountCtxMenuItem";
import { formatAvailableListingSubtitle, formatListingSubtitle } from "./accountObjectUtils";
import CreateListingModal from "./CreateListingModal";
import ListingPropertiesModal from "./ListingPropertiesModal";

const { Text } = Typography;

type ViewMode = "mine" | "available";

interface CtxMenu {
  x: number;
  y: number;
  kind: "header" | "mine" | "available";
  listingRow?: listing.ListingRow;
  availRow?: listing.AvailableListingRow;
}

export default function ListingsPanel() {
  const { modal, message } = AntApp.useApp();

  const [expanded, setExpanded] = useState(false);
  const [mode, setMode] = useState<ViewMode>("mine");
  const [availFilter, setAvailFilter] = useState<string>("SHARED_WITH_ME");
  const [loaded, setLoaded] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [myListings, setMyListings] = useState<listing.ListingRow[]>([]);
  const [availListings, setAvailListings] = useState<listing.AvailableListingRow[]>([]);

  const loadReqIdRef = useRef(0);

  const [ctxMenu, setCtxMenu] = useState<CtxMenu | null>(null);
  const ctxRef = useRef<HTMLDivElement>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [propsTarget, setPropsTarget] = useState<
    | { kind: "mine"; row: listing.ListingRow }
    | { kind: "available"; row: listing.AvailableListingRow }
    | null
  >(null);

  useLayoutEffect(() => {
    if (!ctxMenu || !ctxRef.current) return;
    const el = ctxRef.current;
    const { width, height } = el.getBoundingClientRect();
    const pad = 8;
    el.style.left = `${Math.max(pad, Math.min(ctxMenu.x, window.innerWidth - width - pad))}px`;
    el.style.top = `${Math.max(pad, Math.min(ctxMenu.y, window.innerHeight - height - pad))}px`;
  }, [ctxMenu]);

  const load = async (targetMode: ViewMode = mode, targetFilter: string = availFilter) => {
    const reqId = ++loadReqIdRef.current;
    setLoading(true);
    setError(null);
    try {
      if (targetMode === "mine") {
        const data = await ListListings();
        if (reqId !== loadReqIdRef.current) return;
        setMyListings(data ?? []);
      } else {
        const data = await ListAvailableListings(targetFilter, 200);
        if (reqId !== loadReqIdRef.current) return;
        setAvailListings(data ?? []);
      }
      setLoaded(true);
    } catch (e) {
      if (reqId !== loadReqIdRef.current) return;
      setError(friendlyError(e));
    } finally {
      if (reqId === loadReqIdRef.current) {
        setLoading(false);
      }
    }
  };

  const toggle = () => {
    const next = !expanded;
    setExpanded(next);
    if (next && !loaded && !loading) load();
  };

  const handleAction = (name: string, action: "PUBLISH" | "UNPUBLISH" | "REVIEW") => {
    setCtxMenu(null);
    const run = async () => {
      try {
        await AlterListingAction(name, action);
        message.success(`Listing "${name}": ${action} submitted`);
        await load("mine");
      } catch (e) {
        message.error(friendlyError(e));
      }
    };
    if (action === "PUBLISH" || action === "UNPUBLISH") {
      modal.confirm({
        title: `${action === "PUBLISH" ? "Publish" : "Unpublish"} listing "${name}"?`,
        content: action === "PUBLISH"
          ? "Publishing makes the listing live for target consumers."
          : "Unpublishing hides the listing from new consumers.",
        okText: action === "PUBLISH" ? "Publish" : "Unpublish",
        okButtonProps: action === "UNPUBLISH" ? { danger: true } : undefined,
        onOk: run,
      });
      return;
    }
    run();
  };

  const handleDrop = (name: string) => {
    setCtxMenu(null);
    modal.confirm({
      title: `Drop listing "${name}"?`,
      content: "This permanently drops the listing and cannot be undone.",
      okText: "Drop",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await DropListing(name);
          message.success(`Listing "${name}" dropped`);
          await load("mine");
        } catch (e) {
          message.error(friendlyError(e));
        }
      },
    });
  };

  const count = mode === "mine" ? myListings.length : availListings.length;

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
          <ShopOutlined style={{ color: "var(--text)", fontSize: 13 }} />
          <Text style={{ fontSize: 11, color: "var(--text)", textTransform: "uppercase", letterSpacing: "0.08em" }}>
            Listings{loaded ? ` (${count})` : ""}
          </Text>
        </div>
        <Button
          size="small"
          type="text"
          icon={<PlusOutlined style={{ fontSize: 11 }} />}
          title="Create External Listing…"
          onClick={(e) => { e.stopPropagation(); setCreateOpen(true); }}
          style={{ height: 20, padding: "0 4px", minWidth: 0 }}
        />
        <Button
          size="small"
          type="text"
          icon={<ReloadOutlined style={{ fontSize: 11 }} />}
          loading={loading}
          title="Reload listings"
          onClick={(e) => { e.stopPropagation(); setExpanded(true); load(); }}
          style={{ height: 20, padding: "0 4px", minWidth: 0 }}
        />
      </div>

      {expanded && (
        <div style={{ padding: "0 8px 4px" }} onClick={() => ctxMenu && setCtxMenu(null)}>
          <div style={{ display: "flex", flexDirection: "column", gap: 4, marginBottom: 6 }}>
            <Segmented
              size="small"
              block
              value={mode}
              onChange={(v) => {
                const next = v as ViewMode;
                setMode(next);
                load(next, availFilter);
              }}
              options={[
                { label: "My Listings", value: "mine" },
                { label: "Available", value: "available" },
              ]}
            />
            {mode === "available" && (
              <Select
                size="small"
                value={availFilter}
                onChange={(v) => {
                  setAvailFilter(v);
                  load("available", v);
                }}
                options={[
                  { value: "SHARED_WITH_ME", label: "Shared with me" },
                  { value: "IMPORTED", label: "Imported" },
                  { value: "ORGANIZATION", label: "Organization" },
                  { value: "ALL", label: "All available (limit 200)" },
                ]}
              />
            )}
          </div>

          {loading && <Spin size="small" style={{ display: "block", margin: "8px auto" }} />}
          {!loading && error && (
            <Text style={{ fontSize: 11, color: "#f85149", display: "block", padding: "2px 4px" }}>{error}</Text>
          )}

          {!loading && !error && loaded && mode === "mine" && myListings.length === 0 && (
            <Text type="secondary" style={{ fontSize: 11, display: "block", padding: "2px 4px" }}>
              No listings found.
            </Text>
          )}
          {!loading && !error && loaded && mode === "available" && availListings.length === 0 && (
            <Text type="secondary" style={{ fontSize: 11, display: "block", padding: "2px 4px" }}>
              No available listings found for this filter.
            </Text>
          )}

          {!loading && !error && mode === "mine" && myListings.map((r) => (
            <div
              key={r.globalName || r.name}
              style={{ display: "flex", flexDirection: "column", padding: "4px 6px", borderRadius: 4, cursor: "pointer", fontSize: 12, color: "var(--text)" }}
              onClick={() => setPropsTarget({ kind: "mine", row: r })}
              onContextMenu={(e) => {
                e.preventDefault();
                setCtxMenu({ x: e.clientX, y: e.clientY, kind: "mine", listingRow: r });
              }}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
              title={r.title || r.name}
            >
              <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
                <ShopOutlined style={{ color: "var(--text-muted)", fontSize: 11, flexShrink: 0 }} />
                <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1 }}>
                  {r.name}
                </span>
                {r.state && (
                  <Tag
                    color={r.state.toUpperCase() === "PUBLISHED" ? "green" : "default"}
                    style={{ margin: 0, fontSize: 9, lineHeight: "14px", padding: "0 4px" }}
                  >
                    {r.state}
                  </Tag>
                )}
              </div>
              <div style={{ fontSize: 10, color: "var(--text-muted)", paddingLeft: 15, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                {formatListingSubtitle(r)}
              </div>
            </div>
          ))}

          {!loading && !error && mode === "available" && availListings.map((r) => (
            <div
              key={r.globalName}
              style={{ display: "flex", flexDirection: "column", padding: "4px 6px", borderRadius: 4, cursor: "pointer", fontSize: 12, color: "var(--text)" }}
              onClick={() => setPropsTarget({ kind: "available", row: r })}
              onContextMenu={(e) => {
                e.preventDefault();
                setCtxMenu({ x: e.clientX, y: e.clientY, kind: "available", availRow: r });
              }}
              onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
              onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
              title={`${r.title || r.globalName} (${r.globalName})`}
            >
              <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
                <ShopOutlined style={{ color: "var(--text-muted)", fontSize: 11, flexShrink: 0 }} />
                <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1 }}>
                  {r.title || r.globalName}
                </span>
                {r.isImported && (
                  <Tag color="green" style={{ margin: 0, fontSize: 9, lineHeight: "14px", padding: "0 4px" }}>
                    IMPORTED
                  </Tag>
                )}
              </div>
              <div style={{ fontSize: 10, color: "var(--text-muted)", paddingLeft: 15, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                {formatAvailableListingSubtitle(r)}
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
          {ctxMenu.kind === "header" && (
            <AccountCtxMenuItem
              icon={<PlusOutlined style={{ fontSize: 12 }} />}
              label="Create External Listing…"
              onClick={() => { setCtxMenu(null); setCreateOpen(true); }}
            />
          )}
          {ctxMenu.kind === "mine" && ctxMenu.listingRow && (
            <>
              <AccountCtxMenuItem
                icon={<FileOutlined style={{ fontSize: 12 }} />}
                label="Properties / Manifest…"
                onClick={() => { const r = ctxMenu.listingRow; setCtxMenu(null); if (r) setPropsTarget({ kind: "mine", row: r }); }}
              />
              <AccountCtxMenuItem
                icon={<CheckCircleOutlined style={{ fontSize: 12 }} />}
                label="Publish"
                onClick={() => handleAction(ctxMenu.listingRow!.name, "PUBLISH")}
              />
              <AccountCtxMenuItem
                icon={<StopOutlined style={{ fontSize: 12 }} />}
                label="Unpublish"
                onClick={() => handleAction(ctxMenu.listingRow!.name, "UNPUBLISH")}
              />
              <AccountCtxMenuItem
                icon={<DeleteOutlined style={{ fontSize: 12 }} />}
                label="Drop"
                danger
                onClick={() => handleDrop(ctxMenu.listingRow!.name)}
              />
            </>
          )}
          {ctxMenu.kind === "available" && ctxMenu.availRow && (
            <AccountCtxMenuItem
              icon={<FileOutlined style={{ fontSize: 12 }} />}
              label="Inspect Listing…"
              onClick={() => { const r = ctxMenu.availRow; setCtxMenu(null); if (r) setPropsTarget({ kind: "available", row: r }); }}
            />
          )}
        </div>
      )}

      {createOpen && (
        <CreateListingModal
          onClose={() => setCreateOpen(false)}
          onSuccess={() => {
            setMode("mine");
            setExpanded(true);
            load("mine");
          }}
        />
      )}

      {propsTarget && (
        <ListingPropertiesModal
          target={propsTarget}
          onClose={(changed) => {
            setPropsTarget(null);
            if (changed) load();
          }}
        />
      )}
    </div>
  );
}
