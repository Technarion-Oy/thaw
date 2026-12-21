// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: SQL Editor & Diagnostics

import { useCallback, useEffect, useRef, useState, lazy, Suspense } from "react";
import { flushSync } from "react-dom";
import { useShallow } from "zustand/react/shallow";
import {
  Alert,
  App as AntApp,
  Button,
  Select,
  Space,
  Spin,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import {
  BarChartOutlined,
  CloudUploadOutlined,
  CopyOutlined,
  DiffOutlined,
  ExperimentOutlined,
  ExportOutlined,
  FileExcelOutlined,
  FileOutlined,
  FileTextOutlined,
  PushpinFilled,
  PushpinOutlined,
  RobotOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import { DiffEditor } from "@monaco-editor/react";
import SnowflakeErrorAlert from "../common/SnowflakeErrorAlert";
import {
  DetachWindow,
  SetWindowTitleForWindow,
  SyncWindowTabs,
  UpdateDetachedTabState,
} from "../../../bindings/thaw/internal/app/app";
import {
  Disconnect,
  GetAccountParameters,
  GetCurrentRegion,
  GetCurrentUser,
  GetSessionParameters,
  GetSessionVariables,
  GetSnowsightURL,
} from "../../../bindings/thaw/internal/app/connectionservice";
import {
  PickSaveFile,
  SaveFile,
} from "../../../bindings/thaw/internal/app/filesystemservice";
import {
  CancelQuery,
  StartQuery,
  WaitForQueryResult,
} from "../../../bindings/thaw/internal/app/queryservice";
import {
  NotebookUseContext,
  SaveNotebook,
} from "../../../bindings/thaw/internal/app/snowparkservice";
import { GetSqlStatementRanges } from "../../../bindings/thaw/internal/sqleditor/service";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import { BrowserOpenURL, ClipboardSetText, EventsOn } from "../../utils/wailsRuntime";
import { getWindowId } from "../../utils/windowContext";
import {
  markTabTransferring,
  type DetachedResultPayload,
  type DetachedTabPayload,
  type ResultHistoryEntry,
} from "../../utils/detachedHandoff";
import { exportResultToCsv, writeExcelWorkbook } from "../../utils/resultExport";
import { useQueryStore, type QueryResult, type Tab } from "../../store/queryStore";
import { useConnectionStore } from "../../store/connectionStore";
import { useSessionStore } from "../../store/sessionStore";
import { useThemeStore } from "../../store/themeStore";
import { useFeatureFlagsStore } from "../../store/featureFlagsStore";
import { useGridStore } from "../../store/gridStore";
import { useNotebookToolbarStore } from "../../store/notebookToolbarStore";
import { ensureMonacoSetup } from "./monacoSetup";
import { patchMonacoClipboard } from "../../utils/monacoClipboard";
import { tabDisplayTitle } from "./tabTitle";
import SqlEditor, { clearMetadataCaches } from "./SqlEditor";
import Toolbar from "../toolbar/Toolbar";
import { NotebookToolbarSlot } from "../notebook/NotebookToolbarSlot";
import DetachedWindowBar from "../layout/DetachedWindowBar";
import ResultGrid, { type ResultGridHandle } from "../results/ResultGrid";
import GridSearch from "../results/GridSearch";
import CellDetailPanel from "../results/CellDetailPanel";
import StatusBar from "../results/StatusBar";
import type { ExcelExportEntry } from "../export/ExcelExportModal";

const NotebookTab = lazy(() => import("../notebook/NotebookTab"));
const QueryProfileModal = lazy(() => import("../results/QueryProfileModal"));
const ExcelExportModal = lazy(() => import("../export/ExcelExportModal"));
const SessionPropertiesModal = lazy(() => import("../common/SessionPropertiesModal"));
const AccountParametersModal = lazy(() => import("../common/AccountParametersModal"));

const { Text } = Typography;

const DDL_LEADER_RE = /(?:^|;)\s*(?:CREATE|ALTER|DROP|TRUNCATE|UNDROP)\b/i;

function ranContainedDDL(sql: string): boolean {
  const code = sql
    .replace(/\$\$[\s\S]*?\$\$/g, "$$$$")
    .replace(/'(?:[^']|'')*'/g, "''")
    .replace(/"(?:[^"]|"")*"/g, '""')
    .replace(/--[^\n]*/g, "")
    .replace(/\/\*[\s\S]*?\*\//g, "");
  return DDL_LEADER_RE.test(code);
}

const sqlSnippet = (s: string) => {
  const oneLine = s.replace(/\s+/g, " ").trim();
  return oneLine.length > 48 ? oneLine.slice(0, 48) + "…" : oneLine;
};

const saveDefaultName = (tab: Tab) =>
  tab.isDefaultTitle ? (tab.kind === "notebook" ? "untitled.ipynb" : "untitled.sql") : tab.title;

export interface DetachedTabViewProps {
  sourceWindowId: string;
  initialPayload: DetachedTabPayload;
  reattaching: boolean;
  onReattach: (latest: DetachedTabPayload) => void;
}

export default function DetachedTabView({
  sourceWindowId,
  initialPayload,
  reattaching,
  onReattach,
}: DetachedTabViewProps) {
  const { modal } = AntApp.useApp();

  const {
    hasSelection,
    isRunning,
    error,
    setResult,
    setError,
    markSaved,
  } = useQueryStore(
    useShallow((s) => ({
      hasSelection: s.selectedSql.trim().length > 0,
      isRunning: s.isRunning,
      error: s.error,
      setResult: s.setResult,
      setError: s.setError,
      markSaved: s.markSaved,
    })),
  );

  const tab = useQueryStore((s) => s.tabs.find((t) => t.id === s.activeTabId) ?? initialPayload.tab);
  const activeTabId = tab.id;
  const isNotebookTab = (tab.kind ?? "sql") === "notebook";
  const activeDiff = tab.diff ?? null;
  const isDirty = Boolean(tab.path && tab.sql !== tab.savedSql);
  const hasUnsavedWork = Boolean(!activeDiff && (tab.path ? tab.sql !== tab.savedSql : tab.sql.trim() !== ""));

  const resolved = useThemeStore((s) => s.resolved);
  const editorFont = useThemeStore((s) => s.editorFont);
  const editorFontSize = useThemeStore((s) => s.editorFontSize);
  const featureFlags = useFeatureFlagsStore((s) => s.flags);
  const isConnected = useConnectionStore((s) => s.isConnected);
  const connectionVersion = useConnectionStore((s) => s.connectionVersion);
  const disconnect = useConnectionStore((s) => s.disconnect);
  const sessionError = useSessionStore((s) => s.error);
  const clearSessionError = useSessionStore((s) => s.clearError);
  const sessionRole = useSessionStore((s) => s.role);
  const sessionWarehouse = useSessionStore((s) => s.warehouse);
  const sessionDatabase = useSessionStore((s) => s.database);
  const sessionSchema = useSessionStore((s) => s.schema);

  const [resultHistory, setResultHistory] = useState<ResultHistoryEntry[]>(
    () => initialPayload.resultHistory ?? [],
  );
  // Exact SQL string that last failed so "Use & Retry" on a 000606 banner
  // replays that query rather than an edited buffer or changed selection.
  const lastFailedSqlRef = useRef<string | null>(null);
  const [historyId, setHistoryId] = useState<string | null>(
    () => initialPayload.activeHistoryId ?? initialPayload.resultHistory?.[0]?.id ?? null,
  );
  const [splitPct, setSplitPct] = useState(0.5);
  const [runningQueryId, setRunningQueryId] = useState<string | null>(null);
  const [isCancelling, setIsCancelling] = useState(false);
  const [stmtProgress, setStmtProgress] = useState<{ index: number; total: number; queryID?: string } | null>(null);
  const [activeStmtIdx, setActiveStmtIdx] = useState<number | null>(null);
  const [gridSearchOpen, setGridSearchOpen] = useState(false);
  const [profileQueryId, setProfileQueryId] = useState<string | null>(null);
  const [profileIsLive, setProfileIsLive] = useState(false);
  const [excelExportOpen, setExcelExportOpen] = useState(false);
  const [currentUser, setCurrentUser] = useState<string | null>(null);
  const [currentRegion, setCurrentRegion] = useState<string | null>(null);
  const [sessionPropsOpen, setSessionPropsOpen] = useState(false);
  const [sessionParams, setSessionParams] = useState<snowflake.SessionParam[]>([]);
  const [sessionVars, setSessionVars] = useState<snowflake.SessionVar[]>([]);
  const [sessionPropsError, setSessionPropsError] = useState<string | null>(null);
  const [accountParamsOpen, setAccountParamsOpen] = useState(false);
  const [accountParams, setAccountParams] = useState<snowflake.SessionParam[]>([]);
  const [accountParamsError, setAccountParamsError] = useState<string | null>(null);

  const primaryGridRef = useRef<ResultGridHandle | null>(null);
  const cancelRequestedRef = useRef(false);
  const splitResizing = useRef(false);
  const splitStartY = useRef(0);
  const splitStartPct = useRef(0.5);
  const isSelectionRunRef = useRef(false);
  const selectionBaseStmtIdxRef = useRef(0);
  const resultHistoryRef = useRef(resultHistory);
  resultHistoryRef.current = resultHistory;
  const historyIdRef = useRef(historyId);
  historyIdRef.current = historyId;

  // Sync window tab ownership and load existing Snowflake tabSession context.
  useEffect(() => {
    SyncWindowTabs(getWindowId(), [activeTabId]).catch(() => {});
    const store = useSessionStore.getState();
    store.setActiveTab(activeTabId);
    if (useConnectionStore.getState().isConnected) {
      store.loadContext(activeTabId);
    }
  }, [activeTabId, isConnected, connectionVersion]);

  // Keep user & region badge populated when connected (and refreshed on
  // in-place profile switches where isConnected stays true).
  useEffect(() => {
    if (!isConnected) {
      setCurrentUser(null);
      setCurrentRegion(null);
      return;
    }
    let active = true;
    GetCurrentUser().then((u) => { if (active) setCurrentUser(u || null); }).catch(() => {});
    GetCurrentRegion().then((r) => { if (active) setCurrentRegion(r || null); }).catch(() => {});
    return () => { active = false; };
  }, [isConnected, connectionVersion]);

  // Sync toolbar session switches into the notebook's Python kernel.
  useEffect(() => {
    if (!isNotebookTab || !isConnected) return;
    if (!sessionRole && !sessionWarehouse && !sessionDatabase && !sessionSchema) return;
    NotebookUseContext(activeTabId, sessionRole, sessionWarehouse, sessionDatabase, sessionSchema).catch(() => {});
  }, [activeTabId, isNotebookTab, isConnected, sessionRole, sessionWarehouse, sessionDatabase, sessionSchema]);

  // Keep native title bar in sync with tab title (e.g. after Save As).
  const displayTitle = tabDisplayTitle(tab);
  useEffect(() => {
    SetWindowTitleForWindow(getWindowId(), `Thaw — ${displayTitle}`).catch(() => {});
  }, [displayTitle]);

  // Push the latest tab snapshot & dirty flag to Go so OS-close auto-reattach
  // and ⌘Q quit protection never lose unsaved edits or scratch SQL.
  const syncDetachedStateNow = useCallback(() => {
    const latestTab = useQueryStore.getState().tabs.find((t) => t.id === activeTabId);
    if (!latestTab) return;
    const latestDirty = Boolean(
      !latestTab.diff && (latestTab.path ? latestTab.sql !== latestTab.savedSql : latestTab.sql.trim() !== ""),
    );
    const snapshot: DetachedTabPayload = {
      tab: { ...latestTab, isRunning: false, preview: false },
      resultHistory: resultHistoryRef.current,
      activeHistoryId: historyIdRef.current,
    };
    UpdateDetachedTabState(
      getWindowId(),
      tabDisplayTitle(latestTab),
      latestDirty,
      JSON.stringify(snapshot),
    ).catch(() => {});
  }, [activeTabId]);

  useEffect(() => {
    const timer = setTimeout(syncDetachedStateNow, 200);
    return () => clearTimeout(timer);
  }, [tab.sql, tab.savedSql, tab.path, tab.title, hasUnsavedWork, resultHistory, historyId, syncDetachedStateNow]);

  useEffect(() => {
    window.addEventListener("blur", syncDetachedStateNow);
    return () => window.removeEventListener("blur", syncDetachedStateNow);
  }, [syncDetachedStateNow]);

  // Listen to per-statement execution progress events targeted to this window.
  useEffect(() => {
    const offStart = EventsOn("query:statement-start", (p) => {
      if (!p) return;
      const baseIdx = isSelectionRunRef.current ? selectionBaseStmtIdxRef.current : 0;
      setStmtProgress({ index: p.index, total: p.total });
      setActiveStmtIdx(baseIdx + p.index);
    });
    const offQid = EventsOn("query:statement-qid", (p) => {
      if (!p) return;
      setStmtProgress((prev) => (prev ? { ...prev, queryID: p.queryID } : prev));
    });
    return () => {
      offStart();
      offQid();
    };
  }, []);

  const runQuery = useCallback(async (overrideSql?: string) => {
    const state = useQueryStore.getState();
    const currentTab = state.tabs.find((t) => t.id === activeTabId);
    if (!currentTab || currentTab.isRunning) return;
    const isSel = overrideSql === undefined && state.selectedSql.trim() !== "";
    const toRun = overrideSql ?? (isSel ? state.selectedSql : state.sql);
    if (!toRun.trim()) return;

    isSelectionRunRef.current = isSel;
    selectionBaseStmtIdxRef.current = 0;
    if (isSel) {
      try {
        const ranges = (await GetSqlStatementRanges(state.sql)) ?? [];
        const selStart = state.sql.indexOf(toRun);
        if (selStart >= 0) {
          const idx = ranges.findIndex((r) => r.endOffset > selStart);
          if (idx >= 0) selectionBaseStmtIdxRef.current = idx;
        }
      } catch {
        // non-fatal
      }
    }

    cancelRequestedRef.current = false;
    state.setTabRunning(activeTabId, true);
    state.setError(null);
    setRunningQueryId(null);
    setStmtProgress(null);
    setActiveStmtIdx(null);
    setIsCancelling(false);

    try {
      const qid = await StartQuery(activeTabId, toRun);
      if (qid) setRunningQueryId(qid);
      const raw = await WaitForQueryResult(activeTabId);
      const res: QueryResult = {
        columns: raw?.columns ?? [],
        rows: (raw?.rows ?? []).map((r) => r ?? []),
        rowsAffected: raw?.rowsAffected ?? 0,
        queryID: raw?.queryID || qid || undefined,
        truncated: raw?.truncated,
      };
      const entryId = crypto.randomUUID();
      const entry: ResultHistoryEntry = {
        id: entryId,
        queryID: res.queryID ?? "",
        sql: toRun,
        result: res,
        pinned: false,
      };
      lastFailedSqlRef.current = null;
      flushSync(() => {
        setResult(res);
        setResultHistory((prev) => {
          const pinned = prev.filter((e) => e.pinned);
          const unpinned = prev.filter((e) => !e.pinned);
          return [entry, ...pinned, ...unpinned.slice(0, 9)];
        });
        setHistoryId(entryId);
      });
      if (ranContainedDDL(toRun)) {
        clearMetadataCaches();
      }
      useSessionStore.getState().loadContext(activeTabId);
    } catch (e) {
      if (!cancelRequestedRef.current) {
        lastFailedSqlRef.current = toRun;
        setError(String(e));
      }
    } finally {
      useQueryStore.getState().setTabRunning(activeTabId, false);
      setRunningQueryId(null);
      setStmtProgress(null);
      setActiveStmtIdx(null);
      setIsCancelling(false);
    }
  }, [activeTabId, setError, setResult]);

  const handleCancel = useCallback(async () => {
    cancelRequestedRef.current = true;
    setIsCancelling(true);
    try {
      await CancelQuery(activeTabId);
    } catch {
      // ignore
    }
  }, [activeTabId]);

  const handleSave = useCallback(async (forceSaveAs = false) => {
    const current = useQueryStore.getState().tabs.find((t) => t.id === activeTabId);
    if (!current || current.diff) return;

    let savePath = forceSaveAs ? null : current.path;
    let saveTitle = current.title;
    if (!savePath) {
      savePath = await PickSaveFile(saveDefaultName(current));
      if (!savePath) return;
      saveTitle = savePath.split("/").pop() ?? savePath;
    }
    try {
      if (current.kind === "notebook") {
        await SaveNotebook(savePath, current.sql);
      } else {
        await SaveFile(savePath, current.sql);
      }
      markSaved(activeTabId, savePath, saveTitle);
      syncDetachedStateNow();
      message.success(`Saved ${saveTitle}`);
    } catch (e) {
      message.error(`Save failed: ${String(e)}`);
    }
  }, [activeTabId, markSaved, syncDetachedStateNow]);

  // Listen to keyboard shortcuts and native menu Save / Save As.
  useEffect(() => {
    const onRun = () => { void runQuery(); };
    const onRunAll = () => { void runQuery(useQueryStore.getState().sql); };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape" && isRunning && !isCancelling) {
        void handleCancel();
        return;
      }
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        void handleSave(e.shiftKey);
        return;
      }
      if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "g" && !isNotebookTab) {
        const monacoEl = document.querySelector(".monaco-editor");
        if (monacoEl?.contains(document.activeElement)) return;
        e.preventDefault();
        if (gridSearchOpen) {
          useGridStore.getState().nextMatch();
        } else {
          setGridSearchOpen(true);
        }
      }
    };
    window.addEventListener("run-query", onRun);
    window.addEventListener("run-all-query", onRunAll);
    window.addEventListener("keydown", onKeyDown);
    const offSave = EventsOn("menu:save", () => { void handleSave(false); });
    const offSaveAs = EventsOn("menu:save-as", () => { void handleSave(true); });
    return () => {
      window.removeEventListener("run-query", onRun);
      window.removeEventListener("run-all-query", onRunAll);
      window.removeEventListener("keydown", onKeyDown);
      offSave();
      offSaveAs();
    };
  }, [runQuery, handleCancel, handleSave, isRunning, isCancelling, isNotebookTab, gridSearchOpen]);

  // Resizable editor / results divider.
  useEffect(() => {
    const onMove = (e: MouseEvent) => {
      if (!splitResizing.current) return;
      const delta = e.clientY - splitStartY.current;
      const containerH = window.innerHeight - 100;
      if (containerH <= 0) return;
      const next = Math.min(0.85, Math.max(0.15, splitStartPct.current + delta / containerH));
      setSplitPct(next);
    };
    const onUp = () => {
      if (!splitResizing.current) return;
      splitResizing.current = false;
      document.body.style.cursor = "";
      document.body.style.userSelect = "";
    };
    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", onUp);
    return () => {
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", onUp);
    };
  }, []);

  const displayedEntry = historyId !== null
    ? (resultHistory.find((e) => e.id === historyId) ?? null)
    : null;
  const displayedResult = displayedEntry?.result ?? tab.result;

  const sortedHistory = [
    ...resultHistory.filter((e) => e.pinned),
    ...resultHistory.filter((e) => !e.pinned),
  ];

  const exportCSV = async () => {
    if (!displayedResult) return;
    await exportResultToCsv(displayedResult);
  };

  const exportExcel = async () => {
    if (resultHistory.length > 1) {
      setExcelExportOpen(true);
      return;
    }
    if (!displayedResult) return;
    await writeExcelWorkbook([{ sql: displayedEntry?.sql ?? "", index: 1, result: displayedResult }]);
  };

  const exportExcelSheets = async (ids: string[]) => {
    setExcelExportOpen(false);
    const sheets = ids
      .map((id) => {
        const entry = resultHistory.find((e) => e.id === id);
        return entry ? { sql: entry.sql, index: resultHistory.indexOf(entry) + 1, result: entry.result } : null;
      })
      .filter((s): s is { sql: string; index: number; result: QueryResult } => s !== null);
    await writeExcelWorkbook(sheets);
  };

  const handleDetachResult = async () => {
    if (!displayedResult) return;
    const resultPayload: DetachedResultPayload = {
      title: `Results — ${displayTitle}`,
      sql: displayedEntry?.sql ?? tab.sql,
      sourceTabId: activeTabId,
      result: displayedResult,
    };
    try {
      await DetachWindow({
        kind: "result",
        title: resultPayload.title,
        sourceWindowId,
        tabId: "",
        dirty: false,
        payload: JSON.stringify(resultPayload),
      });
    } catch (e) {
      message.error(`Failed to detach results: ${String(e)}`);
    }
  };

  const handleDisconnect = () => {
    const doDisconnect = async () => {
      try {
        await Disconnect();
        disconnect();
      } catch (e) {
        message.error(String(e));
      }
    };
    if (isRunning) {
      modal.confirm({
        title: "Query running",
        content: "A query is currently running. Disconnect anyway?",
        okText: "Disconnect",
        okType: "danger",
        onOk: doDisconnect,
      });
    } else {
      void doDisconnect();
    }
  };

  const openSessionProperties = async () => {
    setSessionPropsError(null);
    setSessionPropsOpen(true);
    try {
      const [params, vars] = await Promise.all([
        GetSessionParameters(),
        GetSessionVariables(),
      ]);
      setSessionParams(params ?? []);
      setSessionVars(vars ?? []);
    } catch (e) {
      setSessionPropsError(String(e));
    }
  };

  const openAccountParameters = async () => {
    setAccountParamsError(null);
    setAccountParamsOpen(true);
    try {
      const params = await GetAccountParameters();
      setAccountParams(params ?? []);
    } catch (e) {
      setAccountParamsError(String(e));
    }
  };

  const openSnowsight = async () => {
    try {
      const url = await GetSnowsightURL();
      if (url) BrowserOpenURL(url);
    } catch (e) {
      message.error(String(e));
    }
  };

  const handleReattachClick = () => {
    const latestTab = useQueryStore.getState().tabs.find((t) => t.id === activeTabId) ?? tab;
    // Suppress StopNotebookSession on unmount so the live Python kernel stays
    // alive while transferring back to the workspace window.
    markTabTransferring(latestTab.id);
    onReattach({
      tab: { ...latestTab, isRunning: false, preview: false },
      resultHistory,
      activeHistoryId: historyId,
    });
  };

  // Notebook toolbar bridge
  const nbKernelReady = useNotebookToolbarStore((s) => s.kernelReady);
  const nbKernelStarting = useNotebookToolbarStore((s) => s.kernelStarting);
  const nbKernelError = useNotebookToolbarStore((s) => s.kernelError);
  const nbKernelPythonVersion = useNotebookToolbarStore((s) => s.kernelPythonVersion);
  const nbOnRestartKernel = useNotebookToolbarStore((s) => s.onRestartKernel);
  const nbOnDeploy = useNotebookToolbarStore((s) => s.onDeploy);
  const nbOnRunAll = useNotebookToolbarStore((s) => s.onRunAll);

  const nbSlotProps = isNotebookTab && nbOnRestartKernel
    ? {
        kernelReady: nbKernelReady,
        kernelStarting: nbKernelStarting,
        kernelError: nbKernelError,
        kernelPythonVersion: nbKernelPythonVersion,
        onRestartKernel: nbOnRestartKernel,
      }
    : null;

  const deployButton = isNotebookTab && nbOnDeploy ? (
    <Tooltip title="Deploy notebook to Snowflake">
      <Button
        size="small"
        icon={<CloudUploadOutlined />}
        onClick={nbOnDeploy}
        disabled={!isConnected}
        className="thaw-tb-deploy-btn"
      >
        Deploy
      </Button>
    </Tooltip>
  ) : undefined;

  const icon = activeDiff
    ? <DiffOutlined style={{ fontSize: 13 }} />
    : tab.mcpOrigin
    ? <RobotOutlined style={{ fontSize: 13, color: "var(--accent)" }} />
    : isNotebookTab
    ? <ExperimentOutlined style={{ fontSize: 13 }} />
    : <FileOutlined style={{ fontSize: 13 }} />;

  const excelExportEntries: ExcelExportEntry[] = sortedHistory.map((e) => ({
    id: e.id,
    sql: e.sql,
    rowCount: e.result.rows.length,
    pinned: e.pinned,
    index: resultHistory.indexOf(e) + 1,
  }));

  return (
    <div style={{ display: "flex", flexDirection: "column", height: "100vh", background: "var(--bg)" }}>
      <DetachedWindowBar
        icon={icon}
        title={displayTitle}
        subtitle={tab.path ?? undefined}
        dirty={isDirty}
        reattachDisabled={isRunning}
        reattachDisabledReason="Wait for the running query to finish before re-attaching"
        reattaching={reattaching}
        onReattach={handleReattachClick}
      />

      {!activeDiff && (
        <Toolbar
          isRunning={isRunning}
          isCancelling={isCancelling}
          hasSelection={hasSelection}
          currentUser={currentUser}
          currentRegion={currentRegion}
          onRun={isNotebookTab && nbOnRunAll ? nbOnRunAll : () => { void runQuery(); }}
          onCancel={() => { void handleCancel(); }}
          onDisconnect={handleDisconnect}
          onOpenSessionProperties={() => { void openSessionProperties(); }}
          onOpenAccountParameters={() => { void openAccountParameters(); }}
          onOpenSnowsight={() => { void openSnowsight(); }}
          onNewSql={() => {}}
          onNewNotebook={() => {}}
          onSave={() => { void handleSave(false); }}
          contextSlot={nbSlotProps ? <NotebookToolbarSlot {...nbSlotProps} /> : undefined}
          primaryAction={deployButton}
          hideNewTabButtons
        />
      )}

      {sessionError && (
        <Alert
          type="error"
          message={sessionError}
          showIcon
          closable
          onClose={clearSessionError}
          style={{ margin: "8px 12px 0", fontSize: 12 }}
        />
      )}

      {/* Diff tab */}
      {activeDiff && (
        <div style={{ flex: 1, overflow: "hidden", display: "flex", flexDirection: "column" }}>
          <div
            style={{
              display: "grid",
              gridTemplateColumns: "1fr 1fr",
              background: "var(--bg-raised)",
              borderBottom: "1px solid var(--border)",
              flexShrink: 0,
            }}
          >
            <div style={{ padding: "4px 12px", fontSize: 12, color: "var(--text-muted)", borderRight: "1px solid var(--border)" }}>
              {activeDiff.leftLabel}
            </div>
            <div style={{ padding: "4px 12px", fontSize: 12, color: "var(--text-muted)" }}>
              {activeDiff.rightLabel}
            </div>
          </div>
          <div style={{ flex: 1, minHeight: 0 }}>
            <DiffEditor
              height="100%"
              language="sql"
              theme={resolved === "dark" ? "thaw-dark" : "thaw-light"}
              original={activeDiff.leftText}
              modified={activeDiff.rightText}
              beforeMount={ensureMonacoSetup}
              onMount={(editor) => patchMonacoClipboard(editor)}
              options={{
                readOnly: true,
                renderSideBySide: true,
                minimap: { enabled: false },
                fontSize: editorFontSize,
                fontFamily: editorFont,
                scrollBeyondLastLine: false,
              }}
            />
          </div>
        </div>
      )}

      {/* Notebook tab */}
      {!activeDiff && isNotebookTab && (
        <div style={{ flex: 1, overflow: "hidden", minHeight: 0 }}>
          <Suspense fallback={null}>
            <NotebookTab tabId={activeTabId} />
          </Suspense>
        </div>
      )}

      {/* SQL / code tab */}
      {!activeDiff && !isNotebookTab && (
        <>
          <div
            className="editor-area"
            style={{ flex: `0 0 ${splitPct * 100}%`, borderBottom: "1px solid var(--border)", overflow: "hidden", display: "flex" }}
          >
            <div style={{ flex: 1, minWidth: 0, overflow: "hidden" }}>
              <SqlEditor activeStmtIdx={activeStmtIdx} />
            </div>
          </div>

          {/* Horizontal splitter */}
          <div
            onMouseDown={(e) => {
              splitResizing.current = true;
              splitStartY.current = e.clientY;
              splitStartPct.current = splitPct;
              document.body.style.cursor = "row-resize";
              document.body.style.userSelect = "none";
              e.preventDefault();
            }}
            style={{
              height: 5,
              flexShrink: 0,
              cursor: "row-resize",
              background: "color-mix(in srgb, var(--text) 7%, transparent)",
              borderBottom: "1px solid var(--border)",
            }}
          />

          {/* Results pane */}
          <div style={{ flex: 1, overflow: "hidden", display: "flex", flexDirection: "column", minHeight: 0, position: "relative" }}>
            {isRunning && (
              <div
                style={{
                  position: "absolute",
                  inset: 0,
                  zIndex: 10,
                  background: "color-mix(in srgb, var(--bg) 82%, transparent)",
                  display: "flex",
                  flexDirection: "column",
                  alignItems: "center",
                  justifyContent: "center",
                  gap: 8,
                }}
              >
                <Spin />
                {stmtProgress && stmtProgress.total > 1 && (
                  <Text style={{ fontSize: 11, color: "var(--text-muted)" }}>
                    statement {stmtProgress.index + 1} of {stmtProgress.total}
                  </Text>
                )}
                {(stmtProgress?.queryID || runningQueryId) && (
                  <Space size={4}>
                    <Text style={{ fontFamily: "monospace", fontSize: 11, color: "var(--text-muted)" }}>
                      {stmtProgress?.queryID || runningQueryId}
                    </Text>
                    {featureFlags.queryProfile && (
                      <Tooltip title="Query Profile">
                        <Button
                          type="text"
                          size="small"
                          icon={<BarChartOutlined style={{ fontSize: 10, color: "var(--text-muted)" }} />}
                          style={{ height: 16, padding: "0 2px", minWidth: 0 }}
                          onClick={() => {
                            setProfileQueryId((stmtProgress?.queryID || runningQueryId)!);
                            setProfileIsLive(true);
                          }}
                        />
                      </Tooltip>
                    )}
                  </Space>
                )}
              </div>
            )}

            {displayedResult ? (
              <div style={{ display: "flex", flexDirection: "column", height: "100%" }}>
                <SnowflakeErrorAlert
                  error={error}
                  onRetry={
                    lastFailedSqlRef.current
                      ? () => {
                          if (lastFailedSqlRef.current) void runQuery(lastFailedSqlRef.current);
                        }
                      : undefined
                  }
                  closable
                  style={{ margin: "8px 12px 0", flexShrink: 0 }}
                />
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: 8,
                    padding: "3px 12px",
                    background: "var(--bg-raised)",
                    borderBottom: "1px solid var(--border)",
                    flexShrink: 0,
                  }}
                >
                  {resultHistory.length > 1 && (
                    <Select
                      size="small"
                      value={historyId}
                      onChange={setHistoryId}
                      style={{ fontSize: 11, width: 220 }}
                      popupMatchSelectWidth={false}
                      options={sortedHistory.map((e) => {
                        const origIdx = resultHistory.indexOf(e);
                        return {
                          value: e.id,
                          label: `#${origIdx + 1} · ${sqlSnippet(e.sql)} (${e.result.rows.length})`,
                        };
                      })}
                      optionRender={(option) => {
                        const entry = resultHistory.find((e) => e.id === option.value);
                        if (!entry) return option.label;
                        return (
                          <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 4 }}>
                            <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                              {option.label as string}
                            </span>
                            <Button
                              type="text"
                              size="small"
                              icon={
                                entry.pinned
                                  ? <PushpinFilled style={{ fontSize: 11, color: "var(--color-primary, #1677ff)" }} />
                                  : <PushpinOutlined style={{ fontSize: 11, color: "var(--text-muted)" }} />
                              }
                              style={{ height: 16, padding: "0 2px", minWidth: 0, flexShrink: 0 }}
                              onClick={(ev) => {
                                ev.stopPropagation();
                                ev.preventDefault();
                                setResultHistory((prev) =>
                                  prev.map((x) => (x.id === entry.id ? { ...x, pinned: !x.pinned } : x)),
                                );
                              }}
                            />
                          </div>
                        );
                      }}
                    />
                  )}
                  {displayedResult.queryID && (
                    <Space size={4}>
                      <Text style={{ fontFamily: "monospace", fontSize: 11, color: "var(--text-muted)" }}>
                        {displayedResult.queryID}
                      </Text>
                      <Button
                        type="text"
                        size="small"
                        icon={<CopyOutlined style={{ fontSize: 10, color: "var(--text-muted)" }} />}
                        style={{ height: 16, padding: "0 2px", minWidth: 0 }}
                        onClick={async () => {
                          await ClipboardSetText(displayedResult.queryID!);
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
                            onClick={() => {
                              setProfileQueryId(displayedResult.queryID!);
                              setProfileIsLive(false);
                            }}
                          />
                        </Tooltip>
                      )}
                    </Space>
                  )}

                  <div style={{ marginLeft: "auto", display: "flex", alignItems: "center", gap: 6 }}>
                    <Tooltip title="Detach results to new window">
                      <Button
                        type="text"
                        size="small"
                        icon={<ExportOutlined style={{ fontSize: 11, color: "var(--text-muted)" }} />}
                        style={{ height: 18, padding: "0 4px", minWidth: 0 }}
                        onClick={() => { void handleDetachResult(); }}
                      />
                    </Tooltip>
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
                            onClick={() => { void exportCSV(); }}
                          />
                        </Tooltip>
                        <Tooltip title={resultHistory.length > 1 ? "Export resultsets as Excel…" : "Export as Excel"}>
                          <Button
                            type="text"
                            size="small"
                            icon={<FileExcelOutlined style={{ fontSize: 11, color: "var(--text-muted)" }} />}
                            style={{ height: 18, padding: "0 4px", minWidth: 0 }}
                            onClick={() => { void exportExcel(); }}
                          />
                        </Tooltip>
                      </>
                    )}
                    <Text style={{ fontSize: 11, color: "var(--text-faint)" }}>
                      {displayedResult.rows.length} row{displayedResult.rows.length !== 1 ? "s" : ""}
                    </Text>
                    {displayedResult.truncated && (
                      <Tag color="orange" style={{ fontSize: 10, lineHeight: "16px", padding: "0 5px", marginInlineEnd: 0 }}>
                        truncated
                      </Tag>
                    )}
                  </div>
                </div>

                {gridSearchOpen && (
                  <GridSearch
                    columnCount={displayedResult.columns.length}
                    onScrollToRow={(row) => primaryGridRef.current?.scrollToRow(row)}
                    onClose={() => setGridSearchOpen(false)}
                  />
                )}

                <div style={{ display: "flex", flex: 1, overflow: "hidden", minHeight: 0 }}>
                  <div style={{ flex: 1, overflow: "hidden" }}>
                    <ResultGrid result={displayedResult} gridRef={primaryGridRef} />
                  </div>
                  {featureFlags.cellDetailPanel && featureFlags.multiCellCopy && (
                    <CellDetailPanel
                      columns={displayedResult.columns}
                      onVisibleCellChange={(row, col) => primaryGridRef.current?.scrollToCell(row, col)}
                    />
                  )}
                </div>

                {featureFlags.multiCellCopy && <StatusBar />}
              </div>
            ) : (
              <div style={{ padding: 12 }}>
                {error ? (
                  <SnowflakeErrorAlert
                    error={error}
                    onRetry={
                      lastFailedSqlRef.current
                        ? () => {
                            if (lastFailedSqlRef.current) void runQuery(lastFailedSqlRef.current);
                          }
                        : undefined
                    }
                    closable
                  />
                ) : (
                  <Text type="secondary" style={{ fontSize: 12 }}>
                    Run a query (⌘↵) to see results here.
                  </Text>
                )}
              </div>
            )}
          </div>
        </>
      )}

      <Suspense fallback={null}>
        {excelExportOpen && (
          <ExcelExportModal
            open
            entries={excelExportEntries}
            onCancel={() => setExcelExportOpen(false)}
            onExport={exportExcelSheets}
          />
        )}
        {profileQueryId && (
          <QueryProfileModal
            queryId={profileQueryId}
            onClose={() => setProfileQueryId(null)}
            liveRefresh={profileIsLive && isRunning}
          />
        )}
        {sessionPropsOpen && (
          <SessionPropertiesModal
            parameters={sessionParams}
            variables={sessionVars}
            error={sessionPropsError}
            onClose={() => setSessionPropsOpen(false)}
            onParamChange={(key, value) =>
              setSessionParams((prev) => prev.map((p) => (p.key === key ? { ...p, value } : p)))
            }
            onVarChange={(key, value) =>
              setSessionVars((prev) => prev.map((v) => (v.key === key ? { ...v, value } : v)))
            }
          />
        )}
        {accountParamsOpen && (
          <AccountParametersModal
            parameters={accountParams}
            error={accountParamsError}
            onClose={() => setAccountParamsOpen(false)}
            onParamChange={(key, value) =>
              setAccountParams((prev) => prev.map((p) => (p.key === key ? { ...p, value } : p)))
            }
          />
        )}
      </Suspense>
    </div>
  );
}
