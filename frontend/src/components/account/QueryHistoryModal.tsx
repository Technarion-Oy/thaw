// SPDX-License-Identifier: GPL-3.0-or-later

import { useState, useEffect, useRef, Fragment } from "react";
import {
  Modal,
  Select,
  AutoComplete,
  DatePicker,
  InputNumber,
  Checkbox,
  Button,
  Table,
  Tag,
  Spin,
  Alert,
  Space,
  Typography,
  Input,
} from "antd";
import { SearchOutlined, BarChartOutlined, LinkOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import dayjs from "dayjs";
import SnowflakeErrorAlert from "../common/SnowflakeErrorAlert";
import type { Dayjs } from "dayjs";
import { ListUsers } from "../../../bindings/thaw/internal/app/accountservice";
import { GetCurrentUser } from "../../../bindings/thaw/internal/app/connectionservice";
import { GetQueryHistory } from "../../../bindings/thaw/internal/app/queryservice";
import QueryProfileModal from "../results/QueryProfileModal";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { buildQueryHistoryDeepLink } from "../../utils/deepLink";
import { useConnectionStore } from "../../store/connectionStore";
import { useFeatureFlagsStore } from "../../store/featureFlagsStore";
import { useQueryStore } from "../../store/queryStore";
import { useSessionStore } from "../../store/sessionStore";
import type * as queryhistory from "../../../bindings/thaw/internal/queryhistory/models";

const { Text } = Typography;
const { RangePicker } = DatePicker;

// Largest int64 — Snowflake session IDs are int64, so the box must reject
// over-long pastes the backend would otherwise error on. Kept in sync with the
// backend's snowflake.IsNumericID / strconv.ParseInt(_, 10, 64) guard.
const INT64_MAX = 9223372036854775807n;

// isValidSessionId reports whether s is a non-empty decimal integer that fits in
// an int64 (digits only — no sign, whitespace, or leading zeros, so the value
// embedded unquoted matches what the user sees). Mirrors snowflake.IsNumericID.
function isValidSessionId(s: string): boolean {
  const t = s.trim();
  // After this regex, t is a non-empty sign-less decimal string, so BigInt(t)
  // cannot throw.
  if (!/^(?:0|[1-9]\d*)$/.test(t)) return false;
  return BigInt(t) <= INT64_MAX;
}

// "Today" as an end-of-day-bounded range. A function (not a constant) so the
// bounds are evaluated when the range is applied, not at module load.
const todayRange = (): [Dayjs, Dayjs] => [dayjs().startOf("day"), dayjs().endOf("day")];

// Curated option lists for the status / query-type multi-selects. These are the
// common EXECUTION_STATUS / QUERY_TYPE values; the actual option lists are the
// union of these and any distinct values present in the current result set (so a
// value we didn't anticipate still shows up once it's been fetched). Both selects
// also allow free-typed values (Snowflake matches them case-insensitively).
const KNOWN_STATUSES = ["SUCCESS", "FAIL", "RUNNING", "QUEUED", "BLOCKED", "INCIDENT"];
const KNOWN_QUERY_TYPES = [
  "SELECT", "INSERT", "UPDATE", "DELETE", "MERGE", "CREATE", "DROP", "ALTER",
  "SHOW", "DESCRIBE", "USE", "GRANT", "REVOKE", "CALL", "COPY", "PUT", "GET",
  "BEGIN_TRANSACTION", "COMMIT", "ROLLBACK", "UNKNOWN",
];

interface Props {
  onClose: () => void;
  /** Optional Snowflake query ID pre-applied from a `thaw://query-history/<id>` deep link. */
  initialQueryId?: string;
}

type FilterType = "session" | "user" | "warehouse" | "all";

export default function QueryHistoryModal({ onClose, initialQueryId }: Props) {
  const initialQid = (initialQueryId ?? "").trim();
  // The connect-form user is only a fallback — the authoritative identity is
  // CURRENT_USER() (resolved on open), which can differ for SSO/OAuth or in case.
  const connFormUser     = useConnectionStore((s) => s.params?.user ?? "");
  const currentAccount   = useConnectionStore((s) => s.params?.account ?? "");
  const isConnected      = useConnectionStore((s) => s.isConnected);
  const queryProfileFlag = useFeatureFlagsStore((s) => s.flags.queryProfile);
  const defaultWarehouse = useSessionStore((s) => s.warehouse);
  const warehouses       = useSessionStore((s) => s.warehouses);
  const loadWarehouses   = useSessionStore((s) => s.loadWarehouses);

  const [filterType,      setFilterType]      = useState<FilterType>(initialQid ? "all" : "user");
  const [sessionId,       setSessionId]       = useState("");
  const [userName,        setUserName]        = useState(connFormUser);
  const [warehouseName,   setWarehouseName]   = useState(defaultWarehouse);
  // Default to "today" so the modal opens on the current user's recent activity
  // rather than an empty range. Deep links to a specific query ID clear the
  // range so entries from the past 7 days are found.
  const [timeRange,       setTimeRange]       = useState<[Dayjs, Dayjs] | null>(() => (initialQid ? null : todayRange()));
  const [resultLimit,     setResultLimit]     = useState(100);
  const [includeClientGen, setIncludeClientGen] = useState(Boolean(initialQid));
  // Server-side WHERE-clause filters (issue #827). These compose with the scope
  // + time range above and with the client-side query-text search below. Empty
  // values add no predicate. Duration is captured in seconds and converted to ms.
  const [statuses,        setStatuses]        = useState<string[]>([]);
  const [queryTypes,      setQueryTypes]      = useState<string[]>([]);
  const [minDurationSec,  setMinDurationSec]  = useState<number | null>(null);
  const [databaseFilter,  setDatabaseFilter]  = useState("");
  const [schemaFilter,    setSchemaFilter]    = useState("");
  const [queryIdFilter,   setQueryIdFilter]   = useState(initialQid);
  const [rows,            setRows]            = useState<queryhistory.QueryHistoryRow[] | null>(null);
  const [expandedRowKeys, setExpandedRowKeys] = useState<string[]>([]);
  const [loading,         setLoading]         = useState(false);
  const [error,           setError]           = useState<string | null>(null);
  const [querySearch,     setQuerySearch]     = useState("");
  const [userList,        setUserList]        = useState<string[]>([]);
  const [copiedId,        setCopiedId]        = useState<string | null>(null);
  const [copiedLinkId,    setCopiedLinkId]    = useState<string | null>(null);
  const [profileQueryId,  setProfileQueryId]  = useState<string | null>(null);
  const copyTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const copyLinkTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  // Holds the exact range that was active when session scope cleared it, so
  // leaving session scope restores it verbatim (not just "today"). Tagged union
  // so the "no saved range" state can't be confused with a saved `null` (the
  // user having deliberately cleared the range before entering session scope).
  const savedRange = useRef<{ saved: false } | { saved: true; range: [Dayjs, Dayjs] | null }>({ saved: false });
  // Set when the user explicitly edits the user-name field, so the on-open
  // CURRENT_USER() resolution doesn't clobber a name they typed first.
  const userEdited = useRef(false);

  // runQuery accepts optional overrides so callers (e.g. "Filter by this
  // session") can run with new scope/session/range values before the
  // corresponding setState has been flushed. `timeRange` uses `in` detection so
  // an explicit `null` (clear the range) is distinguishable from "not provided".
  const runQuery = async (override?: {
    filterType?: FilterType;
    sessionId?: string;
    userName?: string;
    warehouseName?: string;
    timeRange?: [Dayjs, Dayjs] | null;
    queryId?: string;
  }) => {
    const ft    = override?.filterType ?? filterType;
    const sid   = (override?.sessionId ?? sessionId).trim();
    const un    = (override?.userName ?? userName).trim();
    const wn    = (override?.warehouseName ?? warehouseName).trim();
    const qid   = (override && "queryId" in override ? (override.queryId ?? "") : queryIdFilter).trim();
    const range = override && "timeRange" in override ? override.timeRange : timeRange;
    setLoading(true);
    setError(null);
    setRows(null);
    setExpandedRowKeys([]);
    try {
      const start = range ? range[0].toISOString() : "";
      const end   = range ? range[1].toISOString() : "";
      // Read the extra filters from current state — they aren't part of the
      // drill-down overrides, so like resultLimit/includeClientGen they're taken
      // straight from the latest render (runQueryRef keeps the auto-run fresh).
      const filters: queryhistory.QueryHistoryFilters = {
        statuses,
        queryTypes,
        minDurationMs: minDurationSec && minDurationSec > 0 ? Math.round(minDurationSec * 1000) : 0,
        database: databaseFilter.trim(),
        schema: schemaFilter.trim(),
        queryId: qid,
      };
      const data = await GetQueryHistory(
        ft,
        sid,
        un,
        wn,
        start,
        end,
        resultLimit,
        includeClientGen,
        filters,
      );
      const list = data ?? [];
      setRows(list);
      if (qid && list.length === 1 && list[0].queryId) {
        setExpandedRowKeys([list[0].queryId]);
      }
    } catch (e) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  };

  // Switch to the "session" scope for a specific session id and re-run. Used by
  // the per-row "Filter by this session" action so users can drill down from a
  // query they recognise to everything that ran in the same session. The time
  // range is cleared so sessions that started before today are not filtered out.
  const filterBySession = (sid: string) => {
    // Symmetric with the manual input's Run guard — never enter a stuck state
    // (scope=session, Run disabled) from a malformed id.
    if (!isValidSessionId(sid)) return;
    // Single source of truth for the drill-down filters: the same object drives
    // both the state updates (for the UI) and the override (for the immediate
    // run, since setState hasn't flushed yet in this handler). When adding a new
    // runQuery param, thread it through `params` here only.
    const params = { filterType: "session" as FilterType, sessionId: sid, timeRange: null };
    // Save the exact range so leaving session scope restores it verbatim. Only on
    // the *first* entry into session scope — a session→session drill-down
    // (range already null) must not overwrite the saved value.
    if (filterType !== "session") {
      savedRange.current = { saved: true, range: timeRange };
    }
    setFilterType(params.filterType);
    setSessionId(params.sessionId);
    setTimeRange(params.timeRange);
    setQuerySearch("");
    runQuery(params);
  };

  // Manual "Run" from the form: clear the stale query-text filter so new results
  // aren't silently pre-filtered by an old search term (filterBySession already
  // clears it for the drill-down path).
  const handleRun = () => {
    setQuerySearch("");
    runQuery();
  };

  // "session" scope needs an explicit int64 id. An empty id would silently fall
  // back to QUERY_HISTORY_BY_SESSION() of the pooled metadata connection (never
  // ran the user's editor SQL); a non-numeric / overflowing id is rejected by
  // the backend. Disable Run rather than issue a request that can't succeed.
  const sessionScopeInvalid = filterType === "session" && !isValidSessionId(sessionId);
  // Distinct from the above: flag the field red once the user has typed anything
  // invalid (checked on the raw value so whitespace-only input — which disables
  // Run — still shows a cue), but not the instant they switch to session scope.
  const sessionIdHasError = sessionId !== "" && sessionScopeInvalid;
  // "user"/"warehouse" scope each need an explicit name — an empty filter widens
  // the query (user) or resolves to the pooled metadata connection (warehouse);
  // the backend rejects both. Disable Run; use "all" scope to query across users.
  const userScopeInvalid = filterType === "user" && userName.trim() === "";
  const warehouseScopeInvalid = filterType === "warehouse" && warehouseName.trim() === "";
  const runDisabled = sessionScopeInvalid || userScopeInvalid || warehouseScopeInvalid;

  // Refs the async auto-run reads, kept in sync each render so it never acts on a
  // stale closure (latest runQuery captures the current limit/range/flags; latest
  // typed userName wins over the resolved identity).
  const runQueryRef = useRef(runQuery);
  runQueryRef.current = runQuery;
  const userNameRef = useRef(userName);
  userNameRef.current = userName;

  // Reset the auto-run latch and the (now-stale) user filter on disconnect, so a
  // reconnect — possibly as a different account — re-resolves and re-runs instead
  // of showing the previous user's history. Declared before the auto-run effect
  // so the reset wins when isConnected flips.
  const didAutoRun = useRef(false);
  useEffect(() => {
    if (!isConnected) {
      didAutoRun.current = false;
      userEdited.current = false;
      setUserName("");
    }
  }, [isConnected]);

  // Auto-run once connected. When opened from a `thaw://query-history/<id>`
  // deep link (`initialQid`), run the read-only lookup across all scopes with
  // no time restriction. Otherwise resolve CURRENT_USER() for user scope.
  useEffect(() => {
    if (didAutoRun.current) return;
    if (!isConnected) return;
    if (initialQid) {
      didAutoRun.current = true;
      void runQueryRef.current({ filterType: "all", timeRange: null, queryId: initialQid });
      return;
    }
    if (filterType !== "user") return; // user is driving another scope — stay eligible
    didAutoRun.current = true;         // only consume the latch when we actually auto-run
    let cancelled = false;
    let handedOff = false;
    setLoading(true); // show a spinner and block a manual Run from racing the auto-run
    GetCurrentUser()
      .then((u) => (u && u.trim()) || connFormUser)
      .catch(() => connFormUser)
      .then((resolved) => {
        if (cancelled) return;
        // Respect a name the user explicitly typed first; otherwise use the
        // resolved identity, so the query and the visible input never diverge.
        const typed = userEdited.current ? userNameRef.current.trim() : "";
        const user = typed || resolved.trim();
        if (user !== userNameRef.current) setUserName(user);
        if (!user) {
          // SSO with no connect-form user and CURRENT_USER() failed: don't fire a
          // doomed request. The empty/red field + disabled Run cue the user to
          // type a name and Run manually.
          setLoading(false);
          return;
        }
        handedOff = true;
        runQueryRef.current({ userName: user }); // owns the loading lifecycle from here
      });
    // If the resolve is cancelled before handing off to runQuery (e.g. the user
    // switched scope mid-round-trip), un-burn the latch and clear the spinner so
    // returning to "user" scope can auto-run again — and runQuery, which would
    // otherwise clear loading, never got to run.
    return () => {
      cancelled = true;
      if (!handedOff) {
        didAutoRun.current = false;
        setLoading(false);
      }
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isConnected, filterType]);

  const loadInEditor = (sql: string) => {
    useQueryStore.getState().loadInNewTab(sql);
    onClose();
  };

  const statusColor = (status: string) => {
    if (status === "SUCCESS") return "green";
    if (status === "FAIL" || status === "FAILED") return "red";
    return "blue";
  };

  const formatDuration = (ms: number) => {
    if (ms < 1000) return `${ms}ms`;
    return `${(ms / 1000).toFixed(1)}s`;
  };

  // Highlight all occurrences of `term` in `text` with a <mark> span.
  const highlight = (text: string, term: string) => {
    if (!term) return <>{text}</>;
    const parts = text.split(new RegExp(`(${term.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")})`, "gi"));
    return (
      <>
        {parts.map((part, i) =>
          part.toLowerCase() === term.toLowerCase()
            ? <mark key={i} style={{ background: "var(--accent)", color: "var(--bg)", padding: 0, borderRadius: 2 }}>{part}</mark>
            : part
        )}
      </>
    );
  };

  const visibleRows = rows
    ? (querySearch.trim()
        ? rows.filter((r) => r.queryText.toLowerCase().includes(querySearch.toLowerCase()))
        : rows)
    : null;

  // Option lists for the status / query-type multi-selects: the curated set
  // merged with any distinct values in the current result set, so a fetched value
  // we didn't hard-code still becomes selectable.
  const optionList = (known: string[], get: (r: queryhistory.QueryHistoryRow) => string) => {
    const seen = new Set(known);
    for (const r of rows ?? []) {
      const v = get(r);
      if (v) seen.add(v);
    }
    return Array.from(seen).map((v) => ({ value: v, label: v }));
  };
  const statusOptions = optionList(KNOWN_STATUSES, (r) => r.status);
  const queryTypeOptions = optionList(KNOWN_QUERY_TYPES, (r) => r.queryType);

  // Whether any server-side WHERE filter is active — used to disambiguate an empty
  // result ("no rows matched the filters") from "no history at all".
  const hasServerFilters =
    statuses.length > 0 ||
    queryTypes.length > 0 ||
    (minDurationSec != null && minDurationSec > 0) ||
    databaseFilter.trim() !== "" ||
    schemaFilter.trim() !== "" ||
    queryIdFilter.trim() !== "";

  const columns: ColumnsType<queryhistory.QueryHistoryRow> = [
    {
      key: "status",
      title: "Status",
      dataIndex: "status",
      width: 90,
      render: (v: string) => <Tag color={statusColor(v)}>{v || "—"}</Tag>,
    },
    {
      key: "queryType",
      title: "Type",
      dataIndex: "queryType",
      width: 110,
    },
    {
      key: "queryText",
      title: "Query",
      dataIndex: "queryText",
      ellipsis: true,
      render: (v: string) => {
        const preview = v ? (v.length > 80 ? v.slice(0, 80) + "…" : v) : "—";
        return <span style={{ fontFamily: "monospace", fontSize: 11 }}>{highlight(preview, querySearch)}</span>;
      },
    },
    {
      key: "startTime",
      title: "Start",
      dataIndex: "startTime",
      width: 140,
      render: (v: string) => v ? dayjs(v).format("HH:mm:ss DD MMM") : "—",
    },
    {
      key: "endTime",
      title: "End",
      dataIndex: "endTime",
      width: 140,
      render: (v: string) => v ? dayjs(v).format("HH:mm:ss DD MMM") : "—",
    },
    {
      key: "elapsedMs",
      title: "Duration",
      dataIndex: "elapsedMs",
      width: 80,
      render: (v: number) => formatDuration(v),
    },
  ];

  return (
    <>
    <Modal
      open
      title="Query Activity"
      onCancel={onClose}
      width="min(1300px, 92vw)"
      footer={null}
    >
      {/* Filter form */}
      <div style={{ display: "flex", flexWrap: "wrap", gap: 8, alignItems: "flex-end", marginBottom: 12 }}>
        <div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>Scope</div>
          <Select
            size="small"
            value={filterType}
            disabled={loading}
            onChange={(v) => {
              // Leaving session scope: clear the now-stale id so switching back
              // doesn't silently re-query it.
              if (filterType === "session" && v !== "session") {
                setSessionId("");
              }
              if (v === "session") {
                // Entering session scope (always from a non-session scope here):
                // save the exact range and clear it, so a pasted id for an older
                // session isn't silently bounded by today's window — and so the
                // inverse switch can restore precisely what was there.
                savedRange.current = { saved: true, range: timeRange };
                setTimeRange(null);
              } else if (v === "user") {
                // Returning to user scope from session: restore the saved range
                // verbatim, unless the user set a new one while in session scope
                // (then `timeRange` is no longer the null we set on entry).
                if (savedRange.current.saved && timeRange === null) {
                  setTimeRange(savedRange.current.range);
                }
                savedRange.current = { saved: false };
              } else {
                // warehouse / all: don't silently inherit the user-scope "today"
                // default — clear the range so these scopes show full history
                // unless the user sets one explicitly. Leave `savedRange` intact:
                // it's only consumed by the user-scope restore, so a
                // session→warehouse→user round-trip still restores the range.
                setTimeRange(null);
              }
              setFilterType(v);
            }}
            style={{ width: 160 }}
            options={[
              { value: "session",   label: "By Session" },
              { value: "user",      label: "By User" },
              { value: "warehouse", label: "By Warehouse" },
              { value: "all",       label: "All" },
            ]}
          />
        </div>

        {filterType === "user" && (
          <div>
            <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>User name</div>
            <AutoComplete
              size="small"
              value={userName}
              status={userScopeInvalid ? "error" : undefined}
              onChange={(v) => { userEdited.current = true; setUserName(v); }}
              options={userList.map((u) => ({ value: u }))}
              filterOption={(input, option) =>
                (option?.value ?? "").toLowerCase().includes(input.toLowerCase())
              }
              onDropdownVisibleChange={(open) => {
                if (open && userList.length === 0) {
                  ListUsers().then((users) => setUserList((users ?? []).map((u) => u.name))).catch(() => {});
                }
              }}
              style={{ width: 180 }}
              placeholder="Select or type a user…"
            />
          </div>
        )}

        {filterType === "session" && (
          <div>
            <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>Session ID</div>
            <Input
              size="small"
              value={sessionId}
              status={sessionIdHasError ? "error" : undefined}
              onChange={(e) => setSessionId(e.target.value)}
              onPressEnter={() => { if (!runDisabled && !loading) handleRun(); }}
              style={{ width: 180 }}
              placeholder="Paste a numeric session ID…"
            />
          </div>
        )}

        {filterType === "warehouse" && (
          <div>
            <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>Warehouse name</div>
            <AutoComplete
              size="small"
              value={warehouseName}
              status={warehouseScopeInvalid ? "error" : undefined}
              onChange={setWarehouseName}
              options={warehouses.map((w) => ({ value: w }))}
              filterOption={(input, option) =>
                (option?.value ?? "").toLowerCase().includes(input.toLowerCase())
              }
              onDropdownVisibleChange={(open) => { if (open) loadWarehouses(); }}
              style={{ width: 180 }}
              placeholder="Select or type a warehouse…"
            />
          </div>
        )}

        <div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>Time range</div>
          <RangePicker
            size="small"
            showTime
            style={{ width: 320 }}
            value={timeRange}
            onChange={(v) => setTimeRange(v as [Dayjs, Dayjs] | null)}
          />
        </div>

        <div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>Limit</div>
          <InputNumber
            size="small"
            min={1}
            max={10000}
            value={resultLimit}
            onChange={(v) => setResultLimit(v ?? 100)}
            style={{ width: 80 }}
          />
        </div>

        <div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>Status</div>
          <Select
            mode="multiple"
            allowClear
            size="small"
            value={statuses}
            onChange={setStatuses}
            options={statusOptions}
            style={{ minWidth: 160 }}
            placeholder="Any status"
            maxTagCount="responsive"
          />
        </div>

        <div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>Query type</div>
          <Select
            mode="multiple"
            allowClear
            size="small"
            value={queryTypes}
            onChange={setQueryTypes}
            options={queryTypeOptions}
            style={{ minWidth: 160 }}
            placeholder="Any type"
            maxTagCount="responsive"
          />
        </div>

        <div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>Min duration (s)</div>
          <InputNumber
            size="small"
            min={0}
            step={0.1}
            value={minDurationSec}
            onChange={(v) => setMinDurationSec(v)}
            style={{ width: 100 }}
            placeholder="Any"
          />
        </div>

        <div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>Database</div>
          <Input
            size="small"
            value={databaseFilter}
            onChange={(e) => setDatabaseFilter(e.target.value)}
            onPressEnter={() => { if (!runDisabled && !loading) handleRun(); }}
            style={{ width: 140 }}
            placeholder="Any database"
          />
        </div>

        <div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>Schema</div>
          <Input
            size="small"
            value={schemaFilter}
            onChange={(e) => setSchemaFilter(e.target.value)}
            onPressEnter={() => { if (!runDisabled && !loading) handleRun(); }}
            style={{ width: 140 }}
            placeholder="Any schema"
          />
        </div>

        <div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 2 }}>Query ID</div>
          <Input
            size="small"
            allowClear
            value={queryIdFilter}
            onChange={(e) => setQueryIdFilter(e.target.value)}
            onPressEnter={() => { if (!runDisabled && !loading) handleRun(); }}
            style={{ width: 220 }}
            placeholder="Any query ID"
          />
        </div>

        <div style={{ paddingBottom: 2 }}>
          <Checkbox
            checked={includeClientGen}
            onChange={(e) => setIncludeClientGen(e.target.checked)}
          >
            <span style={{ fontSize: 12 }}>Include client-generated</span>
          </Checkbox>
        </div>

        <Button
          type="primary"
          size="small"
          onClick={handleRun}
          loading={loading}
          disabled={runDisabled}
        >
          Run
        </Button>
      </div>

      {loading && <div style={{ textAlign: "center", padding: 24 }}><Spin /></div>}
      <SnowflakeErrorAlert error={error} onRetry={() => void runQuery()} autoRetryOnWarehouseChange style={{ marginBottom: 8 }} />

      {rows && (
        <>
          {rows.length === 0 && queryIdFilter.trim() !== "" && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 8 }}
              message={`Query ID "${queryIdFilter.trim()}" was not found in recent query history`}
              description="Snowflake INFORMATION_SCHEMA.QUERY_HISTORY retains up to the last 7 days (max 10,000 queries) visible to your current role."
              action={
                queryProfileFlag && /^[0-9a-fA-F-]+$/.test(queryIdFilter.trim()) ? (
                  <Button
                    size="small"
                    icon={<BarChartOutlined />}
                    onClick={() => setProfileQueryId(queryIdFilter.trim())}
                  >
                    View Query Profile
                  </Button>
                ) : undefined
              }
            />
          )}
          <Input
            size="small"
            placeholder="Filter by query text…"
            prefix={<SearchOutlined style={{ color: "var(--text-muted)", fontSize: 11 }} />}
            allowClear
            value={querySearch}
            onChange={(e) => setQuerySearch(e.target.value)}
            style={{ marginBottom: 8 }}
          />
          <Table<queryhistory.QueryHistoryRow>
            dataSource={visibleRows ?? []}
            columns={columns}
            rowKey="queryId"
            size="small"
            scroll={{ y: 420 }}
            pagination={{ pageSize: 50, showSizeChanger: false }}
            expandable={{
              expandedRowKeys,
              onExpandedRowsChange: (keys) => setExpandedRowKeys(keys.map(String)),
              expandedRowRender: (row) => {
                const details: { label: string; value: string | number | null; mono?: boolean }[] = [
                  { label: "User",          value: row.userName      || null },
                  { label: "Warehouse",     value: row.warehouseName || null },
                  { label: "Database",      value: row.databaseName  || null },
                  { label: "Schema",        value: row.schemaName    || null },
                  { label: "Rows produced", value: row.rowsProduced  ?? null },
                  { label: "Bytes scanned", value: row.bytesScanned  ?? null },
                  { label: "Session ID",    value: row.sessionId     || null, mono: true },
                  { label: "Query ID",      value: row.queryId       || null, mono: true },
                ];
                return (
                  <div style={{ padding: "8px 0 4px" }}>
                    <pre style={{ whiteSpace: "pre-wrap", fontSize: 12, margin: "0 0 10px", fontFamily: "monospace" }}>
                      {highlight(row.queryText, querySearch)}
                    </pre>
                    <div style={{ display: "grid", gridTemplateColumns: "max-content 1fr", rowGap: 3, columnGap: 12, fontSize: 12, marginBottom: 8 }}>
                      {details.filter(({ value }) => value !== null).map(({ label, value, mono }) => (
                        <Fragment key={label}>
                          <span style={{ color: "var(--text-muted)", whiteSpace: "nowrap" }}>{label}</span>
                          <span style={{ fontFamily: mono ? "monospace" : undefined, wordBreak: "break-all" }}>{String(value)}</span>
                        </Fragment>
                      ))}
                    </div>
                    <Space>
                      <Button size="small" onClick={() => loadInEditor(row.queryText)}>
                        Load in Editor
                      </Button>
                      <Button
                        size="small"
                        onClick={() => {
                          ClipboardSetText(row.queryText);
                          if (copyTimer.current) clearTimeout(copyTimer.current);
                          setCopiedId(row.queryId);
                          copyTimer.current = setTimeout(() => setCopiedId(null), 1500);
                        }}
                      >
                        {copiedId === row.queryId ? "Copied!" : "Copy"}
                      </Button>
                      {row.queryId && (
                        <Button
                          size="small"
                          icon={<LinkOutlined />}
                          onClick={() => {
                            const link = buildQueryHistoryDeepLink({
                              queryId: row.queryId,
                              account: currentAccount,
                            });
                            if (!link) return;
                            ClipboardSetText(link);
                            if (copyLinkTimer.current) clearTimeout(copyLinkTimer.current);
                            setCopiedLinkId(row.queryId);
                            copyLinkTimer.current = setTimeout(() => setCopiedLinkId(null), 1500);
                          }}
                        >
                          {copiedLinkId === row.queryId ? "Link Copied!" : "Copy Link"}
                        </Button>
                      )}
                      {row.queryId && (
                        <Button
                          size="small"
                          icon={<BarChartOutlined />}
                          onClick={() => { setProfileQueryId(row.queryId); }}
                        >
                          Profile
                        </Button>
                      )}
                      {row.sessionId && (
                        <Button
                          size="small"
                          disabled={loading}
                          onClick={() => filterBySession(row.sessionId)}
                        >
                          Filter by this session
                        </Button>
                      )}
                      {row.errorMessage && (
                        <Text type="danger" style={{ fontSize: 11 }}>{row.errorMessage}</Text>
                      )}
                    </Space>
                  </div>
                );
              },
            }}
          />
          <Text style={{ fontSize: 11, color: "var(--text-muted)" }}>
            {visibleRows?.length ?? 0}{querySearch.trim() && visibleRows?.length !== rows.length ? ` of ${rows.length}` : ""} row{(visibleRows?.length ?? 0) !== 1 ? "s" : ""}
            {hasServerFilters && (
              <span style={{ marginLeft: 8, color: "var(--accent)" }}>
                · filtered{(visibleRows?.length ?? 0) === 0 ? " — no queries match the active filters" : ""}
              </span>
            )}
          </Text>
        </>
      )}
    </Modal>

    {profileQueryId && (
      <QueryProfileModal
        queryId={profileQueryId}
        onClose={() => setProfileQueryId(null)}
      />
    )}
    </>
  );
}
