// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: SQL Editor & Diagnostics

import { useEffect, useRef, useState, lazy, Suspense } from "react";
import { Button, Space, Tag, Tooltip, Typography, message } from "antd";
import {
  BarChartOutlined,
  CodeOutlined,
  CopyOutlined,
  FileExcelOutlined,
  FileTextOutlined,
  SearchOutlined,
  TableOutlined,
} from "@ant-design/icons";
import { OpenSQLInWorkspaceWindow } from "../../../bindings/thaw/internal/app/app";
import { PickSaveExportFile, SaveBinaryFile, SaveFile } from "../../../bindings/thaw/internal/app/filesystemservice";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { deriveSheetName } from "../../utils/excelSheetName";
import { useFeatureFlagsStore } from "../../store/featureFlagsStore";
import type { DetachedResultPayload } from "../../utils/detachedHandoff";
import DetachedWindowBar from "../layout/DetachedWindowBar";
import ResultGrid, { type ResultGridHandle } from "./ResultGrid";
import GridSearch from "./GridSearch";
import CellDetailPanel from "./CellDetailPanel";
import StatusBar from "./StatusBar";

const QueryProfileModal = lazy(() => import("./QueryProfileModal"));

const { Text } = Typography;

export interface DetachedResultViewProps {
  title: string;
  sourceWindowId: string;
  payload: DetachedResultPayload;
  reattaching: boolean;
  onReattach: () => void;
}

