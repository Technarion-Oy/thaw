// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: ER Designer

import { useState, useEffect, useMemo, useCallback, useRef, lazy, Suspense } from "react";
import { Button, Checkbox, Tooltip, message } from "antd";
import { CopyOutlined, EditOutlined, ExportOutlined } from "@ant-design/icons";
import { ListSchemas } from "../../../bindings/thaw/internal/app/objectsservice";
import { FindJoinPaths, BuildJoinState } from "../../../bindings/thaw/internal/app/erdesignerservice";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import type * as erdesigner from "../../../bindings/thaw/internal/erdesigner/models";
import { tableKey, type JoinQueryState, type JoinPath, type DesignerTable } from "./erTypes";
import { buildMermaid } from "./buildMermaid";
import ERDesigner from "./ERDesigner";
// Lazy — pulls in @xyflow/@dagrejs (the canvas renderer) only when shown.
const ERCanvas = lazy(() => import("./ERCanvas"));
import { initFromERData } from "./erCanvasLayout";
import JoinQueryPanel, { JoinPathDisambiguation } from "./JoinQueryPanel";

// ── Typed Wails IPC wrappers ──────────────────────────────────────────────────
type TableRef = { schema: string; name: string };

async function findJoinPaths(
  tables: TableRef[], fks: snowflake.ERForeignKey[],
): Promise<JoinPath[]> {
  return FindJoinPaths(
    tables as unknown as erdesigner.TableRef[], fks,
  ) as Promise<JoinPath[]>;
}

async function buildJoinState(
  path: JoinPath, selected: TableRef[], database: string,
): Promise<JoinQueryState> {
  return BuildJoinState(
    path as unknown as erdesigner.JoinPath,
    selected as unknown as erdesigner.TableRef[],
    database,
  ) as Promise<JoinQueryState>;
}

export interface ERDiagramContentProps {
  database: string;
  data: snowflake.ERDiagramData;
  initialVisibleSchemas?: string[];
  detached?: boolean;
  onOpenInEditor: (sql: string) => void;
  onDesignerSuccess?: () => void;
  onDetach?: (visibleSchemas: string[]) => void;
  onVisibleSchemasChange?: (visibleSchemas: string[]) => void;
}