export default function DetachedResultView({
  title,
  sourceWindowId,
  payload,
  reattaching,
  onReattach,
}: DetachedResultViewProps) {
  const featureFlags = useFeatureFlagsStore((s) => s.flags);
  const gridRef = useRef<ResultGridHandle | null>(null);
  const [gridSearchOpen, setGridSearchOpen] = useState(false);
  const [profileQueryId, setProfileQueryId] = useState<string | null>(null);

  const { result, sql } = payload;

  // ⌘G / Ctrl+G toggles in-grid search.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "g") {
        e.preventDefault();
        setGridSearchOpen((prev) => !prev);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  const exportCSV = async () => {
    const escape = (v: unknown) => {
      const s = v === null || v === undefined ? "" : String(v);
      return s.includes(",") || s.includes('"') || s.includes("\n")
        ? `"${s.replace(/"/g, '""')}"`
        : s;
    };
    const csv =
      result.columns.map(escape).join(",") +
      "\n" +
      result.rows.map((r) => r.map(escape).join(",")).join("\n");
    const path = await PickSaveExportFile("results.csv", "csv");
    if (!path) return;
    try {
      await SaveFile(path, csv);
      message.success("Exported to CSV");
    } catch (e) {
      message.error(String(e));
    }
  };

  const exportExcel = async () => {
    const XLSX = await import("xlsx");
    const wb = XLSX.utils.book_new();
    const used = new Set<string>();
    const ws = XLSX.utils.aoa_to_sheet([result.columns, ...result.rows]);
    XLSX.utils.book_append_sheet(wb, ws, deriveSheetName(sql, 1, used));
    const b64 = XLSX.write(wb, { type: "base64", bookType: "xlsx" });
    const path = await PickSaveExportFile("results.xlsx", "excel");
    if (!path) return;
    try {
      await SaveBinaryFile(path, b64);
      message.success("Exported to Excel");
    } catch (e) {
      message.error(String(e));
    }
  };

  const handleOpenSql = async () => {
    if (!sql.trim()) return;
    try {
      await OpenSQLInWorkspaceWindow(sourceWindowId, sql);
    } catch (e) {
      message.error(String(e));
    }
  };

  const compactSql = sql.replace(/\s+/g, " ").trim();

  return (
    <div style={{ display: "flex", flexDirection: "column", height: "100vh", background: "var(--bg)" }}>
      <DetachedWindowBar
        icon={<TableOutlined style={{ fontSize: 13 }} />}
        title={title || payload.title || "Results"}
        subtitle={compactSql ? compactSql.slice(0, 80) : undefined}
        reattaching={reattaching}
        onReattach={onReattach}
        extra={
          compactSql ? (
            <Tooltip title="Open SQL in workspace editor">
              <Button size="small" icon={<CodeOutlined />} onClick={handleOpenSql}>
                Open SQL
              </Button>
            </Tooltip>
          ) : null
        }
      />

      {/* Result toolbar */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 8,
          padding: "4px 12px",
          background: "var(--bg-raised)",
          borderBottom: "1px solid var(--border)",
          flexShrink: 0,
        }}
      >
        {result.queryID && (
          <Space size={4}>
            <Text style={{ fontFamily: "monospace", fontSize: 11, color: "var(--text-muted)" }}>
              {result.queryID}
            </Text>
            <Button
              type="text"
              size="small"
              icon={<CopyOutlined style={{ fontSize: 10, color: "var(--text-muted)" }} />}
              style={{ height: 16, padding: "0 2px", minWidth: 0 }}
              onClick={async () => {
                await ClipboardSetText(result.queryID!);
                message.success("Query ID copied");
              }}
            />
            {featureFlags.queryProfile && (
              <Tooltip title="Query Profile">
                <Button
                  type="text"
                  size="small"
                  icon={<BarChartOutlined style={{ fontSize: 10, color: "var(--text-muted)" }} />}
                  style={{ height: 16, padding: "0 2px", minWidth: 0 }}
                  onClick={() => setProfileQueryId(result.queryID!)}
                />
              </Tooltip>
            )}
          </Space>
        )}

        <div style={{ marginLeft: "auto", display: "flex", alignItems: "center", gap: 6 }}>
          <Tooltip title="Search Results (⌘G)">
            <Button
              type="text"
              size="small"
              icon={<SearchOutlined style={{ fontSize: 11, color: gridSearchOpen ? "var(--accent)" : "var(--text-muted)" }} />}
              style={{ height: 18, padding: "0 4px", minWidth: 0 }}
              onClick={() => setGridSearchOpen((prev) => !prev)}
            />
          </Tooltip>
          {featureFlags.resultsetExport && (
            <>
              <Tooltip title="Export as CSV">
                <Button
                  type="text"
                  size="small"
                  icon={<FileTextOutlined style={{ fontSize: 11, color: "var(--text-muted)" }} />}
                  style={{ height: 18, padding: "0 4px", minWidth: 0 }}
                  onClick={exportCSV}
                />
              </Tooltip>
              <Tooltip title="Export as Excel">
                <Button
                  type="text"
                  size="small"
                  icon={<FileExcelOutlined style={{ fontSize: 11, color: "var(--text-muted)" }} />}
                  style={{ height: 18, padding: "0 4px", minWidth: 0 }}
                  onClick={exportExcel}
                />
              </Tooltip>
            </>
          )}
          <Text style={{ fontSize: 11, color: "var(--text-faint)" }}>
            {result.rows.length} row{result.rows.length !== 1 ? "s" : ""}
          </Text>
          {result.truncated && (
            <Tooltip title="Results capped at 50,000 rows. Add a LIMIT clause or refine your query to see all data.">
              <Tag color="orange" style={{ fontSize: 10, lineHeight: "16px", padding: "0 5px", marginInlineEnd: 0 }}>
                truncated
              </Tag>
            </Tooltip>
          )}
        </div>
      </div>

      {gridSearchOpen && (
        <GridSearch
          columnCount={result.columns.length}
          onScrollToRow={(row) => gridRef.current?.scrollToRow(row)}
          onClose={() => setGridSearchOpen(false)}
        />
      )}

      <div style={{ display: "flex", flex: 1, overflow: "hidden", minHeight: 0 }}>
        <div style={{ flex: 1, overflow: "hidden" }}>
          <ResultGrid result={result} gridRef={gridRef} />
        </div>
        {featureFlags.cellDetailPanel && featureFlags.multiCellCopy && (
          <CellDetailPanel
            columns={result.columns}
            onVisibleCellChange={(row, col) => gridRef.current?.scrollToCell(row, col)}
          />
        )}
      </div>

      {featureFlags.multiCellCopy && <StatusBar />}

      {profileQueryId && (
        <Suspense fallback={null}>
          <QueryProfileModal
            queryId={profileQueryId}
            onClose={() => setProfileQueryId(null)}
            liveRefresh={false}
          />
        </Suspense>
      )}
    </div>
  );
}