export default function ERDiagramContent({
  database,
  data,
  initialVisibleSchemas,
  detached = false,
  onOpenInEditor,
  onDesignerSuccess,
  onDetach,
  onVisibleSchemasChange,
}: ERDiagramContentProps) {
  const dataSchemas = useMemo(
    () => [...new Set((data.tables ?? []).map((t) => t.schema))],
    [data],
  );

  const [dbSchemas, setDbSchemas] = useState<string[]>([]);
  useEffect(() => {
    ListSchemas(database).then((s) => setDbSchemas(s ?? [])).catch(() => {});
  }, [database]);

  // Merge schemas from ER data with all database schemas, excluding INFORMATION_SCHEMA
  const allSchemas = useMemo(
    () => [...new Set([...dataSchemas, ...dbSchemas])]
      .filter((s) => s.toUpperCase() !== "INFORMATION_SCHEMA")
      .sort(),
    [dataSchemas, dbSchemas],
  );

  const [visibleSchemas, setVisibleSchemas] = useState<Set<string>>(
    () => new Set(initialVisibleSchemas && initialVisibleSchemas.length > 0 ? initialVisibleSchemas : dataSchemas),
  );
  const [designerOpen, setDesignerOpen] = useState(false);
  const [selectedTableIds, setSelectedTableIds] = useState<string[]>([]);

  // Join builder state
  const [joinPanelOpen, setJoinPanelOpen] = useState(false);
  const [joinLoading, setJoinLoading] = useState(false);
  const [joinState, setJoinState] = useState<JoinQueryState | null>(null);
  const [joinPaths, setJoinPaths] = useState<JoinPath[] | null>(null);
  const resolvedTablesRef = useRef<{ schema: string; name: string }[]>([]);

  const designerTables = useMemo(() => initFromERData(data), [data]);

  const tableColumnsMap = useMemo(() => {
    const m = new Map<string, string[]>();
    for (const t of data.tables ?? []) {
      m.set(tableKey(t.schema, t.name), (t.columns ?? []).map((c) => c.name));
    }
    return m;
  }, [data]);

  const tableIdToSchemaName = useMemo(() => {
    const m = new Map<string, { schema: string; name: string }>();
    for (const t of designerTables) {
      m.set(t.id, { schema: t.schema, name: t.name });
    }
    return m;
  }, [designerTables]);

  const designerTablesByKey = useMemo(() => {
    const m = new Map<string, DesignerTable>();
    for (const t of designerTables) {
      m.set(tableKey(t.schema, t.name), t);
    }
    return m;
  }, [designerTables]);

  const toggleSchema = (schema: string) => {
    setVisibleSchemas((prev) => {
      const next = new Set(prev);
      if (next.has(schema)) {
        next.delete(schema);
      } else {
        next.add(schema);
      }
      onVisibleSchemasChange?.(Array.from(next));
      return next;
    });
  };

  const copyMermaid = () => {
    ClipboardSetText(buildMermaid(designerTables, visibleSchemas));
  };

  const handleBuildQuery = useCallback(
    async (tableIds: string[]) => {
      const selected = tableIds
        .map((id) => tableIdToSchemaName.get(id))
        .filter((t): t is { schema: string; name: string } => !!t);

      if (selected.length < 2) return;

      setJoinLoading(true);
      try {
        const paths = await findJoinPaths(selected, data.fks ?? []);
        if (paths.length === 0) {
          void message.warning("Selected tables are not connected by foreign keys");
          return;
        }

        resolvedTablesRef.current = selected;

        if (paths.length === 1) {
          const state = await buildJoinState(paths[0], selected, database);
          setJoinState(state);
          setJoinPaths(null);
          setJoinPanelOpen(true);
        } else {
          setJoinPaths(paths);
          setJoinState(null);
          setJoinPanelOpen(true);
        }
      } catch {
        void message.error("Failed to compute join paths");
      } finally {
        setJoinLoading(false);
      }
    },
    [data.fks, tableIdToSchemaName, database],
  );

  const handleDisambiguationSelect = useCallback(
    async (index: number) => {
      if (!joinPaths) return;
      setJoinLoading(true);
      try {
        const state = await buildJoinState(
          joinPaths[index], resolvedTablesRef.current, database,
        );
        setJoinState(state);
        setJoinPaths(null);
      } catch {
        void message.error("Failed to build join state");
      } finally {
        setJoinLoading(false);
      }
    },
    [joinPaths, database],
  );

  const handleCloseJoinPanel = useCallback(() => {
    setJoinPanelOpen(false);
    setJoinState(null);
    setJoinPaths(null);
  }, []);

  const highlightedEdgeIds = useMemo(() => {
    if (!joinPanelOpen || !joinState) return undefined;

    const usedFKPairs = new Set<string>();
    for (const j of joinState.joins) {
      for (const pair of (j.fkPairs ?? [])) {
        const a = `${pair.from.schema}.${pair.from.table}.${pair.from.col}`;
        const b = `${pair.to.schema}.${pair.to.table}.${pair.to.col}`;
        const [lo, hi] = [a, b].sort();
        usedFKPairs.add(`${lo}=${hi}`);
      }
    }

    const ids = new Set<string>();
    for (const t of designerTables) {
      for (const c of t.columns) {
        if (!c.fkRef) continue;
        const parts = c.fkRef.split(".");
        if (parts.length !== 3) continue;
        const [refSchema, refTable, refCol] = parts;
        const targetTable = designerTablesByKey.get(`${refSchema}.${refTable}`);
        if (!targetTable) continue;
        const targetCol = targetTable.columns.find((tc) => tc.name === refCol);
        if (!targetCol) continue;

        const fromRef = `${t.schema}.${t.name}.${c.name}`;
        const toRef = `${refSchema}.${refTable}.${refCol}`;
        const [lo, hi] = [fromRef, toRef].sort();
        if (usedFKPairs.has(`${lo}=${hi}`)) {
          ids.add(`fk-${t.id}-${c.id}-${targetTable.id}-${targetCol.id}`);
        }
      }
    }
    return ids.size > 0 ? ids : undefined;
  }, [joinPanelOpen, joinState, designerTables, designerTablesByKey]);

  const highlightedNodeIds = useMemo(() => {
    if (!joinPanelOpen || !joinState) return undefined;
    const ids = new Set<string>();
    for (const j of joinState.joins) {
      if (!j.isIntermediate) continue;
      const t = designerTablesByKey.get(tableKey(j.table.schema, j.table.name));
      if (t) ids.add(t.id);
    }
    return ids.size > 0 ? ids : undefined;
  }, [joinPanelOpen, joinState, designerTablesByKey]);

  return (
    <div style={detached ? { display: "flex", flexDirection: "column", flex: 1, minHeight: 0 } : undefined}>
      {/* Toolbar */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 8,
          padding: "8px 16px",
          borderBottom: "1px solid var(--border)",
          flexWrap: "wrap",
          flexShrink: 0,
        }}
      >
        <div style={{ display: "flex", gap: 12, flexWrap: "wrap", flex: 1, alignItems: "center" }}>
          {allSchemas.map((schema) => (
            <Checkbox
              key={schema}
              checked={visibleSchemas.has(schema)}
              onChange={() => toggleSchema(schema)}
            >
              <span style={{ fontSize: 12 }}>{schema}</span>
            </Checkbox>
          ))}
        </div>

        <div style={{ display: "flex", gap: 4, alignItems: "center" }}>
          {!detached && onDetach && (
            <Tooltip title="Open ER Diagram in new window">
              <Button size="small" icon={<ExportOutlined />} onClick={() => onDetach(Array.from(visibleSchemas))}>
                Detach
              </Button>
            </Tooltip>
          )}
          <Button size="small" icon={<CopyOutlined />} onClick={copyMermaid}>
            Copy Mermaid
          </Button>
          <Button size="small" icon={<EditOutlined />} onClick={() => setDesignerOpen(true)}>
            Design Tables…
          </Button>
        </div>
      </div>

      {/* Canvas area */}
      <div
        style={
          detached
            ? { flex: 1, minHeight: 0 }
            : { height: joinPanelOpen ? "45vh" : "70vh", transition: "height 0.2s ease" }
        }
      >
        <Suspense fallback={<div style={{ height: "100%" }} />}>
          <ERCanvas
            key={database}
            tables={designerTables}
            mode="readonly"
            database={database}
            visibleSchemas={visibleSchemas}
            selectedTableIds={selectedTableIds}
            onSelectionChange={setSelectedTableIds}
            onBuildQuery={handleBuildQuery}
            highlightedEdgeIds={highlightedEdgeIds}
            highlightedNodeIds={highlightedNodeIds}
          />
        </Suspense>
      </div>

      {joinLoading && !joinPanelOpen && (
        <div style={{ padding: "12px 16px", borderTop: "1px solid var(--border)", fontSize: 12, color: "var(--text-muted)", flexShrink: 0 }}>
          Computing join paths…
        </div>
      )}
      {joinPanelOpen && joinPaths && !joinState && (
        <JoinPathDisambiguation
          paths={joinPaths}
          onSelect={handleDisambiguationSelect}
          onCancel={handleCloseJoinPanel}
        />
      )}
      {joinPanelOpen && joinState && (
        <div style={detached ? { height: 240, flexShrink: 0 } : { height: "25vh" }}>
          <JoinQueryPanel
            state={joinState}
            tableColumns={tableColumnsMap}
            onChange={setJoinState}
            onOpenInEditor={onOpenInEditor}
            onClose={handleCloseJoinPanel}
          />
        </div>
      )}

      {designerOpen && (
        <ERDesigner
          database={database}
          initialData={data}
          onClose={() => setDesignerOpen(false)}
          onSuccess={() => {
            setDesignerOpen(false);
            onDesignerSuccess?.();
          }}
        />
      )}
    </div>
  );
}
