// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useLayoutEffect, useMemo, useRef, lazy, Suspense } from "react";
import { App as AntApp, Tree, Typography, Spin, Empty, Divider, Modal, Button, Input, Tooltip, Slider, Tag, Space, message, Select, type InputRef } from "antd";
import {
  DatabaseOutlined,
  TableOutlined,
  EyeOutlined,
  FunctionOutlined,
  CodeOutlined,
  NumberOutlined,
  InboxOutlined,
  ApiOutlined,
  FundOutlined,
  ClockCircleOutlined,
  FileTextOutlined,
  FileOutlined,
  FolderOutlined,
  ReloadOutlined,
  PlayCircleOutlined,
  PauseCircleOutlined,
  BarChartOutlined,
  CloudUploadOutlined,
  DeleteOutlined,
  RollbackOutlined,
  EditOutlined,
  HistoryOutlined,
  ApartmentOutlined,
  DownloadOutlined,
  UploadOutlined,
  SearchOutlined,
  SwapOutlined,
  SettingOutlined,
  ClusterOutlined,
  CaretRightFilled,
  CaretDownFilled,
  CopyOutlined,
  DiffOutlined,
  SaveOutlined,
  PlusOutlined,
  PlusSquareOutlined,
  MinusSquareOutlined,
  RightOutlined,
  ShareAltOutlined,
  ExperimentOutlined,
  RobotOutlined,
  LineChartOutlined,
  DotChartOutlined,
  FileSearchOutlined,
  BuildOutlined,
  DashboardOutlined,
  SyncOutlined,
  RetweetOutlined,
  CloudServerOutlined,
  BlockOutlined,
  AlertOutlined,
  TagsOutlined,
  EyeInvisibleOutlined,
  SafetyOutlined,
  SafetyCertificateOutlined,
  FieldTimeOutlined,
  GroupOutlined,
  ColumnWidthOutlined,
  LoginOutlined,
  CodeSandboxOutlined,
  GlobalOutlined,
  ContainerOutlined,
  DeploymentUnitOutlined,
  NodeIndexOutlined,
  ContactsOutlined,
  AppstoreOutlined,
  GoldOutlined,
  MergeCellsOutlined,
  AuditOutlined,
  ThunderboltOutlined,
  KeyOutlined,
  DisconnectOutlined,
  SecurityScanOutlined,
  HddOutlined,
  BranchesOutlined,
  CloseOutlined,
  PartitionOutlined,
  CameraOutlined,
  UndoOutlined,
  LinkOutlined,
} from "@ant-design/icons";
import {
  objectIcon,
  databaseIcon,
  schemaIcon,
  typeGroupIcon,
  columnIcon,
} from "../sidebar/objectIcons";
import { ClipboardSetText, EventsOn } from "../../utils/wailsRuntime";
import type { DataNode } from "antd/es/tree";
import type { Key } from "react";
import { buildSearchPredicate, filterTreeLimited } from "./objectSearch";
import { ListDatabases, ListUserDatabases, ListSchemas, ListObjects, ListBasicObjects, SearchAccountObjects, ClearObjectCache, ClearObjectCacheForDatabase, GetObjectDDL, GetObjectProperties, ListDroppedTables, ListDroppedSchemas, ListDroppedDatabases, GetTableRetentionDays, GetDatabaseRetentionDays, GetSchemaRetentionDays, DropTaskTree, GetTableColumnsWithTypes, GetTableForeignKeys, ListGitRepoEntries, ListGitBranches, ListGitTags, SetGitCommitFilter, GetGitCommitFilter, GetGitFileContent, ExecuteGitFile, DropDatabase, DropSchema, AlterPipe, AlterTable, AlterDynamicTable, AlterExternalTable, AlterIcebergTable, AlterMaterializedView, AlterAlert, ExecuteAlert, AlterModelMonitor, ExecDDL, ListStageEntries, ExecuteStageFile, ListDbtProjectVersions, ListDbtProjectEntries, DownloadFileFromStage, RemoveStageFiles } from "../../../bindings/thaw/internal/app/objectsservice";
import { AlterService } from "../../../bindings/thaw/internal/app/containerservice";
import { GetQuotedIdentifiersIgnoreCase } from "../../../bindings/thaw/internal/app/connectionservice";
import { FetchNotebookContent, MakeNotebookLive } from "../../../bindings/thaw/internal/app/snowparkservice";
import { GetERDiagramData } from "../../../bindings/thaw/internal/app/erdesignerservice";
import { PickDirectory } from "../../../bindings/thaw/internal/app/filesystemservice";
import ObjectNameCaseControl, { identToken, quoteIdent } from "../shared/ObjectNameCaseControl";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import { useQueryStore } from "../../store/queryStore";
import { useSessionStore } from "../../store/sessionStore";
import { insertAtCursor } from "../editor/editorRef";
import { useObjectStore } from "../../store/objectStore";
import { useConnectionStore } from "../../store/connectionStore";
import { useDiffStore } from "../../store/diffStore";
import { useInsertMappingStore } from "../../store/insertMappingStore";
import { useFeatureFlagsStore } from "../../store/featureFlagsStore";
import { useTagManagementStore } from "../../store/tagManagementStore";
import { useContainerServicesStore } from "../../store/containerServicesStore";
import { useDeepLinkStore } from "../../store/deepLinkStore";
import { requestWarehouseAndRetry } from "../../store/warehousePromptStore";
import { isNoActiveWarehouseError } from "../common/errors";
import { buildObjectDeepLink } from "../../utils/deepLink";
import AccountPanel from "../account/AccountPanel";
import CallProcedureModal from "../procedure/CallProcedureModal";
import ExecuteNotebookModal from "../notebook/ExecuteNotebookModal";
import SelectFunctionModal from "../function/SelectFunctionModal";
import CreateTaskModal from "../task/CreateTaskModal";
import CreateDatabaseModal from "../database/CreateDatabaseModal";
import CreateSchemaModal from "../schema/CreateSchemaModal";
import CreateTableModal from "../database/CreateTableModal";
import AddColumnModal from "../database/AddColumnModal";
import InsertRowModal from "../database/InsertRowModal";
import ColumnPropertiesModal from "../column/ColumnPropertiesModal";
import CreateFileFormatModal from "../database/CreateFileFormatModal";
import ObjectSummariesModal from "../database/ObjectSummariesModal";
import ExecuteTaskModal from "../task/ExecuteTaskModal";
// Lazy — pulls in @xyflow/@dagrejs (the graph renderer) only when opened.
const TaskGraphModal = lazy(() => import("../task/TaskGraphModal"));
import TaskHistoryModal from "../task/TaskHistoryModal";
import TaskPropertiesModal from "../task/TaskPropertiesModal";
import TaskStatusesModal from "../task/TaskStatusesModal";
import ERDiagramModal from "../er/ERDiagramModal";
import ERDesigner from "../er/ERDesigner";
import ExportTableModal from "../export/ExportTableModal";
import ImportTableModal from "../export/ImportTableModal";
import PropertiesModal from "../common/PropertiesModal";
import BackupSetsModal from "../backup/BackupSetsModal";
import DependenciesModal from "../lineage/DependenciesModal";
import InsertMappingModal from "../database/InsertMappingModal";
import CreateSecretModal from "../secret/CreateSecretModal";
import UploadToStageModal from "../stage/UploadToStageModal";
import ModifySecretModal from "../secret/ModifySecretModal";
import CreateGitRepositoryModal from "../gitrepoobj/CreateGitRepositoryModal";
import ModifyGitRepositoryModal from "../gitrepoobj/ModifyGitRepositoryModal";
import SetGitCommitFilterModal from "../gitrepoobj/SetGitCommitFilterModal";
import CreateDynamicTableModal from "../dynamictable/CreateDynamicTableModal";
import DynamicTablePropertiesModal from "../dynamictable/DynamicTablePropertiesModal";
import DynamicTableRefreshHistoryModal from "../dynamictable/DynamicTableRefreshHistoryModal";
import * as dtc from "../dynamictable/dynamicTableClauses";
import * as tblc from "../common/tableClauses";
import CreateExternalTableModal from "../externaltable/CreateExternalTableModal";
import ExternalTablePropertiesModal from "../externaltable/ExternalTablePropertiesModal";
import CreateIcebergTableModal from "../icebergtable/CreateIcebergTableModal";
import IcebergTablePropertiesModal from "../icebergtable/IcebergTablePropertiesModal";
import CreateHybridTableModal from "../hybridtable/CreateHybridTableModal";
import HybridTablePropertiesModal from "../hybridtable/HybridTablePropertiesModal";
import CreateEventTableModal from "../eventtable/CreateEventTableModal";
import EventTablePropertiesModal from "../eventtable/EventTablePropertiesModal";
import CreateExternalFunctionModal from "../externalfunction/CreateExternalFunctionModal";
import ExternalFunctionPropertiesModal from "../externalfunction/ExternalFunctionPropertiesModal";
import CreateDataMetricFunctionModal from "../datametricfunction/CreateDataMetricFunctionModal";
import DataMetricFunctionPropertiesModal from "../datametricfunction/DataMetricFunctionPropertiesModal";
import CreateMaterializedViewModal from "../materializedview/CreateMaterializedViewModal";
import MaterializedViewPropertiesModal from "../materializedview/MaterializedViewPropertiesModal";
import CreateViewModal from "../view/CreateViewModal";
import ViewPropertiesModal from "../view/ViewPropertiesModal";
import CreateSequenceModal from "../sequence/CreateSequenceModal";
import SequencePropertiesModal from "../sequence/SequencePropertiesModal";
import SchemaPropertiesModal from "../schema/SchemaPropertiesModal";
import DatabasePropertiesModal from "../database/DatabasePropertiesModal";
import CreateStreamModal from "../stream/CreateStreamModal";
import StreamPropertiesModal from "../stream/StreamPropertiesModal";
import CreateFunctionModal from "../function/CreateFunctionModal";
import FunctionPropertiesModal from "../function/FunctionPropertiesModal";
import CreateProcedureModal from "../procedure/CreateProcedureModal";
import ProcedurePropertiesModal from "../procedure/ProcedurePropertiesModal";
import CreateAlertModal from "../alert/CreateAlertModal";
import AlertPropertiesModal from "../alert/AlertPropertiesModal";
import CreateTagModal from "../tag/CreateTagModal";
import TagPropertiesModal from "../tag/TagPropertiesModal";
import TagReferencesModal from "../tag/TagReferencesModal";
import ObjectGrantsModal from "../account/ObjectGrantsModal";
import type * as grants from "../../../bindings/thaw/internal/grants/models";
import CreateMaskingPolicyModal from "../maskingpolicy/CreateMaskingPolicyModal";
import MaskingPolicyPropertiesModal from "../maskingpolicy/MaskingPolicyPropertiesModal";
import CreatePasswordPolicyModal from "../passwordpolicy/CreatePasswordPolicyModal";
import PasswordPolicyPropertiesModal from "../passwordpolicy/PasswordPolicyPropertiesModal";
import CreateSessionPolicyModal from "../sessionpolicy/CreateSessionPolicyModal";
import SessionPolicyPropertiesModal from "../sessionpolicy/SessionPolicyPropertiesModal";
import CreateAggregationPolicyModal from "../aggregationpolicy/CreateAggregationPolicyModal";
import AggregationPolicyPropertiesModal from "../aggregationpolicy/AggregationPolicyPropertiesModal";
import CreateProjectionPolicyModal from "../projectionpolicy/CreateProjectionPolicyModal";
import ProjectionPolicyPropertiesModal from "../projectionpolicy/ProjectionPolicyPropertiesModal";
import CreateAuthenticationPolicyModal from "../authenticationpolicy/CreateAuthenticationPolicyModal";
import AuthenticationPolicyPropertiesModal from "../authenticationpolicy/AuthenticationPolicyPropertiesModal";
import CreatePackagesPolicyModal from "../packagespolicy/CreatePackagesPolicyModal";
import PackagesPolicyPropertiesModal from "../packagespolicy/PackagesPolicyPropertiesModal";
import CreateRowAccessPolicyModal from "../rowaccesspolicy/CreateRowAccessPolicyModal";
import RowAccessPolicyPropertiesModal from "../rowaccesspolicy/RowAccessPolicyPropertiesModal";
import CreateJoinPolicyModal from "../joinpolicy/CreateJoinPolicyModal";
import JoinPolicyPropertiesModal from "../joinpolicy/JoinPolicyPropertiesModal";
import CreatePrivacyPolicyModal from "../privacypolicy/CreatePrivacyPolicyModal";
import PrivacyPolicyPropertiesModal from "../privacypolicy/PrivacyPolicyPropertiesModal";
import CreateStorageLifecyclePolicyModal from "../storagelifecyclepolicy/CreateStorageLifecyclePolicyModal";
import StorageLifecyclePolicyPropertiesModal from "../storagelifecyclepolicy/StorageLifecyclePolicyPropertiesModal";
import CreateNetworkRuleModal from "../networkrule/CreateNetworkRuleModal";
import NetworkRulePropertiesModal from "../networkrule/NetworkRulePropertiesModal";
import CreateImageRepositoryModal from "../imagerepository/CreateImageRepositoryModal";
import ImageRepositoryPropertiesModal from "../imagerepository/ImageRepositoryPropertiesModal";
import CreateSnapshotModal from "../snapshot/CreateSnapshotModal";
import RestoreSnapshotModal from "../snapshot/RestoreSnapshotModal";
import SnapshotPropertiesModal from "../snapshot/SnapshotPropertiesModal";
import CreateModelModal from "../model/CreateModelModal";
import ModelPropertiesModal from "../model/ModelPropertiesModal";
import CreateModelMonitorModal from "../modelmonitor/CreateModelMonitorModal";
import ModelMonitorPropertiesModal from "../modelmonitor/ModelMonitorPropertiesModal";
import CreateDatasetModal from "../dataset/CreateDatasetModal";
import DatasetPropertiesModal from "../dataset/DatasetPropertiesModal";
import CreateCortexSearchServiceModal from "../cortexsearchservice/CreateCortexSearchServiceModal";
import CortexSearchServicePropertiesModal from "../cortexsearchservice/CortexSearchServicePropertiesModal";
import CreateAgentModal from "../agent/CreateAgentModal";
import AgentPropertiesModal from "../agent/AgentPropertiesModal";
import CreateExternalAgentModal from "../externalagent/CreateExternalAgentModal";
import ExternalAgentPropertiesModal from "../externalagent/ExternalAgentPropertiesModal";
import CreateMCPServerModal from "../mcpserver/CreateMCPServerModal";
import MCPServerPropertiesModal from "../mcpserver/MCPServerPropertiesModal";
import CreateSemanticViewModal from "../semanticview/CreateSemanticViewModal";
import SemanticViewPropertiesModal from "../semanticview/SemanticViewPropertiesModal";
import CreateServiceModal from "../service/CreateServiceModal";
import ServicePropertiesModal from "../service/ServicePropertiesModal";
import CreateGatewayModal from "../gateway/CreateGatewayModal";
import GatewayPropertiesModal from "../gateway/GatewayPropertiesModal";
import CreateContactModal from "../contact/CreateContactModal";
import ContactPropertiesModal from "../contact/ContactPropertiesModal";
import CreateStreamlitModal from "../streamlit/CreateStreamlitModal";
import DeployStreamlitModal from "../streamlit/DeployStreamlitModal";
import NewStreamlitFromTemplateModal from "../streamlit/NewStreamlitFromTemplateModal";
import StreamlitPropertiesModal from "../streamlit/StreamlitPropertiesModal";
import CreateNotebookModal from "../notebook/CreateNotebookModal";
import CreatePipeModal from "../pipe/CreatePipeModal";
import PipePropertiesModal from "../pipe/PipePropertiesModal";
import RefreshPipeModal from "../pipe/RefreshPipeModal";
import PipeCopyHistoryModal from "../pipe/PipeCopyHistoryModal";
import PipeStatusModal from "../pipe/PipeStatusModal";
import CreateStageModal from "../database/CreateStageModal";
import StagePropertiesModal from "../database/StagePropertiesModal";
import StageBrowserModal from "../database/StageBrowserModal";
import CreateDbtProjectModal from "../dbtproject/CreateDbtProjectModal";
import ExecuteDbtProjectModal from "../dbtproject/ExecuteDbtProjectModal";
import ModifyDbtProjectModal from "../dbtproject/ModifyDbtProjectModal";
import AddDbtProjectVersionModal from "../dbtproject/AddDbtProjectVersionModal";
import { parsePredecessors, extractName } from "../../utils/taskHierarchy";
import { kindSupportsDdl } from "../../utils/objectDdl";
import { OBJECT_KIND_LABEL, OBJECT_KIND_ORDER } from "../../generated/objectKinds";

const { Text } = Typography;

// Kind → tree-group label, and the canonical kind order that drives the tree
// grouping, the search result grouping and the search type-filter options. Both
// are generated from the Go object-kind registry (internal/objectkind) — the
// same source the backend derives its SHOW commands, Properties queries and
// GET_DDL types from — so a kind can't be listed here without being wired
// end-to-end. Kinds outside the registry (an object kind a newer Snowflake
// edition returns before Thaw knows about it) fall back to the raw kind string
// and sort last.
const KIND_LABEL = OBJECT_KIND_LABEL;
const KIND_ORDER = OBJECT_KIND_ORDER;

const kindIcon = (kind: string) => objectIcon(kind);

interface ContextMenu {
  x: number;
  y: number;
  nodeKey: string;
  // dbtfile is intentionally absent — DBT files have no context menu actions
  nodeType: "db" | "schema" | "type" | "obj" | "col" | "gitcommits" | "gitdir" | "gitfile" | "stagedir" | "stagefile" | "dbtversion" | "dbtdir";
  objKind?: string;     // set for nodeType === "type" or "obj"
  objArgs?: string;     // parameter type list for PROCEDURE / FUNCTION
  isFinalizer?: boolean; // true when right-clicking a finalizer TASK node
  isRootTask?: boolean;  // true when right-clicking a root-level TASK node (no predecessors, not a finalizer)
  colMeta?: { dataType: string; nullable: boolean; isPrimaryKey: boolean; parentKind: string; comment: string }; // set for nodeType === "col"
}

// INFORMATION_SCHEMA is a Snowflake-owned, read-only system schema: it holds only
// views and table functions, supports no DDL / Time Travel / tagging. Given a
// "schema:DB:SCHEMA" node key, report whether it points at that schema so the
// sidebar can hide the infeasible actions (Create Object, Import Data, Backup
// Sets, …) and open Properties read-only. Mirrors the backend's ListUserSchemas
// exclusion (internal/app/objects.go).
function isInfoSchema(nodeKey: string): boolean {
  return nodeKey.split(":")[2] === "INFORMATION_SCHEMA";
}

// DROPPED_KIND_ORDER fixes the section order in the "Show Dropped Objects"
// modals so groups render in a stable, familiar sequence rather than result
// order. Kinds not listed here sort last (alphabetically among themselves).
const DROPPED_KIND_ORDER = ["TABLE", "ICEBERG TABLE", "SCHEMA", "DATABASE"];

// droppedKindHeading maps a DroppedTable.kind to a pluralised section heading.
function droppedKindHeading(kind: string): string {
  switch (kind) {
    case "TABLE": return "Tables";
    case "ICEBERG TABLE": return "Iceberg Tables";
    case "SCHEMA": return "Schemas";
    case "DATABASE": return "Databases";
    default: return kind;
  }
}

// DroppedObjectGroups renders a list of dropped objects sectioned by kind, each
// row showing the name, its dropped-on timestamp, and an Undrop button. It is
// shared by all three "Show Dropped Objects" modals (schema, database, account
// scope) so grouping and styling stay consistent. onUndrop receives the whole
// row so the caller can pick the correct UNDROP statement from its kind.
function DroppedObjectGroups({
  objects,
  onUndrop,
}: {
  objects: snowflake.DroppedTable[];
  onUndrop: (obj: snowflake.DroppedTable) => void;
}) {
  const byKind = new Map<string, snowflake.DroppedTable[]>();
  for (const o of objects) {
    const k = o.kind || "TABLE";
    const arr = byKind.get(k);
    if (arr) arr.push(o);
    else byKind.set(k, [o]);
  }
  const rank = (k: string) => {
    const i = DROPPED_KIND_ORDER.indexOf(k);
    return i === -1 ? DROPPED_KIND_ORDER.length : i;
  };
  const kinds = Array.from(byKind.keys()).sort(
    (a, b) => rank(a) - rank(b) || a.localeCompare(b),
  );
  return (
    <div>
      {kinds.map((kind) => (
        <div key={kind} style={{ marginBottom: 12 }}>
          <div
            style={{
              fontSize: 11,
              fontWeight: 600,
              textTransform: "uppercase",
              letterSpacing: 0.5,
              color: "var(--text-muted)",
              padding: "4px 4px 6px",
            }}
          >
            {droppedKindHeading(kind)}{" "}
            <span style={{ opacity: 0.6 }}>({byKind.get(kind)!.length})</span>
          </div>
          {byKind.get(kind)!.map((o) => (
            <div
              key={`${o.name}|${o.droppedOn}`}
              style={{
                display: "flex",
                alignItems: "center",
                justifyContent: "space-between",
                padding: "8px 4px",
                borderBottom: "1px solid var(--border)",
              }}
            >
              <div>
                <div style={{ fontFamily: "monospace", fontSize: 13, color: "var(--text)" }}>{o.name}</div>
                <div style={{ fontSize: 11, color: "var(--text-muted)", marginTop: 2 }}>Dropped: {o.droppedOn}</div>
              </div>
              <Button size="small" icon={<RollbackOutlined />} onClick={() => onUndrop(o)}>
                Undrop
              </Button>
            </div>
          ))}
        </div>
      ))}
    </div>
  );
}

interface UndropModal {
  db: string;
  schema: string;
  tables: snowflake.DroppedTable[] | null; // null = loading
  error: string | null;
}

interface UndropSchemasModal {
  db: string;
  schemas: snowflake.DroppedTable[] | null; // null = loading
  error: string | null;
}

interface UndropDatabasesModal {
  databases: snowflake.DroppedTable[] | null; // null = loading
  error: string | null;
}

interface RenameModal {
  db: string;
  schema: string;
  kind: string;
  oldName: string;
  newName: string;
  caseSensitive: boolean;
}

interface TimeTravelModal {
  db: string;
  schema: string;
  name: string;
  retentionDays: number | null; // null = still loading
  minTs: number;   // Unix seconds — oldest queryable point
  maxTs: number;   // Unix seconds — now
  selectedTs: number; // Unix seconds — slider position
}

interface ObjectDDL {
  title: string;
  src: string;
  loading: boolean;
  error: string | null;
}

// Strip all children from a node so Tree will re-call loadData on next expand.
function clearNodeChildren(nodes: DataNode[], targetKey: string): DataNode[] {
  return nodes.map((node) => {
    if (node.key === targetKey) {
      const { children: _removed, ...rest } = node as DataNode & { children?: DataNode[] };
      return rest;
    }
    if ((node as any).children) {
      return { ...node, children: clearNodeChildren((node as any).children, targetKey) };
    }
    return node;
  });
}

// Rebuild a database node's schema children from a fresh `ListSchemas` result
// without collapsing the tree. Schemas that are currently expanded keep their
// already-loaded children (so the open path and scroll position survive and the
// tree never flickers); every other schema — collapsed, newly created, or just
// restored via UNDROP — becomes a fresh childless node so its objects re-fetch
// on the next expand. New schemas appear and dropped ones disappear because the
// children are driven entirely by `schemaNames`. See issue #493.
function syncDatabaseSchemas(
  nodes: DataNode[],
  dbKey: string,
  db: string,
  schemaNames: string[],
  keepLoadedSchemaKeys: Set<string>,
): DataNode[] {
  return nodes.map((node) => {
    if (node.key === dbKey) {
      const existing = new Map(
        (((node as any).children ?? []) as DataNode[]).map((c) => [String(c.key), c]),
      );
      const children: DataNode[] = schemaNames.map((name) => {
        const schemaKey = `schema:${db}:${name}`;
        const prev = existing.get(schemaKey);
        // Preserve loaded children only for schemas we keep open and refresh;
        // anything else is reset to a childless node so it reloads on expand.
        if (prev && keepLoadedSchemaKeys.has(schemaKey) && (prev as any).children) {
          return prev;
        }
        return { title: name, key: schemaKey, icon: schemaIcon(), isLeaf: false };
      });
      return { ...node, children };
    }
    if ((node as any).children) {
      return { ...node, children: syncDatabaseSchemas((node as any).children, dbKey, db, schemaNames, keepLoadedSchemaKeys) };
    }
    return node;
  });
}

// Remove a node by key from the tree (used after DROP DATABASE / DROP SCHEMA).
function removeNode(nodes: DataNode[], targetKey: string): DataNode[] {
  return nodes
    .filter((node) => node.key !== targetKey)
    .map((node) => {
      if ((node as any).children) {
        const updated = removeNode((node as any).children, targetKey);
        // If the last child was removed, strip children entirely so
        // loadData re-triggers on the next expand (re-fetches from server).
        if (updated.length === 0) {
          const { children, ...rest } = node as any;
          return rest;
        }
        return { ...node, children: updated };
      }
      return node;
    });
}

// Tree-node key prefixes that take part in multi-selection. A selection is
// always homogeneous (all objects, all databases, or all columns) — see `selectionKind`.
const MULTI_SELECT_PREFIXES = ["obj:", "db:", "col:"] as const;
const multiSelectPrefix = (key: string): string | null =>
  MULTI_SELECT_PREFIXES.find((p) => key.startsWith(p)) ?? null;

// Highlight painted on a multi-selected row (object or database).
const SELECTED_NODE_STYLE: React.CSSProperties = {
  background: "color-mix(in srgb, var(--accent) 22%, transparent)",
  borderRadius: 3,
  outline: "1px solid var(--accent)",
  outlineOffset: 1,
};

// Cache DDL per unique key; entries expire after DDL_CACHE_TTL so changes
// are visible without a full app restart.
const DDL_CACHE_TTL = 60_000; // ms
const ddlCache = new Map<string, { ddl: string; ts: number }>();

// Cap how many matched objects the search renders. A broad pattern (e.g. `.*`)
// can match thousands of objects; the tree isn't virtualized, so rendering (and
// auto-expanding) them all locks up the UI. We keep the first N and prompt the
// user to refine. The backend LIMIT (accountSearchRowLimit) bounds the fetch;
// this bounds the render.
const SEARCH_RESULT_LIMIT = 500;

// Options for the search type-filter, in canonical KIND_ORDER. The backend
// account search runs one SHOW … IN ACCOUNT per selected kind, so any subset is
// cheap — no fast/slow distinction to surface.
const KIND_FILTER_OPTIONS = KIND_ORDER.map((k) => ({ label: KIND_LABEL[k] ?? k, value: k }));

// buildSearchTree groups a flat list of account-wide search hits (from
// SearchAccountObjects, each carrying its database) into the same
// db → schema → type-group → object DataNode shape the lazily-loaded tree uses,
// so the existing renderer, context menus, and on-expand column/file loading all
// work unchanged. TASK hits are threaded through buildTaskTree per schema.
function buildSearchTree(hits: snowflake.SnowflakeObject[], dbtEnabled: boolean): DataNode[] {
  // db -> schema -> kind -> objects
  const byDb = new Map<string, Map<string, Map<string, snowflake.SnowflakeObject[]>>>();
  for (const o of hits) {
    const kind = (o.kind || "OTHER").toUpperCase();
    if (kind === "DBT PROJECT" && !dbtEnabled) continue;
    const db = o.database || "";
    const schema = o.schema || "";
    let schemas = byDb.get(db);
    if (!schemas) { schemas = new Map(); byDb.set(db, schemas); }
    let kinds = schemas.get(schema);
    if (!kinds) { kinds = new Map(); schemas.set(schema, kinds); }
    let arr = kinds.get(kind);
    if (!arr) { arr = []; kinds.set(kind, arr); }
    arr.push(o);
  }

  const dbNodes: DataNode[] = [];
  for (const db of Array.from(byDb.keys()).sort()) {
    const schemas = byDb.get(db)!;
    const schemaNodes: DataNode[] = [];
    for (const schema of Array.from(schemas.keys()).sort()) {
      const kinds = schemas.get(schema)!;
      const sortedKinds = [
        ...KIND_ORDER.filter((k) => kinds.has(k)),
        ...Array.from(kinds.keys()).filter((k) => !KIND_ORDER.includes(k)).sort(),
      ];
      const typeNodes: DataNode[] = sortedKinds.map((kind) => ({
        title:    KIND_LABEL[kind] ?? kind,
        key:      `type:${db}:${schema}:${kind}`,
        icon:     typeGroupIcon(),
        children: kind === "TASK"
          ? buildTaskTree(kinds.get(kind)!, db, schema)
          : kinds.get(kind)!.map((o) => ({
              title:     o.name,
              key:       `obj:${db}:${schema}:${kind}:${o.name}`,
              icon:      kindIcon(kind),
              isLeaf:    kind !== "TABLE" && kind !== "VIEW" && kind !== "GIT REPOSITORY" && kind !== "STAGE" && kind !== "DBT PROJECT",
              arguments: o.arguments ?? "",
              rowCount:  o.rowCount,
            })),
      }));
      schemaNodes.push({ title: schema, key: `schema:${db}:${schema}`, icon: schemaIcon(), children: typeNodes });
    }
    dbNodes.push({ title: db, key: `db:${db}`, icon: databaseIcon(), children: schemaNodes });
  }
  return dbNodes;
}

// Collect keys of all non-leaf nodes (used to auto-expand filtered results).
function getAllParentKeys(nodes: DataNode[]): Key[] {
  const keys: Key[] = [];
  for (const node of nodes) {
    const children = (node as any).children as DataNode[] | undefined;
    if (children !== undefined) {
      keys.push(node.key as Key);
      keys.push(...getAllParentKeys(children));
    }
  }
  return keys;
}

// Build a hierarchical DataNode tree for TASK objects using predecessor relationships.
// A task is nested under the first predecessor that also exists in this schema.
// Finalizer tasks (those with a FINALIZE clause) are placed as the last child
// of their root task with an isFinalizer marker for titleRender.
// Tasks with no local predecessor and no finalize relationship are placed at root.
function buildTaskTree(
  tasks: snowflake.SnowflakeObject[],
  db: string,
  schema: string,
): DataNode[] {
  const makeNode = (o: snowflake.SnowflakeObject, kids: DataNode[] = [], isFinalizer = false, isRootTask = false): DataNode => ({
    title:       o.name,
    key:         `obj:${db}:${schema}:TASK:${o.name}`,
    icon:        kindIcon("TASK"),
    isLeaf:      kids.length === 0,
    isFinalizer, // consumed by titleRender
    isRootTask,  // consumed by context menu for task history
    ...(kids.length > 0 ? { children: kids } : {}),
  } as DataNode);

  const byName = new Map<string, snowflake.SnowflakeObject>();
  for (const t of tasks) byName.set(t.name.toUpperCase(), t);

  // Build map: rootTaskName.toUpperCase() → finalizer task object
  const finalizerOf = new Map<string, snowflake.SnowflakeObject>();
  const finalizerNames = new Set<string>();
  for (const t of tasks) {
    if (t.finalize) {
      const rootName = extractName(t.finalize).toUpperCase();
      finalizerOf.set(rootName, t);
      finalizerNames.add(t.name.toUpperCase());
    }
  }

  const parentOf = new Map<string, string>();
  const childrenOf = new Map<string, string[]>();

  for (const t of tasks) {
    // Finalizer tasks have no AFTER predecessors — skip predecessor parsing for them.
    if (finalizerNames.has(t.name.toUpperCase())) continue;
    const preds = parsePredecessors(t.predecessors ?? "");
    const localParent = preds
      .map((p) => extractName(p).toUpperCase())
      .find((n) => byName.has(n));
    if (localParent) {
      parentOf.set(t.name.toUpperCase(), localParent);
      if (!childrenOf.has(localParent)) childrenOf.set(localParent, []);
      childrenOf.get(localParent)!.push(t.name);
    }
  }

  const inTree = new Set<string>();

  function buildSubTree(name: string, isRoot: boolean): DataNode {
    inTree.add(name.toUpperCase());
    const task = byName.get(name.toUpperCase())!;
    const kids = (childrenOf.get(name.toUpperCase()) ?? []).map((n) => buildSubTree(n, false));
    // Attach finalizer task as the last child if this is its designated root task.
    const finTask = finalizerOf.get(name.toUpperCase());
    if (finTask) {
      inTree.add(finTask.name.toUpperCase());
      kids.push(makeNode(finTask, [], true));
    }
    return makeNode(task, kids, false, isRoot);
  }

  const result: DataNode[] = [];
  for (const t of tasks) {
    // Skip finalizer tasks (placed inside their root) and tasks with a parent.
    if (finalizerNames.has(t.name.toUpperCase())) continue;
    if (!parentOf.has(t.name.toUpperCase())) result.push(buildSubTree(t.name, true));
  }
  // Safety net: orphaned tasks not yet placed (shouldn't normally occur).
  for (const t of tasks) {
    if (!inTree.has(t.name.toUpperCase())) result.push(makeNode(t));
  }
  return result;
}

function ObjTooltip({ cacheKey, db, schema, kind, name, args, children }: {
  cacheKey: string;
  db: string;
  schema: string;
  kind: string;
  name: string;
  args: string;
  children: React.ReactNode;
}) {
  const getCached = () => {
    const entry = ddlCache.get(cacheKey);
    return entry && Date.now() - entry.ts < DDL_CACHE_TTL ? entry.ddl : null;
  };
  const [content, setContent] = useState<string | null>(getCached);
  const [loading, setLoading] = useState(false);

  const onOpenChange = (open: boolean) => {
    if (!open || loading) return;
    // GET_DDL does not support image repositories, services, or packages
    // policies, so the call would always fail and emit gosnowflake driver
    // error-log noise on every hover. Skip the fetch entirely — with content
    // left null the tooltip simply doesn't show.
    if (!kindSupportsDdl(kind)) return;
    const fresh = getCached();
    if (fresh !== null) {
      if (content !== fresh) setContent(fresh);
      return;
    }
    setLoading(true);
    GetObjectDDL(db, schema, kind, name, args)
      .then((src) => {
        const text = src || "(empty)";
        ddlCache.set(cacheKey, { ddl: text, ts: Date.now() });
        setContent(text);
      })
      .catch(() => {
        // Silently suppress DDL errors (e.g. shared databases like SNOWFLAKE
        // that don't support GET_DDL). Cache an empty string so we don't retry.
        ddlCache.set(cacheKey, { ddl: "", ts: Date.now() });
        setContent("");
      })
      .finally(() => setLoading(false));
  };

  const overlay = (
    <pre
      style={{
        margin: 0,
        fontFamily: "'JetBrains Mono', 'Cascadia Code', monospace",
        fontSize: 11,
        lineHeight: 1.55,
        whiteSpace: "pre-wrap",
        wordBreak: "break-word",
        maxHeight: 340,
        overflowY: "auto",
        color: "var(--text)",
      }}
    >
      {loading ? "Loading…" : content}
    </pre>
  );

  return (
    <Tooltip
      title={loading || content ? overlay : null}
      placement="right"
      mouseEnterDelay={0.6}
      mouseLeaveDelay={0.1}
      onOpenChange={onOpenChange}
      overlayStyle={{ maxWidth: 540 }}
      overlayInnerStyle={{
        background: "var(--bg-overlay)",
        border: "1px solid var(--border)",
        borderRadius: 6,
        padding: "8px 12px",
        boxShadow: "0 4px 16px rgba(0,0,0,0.45)",
      }}
    >
      <span style={{ display: "block", whiteSpace: "nowrap" }}>
        {children}
      </span>
    </Tooltip>
  );
}

// --- Pure helpers for tree node construction (module-level to avoid re-creation per render) ---

// Parses keys in the format prefix:DB:SCHEMA:NAME:path (stagefile, stagedir, dbtdir, dbtversion).
// Currently used for stage file actions (execute, download, delete, upload) and stageFileIsSql.
function parseStageOrDbtKey(menu: ContextMenu | null): { db: string; schema: string; name: string; path: string } | null {
  if (!menu) return null;
  const parts = menu.nodeKey.split(":");
  if (parts.length < 4) return null;
  return { db: parts[1], schema: parts[2], name: parts[3], path: parts.slice(4).join(":") };
}

function buildEntryNodes(
  db: string, schema: string, name: string, entries: snowflake.GitRepoEntry[],
  dirPrefix: string, filePrefix: string,
): DataNode[] {
  return entries.map((e) => ({
    title: e.name,
    key: `${e.isDir ? dirPrefix : filePrefix}:${db}:${schema}:${name}:${e.path}`,
    icon: e.isDir
      ? <FolderOutlined style={{ color: "var(--text-muted)" }} />
      : <FileOutlined style={{ color: "var(--text-muted)", fontSize: "10px" }} />,
    isLeaf: !e.isDir,
  }));
}

function emptyChildNode(parentKey: string): DataNode {
  return {
    title: (
      <Text type="secondary" style={{ fontStyle: "italic", fontSize: 11 }}>
        (empty)
      </Text>
    ),
    key: `empty:${parentKey}`,
    isLeaf: true,
  };
}

export default function Sidebar({ hideAccountPanel = false }: { hideAccountPanel?: boolean }) {
  const { modal, message: contextMsg } = AntApp.useApp();
  const [treeData, setTreeData] = useState<DataNode[]>([]);
  const [loading, setLoading]   = useState(false);
  const [loaded, setLoaded]         = useState(false);

  const [ctxMenu, setCtxMenu]     = useState<ContextMenu | null>(null);
  const [selectedNodeKeys, setSelectedNodeKeys] = useState<Set<string>>(new Set());
  const [selectedNodeArgs, setSelectedNodeArgs] = useState<Map<string, string>>(new Map());
  // Pivot for Shift+click range selection of multi-selectable nodes.
  const [selAnchorKey, setSelAnchorKey] = useState<string | null>(null);
  // What the current multi-selection holds. Object and database selections are
  // mutually exclusive — the Tree's onSelect replaces the selection when a node
  // of the other kind is picked — so the first key decides for all of them.
  const firstSelectedKey: string | undefined = selectedNodeKeys.values().next().value;
  const selectionKind: "obj" | "db" | "col" | null =
    firstSelectedKey === undefined ? null
      : firstSelectedKey.startsWith("db:") ? "db" : firstSelectedKey.startsWith("col:") ? "col" : "obj";
  // Which kind of bulk actions the open context menu may offer. A bulk entry acts
  // on the whole selection, so it only belongs on a row that is *in* the
  // selection — right-clicking outside it would put two entries with different
  // targets ("Drop Database…" for the row under the cursor, "Drop N selected
  // databases…" for rows elsewhere) side by side with no cue which is which.
  // Membership also pins the node kind: an "obj:" / "db:" key can only appear in
  // a selection of that kind, so no separate ctxMenu.nodeType check is needed to
  // keep object bulk entries off database, schema, column, git and stage rows.
  const bulkTarget: "obj" | "db" | "col" | null =
    ctxMenu !== null && selectedNodeKeys.has(ctxMenu.nodeKey) ? selectionKind : null;
  const clearNodeSelection = () => {
    setSelectedNodeKeys(new Set());
    setSelectedNodeArgs(new Map());
    setSelAnchorKey(null);
  };
  // Path of currently-open submenu keys, indexed by nesting depth (0 = first
  // level off the context menu, 1 = a submenu nested inside that one, …).
  const [submenuPath, setSubmenuPath] = useState<string[]>([]);
  const [submenuDirs, setSubmenuDirs] = useState<("left" | "right")[]>([]);
  const submenuTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const submenuOpenTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  // Collapse any open cascading submenus whenever the context menu opens or
  // closes, so it never reappears pre-expanded on the next right-click.
  useEffect(() => {
    if (submenuTimer.current) clearTimeout(submenuTimer.current);
    if (submenuOpenTimer.current) clearTimeout(submenuOpenTimer.current);
    setSubmenuPath([]);
    setSubmenuDirs([]);
  }, [ctxMenu]);
  const [ddlModal, setDdlModal]   = useState<ObjectDDL | null>(null);
  const [grantsModal, setGrantsModal] = useState<grants.ObjectTarget | null>(null);
  const [callModal, setCallModal] = useState<{ db: string; schema: string; name: string; rawArgs: string } | null>(null);
  const [selectFunctionModal, setSelectFunctionModal] = useState<{ db: string; schema: string; name: string; rawArgs: string } | null>(null);
  const [executeNotebookModal, setExecuteNotebookModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createDbOpen, setCreateDbOpen] = useState(false);
  const [createSchemaDb, setCreateSchemaDb] = useState<string | null>(null);
  // Databases that accept DDL (not shared / imported). null = unknown, so
  // nothing is disabled on a failed lookup.
  const [userDbs, setUserDbs] = useState<Set<string> | null>(null);
  const [createTableModal, setCreateTableModal] = useState<{ db: string; schema: string } | null>(null);
  const [addColumnModal, setAddColumnModal] = useState<{ db: string; schema: string; table: string } | null>(null);
  const [insertRowModal, setInsertRowModal] = useState<{ db: string; schema: string; table: string } | null>(null);
  const [columnPropertiesModal, setColumnPropertiesModal] = useState<{ db: string; schema: string; table: string; column: string; parentKind: string; initial: { dataType: string; nullable: boolean; isPrimaryKey: boolean; comment: string } } | null>(null);
  const [createStageModal, setCreateStageModal] = useState<{ db: string; schema: string } | null>(null);
  const [stagePropertiesModal, setStagePropertiesModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [stageBrowserModal, setStageBrowserModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [uploadStageModal, setUploadStageModal] = useState<{ db: string; schema: string; name: string; initialPath: string; nodeKey?: string } | null>(null);
  const [createFileFormatModal, setCreateFileFormatModal] = useState<{ db: string; schema: string } | null>(null);
  const [createSecretModal, setCreateSecretModal] = useState<{ db: string; schema: string } | null>(null);
  const [modifySecretModal, setModifySecretModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createGitRepoModal, setCreateGitRepoModal] = useState<{ db: string; schema: string } | null>(null);
  const [modifyGitRepoModal, setModifyGitRepoModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [gitCommitFilterModal, setGitCommitFilterModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createDbtProjectModal, setCreateDbtProjectModal] = useState<{ db: string; schema: string } | null>(null);
  const [executeDbtProjectModal, setExecuteDbtProjectModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [modifyDbtProjectModal, setModifyDbtProjectModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [addDbtProjectVersionModal, setAddDbtProjectVersionModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createDynamicTableModal, setCreateDynamicTableModal] = useState<{ db: string; schema: string } | null>(null);
  const [dynamicTablePropsModal, setDynamicTablePropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [dtRefreshHistoryModal, setDtRefreshHistoryModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createExternalTableModal, setCreateExternalTableModal] = useState<{ db: string; schema: string } | null>(null);
  const [externalTablePropsModal, setExternalTablePropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createIcebergTableModal, setCreateIcebergTableModal] = useState<{ db: string; schema: string } | null>(null);
  const [icebergTablePropsModal, setIcebergTablePropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createHybridTableModal, setCreateHybridTableModal] = useState<{ db: string; schema: string } | null>(null);
  const [hybridTablePropsModal, setHybridTablePropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createEventTableModal, setCreateEventTableModal] = useState<{ db: string; schema: string } | null>(null);
  const [eventTablePropsModal, setEventTablePropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createExternalFunctionModal, setCreateExternalFunctionModal] = useState<{ db: string; schema: string } | null>(null);
  const [externalFunctionPropsModal, setExternalFunctionPropsModal] = useState<{ db: string; schema: string; name: string; args: string } | null>(null);
  const [createDataMetricFunctionModal, setCreateDataMetricFunctionModal] = useState<{ db: string; schema: string } | null>(null);
  const [dataMetricFunctionPropsModal, setDataMetricFunctionPropsModal] = useState<{ db: string; schema: string; name: string; args: string } | null>(null);
  const [createMaterializedViewModal, setCreateMaterializedViewModal] = useState<{ db: string; schema: string } | null>(null);
  const [materializedViewPropsModal, setMaterializedViewPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createViewModal, setCreateViewModal] = useState<{ db: string; schema: string } | null>(null);
  const [viewPropsModal, setViewPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createSequenceModal, setCreateSequenceModal] = useState<{ db: string; schema: string } | null>(null);
  const [sequencePropsModal, setSequencePropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [schemaPropsModal, setSchemaPropsModal] = useState<{ db: string; schema: string; name: string; readOnly?: boolean } | null>(null);
  const [dbPropsModal, setDbPropsModal] = useState<{ db: string; name: string } | null>(null);
  const [createStreamModal, setCreateStreamModal] = useState<{ db: string; schema: string } | null>(null);
  const [streamPropsModal, setStreamPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createFunctionModal, setCreateFunctionModal] = useState<{ db: string; schema: string } | null>(null);
  const [functionPropsModal, setFunctionPropsModal] = useState<{ db: string; schema: string; name: string; args: string } | null>(null);
  const [createProcedureModal, setCreateProcedureModal] = useState<{ db: string; schema: string } | null>(null);
  const [procedurePropsModal, setProcedurePropsModal] = useState<{ db: string; schema: string; name: string; args: string } | null>(null);
  const [createAlertModal, setCreateAlertModal] = useState<{ db: string; schema: string } | null>(null);
  const [alertPropsModal, setAlertPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createTagModal, setCreateTagModal] = useState<{ db: string; schema: string } | null>(null);
  const [tagPropsModal, setTagPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [tagRefsModal, setTagRefsModal] = useState<{ db: string; schema: string; name: string; kind: string; args?: string; column?: string } | null>(null);
  const [createMaskingPolicyModal, setCreateMaskingPolicyModal] = useState<{ db: string; schema: string } | null>(null);
  const [maskingPolicyPropsModal, setMaskingPolicyPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createPasswordPolicyModal, setCreatePasswordPolicyModal] = useState<{ db: string; schema: string } | null>(null);
  const [passwordPolicyPropsModal, setPasswordPolicyPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createSessionPolicyModal, setCreateSessionPolicyModal] = useState<{ db: string; schema: string } | null>(null);
  const [sessionPolicyPropsModal, setSessionPolicyPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createAggregationPolicyModal, setCreateAggregationPolicyModal] = useState<{ db: string; schema: string } | null>(null);
  const [aggregationPolicyPropsModal, setAggregationPolicyPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createProjectionPolicyModal, setCreateProjectionPolicyModal] = useState<{ db: string; schema: string } | null>(null);
  const [projectionPolicyPropsModal, setProjectionPolicyPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createAuthenticationPolicyModal, setCreateAuthenticationPolicyModal] = useState<{ db: string; schema: string } | null>(null);
  const [authenticationPolicyPropsModal, setAuthenticationPolicyPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createPackagesPolicyModal, setCreatePackagesPolicyModal] = useState<{ db: string; schema: string } | null>(null);
  const [packagesPolicyPropsModal, setPackagesPolicyPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createRowAccessPolicyModal, setCreateRowAccessPolicyModal] = useState<{ db: string; schema: string } | null>(null);
  const [rowAccessPolicyPropsModal, setRowAccessPolicyPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createJoinPolicyModal, setCreateJoinPolicyModal] = useState<{ db: string; schema: string } | null>(null);
  const [joinPolicyPropsModal, setJoinPolicyPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createPrivacyPolicyModal, setCreatePrivacyPolicyModal] = useState<{ db: string; schema: string } | null>(null);
  const [privacyPolicyPropsModal, setPrivacyPolicyPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createStorageLifecyclePolicyModal, setCreateStorageLifecyclePolicyModal] = useState<{ db: string; schema: string } | null>(null);
  const [storageLifecyclePolicyPropsModal, setStorageLifecyclePolicyPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createNetworkRuleModal, setCreateNetworkRuleModal] = useState<{ db: string; schema: string } | null>(null);
  const [networkRulePropsModal, setNetworkRulePropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createImageRepositoryModal, setCreateImageRepositoryModal] = useState<{ db: string; schema: string } | null>(null);
  const [imageRepositoryPropsModal, setImageRepositoryPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [snapshotModal, setSnapshotModal] = useState<{ mode: "create" | "restore"; db: string; schema: string } | null>(null);
  const [snapshotPropsModal, setSnapshotPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createModelModal, setCreateModelModal] = useState<{ db: string; schema: string } | null>(null);
  const [modelPropsModal, setModelPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createModelMonitorModal, setCreateModelMonitorModal] = useState<{ db: string; schema: string } | null>(null);
  const [modelMonitorPropsModal, setModelMonitorPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createDatasetModal, setCreateDatasetModal] = useState<{ db: string; schema: string } | null>(null);
  const [datasetPropsModal, setDatasetPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createCortexSearchModal, setCreateCortexSearchModal] = useState<{ db: string; schema: string } | null>(null);
  const [cortexSearchPropsModal, setCortexSearchPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createAgentModal, setCreateAgentModal] = useState<{ db: string; schema: string } | null>(null);
  const [agentPropsModal, setAgentPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createExternalAgentModal, setCreateExternalAgentModal] = useState<{ db: string; schema: string } | null>(null);
  const [externalAgentPropsModal, setExternalAgentPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createMCPServerModal, setCreateMCPServerModal] = useState<{ db: string; schema: string } | null>(null);
  const [mcpServerPropsModal, setMCPServerPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createSemanticViewModal, setCreateSemanticViewModal] = useState<{ db: string; schema: string } | null>(null);
  const [semanticViewPropsModal, setSemanticViewPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createServiceModal, setCreateServiceModal] = useState<{ db: string; schema: string } | null>(null);
  const [servicePropsModal, setServicePropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createGatewayModal, setCreateGatewayModal] = useState<{ db: string; schema: string } | null>(null);
  const [gatewayPropsModal, setGatewayPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createContactModal, setCreateContactModal] = useState<{ db: string; schema: string } | null>(null);
  const [contactPropsModal, setContactPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createStreamlitModal, setCreateStreamlitModal] = useState<{ db: string; schema: string } | null>(null);
  const [deployStreamlitModal, setDeployStreamlitModal] = useState<{ db: string; schema: string; name?: string; localDir?: string } | null>(null);
  const [templateStreamlitModal, setTemplateStreamlitModal] = useState<{ db: string; schema: string } | null>(null);
  const [streamlitPropsModal, setStreamlitPropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [createNotebookModal, setCreateNotebookModal] = useState<{ db: string; schema: string } | null>(null);
  const [createPipeModal, setCreatePipeModal] = useState<{ db: string; schema: string } | null>(null);
  const [pipePropsModal, setPipePropsModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [refreshPipeModal, setRefreshPipeModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [pipeCopyHistoryModal, setPipeCopyHistoryModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [pipeStatusModal, setPipeStatusModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [objectSummariesModal, setObjectSummariesModal] = useState<string | null>(null);
  const [createTaskModal, setCreateTaskModal] = useState<{ db: string; schema: string } | null>(null);
  const [executeTaskModal, setExecuteTaskModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [taskPropsModal, setTaskPropsModal] = useState<{ db: string; schema: string; name: string; isFinalizer?: boolean } | null>(null);
  const [taskGraphModal, setTaskGraphModal] = useState<{ db: string; schema: string; name: string } | null>(null);
  const [taskHistoryModal, setTaskHistoryModal] = useState<{ db: string; schema: string; name: string; isRoot: boolean } | null>(null);
  const [taskStatusesModal, setTaskStatusesModal] = useState<{ db: string; schema: string } | null>(null);
  const [undropModal, setUndropModal] = useState<UndropModal | null>(null);
  const [undropSchemasModal, setUndropSchemasModal] = useState<UndropSchemasModal | null>(null);
  const [undropDatabasesModal, setUndropDatabasesModal] = useState<UndropDatabasesModal | null>(null);
  const [renameModal, setRenameModal] = useState<RenameModal | null>(null);
  const [renameQiic, setRenameQiic]   = useState(false);
  const [timeTravelModal, setTimeTravelModal] = useState<TimeTravelModal | null>(null);
  const [erModal, setErModal] = useState<{ database: string; data: snowflake.ERDiagramData } | null>(null);
  const [mcpErDesigner, setMcpErDesigner] = useState<{ database: string; merged: snowflake.ERDiagramData; baseline: snowflake.ERDiagramData } | null>(null);
  const [propsModal, setPropsModal] = useState<{ title: string; rows: snowflake.PropertyPair[] | null; error: string | null; tableContext?: { db: string; schema: string; table: string } } | null>(null);
  const [exportModal, setExportModal] = useState<{ db: string; schema: string; table: string } | null>(null);
  const [importModal, setImportModal] = useState<{ db: string; schema: string; table: string } | null>(null);
  const [backupSetsModal, setBackupSetsModal] = useState<{ scopeType: "DATABASE" | "SCHEMA" | "TABLE"; db: string; schema: string; table: string } | null>(null);
  const [depsModal, setDepsModal] = useState<{ db: string; schema: string; kind: string; name: string; args: string } | null>(null);
  // Advanced object search: free-text (or regex) query, a match-case toggle, and
  // a multi-select object-kind filter. The predicate is compiled once per query
  // (memoized below) and threaded through filterTree.
  const [searchQuery, setSearchQuery]               = useState("");
  const [regexMode, setRegexMode]                   = useState(false);
  const [caseSensitive, setCaseSensitive]           = useState(false);
  const [kindFilter, setKindFilter]                 = useState<string[]>([]);
  // Debounced copy of the query — the account-wide backend search only fires once
  // the query settles (~250 ms) so a fast typist doesn't issue a SearchAccountObjects
  // request per keystroke.
  const [debouncedQuery, setDebouncedQuery]         = useState("");
  // Object kinds whose SHOW … IN ACCOUNT hit the backend row cap, so their results
  // may be incomplete — surfaced as a distinct warning (separate from the render cap).
  const [searchCappedKinds, setSearchCappedKinds]   = useState<string[]>([]);
  const searchInputRef = useRef<InputRef>(null);
  // Bumped whenever the search is torn down or superseded; the in-flight
  // SearchAccountObjects fetch compares its captured generation before committing,
  // so a cleared or stale response never overwrites the current results.
  const searchGenRef = useRef(0);

  const searchPredicate = useMemo(
    () => buildSearchPredicate(searchQuery, regexMode, caseSensitive, kindFilter),
    [searchQuery, regexMode, caseSensitive, kindFilter],
  );
  // A search only runs once at least one object type is selected. Searching every
  // kind means ~45 broad SHOW … IN ACCOUNT metadata queries (one per kind, each
  // scanning all databases) with no cheaper account-wide alternative, so we make
  // the type filter the required scope: one query per selected kind, always fast.
  // `searchActive` = a real search is running; `needsKindSelection` = the user has
  // typed a query but not yet chosen a type, so we prompt instead of scanning.
  const searchActive = kindFilter.length > 0;
  const needsKindSelection = !searchActive && !!searchQuery.trim();
  const searchEngaged = searchActive || needsKindSelection;

  // ⌘⇧F / Ctrl+Shift+F — focus the object browser search input. The keydown
  // dispatcher lives here too: nothing else in the app fired the event, so the
  // shortcut was dead (finding 1). Keeping the custom event lets other callers
  // (menus, MCP) focus the search box without reaching into this component.
  useEffect(() => {
    const focus = () => searchInputRef.current?.focus();
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.shiftKey && (e.key === "f" || e.key === "F")) {
        e.preventDefault();
        window.dispatchEvent(new Event("thaw:focus-object-search"));
      }
    };
    window.addEventListener("thaw:focus-object-search", focus);
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("thaw:focus-object-search", focus);
      window.removeEventListener("keydown", onKeyDown);
    };
  }, []);
  // Two separate expansion states so the cascade never touches the user's own
  // tree navigation state. On clear we just wipe searchExpandedKeys.
  const [expandedKeys, setExpandedKeys]             = useState<Key[]>([]);
  const [searchExpandedKeys, setSearchExpandedKeys] = useState<Key[]>([]);
  // searchResults holds the tree built from the backend account search
  // (buildSearchTree). treeData is NEVER written to by search, so clearing the
  // search leaves the user's own expansion intact.
  const [searchResults, setSearchResults]           = useState<DataNode[]>([]);
  const [searchLoading, setSearchLoading]           = useState(false);
  // Bumped after a catalog mutation (drop / create / rename) to re-run the active
  // account search so its results reflect the change instead of showing stale or
  // missing objects.
  const [searchRefreshToken, setSearchRefreshToken] = useState(0);
  const loadingNodes    = useRef<Set<string>>(new Set());
  const [loadingGitNodes, setLoadingGitNodes] = useState<Set<string>>(new Set());
  const [loadingTreeNodes, setLoadingTreeNodes] = useState<Set<string>>(new Set());
  const searchWasActive = useRef(false);
  const ctxRef = useRef<HTMLDivElement>(null);
  // Scroll container around the object tree; used to preserve scroll position
  // across in-place refreshes (issue #493 follow-up).
  const treeScrollRef = useRef<HTMLDivElement>(null);

  const openTagManagementView = useTagManagementStore((s) => s.openView);
  const openContainerServicesView = useContainerServicesStore((s) => s.openView);
  const pendingDiff   = useDiffStore((s) => s.pending);
  const selectForComp = useDiffStore((s) => s.selectForComparison);
  const compareWith   = useDiffStore((s) => s.compareWith);

  const featureFlags = useFeatureFlagsStore((s) => s.flags);

  const isConnected = useConnectionStore((s) => s.isConnected);
  const connectionVersion = useConnectionStore((s) => s.connectionVersion);
  const prevConnectedRef = useRef(isConnected);
  const prevConnVersionRef = useRef(connectionVersion);
  useEffect(() => {
    if (isConnected && (!prevConnectedRef.current || connectionVersion !== prevConnVersionRef.current)) {
      refreshAllDatabases();
    }
    prevConnectedRef.current = isConnected;
    prevConnVersionRef.current = connectionVersion;
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isConnected, connectionVersion]);

  // MCP open_task_graph — opens the task graph modal from an MCP tool call.
  useEffect(() => {
    const off = EventsOn("mcp:open-task-graph", (payload) => {
      setTaskGraphModal({ db: payload.database, schema: payload.schema, name: payload.task });
    });
    return () => off();
  }, []);

  // MCP open_er_designer — opens the ER designer pre-populated with AI-generated tables.
  useEffect(() => {
    const off = EventsOn("mcp:open-er-designer", (payload) => {
      setMcpErDesigner({ database: payload.database, merged: payload.merged, baseline: payload.baseline });
    });
    return () => off();
  }, []);

  // Tools → New Streamlit App from Template — a local scaffolding workflow launched
  // from the menu bar (not the object browser). The active session's db/schema seed
  // the optional "Deploy now" hand-off; scaffolding itself needs neither.
  useEffect(() => {
    const off = EventsOn("menu:streamlit-template", () => {
      const { database, schema } = useSessionStore.getState();
      setTemplateStreamlitModal({ db: database, schema });
    });
    return () => off();
  }, []);

  const insertTarget    = useInsertMappingStore((s) => s.target);
  const insertSources   = useInsertMappingStore((s) => s.sources);
  const setInsertTarget = useInsertMappingStore((s) => s.setTarget);
  const addInsertSource = useInsertMappingStore((s) => s.addSource);

  // Close context menu on outside click
  useEffect(() => {
    if (!ctxMenu) return;
    const close = () => setCtxMenu(null);
    window.addEventListener("click", close);
    return () => window.removeEventListener("click", close);
  }, [ctxMenu]);

  // ── Tree height resize ─────────────────────────────────────────────────────
  const [treeCollapsed, setTreeCollapsed] = useState(false);
  const [treeHeight, setTreeHeight] = useState(360);
  const [resizingTree, setResizingTree] = useState(false);
  const treeResizeStartY = useRef(0);
  const treeResizeStartH = useRef(0);

  useEffect(() => {
    if (!resizingTree) return;
    document.body.style.cursor = "row-resize";
    document.body.style.userSelect = "none";
    const onMove = (e: MouseEvent) => {
      const delta = e.clientY - treeResizeStartY.current;
      setTreeHeight(Math.max(80, Math.min(800, treeResizeStartH.current + delta)));
    };
    const onUp = () => setResizingTree(false);
    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", onUp);
    return () => {
      document.body.style.cursor = "";
      document.body.style.userSelect = "";
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", onUp);
    };
  }, [resizingTree]);

  // Debounce the query into `debouncedQuery` so the backend search fires once
  // typing pauses, not per keystroke. The immediate `searchQuery` still drives
  // client-side filtering of already-loaded results for instant feedback.
  useEffect(() => {
    const t = setTimeout(() => setDebouncedQuery(searchQuery), 250);
    return () => clearTimeout(t);
  }, [searchQuery]);

  // Keep the latest search results reachable from effects without adding them as
  // a dependency (so re-filtering on a predicate change doesn't re-run the fetch).
  const searchResultsRef = useRef<DataNode[]>([]);
  searchResultsRef.current = searchResults;

  // What the backend query depends on. The fetch runs only once ≥1 type is
  // selected (one SHOW … IN ACCOUNT per selected kind). In regex mode the query
  // text is NOT pushed to the server (we fetch all of the selected kinds and
  // filter names client-side), so refining a regex doesn't refetch — only the
  // kind set does. Substring mode pushes the debounced text as a LIKE, so a
  // non-empty query only refetches once typing settles.
  const namePattern = regexMode ? "" : debouncedQuery.trim();
  const fetchActive = searchActive; // requires at least one object type
  const searchServerKey = fetchActive ? JSON.stringify([namePattern, [...kindFilter].sort()]) : "";

  // Run the account-wide backend search. One SHOW … IN ACCOUNT per selected kind
  // (via App.SearchAccountObjects) replaces the old O(databases × schemas)
  // per-schema cascade. Results are grouped back into the normal tree shape; the
  // generation guard drops a response from a superseded/cleared search.
  useEffect(() => {
    if (!fetchActive || !isConnected) return;
    const gen = ++searchGenRef.current;
    searchWasActive.current = true;
    setSearchLoading(true);
    SearchAccountObjects(namePattern, kindFilter)
      .then((res) => {
        if (searchGenRef.current !== gen) return;
        const tree = buildSearchTree(res?.objects ?? [], featureFlags.dbtProjectBrowser);
        setSearchResults(tree);
        setSearchCappedKinds(res?.cappedKinds ?? []);
        setSearchExpandedKeys(getAllParentKeys(filterTreeLimited(tree, searchPredicate.matches, SEARCH_RESULT_LIMIT).nodes));
      })
      .catch((e) => {
        if (searchGenRef.current !== gen) return;
        console.error(e);
        setSearchResults([]);
        setSearchCappedKinds([]);
      })
      .finally(() => {
        if (searchGenRef.current === gen) setSearchLoading(false);
      });
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fetchActive, searchServerKey, isConnected, searchRefreshToken]);

  // Recompute the auto-expanded set when the predicate changes without a refetch
  // (regex text refinement, case toggle) — reads the current results via ref so
  // it doesn't fire on lazy column/file loads, which would clobber manual
  // collapses.
  useEffect(() => {
    if (!searchActive) return;
    setSearchExpandedKeys(getAllParentKeys(filterTreeLimited(searchResultsRef.current, searchPredicate.matches, SEARCH_RESULT_LIMIT).nodes));
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [searchPredicate, searchActive]);

  // Tear down search state when the search fully clears (no query and no kind
  // filter). treeData is intentionally left untouched — search only ever writes
  // searchResults, so the user's own tree expansion survives.
  useEffect(() => {
    if (!searchActive && searchWasActive.current) {
      searchGenRef.current += 1; // drop any in-flight response
      searchWasActive.current = false;
      setSearchResults([]);
      setSearchExpandedKeys([]);
      setSearchCappedKinds([]);
      setSearchLoading(false);
    }
  }, [searchActive]);

  const searchDisplay = useMemo(
    () =>
      searchActive
        ? filterTreeLimited(searchResults, searchPredicate.matches, SEARCH_RESULT_LIMIT)
        : { nodes: treeData, matched: 0, truncated: false },
    [searchResults, treeData, searchActive, searchPredicate],
  );
  const displayData = searchDisplay.nodes;
  // True when the search matched more than we render — the UI prompts to refine.
  const searchTruncated = searchActive && searchDisplay.truncated;

  // True while an active search is still resolving — either the query debounce
  // hasn't caught up or the backend fetch is in flight. Used to show a
  // "searching" spinner instead of flashing "no match" before results arrive.
  const searchSettling =
    searchActive && (searchLoading || (!!searchQuery && searchQuery !== debouncedQuery));

  // Visible nodes in top-to-bottom order, honoring the controlled expanded set —
  // used to resolve Shift+click range selection in the object store.
  const flattenVisibleNodes = (nodes: DataNode[], expanded: Set<string>, out: DataNode[]): DataNode[] => {
    for (const n of nodes) {
      out.push(n);
      const kids = (n as any).children as DataNode[] | undefined;
      if (kids?.length && expanded.has(String(n.key))) flattenVisibleNodes(kids, expanded, out);
    }
    return out;
  };

  // Derived flag: is the right-clicked stage file a .sql file? Used to gate Execute File and the divider.
  const stageFileIsSql = useMemo(
    () => ctxMenu?.nodeType === "stagefile" && parseStageOrDbtKey(ctxMenu)?.path.toLowerCase().endsWith(".sql"),
    [ctxMenu],
  );

  // Clamp context menu inside the viewport (runs before browser paint — no flash)
  useLayoutEffect(() => {
    if (!ctxMenu || !ctxRef.current) return;
    const el = ctxRef.current;
    const { width, height } = el.getBoundingClientRect();
    const pad = 8;
    const left = Math.max(pad, Math.min(ctxMenu.x, window.innerWidth  - width  - pad));
    const top  = Math.max(pad, Math.min(ctxMenu.y, window.innerHeight - height - pad));
    el.style.left = `${left}px`;
    el.style.top  = `${top}px`;
  }, [ctxMenu]);

  const doLoadDatabases = async () => {
    setLoading(true);
    try {
      const dbs = (await ListDatabases()) ?? [];
      setTreeData(
        dbs.map((db) => ({
          title: db,
          key: `db:${db}`,
          icon: databaseIcon(),
          isLeaf: false,
        }))
      );
      useObjectStore.getState().setDatabases(dbs);
      setLoaded(true);
      ListUserDatabases().then((u) => setUserDbs(new Set(u ?? []))).catch(() => setUserDbs(null));
      window.dispatchEvent(new Event("thaw:refresh-diagnostics"));
    } catch (e) {
      console.error(e);
    } finally {
      setLoading(false);
    }
  };

  const loadDatabases = () => {
    if (loaded) return;
    doLoadDatabases();
  };

  const refreshAllDatabases = async () => {
    await ClearObjectCache();
    setLoaded(false);
    setTreeData([]);
    setSearchQuery("");
    setDebouncedQuery("");
    setKindFilter([]);
    setSearchResults([]);
    setSearchCappedKinds([]);
    setExpandedKeys([]);
    setSearchExpandedKeys([]);
    searchWasActive.current = false;
    searchGenRef.current += 1;
    setSearchLoading(false);
    loadingNodes.current.clear();
    setLoadingTreeNodes(new Set());
    useObjectStore.getState().setDatabases([]);
    doLoadDatabases();
  };

  // commit is setSearchResults when called for search (results never touch
  // treeData); omitted (→ setTreeData) for user-triggered tree expansion.
  // basicOnly skips extended object types (PROCEDURE, FUNCTION, TASK, etc.) for
  // faster loading — retained for callers that still pass it.
  const onLoadData = async (
    node: DataNode & { children?: DataNode[] },
    commit?: React.Dispatch<React.SetStateAction<DataNode[]>>,
    basicOnly?: boolean,
  ) => {
    if (node.children) return;
    const key    = String(node.key);
    const parts  = key.split(":");
    const setData = commit ?? setTreeData;

    if (parts[0] === "db") {
      const db = parts[1];
      setLoadingTreeNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
      try {
        const schemas = (await ListSchemas(db)) ?? [];
        setData((prev) =>
          updateNode(prev, key, schemas.map((s) => ({
            title:  s,
            key:    `schema:${db}:${s}`,
            icon:   schemaIcon(),
            isLeaf: false,
          })))
        );
        if (!commit) useObjectStore.getState().addSchemas(db, schemas);
      } catch {
        // Shared / restricted databases (e.g. SNOWFLAKE) don't support
        // SHOW SCHEMAS. Mark as empty so the cascade doesn't retry.
        setData((prev) => updateNode(prev, key, []));
      } finally {
        setLoadingTreeNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
      }
    } else if (parts[0] === "schema") {
      const [, db, schema] = parts;
      setLoadingTreeNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
      try {
        // When in search cascade mode (basicOnly), check if objectStore already
        // has objects for this schema from a prior normal expansion. This avoids
        // any IPC call and includes all object types (procedures, tasks, etc.).
        const cached = basicOnly
          ? useObjectStore.getState().objects.filter((o) => o.db === db && o.schema === schema)
          : [];
        const objects = (cached.length > 0
          ? cached.map((o) => ({ name: o.name, kind: o.kind })) as snowflake.SnowflakeObject[]
          : basicOnly
            ? await ListBasicObjects(db, schema)
            : await ListObjects(db, schema)) ?? [];

        const groups: Record<string, snowflake.SnowflakeObject[]> = {};
        for (const obj of objects) {
          const k = (obj.kind || "OTHER").toUpperCase();
          if (!groups[k]) groups[k] = [];
          groups[k].push(obj);
        }

        // Filter out gated object types
        if (!featureFlags.dbtProjectBrowser) delete groups["DBT PROJECT"];

        const sortedKinds = [
          ...KIND_ORDER.filter((k) => groups[k]),
          ...Object.keys(groups).filter((k) => !KIND_ORDER.includes(k)).sort(),
        ];

        const typeNodes: DataNode[] = sortedKinds.map((kind) => ({
          title:    KIND_LABEL[kind] ?? kind,
          key:      `type:${db}:${schema}:${kind}`,
          icon:     typeGroupIcon(),
          children: kind === "TASK"
            ? buildTaskTree(groups[kind], db, schema)
            : groups[kind].map((o) => ({
                title:     o.name,
                key:       `obj:${db}:${schema}:${kind}:${o.name}`,
                icon:      kindIcon(kind),
                isLeaf:    kind !== "TABLE" && kind !== "VIEW" && kind !== "GIT REPOSITORY" && kind !== "STAGE" && kind !== "DBT PROJECT",
                arguments: o.arguments ?? "",
                rowCount:  o.rowCount,
              })),
        }));

        setData((prev) => updateNode(prev, key, typeNodes));
        if (!commit) useObjectStore.getState().addObjects(db, schema, objects.map((o) => ({ name: o.name, kind: (o.kind || "OTHER").toUpperCase() })));
      } catch {
        // Schema not accessible — mark as empty so the cascade doesn't retry.
        setData((prev) => updateNode(prev, key, []));
      } finally {
        setLoadingTreeNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
      }
    } else if (parts[0] === "obj") {
      const db     = parts[1];
      const schema = parts[2];
      const kind   = parts[3];
      const name   = parts.slice(4).join(":");

      if (kind === "TABLE" || kind === "VIEW") {
        setLoadingTreeNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
        try {
          const [columns, fks] = await Promise.all([
            GetTableColumnsWithTypes(db, schema, name),
            kind === "TABLE" ? GetTableForeignKeys(db, schema, name) : Promise.resolve([]),
          ]);

          const fkMap = new Map<string, snowflake.TableForeignKey>();
          if (fks) {
            for (const fk of fks) {
              fkMap.set(fk.fkColumn, fk);
            }
          }

          const colNodes: DataNode[] = (columns || []).map((c) => {
            const isPK = c.isPrimaryKey;
            const fk = fkMap.get(c.name);

            const title = (
              <span style={{ display: "flex", alignItems: "center", width: "100%", overflow: "hidden" }}>
                <Text style={{ fontSize: "12px" }} ellipsis>
                  {c.name}
                  {fk && (
                    <Text type="secondary" style={{ fontSize: "10px", marginLeft: "4px", fontStyle: "italic" }}>
                      → {fk.pkTable}
                    </Text>
                  )}
                </Text>
                <span style={{
                  marginLeft: "auto",
                  fontSize: 10,
                  color: "var(--text-faint)",
                  fontFamily: "var(--editor-font, monospace)",
                  textTransform: "uppercase",
                  letterSpacing: "0.04em",
                }}>
                  {c.dataType.split("(")[0]}
                </span>
              </span>
            );

            return {
              title,
              key: `col:${db}:${schema}:${name}:${c.name}`,
              icon: columnIcon(c.dataType, {
                primaryKey: isPK,
                foreignKey: !!fk,
              }),
              isLeaf: true,
              colDataType: c.dataType,
              colNullable: c.nullable,
              colIsPrimaryKey: isPK,
              colParentKind: kind,
              colComment: c.comment,
            };
          });

          setData((prev) => updateNode(prev, key, colNodes));
        } catch (e) {
          console.error(e);
          setData((prev) => updateNode(prev, key, []));
        } finally {
          setLoadingTreeNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
        }
      } else if (kind === "GIT REPOSITORY") {
        const typeNodes: DataNode[] = [
          {
            title: "branches",
            key: `gitbranches:${db}:${schema}:${name}`,
            icon: <FolderOutlined style={{ color: "var(--text-muted)" }} />,
            isLeaf: false,
          },
          {
            title: "tags",
            key: `gittags:${db}:${schema}:${name}`,
            icon: <FolderOutlined style={{ color: "var(--text-muted)" }} />,
            isLeaf: false,
          },
          {
            title: "commits",
            key: `gitcommits:${db}:${schema}:${name}`,
            icon: <FolderOutlined style={{ color: "var(--text-muted)" }} />,
            isLeaf: false,
          },
        ];
        setData((prev) => updateNode(prev, key, typeNodes));
      } else if (kind === "STAGE") {
        setLoadingGitNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
        try {
          const entries = await ListStageEntries(db, schema, name, "");
          const nodes = buildEntryNodes(db, schema, name, entries ?? [], "stagedir", "stagefile");
          setData((prev) => updateNode(prev, key, nodes.length ? nodes : [emptyChildNode(key)]));
        } catch (e) {
          console.error(e);
          setData((prev) => clearNodeChildren(prev, key));
        } finally {
          setLoadingGitNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
        }
      } else if (kind === "DBT PROJECT") {
        setLoadingGitNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
        try {
          const versions = await ListDbtProjectVersions(db, schema, name);
          const nodes: DataNode[] = (versions ?? []).map((v) => {
            const badge = v.isDefault ? " (default)" : "";
            const label = v.alias ? `${v.version} — ${v.alias}${badge}` : `${v.version}${badge}`;
            return {
              title: label,
              key: `dbtversion:${db}:${schema}:${name}:${v.version}`,
              icon: <FolderOutlined style={{ color: "var(--text-muted)" }} />,
              isLeaf: false,
            };
          });
          setData((prev) => updateNode(prev, key, nodes.length ? nodes : [emptyChildNode(key)]));
        } catch (e) {
          console.error(e);
          setData((prev) => clearNodeChildren(prev, key));
        } finally {
          setLoadingGitNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
        }
      }
    } else if (parts[0] === "gitbranches") {
      const db     = parts[1];
      const schema = parts[2];
      const repo   = parts[3];
      setLoadingGitNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
      try {
        const branches = await ListGitBranches(db, schema, repo);
        const items = (branches || []).map((b) => ({
          title: b.name,
          key: `gitdir:${db}:${schema}:${repo}:branches/${b.name}`,
          icon: <FolderOutlined />,
          isLeaf: false,
        }));
        setData((prev) => updateNode(prev, key, items.length ? items : [gitEmptyNode(key)]));
      } catch (e) {
        console.error(e);
        setData((prev) => clearNodeChildren(prev, key));
      } finally {
        setLoadingGitNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
      }
    } else if (parts[0] === "gittags") {
      const db     = parts[1];
      const schema = parts[2];
      const repo   = parts[3];
      setLoadingGitNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
      try {
        const tags = await ListGitTags(db, schema, repo);
        const items = (tags || []).map((t) => ({
          title: t.name,
          key: `gitdir:${db}:${schema}:${repo}:tags/${t.name}`,
          icon: <FolderOutlined />,
          isLeaf: false,
        }));
        setData((prev) => updateNode(prev, key, items.length ? items : [gitEmptyNode(key)]));
      } catch (e) {
        console.error(e);
        setData((prev) => clearNodeChildren(prev, key));
      } finally {
        setLoadingGitNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
      }
    } else if (parts[0] === "gitcommits") {
      const db     = parts[1];
      const schema = parts[2];
      const repo   = parts[3];
      setLoadingGitNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
      try {
        const commitHash = await GetGitCommitFilter(db, schema, repo);
        if (commitHash) {
          setData((prev) => updateNode(prev, key, [
            {
              title: commitHash,
              key: `gitdir:${db}:${schema}:${repo}:commits/${commitHash}`,
              icon: <FolderOutlined />,
              isLeaf: false,
            }
          ]));
        } else {
          setData((prev) => updateNode(prev, key, [
            {
              title: (
                <Space size={4}>
                  <EditOutlined style={{ fontSize: 10, color: "var(--accent)" }} />
                  <Text type="secondary" style={{ fontStyle: "italic", fontSize: 12, cursor: "pointer" }}>
                    (no commit filter set — click to set)
                  </Text>
                </Space>
              ),
              key: `gitcommit-empty:${db}:${schema}:${repo}`,
              isLeaf: true,
            }
          ]));
        }
      } catch (e) {
        console.error(e);
        setData((prev) => clearNodeChildren(prev, key));
      } finally {
        setLoadingGitNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
      }
    } else if (parts[0] === "gitdir") {
      const db       = parts[1];
      const schema   = parts[2];
      const repoName = parts[3];
      const dirPath  = parts.slice(4).join(":");
      setLoadingGitNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
      try {
        const entries = await ListGitRepoEntries(db, schema, repoName, dirPath);
        const nodes = buildGitEntryNodes(db, schema, repoName, entries ?? []);
        setData((prev) => updateNode(prev, key, nodes.length ? nodes : [gitEmptyNode(key)]));
      } catch (e) {
        console.error(e);
        setData((prev) => clearNodeChildren(prev, key));
      } finally {
        setLoadingGitNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
      }
    } else if (parts[0] === "stagedir") {
      const db        = parts[1];
      const schema    = parts[2];
      const stageName = parts[3];
      const dirPath   = parts.slice(4).join(":");
      setLoadingGitNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
      try {
        const entries = await ListStageEntries(db, schema, stageName, dirPath);
        const nodes = buildEntryNodes(db, schema, stageName, entries ?? [], "stagedir", "stagefile");
        setData((prev) => updateNode(prev, key, nodes.length ? nodes : [emptyChildNode(key)]));
      } catch (e) {
        console.error(e);
        setData((prev) => clearNodeChildren(prev, key));
      } finally {
        setLoadingGitNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
      }
    } else if (parts[0] === "dbtversion") {
      const db      = parts[1];
      const schema  = parts[2];
      const dbtName = parts[3];
      const version = parts.slice(4).join(":");
      setLoadingGitNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
      try {
        // Snowflake-native DBT PROJECTs store files under @project/versions/<N>/…
        // (observed from SHOW VERSIONS IN DBT PROJECT and LIST @project output)
        const entries = await ListDbtProjectEntries(db, schema, dbtName, `versions/${version}/`);
        const nodes = buildEntryNodes(db, schema, dbtName, entries ?? [], "dbtdir", "dbtfile");
        setData((prev) => updateNode(prev, key, nodes.length ? nodes : [emptyChildNode(key)]));
      } catch (e) {
        console.error(e);
        setData((prev) => clearNodeChildren(prev, key));
      } finally {
        setLoadingGitNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
      }
    } else if (parts[0] === "dbtdir") {
      const db      = parts[1];
      const schema  = parts[2];
      const dbtName = parts[3];
      const dirPath = parts.slice(4).join(":");
      setLoadingGitNodes((prev) => { const s = new Set(prev); s.add(key); return s; });
      try {
        const entries = await ListDbtProjectEntries(db, schema, dbtName, dirPath);
        const nodes = buildEntryNodes(db, schema, dbtName, entries ?? [], "dbtdir", "dbtfile");
        setData((prev) => updateNode(prev, key, nodes.length ? nodes : [emptyChildNode(key)]));
      } catch (e) {
        console.error(e);
        setData((prev) => clearNodeChildren(prev, key));
      } finally {
        setLoadingGitNodes((prev) => { const s = new Set(prev); s.delete(key); return s; });
      }
    }
  };

  function buildGitEntryNodes(db: string, schema: string, repoName: string, entries: snowflake.GitRepoEntry[]): DataNode[] {
    return entries.map((e) => ({
      title: e.name,
      key: e.isDir
        ? `gitdir:${db}:${schema}:${repoName}:${e.path}`
        : `gitfile:${db}:${schema}:${repoName}:${e.path}`,
      icon: e.isDir
        ? <FolderOutlined style={{ color: "var(--text-muted)" }} />
        : <FileOutlined style={{ color: "var(--text-muted)", fontSize: "10px" }} />,
      isLeaf: !e.isDir,
    }));
  }

  function gitEmptyNode(parentKey: string): DataNode {
    return {
      title: (
        <Text type="secondary" style={{ fontStyle: "italic", fontSize: 11 }}>
          (empty)
        </Text>
      ),
      key: `gitempty:${parentKey}`,
      isLeaf: true,
    };
  }

  function updateNode(nodes: DataNode[], targetKey: string, children: DataNode[]): DataNode[] {
    return nodes.map((node) => {
      if (node.key === targetKey) return { ...node, children };
      if ((node as any).children) return { ...node, children: updateNode((node as any).children, targetKey, children) };
      return node;
    });
  }

  // ── Context menu ────────────────────────────────────────────────────────────

  const onRightClick = ({ event, node }: { event: React.MouseEvent; node: DataNode }) => {
    event.preventDefault();
    const key = String(node.key);
    if (key.startsWith("db:")) {
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "db" });
    } else if (key.startsWith("schema:")) {
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "schema" });
    } else if (key.startsWith("type:")) {
      // key format: type:DB:SCHEMA:KIND
      const objKind = key.split(":")[3];
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "type", objKind });
    } else if (key.startsWith("obj:")) {
      // key format: obj:DB:SCHEMA:KIND:NAME
      const objKind     = key.split(":")[3];
      const objArgs     = (node as any).arguments ?? "";
      const isFinalizer = !!(node as any).isFinalizer;
      const isRootTask  = !!(node as any).isRootTask;
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "obj", objKind, objArgs, isFinalizer, isRootTask });
    } else if (key.startsWith("gitcommits:") || key.startsWith("gitcommit-empty:")) {
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "gitcommits" });
    } else if (key.startsWith("gitdir:")) {
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "gitdir" });
    } else if (key.startsWith("gitfile:")) {
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "gitfile" });
    } else if (key.startsWith("stagedir:")) {
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "stagedir" });
    } else if (key.startsWith("stagefile:")) {
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "stagefile" });
    } else if (key.startsWith("dbtversion:")) {
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "dbtversion" });
    } else if (key.startsWith("dbtdir:")) {
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "dbtdir" });
    } else if (key.startsWith("col:")) {
      const colMeta = {
        dataType: (node as any).colDataType ?? "",
        nullable: !!(node as any).colNullable,
        isPrimaryKey: !!(node as any).colIsPrimaryKey,
        parentKind: (node as any).colParentKind ?? "",
        comment: (node as any).colComment ?? "",
      };
      setCtxMenu({ x: event.clientX, y: event.clientY, nodeKey: key, nodeType: "col", colMeta });
    }
  };

  // Refresh a database's objects, preserving the open tree path AND the scroll
  // position.
  //
  // The naive approach — stripping the whole `db:` subtree — drops every
  // descendant `schema:`/`type:`/`obj:` node from treeData while their keys
  // linger in `expandedKeys`, so Ant Design renders the previously-open path
  // collapsed; the tree also briefly shrinks to nothing, which resets the
  // scroll container to the top (issue #493).
  //
  // Instead, re-fetch the schema list and rebuild the db node's children with
  // `syncDatabaseSchemas`, which keeps the loaded children of currently-open
  // schemas intact (no collapse, no flicker) while picking up new / restored
  // schemas and dropping removed ones, and resets collapsed schemas to childless
  // so they re-fetch on next expand. Then reload each open schema's objects in
  // place. The tree never collapses, so the open path and scroll survive and
  // created / renamed / dropped objects appear where the user is looking.
  //
  // `reveal` (used after a create) force-expands the new object's
  // schema → type path so a brand-new type group opens automatically.
  // Re-run the active account search after a catalog mutation so its results
  // don't show a dropped object (or miss a newly created / renamed one). No-op
  // when no search is active; the backend SHOW … IN ACCOUNT re-query reflects the
  // committed DDL, so callers just fire this after the mutation succeeds.
  const refreshActiveSearch = () => {
    if (searchWasActive.current) setSearchRefreshToken((t) => t + 1);
  };

  const refreshDatabaseByName = async (
    db: string,
    reveal?: { schema: string; kind?: string },
  ) => {
    refreshActiveSearch();
    await ClearObjectCacheForDatabase(db);
    const dbKey = `db:${db}`;

    // Schemas whose loaded children we keep and refresh: every one currently
    // expanded under this db, plus the reveal target (which may not have been
    // expanded before the create).
    const openSchemaKeys = new Set(
      expandedKeys.map(String).filter((k) => k.startsWith(`schema:${db}:`)),
    );
    if (reveal) {
      const revealSchemaKey = `schema:${db}:${reveal.schema}`;
      openSchemaKeys.add(revealSchemaKey);
      const newlyOpen = [dbKey, revealSchemaKey];
      if (reveal.kind) newlyOpen.push(`type:${db}:${reveal.schema}:${reveal.kind}`);
      setExpandedKeys((prev) => {
        const set = new Set(prev.map(String));
        newlyOpen.forEach((k) => set.add(k));
        return Array.from(set) as Key[];
      });
    }

    // If the database node itself isn't open (and we're not revealing into it),
    // nothing is visible to preserve — strip its children so the next expand
    // re-fetches everything, and we're done.
    if (!expandedKeys.includes(dbKey) && !reveal) {
      useObjectStore.getState().clearDatabase(db);
      setTreeData((prev) => clearNodeChildren(prev, dbKey));
      // Catalog changed — drop the editor's cached column/object metadata.
      window.dispatchEvent(new Event("thaw:refresh-diagnostics"));
      return;
    }

    // Capture scroll so we can pin it back if a row-count change nudges it.
    const savedScrollTop = treeScrollRef.current?.scrollTop ?? 0;

    // Re-fetch the schema list so new / restored / dropped schemas are reflected,
    // then rebuild the db node's children without collapsing the open ones.
    let schemaNames: string[];
    try {
      schemaNames = (await ListSchemas(db)) ?? [];
    } catch {
      // Shared / restricted databases (e.g. SNOWFLAKE) don't support SHOW
      // SCHEMAS — treat as empty, matching onLoadData's db branch.
      schemaNames = [];
    }
    useObjectStore.getState().addSchemas(db, schemaNames);
    setTreeData((prev) => syncDatabaseSchemas(prev, dbKey, db, schemaNames, openSchemaKeys));

    // Reload the objects of each open schema in place (fresh data). After the
    // sync above the reveal target exists as a node, so onLoadData populates it.
    // The per-schema reloads are independent (each does its own functional
    // setData) and order-insensitive, so fan the IPCs out in parallel rather
    // than serializing one ListObjects round-trip per open schema.
    const schemaPrefix = `schema:${db}:`;
    await Promise.all(
      Array.from(openSchemaKeys)
        .filter((schemaKey) => schemaNames.includes(schemaKey.slice(schemaPrefix.length)))
        .map((schemaKey) => onLoadData({ key: schemaKey } as DataNode & { children?: DataNode[] })),
    );

    // Catalog was re-fetched — drop the editor's cached column/object metadata so
    // autocomplete/diagnostics reflect the refreshed objects.
    window.dispatchEvent(new Event("thaw:refresh-diagnostics"));

    // Restore scroll after React commits the rebuilt rows. A double rAF makes
    // this deterministic: the first frame lets React flush the batched setData
    // commits, the second runs after layout so scrollTop sticks.
    requestAnimationFrame(() => {
      requestAnimationFrame(() => {
        if (treeScrollRef.current) treeScrollRef.current.scrollTop = savedScrollTop;
      });
    });
  };

  const refreshDatabase = () => {
    if (!ctxMenu) return;
    const db = ctxMenu.nodeKey.slice("db:".length);
    setCtxMenu(null);
    refreshDatabaseByName(db);
  };

  const showDroppedTables = async () => {
    if (!ctxMenu) return;
    // key format: schema:DB:SCHEMA
    const [, db, schema] = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setUndropModal({ db, schema, tables: null, error: null });
    try {
      const tables = await ListDroppedTables(db, schema);
      setUndropModal((prev) => prev ? { ...prev, tables: tables ?? [] } : null);
    } catch (e) {
      setUndropModal((prev) => prev ? { ...prev, tables: [], error: String(e) } : null);
    }
  };

  // undropSchemaObject restores a dropped schema-level object (regular or
  // iceberg table). The UNDROP keyword is chosen from the row's kind so iceberg
  // tables use UNDROP ICEBERG TABLE (a plain UNDROP TABLE would fail on them).
  const undropSchemaObject = async (db: string, schema: string, obj: snowflake.DroppedTable) => {
    const q = (s: string) => `"${s.replace(/"/g, '""')}"`;
    const kind = obj.kind === "ICEBERG TABLE" ? "ICEBERG TABLE" : "TABLE";
    const label = kind === "ICEBERG TABLE" ? "Iceberg table" : "Table";
    const sql = `UNDROP ${kind} ${q(db)}.${q(schema)}.${q(obj.name)};`;
    setUndropModal(null);
    try {
      await ExecDDL(sql);
      message.success(`${label} "${obj.name}" restored`);
      refreshDatabaseByName(db);
    } catch (e) {
      message.error(String(e));
    }
  };

  const showDroppedSchemas = async () => {
    if (!ctxMenu) return;
    const db = ctxMenu.nodeKey.slice("db:".length);
    setCtxMenu(null);
    setUndropSchemasModal({ db, schemas: null, error: null });
    try {
      const schemas = await ListDroppedSchemas(db);
      setUndropSchemasModal((prev) => prev ? { ...prev, schemas: schemas ?? [] } : null);
    } catch (e) {
      setUndropSchemasModal((prev) => prev ? { ...prev, schemas: [], error: String(e) } : null);
    }
  };

  const undropSchema = async (db: string, name: string) => {
    const q = (s: string) => `"${s.replace(/"/g, '""')}"`;
    const sql = `UNDROP SCHEMA ${q(db)}.${q(name)};`;
    setUndropSchemasModal(null);
    try {
      await ExecDDL(sql);
      message.success(`Schema "${name}" restored`);
      refreshDatabaseByName(db);
    } catch (e) {
      message.error(String(e));
    }
  };

  const showDroppedDatabases = async () => {
    setUndropDatabasesModal({ databases: null, error: null });
    try {
      const databases = await ListDroppedDatabases();
      setUndropDatabasesModal((prev) => prev ? { ...prev, databases: databases ?? [] } : null);
    } catch (e) {
      setUndropDatabasesModal((prev) => prev ? { ...prev, databases: [], error: String(e) } : null);
    }
  };

  const undropDatabase = async (name: string) => {
    const q = (s: string) => `"${s.replace(/"/g, '""')}"`;
    const sql = `UNDROP DATABASE ${q(name)};`;
    setUndropDatabasesModal(null);
    try {
      await ExecDDL(sql);
      message.success(`Database "${name}" restored`);
      refreshAllDatabases();
    } catch (e) {
      message.error(String(e));
    }
  };

  const selectTop1000 = () => {
    if (!ctxMenu) return;
    setCtxMenu(null);

    // key format: obj:DB:SCHEMA:KIND:NAME
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const name = nameParts.join(":");
    const sql = `SELECT * FROM "${db}"."${schema}"."${name}" LIMIT 1000;`;

    useQueryStore.getState().executeInNewTab(sql);
  };

  const callProcedure = () => {
    if (!ctxMenu) return;
    const { nodeKey, objArgs = "" } = ctxMenu;
    setCtxMenu(null);
    // key format: obj:DB:SCHEMA:KIND:NAME
    const [, db, schema, , ...nameParts] = nodeKey.split(":");
    const name = nameParts.join(":");
    setCallModal({ db, schema, name, rawArgs: objArgs });
  };

  const selectFunction = () => {
    if (!ctxMenu) return;
    const { nodeKey, objArgs = "" } = ctxMenu;
    setCtxMenu(null);
    const [, db, schema, , ...nameParts] = nodeKey.split(":");
    const name = nameParts.join(":");
    setSelectFunctionModal({ db, schema, name, rawArgs: objArgs });
  };

  const executeNotebook = () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const name = nameParts.join(":");
    setCtxMenu(null);
    setExecuteNotebookModal({ db, schema, name });
  };

  const makeNotebookLive = async () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const name = nameParts.join(":");
    setCtxMenu(null);
    try {
      await MakeNotebookLive(db, schema, name);
      message.success(`Notebook "${name}" is now live.`);
    } catch (e) {
      message.error(`Failed to make notebook live: ${String(e)}`);
    }
  };

  const executeTask = () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const name = nameParts.join(":");
    setCtxMenu(null);
    setExecuteTaskModal({ db, schema, name });
  };

  const openTaskGraph = () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const name = nameParts.join(":");
    setCtxMenu(null);
    setTaskGraphModal({ db, schema, name });
  };

  const openTaskHistory = () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const name = nameParts.join(":");
    setCtxMenu(null);
    setTaskHistoryModal({ db, schema, name, isRoot: !!ctxMenu.isRootTask });
  };

  const openCreateTable = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateTableModal({ db, schema });
  };

  const openCreateStage = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateStageModal({ db, schema });
  };


  const openStageBrowser = () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const name = nameParts.join(":");
    setCtxMenu(null);
    setStageBrowserModal({ db, schema, name });
  };

  const uploadToStage = () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const name = nameParts.join(":");
    setCtxMenu(null);
    setUploadStageModal({ db, schema, name, initialPath: "" });
  };

  const openCreateFileFormat = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateFileFormatModal({ db, schema });
  };

  const openObjectSummaries = () => {
    if (!ctxMenu) return;
    const db = ctxMenu.nodeKey.slice("db:".length);
    setCtxMenu(null);
    setObjectSummariesModal(db);
  };

  const openCreateTask = () => {
    if (!ctxMenu) return;
    // Works for both schema:DB:SCHEMA and type:DB:SCHEMA:KIND keys
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateTaskModal({ db, schema });
  };

  const openCreateSecret = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateSecretModal({ db, schema });
  };

  const openModifySecret = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts[4];
    setCtxMenu(null);
    setModifySecretModal({ db, schema, name });
  };

  const openCreateGitRepository = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateGitRepoModal({ db, schema });
  };

  const openModifyGitRepository = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts[4];
    setCtxMenu(null);
    setModifyGitRepoModal({ db, schema, name });
  };

  const openCreateDbtProject = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateDbtProjectModal({ db, schema });
  };

  const openExecuteDbtProject = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts[4];
    setCtxMenu(null);
    setExecuteDbtProjectModal({ db, schema, name });
  };

  const openModifyDbtProject = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts[4];
    setCtxMenu(null);
    setModifyDbtProjectModal({ db, schema, name });
  };

  const openAddDbtProjectVersion = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts[4];
    setCtxMenu(null);
    setAddDbtProjectVersionModal({ db, schema, name });
  };

  const showDbtProjectVersions = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts[4];
    setCtxMenu(null);
    useQueryStore.getState().executeInNewTab(`SHOW VERSIONS IN DBT PROJECT ${quoteIdent(db)}.${quoteIdent(schema)}.${quoteIdent(name)};`);
  };

  const describeDbtProject = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts[4];
    setCtxMenu(null);
    useQueryStore.getState().executeInNewTab(`DESCRIBE DBT PROJECT ${quoteIdent(db)}.${quoteIdent(schema)}.${quoteIdent(name)};`);
  };

  const openCreatePipe = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreatePipeModal({ db, schema });
  };


  const openRefreshPipe = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    setRefreshPipeModal({ db, schema, name });
  };

  const openPipeCopyHistory = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    setPipeCopyHistoryModal({ db, schema, name });
  };

  const pausePipeExecution = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Pause Pipe Execution",
      content: `Pause execution of pipe "${name}"? Snowpipe will stop ingesting files until resumed.`,
      okText: "Pause",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await AlterPipe(db, schema, name, "SET PIPE_EXECUTION_PAUSED = TRUE");
          contextMsg.success(`Pipe "${name}" paused.`);
        } catch (e) {
          contextMsg.error(`Failed to pause pipe: ${String(e)}`);
        }
      },
    });
  };

  const unpausePipeExecution = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Resume Pipe Execution",
      content: `Resume execution of pipe "${name}"?`,
      okText: "Resume",
      onOk: async () => {
        try {
          await AlterPipe(db, schema, name, "SET PIPE_EXECUTION_PAUSED = FALSE");
          contextMsg.success(`Pipe "${name}" resumed.`);
        } catch (e) {
          contextMsg.error(`Failed to resume pipe: ${String(e)}`);
        }
      },
    });
  };

  const openPipeStatusModal = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    setPipeStatusModal({ db, schema, name });
  };

  const openCreateDynamicTable = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateDynamicTableModal({ db, schema });
  };


  const openDynamicTableRefreshHistory = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setDtRefreshHistoryModal({ db: parts[1], schema: parts[2], name: parts.slice(4).join(":") });
  };

  // Target of a table / dynamic-table context-menu action (the obj node, or a
  // column's parent) plus the ALTER IPC for its kind.
  const alterTarget = () => {
    if (!ctxMenu) return null;
    const kind = (ctxMenu.nodeType === "col" ? ctxMenu.colMeta?.parentKind : ctxMenu.objKind) ?? "TABLE";
    // EXTERNAL TABLE column actions are plain `ALTER TABLE` clauses too.
    const alter = kind === "DYNAMIC TABLE" ? AlterDynamicTable : AlterTable;
    if (ctxMenu.nodeType === "col") {
      const { db, schema, table, column } = parseColKey(ctxMenu.nodeKey);
      setCtxMenu(null);
      return { db, schema, name: table, column, kind, alter };
    }
    const parts = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    return { db: parts[1], schema: parts[2], name: parts.slice(4).join(":"), column: "", kind, alter };
  };

  // ponytail: one confirm/prompt for every ALTER [DYNAMIC] TABLE action. With `input`
  // the dialog carries a text field (or a Select when `options` is given) whose
  // value feeds `clause`; a clause builder that throws keeps the dialog open.
  const alterAction = (a: {
    title: string;
    content?: React.ReactNode;
    input?: { placeholder: string; optional?: boolean; options?: { value: string; label: string }[] };
    clause: (value: string, column: string) => string;
    ok: string;
    done: string;
    danger?: boolean;
    /** Re-fetch the table's columns afterwards even from an obj node (column actions do so anyway). */
    columns?: boolean;
  }) => {
    const t = alterTarget();
    if (!t) return;
    let value = "";
    modal.confirm({
      title: a.title,
      width: a.input ? 480 : undefined,
      content: (
        <div>
          {a.content}
          {a.input && (
            <div style={{ marginTop: a.content ? 8 : 0 }}>
              {a.input.options
                ? <Select style={{ width: "100%" }} showSearch placeholder={a.input.placeholder} options={a.input.options} onChange={(v: string) => { value = v; }} />
                : <Input autoFocus placeholder={a.input.placeholder} onChange={(e) => { value = e.target.value; }} />}
            </div>
          )}
        </div>
      ),
      okText: a.ok,
      okButtonProps: a.danger ? { danger: true } : undefined,
      onOk: async () => {
        let clause: string;
        try {
          if (a.input && !a.input.optional && !value.trim()) throw new Error("A value is required.");
          clause = a.clause(value, t.column);
        } catch (e) {
          contextMsg.error(String(e instanceof Error ? e.message : e));
          return Promise.reject();
        }
        try {
          await t.alter(t.db, t.schema, t.name, clause);
          contextMsg.success(a.done);
          if (t.column || a.columns) refreshTableColumns(t.db, t.schema, t.name, t.kind);
        } catch (e) {
          contextMsg.error(`${a.title} failed: ${String(e)}`);
        }
      },
    });
  };

  const suspendDynamicTable = () => alterAction({
    title: "Suspend Dynamic Table", content: "Suspend automatic refreshes?",
    clause: () => "SUSPEND", ok: "Suspend", done: "Dynamic table suspended.", danger: true,
  });
  const resumeDynamicTable = () => alterAction({
    title: "Resume Dynamic Table", content: "Resume automatic refreshes?",
    clause: () => "RESUME", ok: "Resume", done: "Dynamic table resumed.",
  });
  const refreshDynamicTable = () => alterAction({
    title: "Refresh Dynamic Table", content: "Trigger a manual refresh now?",
    clause: () => "REFRESH", ok: "Refresh", done: "Dynamic table refresh triggered.",
  });
  const refreshDynamicTableCopySession = () => alterAction({
    title: "Refresh Dynamic Table (Copy Session)",
    content: "Trigger a manual refresh that runs in a copy of the current session (current role, secondary roles and session parameters)?",
    clause: () => "REFRESH COPY SESSION", ok: "Refresh", done: "Dynamic table refresh triggered.",
  });
  // Swap a TABLE or DYNAMIC TABLE with a sibling of the same kind.
  const swapTable = async () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...rest] = ctxMenu.nodeKey.split(":");
    const self = rest.join(":");
    const kind = ctxMenu.objKind ?? "DYNAMIC TABLE";
    const label = kind.toLowerCase();
    let siblings: string[] = [];
    try {
      siblings = ((await ListObjects(db, schema)) ?? [])
        .filter((o) => o.kind === kind && o.name !== self).map((o) => o.name);
    } catch { /* fall through to an empty picker */ }
    alterAction({
      title: kind === "TABLE" ? "Swap Table" : "Swap Dynamic Table",
      content: `Exchange the names (and contents) of "${self}" and another ${label} in ${schema}.`,
      input: { placeholder: `${label[0].toUpperCase()}${label.slice(1)} to swap with`, options: siblings.map((n) => ({ value: quoteIdent(n), label: n })) },
      clause: (v) => `SWAP WITH ${v}`, ok: "Swap", done: "Tables swapped.", danger: true,
    });
  };

  // ─── EXTERNAL TABLE — virtual columns (ALTER TABLE … ADD / RENAME COLUMN) ──
  const addExternalTableColumn = () => alterAction({
    title: "Add Column",
    input: { placeholder: "<name> <type> AS (<expr>) — e.g. c1 VARCHAR AS (value:c1::varchar)" },
    clause: tblc.addExternalColumn, ok: "Add", done: "Column added.", columns: true,
  });
  const renameExternalTableColumn = () => alterAction({
    title: "Rename Column", input: { placeholder: "New column name" },
    clause: (v, col) => tblc.renameColumn(col, v), ok: "Rename", done: "Column renamed.",
  });

  // ─── Base TABLE (obj node) — constraints and data metric functions ─────────
  const tableConstraint = (op: "ADD" | "DROP" | "RENAME" | "ALTER") => () => alterAction({
    title: { ADD: "Add Constraint", DROP: "Drop Constraint", RENAME: "Rename Constraint", ALTER: "Alter Constraint" }[op],
    input: { placeholder: {
      ADD: "e.g. CONSTRAINT pk PRIMARY KEY (id) · UNIQUE (a, b) · FOREIGN KEY (cid) REFERENCES cust (id)",
      DROP: "<name> | PRIMARY KEY | UNIQUE (cols) | FOREIGN KEY (cols)  [CASCADE | RESTRICT]",
      RENAME: "<old name> TO <new name>",
      ALTER: "<name> | PRIMARY KEY (cols) …  [NOT] ENFORCED · VALIDATE | NOVALIDATE · RELY | NORELY",
    }[op] },
    clause: { ADD: tblc.addConstraint, DROP: tblc.dropConstraint, RENAME: tblc.renameConstraint, ALTER: tblc.alterConstraint }[op],
    ok: { ADD: "Add", DROP: "Drop", RENAME: "Rename", ALTER: "Alter" }[op], done: "Constraint updated.", danger: op === "DROP",
  });
  const tableDmf = (op: "ADD" | "DROP" | "SUSPEND" | "RESUME") => () => alterAction({
    title: { ADD: "Attach Data Metric Function", DROP: "Detach Data Metric Function", SUSPEND: "Suspend Data Metric Function", RESUME: "Resume Data Metric Function" }[op],
    content: op === "ADD" ? "The table needs a DATA_METRIC_SCHEDULE (Properties) before the function runs." : undefined,
    input: { placeholder: op === "ADD" ? "<function> ON (col, …) [WITHIN GROUP (…)] [FILTER (…)] [EXPECTATION n (expr)] [EXECUTE AS ROLE <role>]" : "<function> ON (col, …)" },
    clause: (v) => op === "ADD" ? tblc.addDataMetricFunction(v) : op === "DROP" ? tblc.dropDataMetricFunction(v) : tblc.modifyDataMetricFunction(v, op),
    ok: { ADD: "Attach", DROP: "Detach", SUSPEND: "Suspend", RESUME: "Resume" }[op], done: "Data metric function updated.", danger: op === "DROP",
  });
  const tableDmfModify = () => alterAction({
    title: "Modify Data Metric Function",
    input: { placeholder: "<function> ON (col, …) ADD | MODIFY | DROP EXPECTATION … · FILTER (…)   or   <function> SET <prop> = <value>" },
    clause: tblc.modifyDataMetricFunctionAction, ok: "Modify", done: "Data metric function updated.",
  });
  const tableDmfSchedule = () => alterAction({
    title: "Data Metric Schedule",
    input: { placeholder: "5 MINUTE · USING CRON 0 8 * * * UTC · TRIGGER_ON_CHANGES (blank to unset)", optional: true },
    clause: tblc.dataMetricSchedule, ok: "Save", done: "Data metric schedule updated.",
  });
  const setDynamicTableClusterBy = () => alterAction({
    title: "Set Clustering Key", input: { placeholder: "Clustering expressions, e.g. region, DATE_TRUNC('day', ts)" },
    clause: dtc.clusterBy, ok: "Set", done: "Clustering key set.",
  });
  const dropDynamicTableClusterBy = () => alterAction({
    title: "Drop Clustering Key", content: "Remove the clustering key?",
    clause: () => "DROP CLUSTERING KEY", ok: "Drop", done: "Clustering key dropped.", danger: true,
  });
  const recluster = (verb: "SUSPEND" | "RESUME") => () => alterAction({
    title: `${verb === "SUSPEND" ? "Suspend" : "Resume"} Recluster`, content: `${verb === "SUSPEND" ? "Suspend" : "Resume"} automatic clustering?`,
    clause: () => `${verb} RECLUSTER`, ok: verb === "SUSPEND" ? "Suspend" : "Resume", done: `Recluster ${verb === "SUSPEND" ? "suspended" : "resumed"}.`,
  });
  const searchOpt = (verb: "ADD" | "DROP" | "SUSPEND" | "RESUME") => () => alterAction({
    title: `${verb[0] + verb.slice(1).toLowerCase()} Search Optimization`,
    content: verb === "ADD" ? "May incur additional storage and compute cost. Leave blank for the whole table." : "Leave blank for the whole table.",
    input: { placeholder: "Optional ON targets, e.g. EQUALITY(c1), SUBSTRING(c2)", optional: true },
    clause: (v) => dtc.searchOptimization(verb, v), ok: verb[0] + verb.slice(1).toLowerCase(),
    done: "Search optimization updated.", danger: verb === "DROP",
  });

  // Column-level (col node under a DYNAMIC TABLE).
  const dtColumnComment = () => alterAction({
    title: "Column Comment", input: { placeholder: "Comment (blank to unset)", optional: true },
    clause: (v, col) => dtc.columnComment(col, v), ok: "Save", done: "Column comment updated.",
  });
  const dtColumnPolicy = (kind: "MASKING" | "PROJECTION") => () => alterAction({
    title: `Set ${kind === "MASKING" ? "Masking" : "Projection"} Policy`,
    input: { placeholder: kind === "MASKING" ? "<policy> [USING (col, cond_col …)] [FORCE]" : "<policy> [FORCE]" },
    clause: (v, col) => kind === "MASKING" ? dtc.columnMaskingPolicy(col, v) : dtc.columnProjectionPolicy(col, v),
    ok: "Set", done: "Policy set.",
  });
  const dtColumnUnsetPolicy = (kind: "MASKING" | "PROJECTION") => () => alterAction({
    title: `Unset ${kind === "MASKING" ? "Masking" : "Projection"} Policy`, content: "Detach the policy from this column?",
    clause: (_, col) => dtc.unsetColumnPolicy(col, kind), ok: "Unset", done: "Policy unset.", danger: true,
  });
  const dtColumnSetTag = () => alterAction({
    title: "Set Column Tag", input: { placeholder: "<tag> = <value>" },
    clause: (v, col) => dtc.columnSetTag(col, v), ok: "Set", done: "Tag set.",
  });
  const dtColumnUnsetTag = () => alterAction({
    title: "Unset Column Tag", input: { placeholder: "<tag>" },
    clause: (v, col) => dtc.columnUnsetTag(col, v), ok: "Unset", done: "Tag unset.", danger: true,
  });

  const openCreateExternalTable = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateExternalTableModal({ db, schema });
  };


  const refreshExternalTable = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Refresh External Table",
      content: `Refresh the file-level metadata of "${name}" now?`,
      okText: "Refresh",
      onOk: async () => {
        try {
          await AlterExternalTable(db, schema, name, "REFRESH");
          contextMsg.success(`External table "${name}" refresh triggered.`);
        } catch (e) {
          contextMsg.error(`Failed to refresh external table: ${String(e)}`);
        }
      },
    });
  };

  const openCreateIcebergTable = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateIcebergTableModal({ db, schema });
  };


  const refreshIcebergTable = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Refresh Iceberg Table",
      content: `Re-sync the metadata of "${name}" from its catalog now? Applies to externally-managed Iceberg tables.`,
      okText: "Refresh",
      onOk: async () => {
        try {
          await AlterIcebergTable(db, schema, name, "REFRESH");
          contextMsg.success(`Iceberg table "${name}" refresh triggered.`);
        } catch (e) {
          contextMsg.error(`Failed to refresh iceberg table: ${String(e)}`);
        }
      },
    });
  };

  const openCreateHybridTable = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateHybridTableModal({ db, schema });
  };


  const openCreateEventTable = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateEventTableModal({ db, schema });
  };


  const openCreateExternalFunction = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateExternalFunctionModal({ db, schema });
  };


  const openCreateDataMetricFunction = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateDataMetricFunctionModal({ db, schema });
  };


  const openCreateMaterializedView = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateMaterializedViewModal({ db, schema });
  };


  const openCreateView = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setCreateViewModal({ db: parts[1], schema: parts[2] });
  };


  const openCreateSequence = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setCreateSequenceModal({ db: parts[1], schema: parts[2] });
  };


  const openCreateStream = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setCreateStreamModal({ db: parts[1], schema: parts[2] });
  };


  const openCreateFunction = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setCreateFunctionModal({ db: parts[1], schema: parts[2] });
  };


  const openCreateProcedure = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setCreateProcedureModal({ db: parts[1], schema: parts[2] });
  };


  const suspendMaterializedView = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Suspend Materialized View",
      content: `Suspend use and maintenance of "${name}"?`,
      okText: "Suspend",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await AlterMaterializedView(db, schema, name, "SUSPEND");
          contextMsg.success(`Materialized view "${name}" suspended.`);
        } catch (e) {
          contextMsg.error(`Failed to suspend materialized view: ${String(e)}`);
        }
      },
    });
  };

  const resumeMaterializedView = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Resume Materialized View",
      content: `Resume use and maintenance of "${name}"?`,
      okText: "Resume",
      onOk: async () => {
        try {
          await AlterMaterializedView(db, schema, name, "RESUME");
          contextMsg.success(`Materialized view "${name}" resumed.`);
        } catch (e) {
          contextMsg.error(`Failed to resume materialized view: ${String(e)}`);
        }
      },
    });
  };

  const openCreateAlert = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateAlertModal({ db, schema });
  };


  const openCreateTag = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateTagModal({ db, schema });
  };


  const openTagManagement = () => {
    setCtxMenu(null);
    openTagManagementView();
  };

  const openManageServices = () => {
    setCtxMenu(null);
    openContainerServicesView("services");
  };

  const openTagReferences = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    const kind = ctxMenu.objKind ?? "";
    const args = ctxMenu.objArgs ?? "";
    setCtxMenu(null);
    setTagRefsModal({ db, schema, name, kind, args });
  };

  const openColumnTagReferences = () => {
    if (!ctxMenu) return;
    const { db, schema, table, column } = parseColKey(ctxMenu.nodeKey);
    const kind = ctxMenu.colMeta?.parentKind ?? "TABLE";
    setCtxMenu(null);
    setTagRefsModal({ db, schema, name: table, kind, column });
  };

  const openSchemaTagReferences = () => {
    if (!ctxMenu) return;
    const [, db, schema] = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setTagRefsModal({ db, schema, name: schema, kind: "SCHEMA" });
  };

  const openDatabaseTagReferences = () => {
    if (!ctxMenu) return;
    const db = ctxMenu.nodeKey.slice("db:".length);
    setCtxMenu(null);
    setTagRefsModal({ db, schema: "", name: db, kind: "DATABASE" });
  };

  const openObjectGrants = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    const kind = ctxMenu.objKind ?? "";
    const args = ctxMenu.objArgs ?? "";
    setCtxMenu(null);
    setGrantsModal({ objectType: kind, database: db, schema, name, args, rawName: "" });
  };

  const openSchemaGrants = () => {
    if (!ctxMenu) return;
    const [, db, schema] = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setGrantsModal({ objectType: "SCHEMA", database: db, schema, name: "", args: "", rawName: "" });
  };

  const openDatabaseGrants = () => {
    if (!ctxMenu) return;
    const db = ctxMenu.nodeKey.slice("db:".length);
    setCtxMenu(null);
    setGrantsModal({ objectType: "DATABASE", database: db, schema: "", name: "", args: "", rawName: "" });
  };

  const openCreateMaskingPolicy = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateMaskingPolicyModal({ db, schema });
  };


  const openCreatePasswordPolicy = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreatePasswordPolicyModal({ db, schema });
  };


  const openCreateSessionPolicy = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateSessionPolicyModal({ db, schema });
  };


  const openCreateAggregationPolicy = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateAggregationPolicyModal({ db, schema });
  };


  const openCreateProjectionPolicy = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateProjectionPolicyModal({ db, schema });
  };


  const openCreateAuthenticationPolicy = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateAuthenticationPolicyModal({ db, schema });
  };


  const openCreatePackagesPolicy = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreatePackagesPolicyModal({ db, schema });
  };


  const openCreateRowAccessPolicy = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateRowAccessPolicyModal({ db, schema });
  };


  const openCreateJoinPolicy = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateJoinPolicyModal({ db, schema });
  };


  const openCreatePrivacyPolicy = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreatePrivacyPolicyModal({ db, schema });
  };


  const openCreateStorageLifecyclePolicy = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateStorageLifecyclePolicyModal({ db, schema });
  };


  const openCreateNetworkRule = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateNetworkRuleModal({ db, schema });
  };


  const openCreateImageRepository = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateImageRepositoryModal({ db, schema });
  };


  const openCreateModel = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateModelModal({ db, schema });
  };


  const openCreateModelMonitor = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateModelMonitorModal({ db, schema });
  };


  const openCreateDataset = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateDatasetModal({ db, schema });
  };


  const suspendModelMonitor = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Suspend Model Monitor",
      content: `Suspend monitoring for "${name}"?`,
      okText: "Suspend",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await AlterModelMonitor(db, schema, name, "SUSPEND");
          contextMsg.success(`Model monitor "${name}" suspended.`);
        } catch (e) {
          contextMsg.error(`Failed to suspend model monitor: ${String(e)}`);
        }
      },
    });
  };

  const resumeModelMonitor = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Resume Model Monitor",
      content: `Resume monitoring for "${name}"?`,
      okText: "Resume",
      onOk: async () => {
        try {
          await AlterModelMonitor(db, schema, name, "RESUME");
          contextMsg.success(`Model monitor "${name}" resumed.`);
        } catch (e) {
          contextMsg.error(`Failed to resume model monitor: ${String(e)}`);
        }
      },
    });
  };

  const openCreateCortexSearchService = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateCortexSearchModal({ db, schema });
  };


  const openCreateAgent = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateAgentModal({ db, schema });
  };


  const openCreateExternalAgent = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateExternalAgentModal({ db, schema });
  };


  const openCreateMCPServer = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateMCPServerModal({ db, schema });
  };


  const openCreateSemanticView = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateSemanticViewModal({ db, schema });
  };


  const openCreateService = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateServiceModal({ db, schema });
  };


  const openSnapshotModal = (mode: "create" | "restore") => () => {
    if (!ctxMenu) return;
    const [, db, schema] = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setSnapshotModal({ mode, db, schema });
  };

  const openCreateGateway = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateGatewayModal({ db, schema });
  };


  const openCreateContact = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateContactModal({ db, schema });
  };


  const openCreateStreamlit = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateStreamlitModal({ db, schema });
  };

  const openDeployStreamlit = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setDeployStreamlitModal({ db, schema });
  };

  // Redeploy an existing app from a local folder: opens the deploy modal fixed to
  // the selected STREAMLIT object with OR REPLACE enforced (snapshot semantics).
  const openRedeployStreamlit = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    setDeployStreamlitModal({ db, schema, name });
  };


  const openCreateNotebook = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setCreateNotebookModal({ db, schema });
  };

  const suspendService = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Suspend Service",
      content: `Suspend "${name}"? Snowflake shuts down and deletes its containers until the service is resumed.`,
      okText: "Suspend",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await AlterService(db, schema, name, "SUSPEND");
          contextMsg.success(`Service "${name}" suspended.`);
        } catch (e) {
          contextMsg.error(`Failed to suspend service: ${String(e)}`);
        }
      },
    });
  };

  const resumeService = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Resume Service",
      content: `Resume "${name}"? Snowflake recreates its containers from the service spec.`,
      okText: "Resume",
      onOk: async () => {
        try {
          await AlterService(db, schema, name, "RESUME");
          contextMsg.success(`Service "${name}" resumed.`);
        } catch (e) {
          contextMsg.error(`Failed to resume service: ${String(e)}`);
        }
      },
    });
  };

  const suspendAlert = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Suspend Alert",
      content: `Suspend scheduled evaluation of "${name}"?`,
      okText: "Suspend",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await AlterAlert(db, schema, name, "SUSPEND");
          contextMsg.success(`Alert "${name}" suspended.`);
        } catch (e) {
          contextMsg.error(`Failed to suspend alert: ${String(e)}`);
        }
      },
    });
  };

  const resumeAlert = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Resume Alert",
      content: `Resume scheduled evaluation of "${name}"?`,
      okText: "Resume",
      onOk: async () => {
        try {
          await AlterAlert(db, schema, name, "RESUME");
          contextMsg.success(`Alert "${name}" resumed.`);
        } catch (e) {
          contextMsg.error(`Failed to resume alert: ${String(e)}`);
        }
      },
    });
  };

  const executeAlert = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts.slice(4).join(":");
    setCtxMenu(null);
    modal.confirm({
      title: "Execute Alert",
      content: `Run an immediate evaluation of "${name}" now?`,
      okText: "Execute",
      onOk: async () => {
        try {
          await ExecuteAlert(db, schema, name);
          contextMsg.success(`Alert "${name}" executed.`);
        } catch (e) {
          contextMsg.error(`Failed to execute alert: ${String(e)}`);
        }
      },
    });
  };

  const openCommitFilterModal = () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    let db: string, schema: string, name: string;
    if (ctxMenu.nodeKey.startsWith("obj:")) {
      db = parts[1];
      schema = parts[2];
      name = parts[4];
    } else {
      db = parts[1];
      schema = parts[2];
      name = parts[3];
    }
    setCtxMenu(null);
    setGitCommitFilterModal({ db, schema, name });
  };

  const clearGitCommitFilter = async () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts[3];
    const nodeKey = ctxMenu.nodeKey;
    setCtxMenu(null);
    await SetGitCommitFilter(db, schema, name, "");
    setTreeData((prev) => clearNodeChildren(prev, nodeKey.startsWith("gitcommit-empty") ? `gitcommits:${db}:${schema}:${name}` : nodeKey));
    message.success("Commit filter cleared");
  };

  const refreshTreeNode = () => {
    if (!ctxMenu) return;
    const key = ctxMenu.nodeKey;
    setCtxMenu(null);
    setTreeData((prev) => clearNodeChildren(prev, key));
  };

  const viewGitFileContent = async () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const repoName = parts[3];
    const filePath = parts.slice(4).join(":");
    setCtxMenu(null);
    const hide = message.loading(`Reading ${filePath}…`, 0);
    try {
      const content = await GetGitFileContent(db, schema, repoName, filePath);
      useQueryStore.getState().loadInNewTab(content);
    } catch (e) {
      message.error(String(e));
    } finally {
      hide();
    }
  };

  const executeGitFile = async () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const repoName = parts[3];
    const filePath = parts.slice(4).join(":");
    setCtxMenu(null);
    const hide = message.loading(`Executing ${filePath}…`, 0);
    try {
      await ExecuteGitFile(db, schema, repoName, filePath);
      message.success(`${filePath} executed successfully`);
    } catch (e) {
      message.error(String(e));
    } finally {
      hide();
    }
  };


  // --- Stage file action handlers ---

  const executeStageFile = async () => {
    const k = parseStageOrDbtKey(ctxMenu);
    if (!k) return;
    setCtxMenu(null);
    const hide = message.loading(`Executing ${k.path}…`, 0);
    try {
      await ExecuteStageFile(k.db, k.schema, k.name, k.path);
      message.success(`${k.path} executed successfully`);
    } catch (e) {
      message.error(String(e));
    } finally {
      hide();
    }
  };

  const downloadStageFile = async () => {
    const k = parseStageOrDbtKey(ctxMenu);
    if (!k) return;
    setCtxMenu(null);
    const localPath = await PickDirectory();
    if (!localPath) return;
    const stageRef = `@${quoteIdent(k.db)}.${quoteIdent(k.schema)}.${quoteIdent(k.name)}/${k.path}`;
    const hide = message.loading(`Downloading ${k.path}…`, 0);
    try {
      await DownloadFileFromStage(stageRef, localPath, 4, "");
      message.success(`Downloaded ${k.path} successfully.`);
    } catch (e) {
      message.error(`Failed to download file: ${String(e)}`);
    } finally {
      hide();
    }
  };

  const deleteStageFile = () => {
    const k = parseStageOrDbtKey(ctxMenu);
    if (!k) return;
    const fileKey = ctxMenu!.nodeKey;
    setCtxMenu(null);
    const stageRef = `@${quoteIdent(k.db)}.${quoteIdent(k.schema)}.${quoteIdent(k.name)}/${k.path}`;
    modal.confirm({
      title: "Delete Stage File",
      content: `Are you sure you want to delete ${k.path}?`,
      okText: "Delete",
      okButtonProps: { danger: true },
      onOk: async () => {
        const hide = message.loading(`Deleting ${k.path}…`, 0);
        try {
          await RemoveStageFiles(stageRef, "");
          message.success(`${k.path} deleted.`);
          setTreeData((prev) => removeNode(prev, fileKey));
        } catch (e) {
          message.error(`Failed to delete: ${String(e)}`);
        } finally {
          hide();
        }
      },
    });
  };

  const uploadToStageDir = () => {
    const k = parseStageOrDbtKey(ctxMenu);
    if (!k) return;
    const nodeKey = ctxMenu!.nodeKey;
    setCtxMenu(null);
    setUploadStageModal({ db: k.db, schema: k.schema, name: k.name, initialPath: k.path, nodeKey });
  };

  // Re-fetch a stage directory's contents so a freshly uploaded file appears
  // without collapsing the node. Falls back to clearing children so the next
  // expand re-fetches. Used as the upload modal's onSuccess for the dir flow.
  const refreshStageDir = async (db: string, schema: string, name: string, path: string, nodeKey: string) => {
    try {
      const entries = await ListStageEntries(db, schema, name, path);
      const nodes = buildEntryNodes(db, schema, name, entries ?? [], "stagedir", "stagefile");
      setTreeData((prev) => updateNode(prev, nodeKey, nodes.length ? nodes : [emptyChildNode(nodeKey)]));
    } catch (e) {
      console.error("Failed to refresh directory after upload:", e);
      setTreeData((prev) => clearNodeChildren(prev, nodeKey));
    }
  };

  // --- DBT Project file action handlers ---

  const fetchGitRepository = async () => {
    if (!ctxMenu) return;
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    const name = parts[4];
    setCtxMenu(null);
    const q = (s: string) => `"${s.replace(/"/g, '""')}"`;
    const sql = `ALTER GIT REPOSITORY ${q(db)}.${q(schema)}.${q(name)} FETCH;`;
    const hide = message.loading("Fetching repository…", 0);
    try {
      const { ExecDDL } = await import("../../../bindings/thaw/internal/app/objectsservice");
      await ExecDDL(sql);
      hide();
      message.success("Repository fetched successfully");
    } catch (err) {
      hide();
      message.error(String(err));
    }
  };

  const openTaskStatuses = () => {
    if (!ctxMenu) return;
    // key format: type:DB:SCHEMA:KIND
    const parts = ctxMenu.nodeKey.split(":");
    const db = parts[1];
    const schema = parts[2];
    setCtxMenu(null);
    setTaskStatusesModal({ db, schema });
  };

  const viewDependencies = () => {
    if (!ctxMenu) return;
    const { nodeKey, objKind = "", objArgs = "" } = ctxMenu;
    setCtxMenu(null);
    // key format: obj:DB:SCHEMA:KIND:NAME
    const [, db, schema, , ...nameParts] = nodeKey.split(":");
    const name = nameParts.join(":");
    setDepsModal({ db, schema, kind: objKind, name, args: objArgs });
  };

  // Hands the databases off to the DDL export dialog (owned by QueryPage, the
  // same one Tools → Export Database DDL… opens) with them pre-selected, so the
  // output directory, filters, path template and warehouse can be reviewed
  // before anything is written.
  const openDdlExport = (databases: string[]) => {
    window.dispatchEvent(new CustomEvent("thaw:export-ddl", { detail: { databases } }));
  };

  const exportDatabase = () => {
    if (!ctxMenu) return;
    const db = ctxMenu.nodeKey.slice("db:".length);
    setCtxMenu(null);
    openDdlExport([db]);
  };

  const loadERDiagram = async (db: string) => {
    const hide = message.loading(`Loading ER diagram for ${db}…`, 0);
    try {
      const data = await GetERDiagramData(db);
      hide();
      setErModal({ database: db, data });
    } catch (e) {
      hide();
      if (isNoActiveWarehouseError(e)) {
        requestWarehouseAndRetry(() => { void loadERDiagram(db); });
        return;
      }
      message.error(String(e));
    }
  };

  const generateERDiagram = async () => {
    if (!ctxMenu) return;
    const db = ctxMenu.nodeKey.slice("db:".length);
    setCtxMenu(null);
    await loadERDiagram(db);
  };

  const deleteObject = () => {
    if (!ctxMenu) return;
    const { nodeKey, objKind = "", objArgs = "" } = ctxMenu;
    setCtxMenu(null);

    // key format: obj:DB:SCHEMA:KIND:NAME
    const [, db, schema, , ...nameParts] = nodeKey.split(":");
    const name = nameParts.join(":");

    const q = (s: string) => `"${s.replace(/"/g, '""')}"`;
    const fullName = `${q(db)}.${q(schema)}.${q(name)}`;

    let sql: string;
    switch (objKind) {
      case "TABLE":       sql = `DROP TABLE ${fullName};`; break;
      case "VIEW":        sql = `DROP VIEW ${fullName};`; break;
      case "DYNAMIC TABLE": sql = `DROP DYNAMIC TABLE ${fullName};`; break;
      case "EXTERNAL TABLE": sql = `DROP EXTERNAL TABLE ${fullName};`; break;
      case "ICEBERG TABLE": sql = `DROP ICEBERG TABLE ${fullName};`; break;
      // Hybrid tables have no DROP HYBRID TABLE statement — they are dropped via
      // DROP TABLE (which defaults to RESTRICT for hybrid tables).
      case "HYBRID TABLE": sql = `DROP TABLE ${fullName};`; break;
      // Event tables share the standard TABLE commands — there is no
      // DROP EVENT TABLE statement, so they are dropped via DROP TABLE.
      case "EVENT TABLE": sql = `DROP TABLE ${fullName};`; break;
      case "MATERIALIZED VIEW": sql = `DROP MATERIALIZED VIEW ${fullName};`; break;
      case "ALERT":       sql = `DROP ALERT ${fullName};`; break;
      case "TAG":         sql = `DROP TAG ${fullName};`; break;
      case "MASKING POLICY": sql = `DROP MASKING POLICY ${fullName};`; break;
      case "ROW ACCESS POLICY": sql = `DROP ROW ACCESS POLICY ${fullName};`; break;
      case "JOIN POLICY": sql = `DROP JOIN POLICY ${fullName};`; break;
      case "PRIVACY POLICY": sql = `DROP PRIVACY POLICY ${fullName};`; break;
      case "STORAGE LIFECYCLE POLICY": sql = `DROP STORAGE LIFECYCLE POLICY ${fullName};`; break;
      case "PASSWORD POLICY": sql = `DROP PASSWORD POLICY ${fullName};`; break;
      case "SESSION POLICY": sql = `DROP SESSION POLICY ${fullName};`; break;
      case "AGGREGATION POLICY": sql = `DROP AGGREGATION POLICY ${fullName};`; break;
      case "PROJECTION POLICY": sql = `DROP PROJECTION POLICY ${fullName};`; break;
      case "AUTHENTICATION POLICY": sql = `DROP AUTHENTICATION POLICY ${fullName};`; break;
      case "PACKAGES POLICY": sql = `DROP PACKAGES POLICY ${fullName};`; break;
      case "NETWORK RULE": sql = `DROP NETWORK RULE ${fullName};`; break;
      case "IMAGE REPOSITORY": sql = `DROP IMAGE REPOSITORY ${fullName};`; break;
      case "MODEL":       sql = `DROP MODEL ${fullName};`; break;
      case "MODEL MONITOR": sql = `DROP MODEL MONITOR ${fullName};`; break;
      case "DATASET":     sql = `DROP DATASET ${fullName};`; break;
      case "CORTEX SEARCH SERVICE": sql = `DROP CORTEX SEARCH SERVICE ${fullName};`; break;
      case "AGENT":       sql = `DROP AGENT ${fullName};`; break;
      case "EXTERNAL AGENT": sql = `DROP EXTERNAL AGENT ${fullName};`; break;
      case "MCP SERVER":  sql = `DROP MCP SERVER ${fullName};`; break;
      case "SEMANTIC VIEW": sql = `DROP SEMANTIC VIEW ${fullName};`; break;
      case "SERVICE":     sql = `DROP SERVICE ${fullName};`; break;
      case "GATEWAY":     sql = `DROP GATEWAY ${fullName};`; break;
      case "CONTACT":     sql = `DROP CONTACT ${fullName};`; break;
      case "STREAMLIT":   sql = `DROP STREAMLIT ${fullName};`; break;
      case "SEQUENCE":    sql = `DROP SEQUENCE ${fullName};`; break;
      case "STAGE":       sql = `DROP STAGE ${fullName};`; break;
      case "STREAM":      sql = `DROP STREAM ${fullName};`; break;
      case "TASK":        sql = `DROP TASK ${fullName};`; break;
      case "FILE FORMAT": sql = `DROP FILE FORMAT ${fullName};`; break;
      case "PIPE":        sql = `DROP PIPE ${fullName};`; break;
      case "FUNCTION":    sql = `DROP FUNCTION ${fullName}(${objArgs});`; break;
      // External functions have no DROP EXTERNAL FUNCTION statement — they are
      // dropped via DROP FUNCTION with the argument signature.
      case "EXTERNAL FUNCTION": sql = `DROP FUNCTION ${fullName}(${objArgs});`; break;
      // Data metric functions have no DROP DATA METRIC FUNCTION statement — they
      // are dropped via DROP FUNCTION with the TABLE argument signature.
      case "DATA METRIC FUNCTION": sql = `DROP FUNCTION ${fullName}(${objArgs});`; break;
      case "PROCEDURE":   sql = `DROP PROCEDURE ${fullName}(${objArgs});`; break;
      default:            sql = `DROP ${objKind} ${fullName};`;
    }

    modal.confirm({
      title: `Drop ${objKind.toLowerCase()} "${name}"?`,
      content: `This will permanently delete ${db}.${schema}.${name}. This action cannot be undone.`,
      okText: "Drop",
      okType: "danger",
      cancelText: "Cancel",
      onOk: async () => {
        try {
          await ExecDDL(sql);
          message.success(`Dropped ${objKind.toLowerCase()} "${name}"`);
          refreshDatabaseByName(db);
        } catch (e) {
          message.error(String(e));
        }
      },
    });
  };

  const deleteTaskGraph = () => {
    if (!ctxMenu) return;
    const { nodeKey } = ctxMenu;
    setCtxMenu(null);
    // key format: obj:DB:SCHEMA:KIND:NAME
    const [, db, schema, , ...nameParts] = nodeKey.split(":");
    const name = nameParts.join(":");
    modal.confirm({
      title: `Delete task graph "${name}"?`,
      content: `This will suspend and permanently drop "${name}" and all its child tasks. This action cannot be undone.`,
      okText: "Delete Graph",
      okType: "danger",
      cancelText: "Cancel",
      onOk: async () => {
        try {
          await DropTaskTree(db, schema, name);
          refreshDatabaseByName(db);
        } catch (e) {
          message.error(String(e));
        }
      },
    });
  };

  const dropDatabaseNode = async () => {
    if (!ctxMenu) return;
    const db = ctxMenu.nodeKey.slice("db:".length);
    setCtxMenu(null);
    // The retention lookup is a round trip to Snowflake and the confirmation can't
    // open until it lands, so say the click registered rather than leaving the UI
    // silent (and inviting a second click).
    const hide = message.loading(`Checking Time Travel retention for "${db}"…`, 0);
    let retentionDays = 1;
    try {
      retentionDays = await GetDatabaseRetentionDays(db);
    } catch {
      // fall back to default; non-fatal
    } finally {
      hide();
    }
    const retentionNote = retentionDays > 0
      ? `This action can be undone within the ${retentionDays}-day Time Travel retention window.`
      : "No Time Travel retention is configured. This action cannot be undone.";
    let dropMode = "CASCADE";
    modal.confirm({
      title: `Drop database "${db}"?`,
      content: (
        <div>
          <p style={{ marginBottom: 8 }}>
            This will permanently drop <strong>{db}</strong> and all its schemas and objects.
          </p>
          <p style={{ marginBottom: 12, color: retentionDays > 0 ? "var(--text-muted)" : "#cf222e" }}>
            {retentionNote}
          </p>
          <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
            <span>Mode:</span>
            <Select
              defaultValue="CASCADE"
              style={{ width: 120 }}
              onChange={(v: string) => { dropMode = v; }}
              options={[
                { value: "CASCADE", label: "CASCADE" },
                { value: "RESTRICT", label: "RESTRICT" },
              ]}
            />
          </div>
        </div>
      ),
      okText: "Drop",
      okType: "danger",
      cancelText: "Cancel",
      onOk: async () => {
        try {
          await DropDatabase(db, dropMode);
          useObjectStore.getState().removeDatabase(db);
          setTreeData((prev) => prev.filter((n) => n.key !== `db:${db}`));
          refreshActiveSearch();
        } catch (e) {
          contextMsg.error(String(e));
        }
      },
    });
  };

  const dropSchemaNode = async () => {
    if (!ctxMenu) return;
    // key format: schema:DB:SCHEMA
    const [, db, schema] = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    let retentionDays = 1;
    try {
      retentionDays = await GetSchemaRetentionDays(db, schema);
    } catch {
      // fall back to default; non-fatal
    }
    const retentionNote = retentionDays > 0
      ? `This action can be undone within the ${retentionDays}-day Time Travel retention window.`
      : "No Time Travel retention is configured. This action cannot be undone.";
    let dropMode = "CASCADE";
    modal.confirm({
      title: `Drop schema "${db}.${schema}"?`,
      content: (
        <div>
          <p style={{ marginBottom: 8 }}>
            This will permanently drop <strong>{db}.{schema}</strong> and all its objects.
          </p>
          <p style={{ marginBottom: 12, color: retentionDays > 0 ? "var(--text-muted)" : "#cf222e" }}>
            {retentionNote}
          </p>
          <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
            <span>Mode:</span>
            <Select
              defaultValue="CASCADE"
              style={{ width: 120 }}
              onChange={(v: string) => { dropMode = v; }}
              options={[
                { value: "CASCADE", label: "CASCADE" },
                { value: "RESTRICT", label: "RESTRICT" },
              ]}
            />
          </div>
        </div>
      ),
      okText: "Drop",
      okType: "danger",
      cancelText: "Cancel",
      onOk: async () => {
        try {
          await DropSchema(db, schema, dropMode);
          useObjectStore.getState().removeSchema(db, schema);
          setTreeData((prev) => removeNode(prev, `schema:${db}:${schema}`));
          refreshActiveSearch();
        } catch (e) {
          contextMsg.error(String(e));
        }
      },
    });
  };

  const renameObject = () => {
    if (!ctxMenu) return;
    const { nodeKey, objKind = "" } = ctxMenu;
    setCtxMenu(null);
    // key format: obj:DB:SCHEMA:KIND:NAME
    const [, db, schema, , ...nameParts] = nodeKey.split(":");
    const oldName = nameParts.join(":");
    setRenameModal({ db, schema, kind: objKind, oldName, newName: oldName, caseSensitive: false });
    setRenameQiic(false);
    GetQuotedIdentifiersIgnoreCase().then((v) => setRenameQiic(v ?? false)).catch(() => {});
  };

  const executeRename = async () => {
    if (!renameModal) return;
    const { db, schema, kind, oldName, newName, caseSensitive } = renameModal;
    const trimmed = newName.trim();
    if (!trimmed || trimmed === oldName) {
      setRenameModal(null);
      return;
    }
    const q = (s: string) => `"${s.replace(/"/g, '""')}"`;
    const fullOld = `${q(db)}.${q(schema)}.${q(oldName)}`;
    const fullNew = `${q(db)}.${q(schema)}.${identToken(trimmed, caseSensitive)}`;

    let sql: string;
    switch (kind) {
      case "TABLE":       sql = `ALTER TABLE ${fullOld} RENAME TO ${fullNew};`; break;
      case "VIEW":        sql = `ALTER VIEW ${fullOld} RENAME TO ${fullNew};`; break;
      case "DYNAMIC TABLE": sql = `ALTER DYNAMIC TABLE ${fullOld} RENAME TO ${fullNew};`; break;
      case "ICEBERG TABLE": sql = `ALTER ICEBERG TABLE ${fullOld} RENAME TO ${fullNew};`; break;
      // Hybrid tables are renamed through the plain TABLE grammar (no ALTER
      // HYBRID TABLE statement).
      case "HYBRID TABLE": sql = `ALTER TABLE ${fullOld} RENAME TO ${fullNew};`; break;
      // Event tables are renamed through the plain TABLE grammar (no ALTER
      // EVENT TABLE statement).
      case "EVENT TABLE": sql = `ALTER TABLE ${fullOld} RENAME TO ${fullNew};`; break;
      case "MATERIALIZED VIEW": sql = `ALTER MATERIALIZED VIEW ${fullOld} RENAME TO ${fullNew};`; break;
      case "SEQUENCE":    sql = `ALTER SEQUENCE ${fullOld} RENAME TO ${fullNew};`; break;
      case "STAGE":       sql = `ALTER STAGE ${fullOld} RENAME TO ${fullNew};`; break;
      case "STREAM":      sql = `ALTER STREAM ${fullOld} RENAME TO ${fullNew};`; break;
      case "TASK":        sql = `ALTER TASK ${fullOld} RENAME TO ${fullNew};`; break;
      case "FILE FORMAT": sql = `ALTER FILE FORMAT ${fullOld} RENAME TO ${fullNew};`; break;
      case "PIPE":        sql = `ALTER PIPE ${fullOld} RENAME TO ${fullNew};`; break;
      default:            sql = `ALTER ${kind} ${fullOld} RENAME TO ${fullNew};`;
    }

    setRenameModal(null);
    try {
      await ExecDDL(sql);
      message.success(`Renamed "${oldName}" to "${trimmed}"`);
      await refreshDatabaseByName(db, { schema, kind });
    } catch (e) {
      message.error(String(e));
    }
  };

  // ── Column context menu handlers ──────────────────────────────────────────

  // Refresh only the columns of a specific table (surgical — no full DB refresh).
  const refreshTableColumns = (db: string, schema: string, table: string, kind = "TABLE") => {
    // `kind` is the obj: key segment (TABLE, DYNAMIC TABLE, EXTERNAL TABLE, …).
    const tableKey = `obj:${db}:${schema}:${kind}:${table}`;
    setTreeData((prev) => clearNodeChildren(prev, tableKey));
  };

  // Helper to parse col: key → { db, schema, table, column }
  const parseColKey = (key: string) => {
    // key format: col:DB:SCHEMA:TABLE:COLUMN
    const [, db, schema, table, ...colParts] = key.split(":");
    return { db, schema, table, column: colParts.join(":") };
  };

  const openAddColumnModal = () => {
    if (!ctxMenu) return;
    // Can be called from TABLE obj: node or col: node
    if (ctxMenu.nodeType === "obj") {
      const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
      setCtxMenu(null);
      setAddColumnModal({ db, schema, table: nameParts.join(":") });
    } else if (ctxMenu.nodeType === "col") {
      const { db, schema, table } = parseColKey(ctxMenu.nodeKey);
      setCtxMenu(null);
      setAddColumnModal({ db, schema, table });
    }
  };

  // Multi-selected columns of the right-clicked column's table (just that column
  // when it isn't part of a column selection).
  const dropColumnTargets = (): string[] => {
    if (!ctxMenu) return [];
    const { db, schema, table, column } = parseColKey(ctxMenu.nodeKey);
    if (bulkTarget !== "col") return [column];
    const prefix = `col:${db}:${schema}:${table}:`;
    return Array.from(selectedNodeKeys).filter((k) => k.startsWith(prefix)).map((k) => parseColKey(k).column);
  };

  const dropColumn = () => {
    if (!ctxMenu) return;
    const { db, schema, table } = parseColKey(ctxMenu.nodeKey);
    const cols = dropColumnTargets();
    // External tables have no CASCADE / RESTRICT in the grammar.
    const external = ctxMenu.colMeta?.parentKind === "EXTERNAL TABLE";
    if (cols.length > 1) clearNodeSelection();
    const list = cols.map((c) => `"${c}"`).join(", ");
    alterAction({
      title: cols.length > 1 ? `Drop ${cols.length} columns?` : `Drop column ${list}?`,
      content: `This will permanently remove ${list} from ${db}.${schema}.${table}. This action cannot be undone.`,
      // CASCADE / RESTRICT is only documented for a single-column DROP.
      input: cols.length > 1 || external ? undefined : {
        placeholder: "Dependent constraints: default", optional: true,
        options: [{ value: "CASCADE", label: "CASCADE — also drop dependent foreign keys" }, { value: "RESTRICT", label: "RESTRICT — fail if referenced" }],
      },
      clause: (v) => tblc.dropColumns(cols, v as "" | "CASCADE" | "RESTRICT"),
      ok: "Drop", done: cols.length > 1 ? `Dropped ${cols.length} columns.` : `Dropped column ${list}.`, danger: true,
    });
  };

  const openColumnProperties = () => {
    if (!ctxMenu) return;
    const { db, schema, table, column } = parseColKey(ctxMenu.nodeKey);
    const m = ctxMenu.colMeta;
    setCtxMenu(null);
    setColumnPropertiesModal({
      db, schema, table, column,
      parentKind: m?.parentKind ?? "TABLE",
      initial: {
        dataType: m?.dataType ?? "VARCHAR",
        nullable: m?.nullable ?? true,
        isPrimaryKey: m?.isPrimaryKey ?? false,
        comment: m?.comment ?? "",
      },
    });
  };

  const insertColumnName = () => {
    if (!ctxMenu) return;
    const { column } = parseColKey(ctxMenu.nodeKey);
    setCtxMenu(null);
    insertAtCursor(quoteIdent(column));
  };

  const openTimeTravelModal = async () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const name = nameParts.join(":");
    setCtxMenu(null);

    const maxTs = Math.floor(Date.now() / 1000);
    const defaultMin = maxTs - 86400; // 1 day fallback while loading
    setTimeTravelModal({ db, schema, name, retentionDays: null, minTs: defaultMin, maxTs, selectedTs: maxTs - 3600 });

    try {
      const days = await GetTableRetentionDays(db, schema, name);
      const retentionDays = Math.max(days, 1);
      const minTs = maxTs - retentionDays * 86400;
      setTimeTravelModal((prev) =>
        prev ? { ...prev, retentionDays, minTs, selectedTs: Math.max(prev.selectedTs, minTs) } : null,
      );
    } catch {
      setTimeTravelModal((prev) => prev ? { ...prev, retentionDays: 1 } : null);
    }
  };

  const executeTimeTravel = () => {
    if (!timeTravelModal) return;
    const { db, schema, name, selectedTs } = timeTravelModal;
    setTimeTravelModal(null);
    const q = (s: string) => `"${s.replace(/"/g, '""')}"`;
    const sql = `SELECT * FROM ${q(db)}.${q(schema)}.${q(name)} AT(TIMESTAMP => TO_TIMESTAMP_NTZ(${selectedTs})) LIMIT 1000;`;
    useQueryStore.getState().executeInNewTab(sql);
  };

  const openNotebookFromSnowflake = async () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const name = nameParts.join(":");
    setCtxMenu(null);
    try {
      const content = await FetchNotebookContent(db, schema, name);
      useQueryStore.getState().openNotebookUnsaved(name, content);
    } catch (e) {
      message.error(`Failed to open notebook: ${String(e)}`);
    }
  };

  const openExportModal = () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const table = nameParts.join(":");
    setCtxMenu(null);
    setExportModal({ db, schema, table });
  };

  const openImportModal = () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const table = nameParts.join(":");
    setCtxMenu(null);
    setImportModal({ db, schema, table });
  };

  const openInsertRowModal = () => {
    if (!ctxMenu) return;
    const [, db, schema, , ...nameParts] = ctxMenu.nodeKey.split(":");
    const table = nameParts.join(":");
    setCtxMenu(null);
    setInsertRowModal({ db, schema, table });
  };

  const openSchemaExportModal = () => {
    if (!ctxMenu) return;
    const [, db, schema] = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setExportModal({ db, schema, table: "" });
  };

  const openSchemaImportModal = () => {
    if (!ctxMenu) return;
    const [, db, schema] = ctxMenu.nodeKey.split(":");
    setCtxMenu(null);
    setImportModal({ db, schema, table: "" });
  };

  const openBackupSets = () => {
    if (!ctxMenu) return;
    const { nodeKey, nodeType } = ctxMenu;
    setCtxMenu(null);
    if (nodeType === "db") {
      const db = nodeKey.slice("db:".length);
      setBackupSetsModal({ scopeType: "DATABASE", db, schema: "", table: "" });
    } else if (nodeType === "schema") {
      const [, db, schema] = nodeKey.split(":");
      setBackupSetsModal({ scopeType: "SCHEMA", db, schema, table: "" });
    } else {
      // obj — TABLE
      const [, db, schema, , ...nameParts] = nodeKey.split(":");
      const table = nameParts.join(":");
      setBackupSetsModal({ scopeType: "TABLE", db, schema, table });
    }
  };

  const insertFullName = () => {
    if (!ctxMenu) return;
    const { nodeKey, nodeType } = ctxMenu;
    setCtxMenu(null);
    const q = (s: string) => `"${s.replace(/"/g, '""')}"`;
    if (nodeType === "db") {
      const db = nodeKey.slice("db:".length);
      insertAtCursor(q(db));
    } else if (nodeType === "schema") {
      const [, db, schema] = nodeKey.split(":");
      insertAtCursor(`${q(db)}.${q(schema)}`);
    } else {
      // key format: obj:DB:SCHEMA:KIND:NAME
      const [, db, schema, , ...nameParts] = nodeKey.split(":");
      const name = nameParts.join(":");
      insertAtCursor(`${q(db)}.${q(schema)}.${q(name)}`);
    }
  };

  const viewDefinition = async () => {
    if (!ctxMenu) return;
    const { nodeKey, objArgs = "" } = ctxMenu;
    setCtxMenu(null);

    // key format: obj:db:schema:kind:name
    const [, db, schema, kind, ...nameParts] = nodeKey.split(":");
    const name = nameParts.join(":");

    setDdlModal({ title: `${kind}: ${db}.${schema}.${name}`, src: "", loading: true, error: null });
    try {
      const src = await GetObjectDDL(db, schema, kind, name, objArgs);
      setDdlModal((prev) => (prev ? { ...prev, src, loading: false } : null));
    } catch (e) {
      setDdlModal((prev) => (prev ? { ...prev, error: String(e), loading: false } : null));
    }
  };

  // ── Properties dispatch ──────────────────────────────────────────────────────
  // The ONE kind → Properties-modal mapping (#921). Every sidebar Properties menu
  // item reaches it through viewProperties, and so does anything outside the
  // sidebar that dispatches `thaw:open-object-properties` (the editor's
  // context menu) — the modal state stays owned here, so nothing needs a store.
  // A kind with no dedicated modal falls through to the generic read-only list.
  const openObjectProperties = async (o: {
    kind: string; db: string; schema: string; name: string;
    args?: string; isFinalizer?: boolean; readOnly?: boolean;
  }) => {
    const { kind, db, schema, name } = o;
    const p = { db, schema, name };
    const args = o.args ?? "";
    switch (kind) {
      // Databases / schemas / tasks get dedicated editable modals (ALTER options).
      // INFORMATION_SCHEMA opens the schema modal read-only (no ALTER controls, no
      // Danger zone) rather than offering edits Snowflake always rejects.
      case "DATABASE":                 return setDbPropsModal({ db, name });
      case "SCHEMA":                   return setSchemaPropsModal({ ...p, readOnly: o.readOnly });
      case "TASK":                     return setTaskPropsModal({ ...p, isFinalizer: o.isFinalizer });
      case "STAGE":                    return setStagePropertiesModal(p);
      case "PIPE":                     return setPipePropsModal(p);
      case "DYNAMIC TABLE":            return setDynamicTablePropsModal(p);
      case "EXTERNAL TABLE":           return setExternalTablePropsModal(p);
      case "ICEBERG TABLE":            return setIcebergTablePropsModal(p);
      case "HYBRID TABLE":             return setHybridTablePropsModal(p);
      case "EVENT TABLE":              return setEventTablePropsModal(p);
      case "MATERIALIZED VIEW":        return setMaterializedViewPropsModal(p);
      case "VIEW":                     return setViewPropsModal(p);
      case "SEQUENCE":                 return setSequencePropsModal(p);
      case "STREAM":                   return setStreamPropsModal(p);
      case "ALERT":                    return setAlertPropsModal(p);
      case "TAG":                      return setTagPropsModal(p);
      case "MASKING POLICY":           return setMaskingPolicyPropsModal(p);
      case "PASSWORD POLICY":          return setPasswordPolicyPropsModal(p);
      case "SESSION POLICY":           return setSessionPolicyPropsModal(p);
      case "AGGREGATION POLICY":       return setAggregationPolicyPropsModal(p);
      case "PROJECTION POLICY":        return setProjectionPolicyPropsModal(p);
      case "AUTHENTICATION POLICY":    return setAuthenticationPolicyPropsModal(p);
      case "PACKAGES POLICY":          return setPackagesPolicyPropsModal(p);
      case "ROW ACCESS POLICY":        return setRowAccessPolicyPropsModal(p);
      case "JOIN POLICY":              return setJoinPolicyPropsModal(p);
      case "PRIVACY POLICY":           return setPrivacyPolicyPropsModal(p);
      case "STORAGE LIFECYCLE POLICY": return setStorageLifecyclePolicyPropsModal(p);
      case "NETWORK RULE":             return setNetworkRulePropsModal(p);
      case "IMAGE REPOSITORY":         return setImageRepositoryPropsModal(p);
      case "MODEL":                    return setModelPropsModal(p);
      case "MODEL MONITOR":            return setModelMonitorPropsModal(p);
      case "DATASET":                  return setDatasetPropsModal(p);
      case "CORTEX SEARCH SERVICE":    return setCortexSearchPropsModal(p);
      case "AGENT":                    return setAgentPropsModal(p);
      case "EXTERNAL AGENT":           return setExternalAgentPropsModal(p);
      case "MCP SERVER":               return setMCPServerPropsModal(p);
      case "SEMANTIC VIEW":            return setSemanticViewPropsModal(p);
      case "SERVICE":                  return setServicePropsModal(p);
      case "GATEWAY":                  return setGatewayPropsModal(p);
      case "SNAPSHOT":                 return setSnapshotPropsModal(p);
      case "CONTACT":                  return setContactPropsModal(p);
      case "STREAMLIT":                return setStreamlitPropsModal(p);
      // The callable kinds need the argument signature to resolve the overload
      // for DESCRIBE / ALTER.
      case "FUNCTION":                 return setFunctionPropsModal({ ...p, args });
      case "PROCEDURE":                return setProcedurePropsModal({ ...p, args });
      case "EXTERNAL FUNCTION":        return setExternalFunctionPropsModal({ ...p, args });
      case "DATA METRIC FUNCTION":     return setDataMetricFunctionPropsModal({ ...p, args });
    }

    const tableContext = kind === "TABLE" ? { db, schema, table: name } : undefined;
    setPropsModal({ title: `Properties: ${kind} — ${db}.${schema}.${name}`, rows: null, error: null, tableContext });
    try {
      const rows = await GetObjectProperties(db, schema, kind, name);
      setPropsModal((prev) => prev ? { ...prev, rows: rows ?? [] } : null);
    } catch (e) {
      setPropsModal((prev) => prev ? { ...prev, rows: [], error: String(e) } : null);
    }
  };

  // Outside-the-sidebar entry point for the dispatch above: the SQL editor's
  // "Properties…" context-menu item resolves the identifier under the click and
  // fires this event with {kind, db, schema, name}. A ref keeps the listener
  // registered once while always calling the current render's closure.
  const openObjectPropertiesRef = useRef(openObjectProperties);
  openObjectPropertiesRef.current = openObjectProperties;
  useEffect(() => {
    const onOpenProps = (e: Event) => { void openObjectPropertiesRef.current((e as CustomEvent).detail); };
    window.addEventListener("thaw:open-object-properties", onOpenProps);
    return () => window.removeEventListener("thaw:open-object-properties", onOpenProps);
  }, []);

  // Consume validated `thaw://object/...` deep-link navigation requests queued
  // in deepLinkStore (works even when the left sidebar was collapsed and had
  // to be unhidden before Sidebar mounted). Strictly read-only: expands the
  // tree path best-effort and opens Properties (never executes or mutates).
  const pendingObjectTarget = useDeepLinkStore((s) => s.pendingObjectTarget);
  useEffect(() => {
    if (!pendingObjectTarget) return;
    useDeepLinkStore.getState().consumeObjectNavigation(pendingObjectTarget.seq);

    const { kind, db, schema, name } = pendingObjectTarget;
    const keysToExpand: string[] = [];
    let targetNodeKey = "";
    if (kind === "DATABASE") {
      targetNodeKey = `db:${db}`;
      keysToExpand.push(targetNodeKey);
    } else if (kind === "SCHEMA") {
      targetNodeKey = `schema:${db}:${schema}`;
      keysToExpand.push(`db:${db}`, targetNodeKey);
    } else {
      targetNodeKey = `obj:${db}:${schema}:${kind}:${name}`;
      keysToExpand.push(`db:${db}`, `schema:${db}:${schema}`, `type:${db}:${schema}:${kind}`);
    }
    setExpandedKeys((prev) => {
      const next = new Set(prev.map(String));
      keysToExpand.forEach((k) => next.add(k));
      return Array.from(next) as Key[];
    });
    if (targetNodeKey) {
      setSelectedNodeKeys(new Set([targetNodeKey]));
    }

    // NOTEBOOK opts out of generic GetObjectProperties (NoPropertiesQuery) and
    // must never be auto-opened/executed from a link — reveal in tree only.
    if (kind === "NOTEBOOK") {
      message.info(`Located NOTEBOOK ${db}.${schema}.${name} in Object Browser.`);
      return;
    }

    void openObjectPropertiesRef.current(pendingObjectTarget);
  }, [pendingObjectTarget]);

  const copyThawLink = () => {
    if (!ctxMenu) return;
    const { nodeKey, nodeType, objKind = "", objArgs } = ctxMenu;
    setCtxMenu(null);
    const account = useConnectionStore.getState().params?.account ?? "";
    let link: string | null = null;
    if (nodeType === "db") {
      const db = nodeKey.slice("db:".length);
      link = buildObjectDeepLink({ kind: "DATABASE", database: db, name: db, account });
    } else if (nodeType === "schema") {
      const [, db, schema] = nodeKey.split(":");
      link = buildObjectDeepLink({ kind: "SCHEMA", database: db, schema, name: schema, account });
    } else if (nodeType === "obj") {
      const [, db, schema, , ...nameParts] = nodeKey.split(":");
      link = buildObjectDeepLink({
        kind: objKind,
        database: db,
        schema,
        name: nameParts.join(":"),
        args: objArgs,
        account,
      });
    }
    if (!link) {
      message.error("Could not build a Thaw link for this object.");
      return;
    }
    ClipboardSetText(link).then(() => message.success("Thaw link copied to clipboard"));
  };

  const viewProperties = () => {
    if (!ctxMenu) return;
    const { nodeKey, nodeType, objKind = "", objArgs, isFinalizer } = ctxMenu;
    setCtxMenu(null);

    if (nodeType === "db") {
      const db = nodeKey.slice("db:".length);
      void openObjectProperties({ kind: "DATABASE", db, schema: "", name: db });
      return;
    }
    if (nodeType === "schema") {
      // key format: schema:DB:SCHEMA
      const [, db, schema] = nodeKey.split(":");
      void openObjectProperties({ kind: "SCHEMA", db, schema, name: schema, readOnly: isInfoSchema(nodeKey) });
      return;
    }
    // key format: obj:DB:SCHEMA:KIND:NAME
    const [, db, schema, , ...nameParts] = nodeKey.split(":");
    void openObjectProperties({ kind: objKind, db, schema, name: nameParts.join(":"), args: objArgs, isFinalizer });
  };

  const selectObjForComparison = () => {
    if (!ctxMenu) return;
    const { nodeKey, objKind = "", objArgs = "" } = ctxMenu;
    const [, db, schema, kind, ...nameParts] = nodeKey.split(":");
    const name = nameParts.join(":");
    const k = kind || objKind;
    setCtxMenu(null);
    selectForComp({
      category: "obj",
      label:    `${k}: ${db}.${schema}.${name}`,
      db, schema, kind: k, name, args: objArgs,
    });
    message.success(`Selected for comparison: ${name}`);
  };

  const compareObjWith = () => {
    if (!ctxMenu) return;
    const { nodeKey, objKind = "", objArgs = "" } = ctxMenu;
    const [, db, schema, kind, ...nameParts] = nodeKey.split(":");
    const name = nameParts.join(":");
    const k = kind || objKind;
    setCtxMenu(null);
    compareWith({
      category: "obj",
      label:    `${k}: ${db}.${schema}.${name}`,
      db, schema, kind: k, name, args: objArgs,
    });
  };

  const selectForInsertTarget = () => {
    if (!ctxMenu) return;
    const { nodeKey } = ctxMenu;
    const [, db, schema, , ...nameParts] = nodeKey.split(":");
    const name = nameParts.join(":");
    setCtxMenu(null);
    setInsertTarget({ db, schema, name });
    message.success(`Selected as insert target: ${name}`);
  };

  const selectAsInsertSource = () => {
    if (!ctxMenu) return;
    const { nodeKey } = ctxMenu;
    const [, db, schema, , ...nameParts] = nodeKey.split(":");
    const name = nameParts.join(":");
    setCtxMenu(null);
    addInsertSource({ db, schema, name });
  };

  const addSelectedAsInsertSources = () => {
    selectedNodeKeys.forEach((key) => {
      const parts  = key.split(":");
      const db     = parts[1];
      const schema = parts[2];
      const name   = parts.slice(4).join(":");
      addInsertSource({ db, schema, name });
    });
    clearNodeSelection();
    setCtxMenu(null);
  };

  const deleteSelectedObjects = () => {
    const items = Array.from(selectedNodeKeys).map((key) => {
      const parts = key.split(":");
      return {
        key,
        db:   parts[1],
        schema: parts[2],
        kind: parts[3],
        name: parts.slice(4).join(":"),
        args: selectedNodeArgs.get(key) ?? "",
      };
    });
    clearNodeSelection();
    setCtxMenu(null);

    const q = (s: string) => `"${s.replace(/"/g, '""')}"`;
    const buildDropSql = (db: string, schema: string, kind: string, name: string, args: string): string => {
      const fullName = `${q(db)}.${q(schema)}.${q(name)}`;
      switch (kind) {
        case "TABLE":       return `DROP TABLE ${fullName};`;
        case "VIEW":        return `DROP VIEW ${fullName};`;
        case "DYNAMIC TABLE": return `DROP DYNAMIC TABLE ${fullName};`;
        case "EXTERNAL TABLE": return `DROP EXTERNAL TABLE ${fullName};`;
        case "ICEBERG TABLE": return `DROP ICEBERG TABLE ${fullName};`;
        case "HYBRID TABLE": return `DROP TABLE ${fullName};`;
        case "EVENT TABLE": return `DROP TABLE ${fullName};`;
        case "MATERIALIZED VIEW": return `DROP MATERIALIZED VIEW ${fullName};`;
        case "ALERT":       return `DROP ALERT ${fullName};`;
        case "TAG":         return `DROP TAG ${fullName};`;
        case "MASKING POLICY": return `DROP MASKING POLICY ${fullName};`;
        case "ROW ACCESS POLICY": return `DROP ROW ACCESS POLICY ${fullName};`;
        case "JOIN POLICY": return `DROP JOIN POLICY ${fullName};`;
        case "PRIVACY POLICY": return `DROP PRIVACY POLICY ${fullName};`;
        case "STORAGE LIFECYCLE POLICY": return `DROP STORAGE LIFECYCLE POLICY ${fullName};`;
        case "PASSWORD POLICY": return `DROP PASSWORD POLICY ${fullName};`;
        case "SESSION POLICY": return `DROP SESSION POLICY ${fullName};`;
        case "AGGREGATION POLICY": return `DROP AGGREGATION POLICY ${fullName};`;
        case "PROJECTION POLICY": return `DROP PROJECTION POLICY ${fullName};`;
        case "AUTHENTICATION POLICY": return `DROP AUTHENTICATION POLICY ${fullName};`;
        case "PACKAGES POLICY": return `DROP PACKAGES POLICY ${fullName};`;
        case "NETWORK RULE": return `DROP NETWORK RULE ${fullName};`;
        case "IMAGE REPOSITORY": return `DROP IMAGE REPOSITORY ${fullName};`;
        case "MODEL":       return `DROP MODEL ${fullName};`;
        case "MODEL MONITOR": return `DROP MODEL MONITOR ${fullName};`;
        case "DATASET":     return `DROP DATASET ${fullName};`;
        case "CORTEX SEARCH SERVICE": return `DROP CORTEX SEARCH SERVICE ${fullName};`;
        case "AGENT":       return `DROP AGENT ${fullName};`;
        case "EXTERNAL AGENT": return `DROP EXTERNAL AGENT ${fullName};`;
        case "MCP SERVER":  return `DROP MCP SERVER ${fullName};`;
        case "SEMANTIC VIEW": return `DROP SEMANTIC VIEW ${fullName};`;
        case "SERVICE":     return `DROP SERVICE ${fullName};`;
        case "GATEWAY":     return `DROP GATEWAY ${fullName};`;
        case "CONTACT":     return `DROP CONTACT ${fullName};`;
        case "STREAMLIT":   return `DROP STREAMLIT ${fullName};`;
        case "SEQUENCE":    return `DROP SEQUENCE ${fullName};`;
        case "STAGE":       return `DROP STAGE ${fullName};`;
        case "STREAM":      return `DROP STREAM ${fullName};`;
        case "TASK":        return `DROP TASK ${fullName};`;
        case "FILE FORMAT": return `DROP FILE FORMAT ${fullName};`;
        case "PIPE":        return `DROP PIPE ${fullName};`;
        case "FUNCTION":    return `DROP FUNCTION ${fullName}(${args});`;
        case "EXTERNAL FUNCTION": return `DROP FUNCTION ${fullName}(${args});`;
        case "DATA METRIC FUNCTION": return `DROP FUNCTION ${fullName}(${args});`;
        case "PROCEDURE":   return `DROP PROCEDURE ${fullName}(${args});`;
        default:            return `DROP ${kind} ${fullName};`;
      }
    };

    modal.confirm({
      title: `Drop ${items.length} objects?`,
      content: (
        <div>
          <p style={{ marginBottom: 8 }}>This will permanently drop the following objects. This action cannot be undone.</p>
          <ul style={{ margin: 0, paddingLeft: 20, maxHeight: 200, overflowY: "auto" }}>
            {items.map((item) => (
              <li key={item.key} style={{ fontFamily: "monospace", fontSize: 12 }}>
                {item.kind}: {item.db}.{item.schema}.{item.name}
              </li>
            ))}
          </ul>
        </div>
      ),
      okText: "Drop All",
      okType: "danger",
      cancelText: "Cancel",
      onOk: async () => {
        const affectedDbs = new Set<string>();
        let failed = 0;
        for (const item of items) {
          try {
            await ExecDDL(buildDropSql(item.db, item.schema, item.kind, item.name, item.args));
            affectedDbs.add(item.db);
          } catch (e) {
            failed++;
            message.error(`Failed to drop ${item.kind.toLowerCase()} "${item.name}": ${String(e)}`);
          }
        }
        // Every batch closes with one summary, all-failed included — the per-item
        // error toasts can stack past the top of the screen on a long selection.
        if (failed === 0) {
          message.success(`Dropped ${items.length} object${items.length > 1 ? "s" : ""}`);
        } else if (failed < items.length) {
          message.warning(`Dropped ${items.length - failed} of ${items.length} objects`);
        } else {
          message.error(`Dropped 0 of ${items.length} objects`);
        }
        affectedDbs.forEach((db) => refreshDatabaseByName(db));
      },
    });
  };

  // Names of the multi-selected databases.
  const selectedDatabaseNames = (): string[] =>
    Array.from(selectedNodeKeys)
      .filter((key) => key.startsWith("db:"))
      .map((key) => key.slice("db:".length));

  const exportSelectedDatabases = () => {
    const dbs = selectedDatabaseNames();
    clearNodeSelection();
    setCtxMenu(null);
    openDdlExport(dbs);
  };

  const dropSelectedDatabases = async () => {
    const dbs = selectedDatabaseNames();
    clearNodeSelection();
    setCtxMenu(null);
    // Time Travel retention is per database, so each one gets its own note —
    // a zero-retention database in the list is an irreversible drop. One round
    // trip per database, so a large selection is a visible pause before the
    // confirmation appears: hold a loading toast until they all land.
    const hide = message.loading(`Checking Time Travel retention for ${dbs.length} databases…`, 0);
    const retentions = await Promise.all(dbs.map(async (db) => {
      try {
        return await GetDatabaseRetentionDays(db);
      } catch {
        return 1; // fall back to default; non-fatal
      }
    }));
    hide();
    let dropMode = "CASCADE";
    modal.confirm({
      title: `Drop ${dbs.length} databases?`,
      content: (
        <div>
          <p style={{ marginBottom: 8 }}>
            This will permanently drop the following databases and every schema and object inside them.
          </p>
          <ul style={{ margin: "0 0 12px", paddingLeft: 20, maxHeight: 200, overflowY: "auto" }}>
            {dbs.map((db, i) => (
              <li key={db} style={{ fontFamily: "monospace", fontSize: 12 }}>
                {db}
                <span style={{ color: retentions[i] > 0 ? "var(--text-muted)" : "#cf222e" }}>
                  {retentions[i] > 0
                    ? ` — undoable within ${retentions[i]} day${retentions[i] > 1 ? "s" : ""}`
                    : " — no Time Travel retention, cannot be undone"}
                </span>
              </li>
            ))}
          </ul>
          <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
            <span>Mode:</span>
            <Select
              defaultValue="CASCADE"
              style={{ width: 120 }}
              onChange={(v: string) => { dropMode = v; }}
              options={[
                { value: "CASCADE", label: "CASCADE" },
                { value: "RESTRICT", label: "RESTRICT" },
              ]}
            />
          </div>
        </div>
      ),
      okText: "Drop All",
      okType: "danger",
      cancelText: "Cancel",
      onOk: async () => {
        let failed = 0;
        for (const db of dbs) {
          try {
            await DropDatabase(db, dropMode);
            useObjectStore.getState().removeDatabase(db);
            setTreeData((prev) => prev.filter((n) => n.key !== `db:${db}`));
          } catch (e) {
            failed++;
            contextMsg.error(`Failed to drop database "${db}": ${String(e)}`);
          }
        }
        if (failed === 0) {
          contextMsg.success(`Dropped ${dbs.length} databases`);
        } else if (failed < dbs.length) {
          contextMsg.warning(`Dropped ${dbs.length - failed} of ${dbs.length} databases`);
        } else {
          contextMsg.error(`Dropped 0 of ${dbs.length} databases`);
        }
        refreshActiveSearch();
      },
    });
  };

  // ── Render ──────────────────────────────────────────────────────────────────

  const menuItem = (label: string, icon: React.ReactNode, onClick: () => void, color?: string, disabled?: boolean, disabledReason?: string) => {
    const el = (
      <div
        style={{
          display: "flex", alignItems: "center", gap: 8, padding: "6px 14px", fontSize: 13,
          cursor: disabled ? "default" : "pointer",
          color: disabled ? "var(--text-muted)" : (color ?? "var(--text)"),
          opacity: disabled ? 0.45 : 1,
        }}
        onMouseEnter={(e) => { if (!disabled) e.currentTarget.style.background = "var(--border)"; }}
        onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
        onClick={disabled ? undefined : onClick}
      >
        {icon}
        {label}
      </div>
    );
    // A disabled item's tooltip lives inside the deepest open panel; when that
    // panel opened leftward (near the screen edge) a right-placed tooltip would
    // point back over the menu, so mirror it to the panel's direction.
    const tooltipPlacement = submenuDirs[submenuDirs.length - 1] === "left" ? "left" : "right";
    return disabled && disabledReason
      ? <Tooltip title={disabledReason} placement={tooltipPlacement} mouseEnterDelay={0.4}>{el}</Tooltip>
      : el;
  };

  // A menu item that reveals a cascading submenu on hover.
  // Uses a 150 ms hide-delay so the mouse can travel into the submenu panel
  // without it disappearing.
  const applyOpenSub = (depth: number, key: string, dir: "left" | "right") => {
    setSubmenuPath((p) => [...p.slice(0, depth), key]);
    setSubmenuDirs((d) => { const nd = d.slice(0, depth); nd[depth] = dir; return nd; });
  };
  const showSub = (depth: number, key: string, triggerEl: HTMLElement) => {
    if (submenuTimer.current) clearTimeout(submenuTimer.current);
    if (submenuOpenTimer.current) clearTimeout(submenuOpenTimer.current);
    const rect = triggerEl.getBoundingClientRect();
    let dir: "left" | "right" = window.innerWidth - rect.right >= 160 ? "right" : "left";
    // Once a parent panel has flipped left (near the right screen edge), keep
    // deeper levels opening left too — otherwise a nested panel computed purely
    // from its own (now left-shifted) trigger would open right, back over the
    // parent panel and overlap it.
    if (depth > 0 && submenuDirs[depth - 1] === "left") dir = "left";
    // If a different sibling is already open at this depth, defer the swap so a
    // diagonal cursor path into the open sub-panel (passing over sibling rows)
    // doesn't collapse it out from under the cursor. Entering the open panel
    // cancels this pending swap via cancelHide.
    if (submenuPath[depth] !== undefined && submenuPath[depth] !== key) {
      submenuOpenTimer.current = setTimeout(() => applyOpenSub(depth, key, dir), 220);
    } else {
      applyOpenSub(depth, key, dir);
    }
  };
  // Callback ref: clamp a submenu panel into the viewport after it lays out.
  // Passed inline so it re-runs on every render (React invokes a fresh callback
  // ref each render), keeping the clamp correct as nested levels re-render. The
  // panel defaults to top:0 (aligned with its trigger, growing down); we prefer
  // that and only shift up as much as needed, falling back to a scroll cap when
  // the menu is taller than the viewport.
  const clampSubPanel = (el: HTMLDivElement | null) => {
    if (!el) return;
    const pad = 8;
    const vh = window.innerHeight;
    el.style.maxHeight = "";
    el.style.overflowY = "";
    el.style.top = "0px";
    const triggerTop = el.getBoundingClientRect().top;
    const fullH = el.scrollHeight;
    if (fullH <= vh - 2 * pad) {
      // Fits in the viewport: keep the natural (trigger-aligned) top but clamp it
      // into [pad, vh - pad - fullH] so it overruns neither the bottom nor the top
      // (the latter when the trigger row is scrolled above the visible area).
      const top = Math.max(pad, Math.min(triggerTop, vh - pad - fullH));
      el.style.top = `${top - triggerTop}px`;
    } else {
      el.style.top = `${pad - triggerTop}px`; // taller than viewport — pin & scroll
      el.style.maxHeight = `${vh - 2 * pad}px`;
      el.style.overflowY = "auto";
    }
  };
  const hideSub = (depth: number) => {
    if (submenuTimer.current) clearTimeout(submenuTimer.current);
    if (submenuOpenTimer.current) clearTimeout(submenuOpenTimer.current);
    submenuTimer.current = setTimeout(() => setSubmenuPath((p) => p.slice(0, depth)), 150);
  };
  const cancelHide = () => {
    if (submenuTimer.current) clearTimeout(submenuTimer.current);
    if (submenuOpenTimer.current) clearTimeout(submenuOpenTimer.current);
  };

  const menuItemSub = (label: string, icon: React.ReactNode, subKey: string, children: React.ReactNode, depth: number = 0) => {
    const open = submenuPath[depth] === subKey;
    const dir = submenuDirs[depth] ?? "right";
    return (
      <div style={{ position: "relative" }} onMouseEnter={(e) => showSub(depth, subKey, e.currentTarget)} onMouseLeave={() => hideSub(depth)}>
        <div
          style={{ display: "flex", alignItems: "center", justifyContent: "space-between", padding: "6px 14px", fontSize: 13, cursor: "default", color: "var(--text)", background: open ? "var(--border)" : "transparent" }}
          onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
          onMouseLeave={(e) => (e.currentTarget.style.background = open ? "var(--border)" : "transparent")}
        >
          <span style={{ display: "flex", alignItems: "center", gap: 8 }}>{icon}{label}</span>
          <RightOutlined style={{ fontSize: 9, opacity: 0.5, marginLeft: 12 }} />
        </div>
        {open && (
          <div
            ref={clampSubPanel}
            style={{ position: "absolute", top: 0, ...(dir === "right" ? { left: "100%" } : { right: "100%" }), background: "var(--bg-overlay)", border: "1px solid var(--border)", borderRadius: 6, boxShadow: "0 4px 16px rgba(0,0,0,0.5)", minWidth: 160, zIndex: 10000 }}
            onMouseEnter={cancelHide}
            onMouseLeave={() => hideSub(depth)}
          >
            {children}
          </div>
        )}
      </div>
    );
  };

  return (
    <div style={{ padding: "8px 4px" }}>
      <div style={{ display: "flex", alignItems: "center", padding: "0 4px 0 8px", marginBottom: treeCollapsed ? 4 : 8, gap: 2 }}>
        <div
          style={{ display: "flex", alignItems: "center", gap: 4, cursor: "pointer", flex: 1, padding: "2px 4px", borderRadius: 4 }}
          onClick={() => setTreeCollapsed((c) => !c)}
          onMouseEnter={(e) => (e.currentTarget.style.background = "var(--border)")}
          onMouseLeave={(e) => (e.currentTarget.style.background = "transparent")}
        >
          {treeCollapsed
            ? <CaretRightFilled style={{ fontSize: 9, color: "var(--text-muted)" }} />
            : <CaretDownFilled style={{ fontSize: 9, color: "var(--text-muted)" }} />
          }
          <Text style={{ fontSize: 11, color: "var(--text)", textTransform: "uppercase", letterSpacing: "0.08em" }}>
            Objects
          </Text>
        </div>
        <Tooltip title="Show dropped databases">
          <Button
            type="text"
            size="small"
            icon={<RollbackOutlined style={{ fontSize: 11 }} />}
            onClick={showDroppedDatabases}
            style={{ height: 20, padding: "0 4px", minWidth: 0, color: "var(--text-muted)" }}
          />
        </Tooltip>
        <Tooltip title="Create database">
          <Button
            type="text"
            size="small"
            icon={<PlusOutlined style={{ fontSize: 11 }} />}
            onClick={() => setCreateDbOpen(true)}
            style={{ height: 20, padding: "0 4px", minWidth: 0, color: "var(--text-muted)" }}
          />
        </Tooltip>
        <Tooltip title="Refresh all databases">
          <Button
            type="text"
            size="small"
            icon={<ReloadOutlined style={{ fontSize: 11 }} />}
            loading={loading}
            onClick={refreshAllDatabases}
            style={{ height: 20, padding: "0 4px", minWidth: 0, color: "var(--text-muted)" }}
          />
        </Tooltip>
      </div>

      {!treeCollapsed && !isConnected && (
        <div style={{ padding: "24px 16px", textAlign: "center", color: "var(--text-muted)" }}>
          <DisconnectOutlined style={{ fontSize: 24, marginBottom: 8, display: "block", margin: "0 auto 8px" }} />
          <div style={{ fontSize: 13, marginBottom: 12 }}>Not connected to Snowflake</div>
          <Button size="small" type="primary" onClick={() => window.dispatchEvent(new Event("thaw:connect"))}>
            Connect to browse objects
          </Button>
        </div>
      )}

      {!treeCollapsed && isConnected && (
        <div ref={treeScrollRef} style={{ height: treeHeight, overflow: "auto" }}>
          <div style={{ padding: "0 8px 8px", display: "flex", flexDirection: "column", gap: 4 }}>
            <Input
              ref={searchInputRef}
              size="small"
              placeholder={regexMode ? "Search objects (regex)…" : "Filter objects…"}
              prefix={<SearchOutlined style={{ color: "var(--text-muted)", fontSize: 11 }} />}
              status={searchPredicate.regexError ? "error" : undefined}
              allowClear
              value={searchQuery}
              // Teardown on clear is handled by the searchActive effect, which
              // leaves treeData (the user's own expansion) intact — finding 5.
              onChange={(e) => setSearchQuery(e.target.value)}
              suffix={
                <Space size={2}>
                  <Tooltip title="Match case">
                    <Button
                      size="small"
                      type={caseSensitive ? "primary" : "text"}
                      onClick={() => setCaseSensitive((v) => !v)}
                      style={{ height: 18, minWidth: 0, padding: "0 4px", fontSize: 11, lineHeight: "16px" }}
                    >
                      Aa
                    </Button>
                  </Tooltip>
                  <Tooltip title="Use regular expression">
                    <Button
                      size="small"
                      type={regexMode ? "primary" : "text"}
                      onClick={() => setRegexMode((v) => !v)}
                      style={{ height: 18, minWidth: 0, padding: "0 4px", fontSize: 11, lineHeight: "16px" }}
                    >
                      .*
                    </Button>
                  </Tooltip>
                </Space>
              }
              style={{ fontSize: 12 }}
            />
            {searchPredicate.regexError && (
              <Text type="danger" style={{ fontSize: 10 }}>
                Invalid regex — matching literally
              </Text>
            )}
            <Select
              size="small"
              mode="multiple"
              allowClear
              placeholder="Select object type(s) to search"
              value={kindFilter}
              onChange={(v) => setKindFilter(v)}
              options={KIND_FILTER_OPTIONS}
              maxTagCount="responsive"
              style={{ width: "100%", fontSize: 12 }}
              popupMatchSelectWidth={260}
            />
          </div>

          {loading && <Spin size="small" style={{ display: "block", margin: "16px auto" }} />}

          {/* The account-wide search is independent of the loaded tree, so its
              results/spinner render even before databases have been listed. */}
          {!loaded && !loading && !searchEngaged && (
            <div style={{ padding: "16px 12px" }}>
              <Text type="secondary" style={{ cursor: "pointer", fontSize: 12 }} onClick={loadDatabases}>
                Click to load databases
              </Text>
            </div>
          )}

          {loaded && treeData.length === 0 && !searchEngaged && <Empty description="No databases" imageStyle={{ height: 40 }} />}

          {/* A search runs only once ≥1 object type is chosen — prompt when the
              user has typed but not yet picked a type. */}
          {needsKindSelection && (
            <div style={{ padding: "12px", fontSize: 12, color: "var(--text-muted)" }}>
              Select at least one object type to search
            </div>
          )}

          {searchActive && displayData.length === 0 && searchSettling && (
            <div style={{ padding: "12px", fontSize: 12, color: "var(--text-muted)", display: "flex", alignItems: "center", gap: 8 }}>
              <Spin size="small" /> Searching…
            </div>
          )}

          {searchActive && displayData.length === 0 && !searchSettling && (
            <div style={{ padding: "12px", fontSize: 12, color: "var(--text-muted)" }}>
              {searchQuery ? <>No objects match &quot;{searchQuery}&quot;</> : "No objects of the selected type(s)"}
            </div>
          )}

          {/* A kind whose SHOW … IN ACCOUNT hit the backend row cap may be missing
              matches entirely (its name filter runs client-side, after the cap),
              so this is a stronger signal than the render-cap notice below. */}
          {searchActive && !searchSettling && searchCappedKinds.length > 0 && (
            <div style={{ padding: "6px 12px", fontSize: 11 }}>
              <Text type="warning" style={{ fontSize: 11 }}>
                Results may be incomplete for {searchCappedKinds.map((k) => KIND_LABEL[k] ?? k).join(", ")} — this object type has more objects than the search scans. Add a name filter or narrow the type(s).
              </Text>
            </div>
          )}

          {searchTruncated && (
            <div style={{ padding: "6px 12px", fontSize: 11, color: "var(--text-muted)", fontStyle: "italic" }}>
              Showing first {SEARCH_RESULT_LIMIT} matches — refine your search or narrow the object type(s).
            </div>
          )}

          {(searchActive ? displayData.length > 0 : (!searchEngaged && treeData.length > 0)) && (
            <div
              // userSelect:none stops the browser from painting a text highlight
              // across node labels during Shift/Cmd+click multi-selection.
              style={{ overflowX: "auto", userSelect: "none" }}
              // Shift+click extends the document's text selection (still painted by
              // WebKit despite user-select:none); preventDefault on the shift
              // mousedown suppresses it without blocking the click.
              onMouseDown={(e) => { if (e.shiftKey) e.preventDefault(); }}
              onClick={(e) => {
                // Clear multi-selection on any plain (non-modifier) click that
                // bubbles up from the tree. Ctrl/Cmd/Shift+clicks on selectable
                // nodes call stopPropagation() so they never reach this handler.
                if (!e.ctrlKey && !e.metaKey && !e.shiftKey && selectedNodeKeys.size > 0) {
                  clearNodeSelection();
                }
              }}
            >
            <Tree
              className="object-browser-tree"
              treeData={displayData}
              onRightClick={onRightClick as any}
               selectedKeys={Array.from(selectedNodeKeys)}
               multiple
               switcherIcon={(props: any) => {
                 if (props.isLeaf) return null;
                 return props.expanded ? <MinusSquareOutlined style={{ fontSize: 11, color: "var(--text-muted)" }} /> : <PlusSquareOutlined style={{ fontSize: 11, color: "var(--text-muted)" }} />;
               }}
               onSelect={(_keys, info) => {
                 const { nativeEvent, node } = info;
                 const key = String(node.key);

                 if (key.startsWith("gitcommit-empty:")) {
                   const parts = key.split(":");
                   setGitCommitFilterModal({ db: parts[1], schema: parts[2], name: parts[3] });
                   return;
                 }

                 // Only object and database nodes are multi-selectable, and a
                 // selection never mixes the two: range walks and the bulk
                 // context-menu actions are only meaningful within one kind.
                 const prefix = multiSelectPrefix(key);
                 if (!prefix) return;

                // Shift+click — select the range between the anchor and this node
                // across the visible nodes of the same kind.
                if (nativeEvent.shiftKey) {
                  nativeEvent.stopPropagation();
                  const expandedSet = new Set((searchActive ? searchExpandedKeys : expandedKeys).map(String));
                  const flat = flattenVisibleNodes(displayData, expandedSet, []);
                  const keys = flat.map((n) => String(n.key));
                  const anchor = selAnchorKey && selAnchorKey.startsWith(prefix) && keys.includes(selAnchorKey) ? selAnchorKey : key;
                  const ai = keys.indexOf(anchor);
                  const bi = keys.indexOf(key);
                  if (ai >= 0 && bi >= 0) {
                    const [lo, hi] = ai < bi ? [ai, bi] : [bi, ai];
                    const rangeNodes = flat.slice(lo, hi + 1).filter((n) => String(n.key).startsWith(prefix));
                    setSelAnchorKey(anchor);
                    setSelectedNodeKeys(new Set(rangeNodes.map((n) => String(n.key))));
                    setSelectedNodeArgs(new Map(
                      rangeNodes
                        .map((n) => [String(n.key), (n as any).arguments ?? ""] as [string, string])
                        .filter(([, a]) => a),
                    ));
                  }
                  return;
                }

                if (nativeEvent.ctrlKey || nativeEvent.metaKey) {
                  nativeEvent.stopPropagation();
                  setSelAnchorKey(key);
                  // Keys of the other kind are dropped, so toggling starts a
                  // fresh selection when the user switches between the two.
                  setSelectedNodeKeys((prev) => {
                    const next = new Set(Array.from(prev).filter((k) => k.startsWith(prefix)));
                    if (next.has(key)) next.delete(key); else next.add(key);
                    return next;
                  });
                  setSelectedNodeArgs((prev) => {
                    const next = new Map(Array.from(prev).filter(([k]) => k.startsWith(prefix)));
                    if (next.has(key)) {
                      next.delete(key);
                    } else {
                      const args = (node as any).arguments ?? "";
                      if (args) next.set(key, args);
                    }
                    return next;
                  });
                }
              }}
              expandedKeys={searchActive ? searchExpandedKeys : expandedKeys}
              expandAction={"click" as any}
              motion={false as any}
              onExpand={(keys, { expanded, node, nativeEvent }) => {
                // expandAction="click" fires this for plain and modified clicks
                // alike. A Cmd/Ctrl/Shift+click is a multi-selection gesture, so
                // swallow it here — otherwise picking N databases would also
                // expand N of them and kick off N schema loads. Ignoring the new
                // keys is enough: expandedKeys is controlled, so rc-tree's own
                // (uncontrolled) update is discarded.
                const me = nativeEvent as MouseEvent | undefined;
                if ((me?.ctrlKey || me?.metaKey || me?.shiftKey) && multiSelectPrefix(String(node.key))) return;
                if (searchActive) {
                  setSearchExpandedKeys(keys as Key[]);
                  // Trigger lazy load when a node without children is expanded during search.
                  if (expanded && !(node as any).children) {
                    onLoadData(node as unknown as DataNode & { children?: DataNode[] }, setSearchResults);
                  }
                } else {
                  setExpandedKeys(keys as Key[]);
                  // Trigger lazy load when a node without children is expanded.
                  // We drive loading from onExpand instead of the Tree's loadData
                  // prop so rc-tree never puts a node into "loading" state, which
                  // would block the user from collapsing it.
                  if (expanded && !(node as any).children) {
                    onLoadData(node as unknown as DataNode & { children?: DataNode[] });
                  }
                }
              }}              showIcon
              blockNode
              style={{ background: "transparent", color: "var(--text)" }}
              titleRender={(node) => {
                const key = String(node.key);
                if (key.startsWith("db:") || key.startsWith("schema:")) {
                  const isLoading = loadingTreeNodes.has(key);
                  // Only databases join the multi-selection; schemas render plain.
                  const dbSelectionStyle = selectedNodeKeys.has(key) ? SELECTED_NODE_STYLE : undefined;
                  if (isLoading) {
                    return (
                      <Space size={4}>
                        <span style={dbSelectionStyle}>{node.title as React.ReactNode}</span>
                        <SyncOutlined spin style={{ fontSize: 10, color: "var(--text-muted)" }} />
                      </Space>
                    );
                  }
                  if (dbSelectionStyle) return <span style={dbSelectionStyle}>{node.title as React.ReactNode}</span>;
                  return node.title as React.ReactNode;
                }
                if (key.startsWith("obj:")) {
                  const parts = key.split(":");
                  const db     = parts[1];
                  const schema = parts[2];
                  const kind   = parts[3];
                  const name   = parts.slice(4).join(":");
                  const args        = (node as any).arguments ?? "";
                  const rowCount    = (node as any).rowCount as number | undefined;
                  const isEmpty     = kind === "TABLE" && rowCount !== undefined && rowCount === 0;
                  const isFinalizer = !!(node as any).isFinalizer;
                  const tooltip = (
                    <ObjTooltip cacheKey={key} db={db} schema={schema} kind={kind} name={name} args={args}>
                      <span style={isEmpty ? { color: "var(--text-faint)" } : undefined}>
                        {String(node.title)}
                        {isFinalizer && (
                          <Tag color="purple" style={{ marginLeft: 5, fontSize: 10, lineHeight: "14px", padding: "0 4px", verticalAlign: "middle" }}>
                            Finalizer
                          </Tag>
                        )}
                      </span>
                    </ObjTooltip>
                  );
                  const isSelected = selectedNodeKeys.has(key);
                  const isInsertSource =
                    (kind === "TABLE" || kind === "VIEW") &&
                    insertTarget !== null &&
                    insertSources.some(
                      (s) => s.db === db && s.schema === schema && s.name === name,
                    );
                  const selectionStyle: React.CSSProperties | undefined =
                    isSelected
                      ? SELECTED_NODE_STYLE
                      : isInsertSource
                        ? { borderRadius: 3, outline: "1px dashed var(--accent)", outlineOffset: 1 }
                        : undefined;

                  if (kind === "TABLE" || kind === "VIEW") {
                    const isLoadingObj = loadingTreeNodes.has(key);
                    return (
                      <span
                        draggable
                        onDragStart={(e) => {
                          e.dataTransfer.setData("thaw/table", JSON.stringify({ db, schema, name }));
                          e.dataTransfer.effectAllowed = "copy";
                          e.stopPropagation();
                        }}
                        style={selectionStyle}
                      >
                        {isLoadingObj ? (
                          <Space size={4}>
                            {tooltip}
                            <SyncOutlined spin style={{ fontSize: 10, color: "var(--text-muted)" }} />
                          </Space>
                        ) : tooltip}
                      </span>
                    );
                  }
                  if (kind === "STAGE" || kind === "DBT PROJECT" || kind === "GIT REPOSITORY") {
                    const isLoadingObj = loadingGitNodes.has(key);
                    return (
                      <span style={selectionStyle}>
                        {isLoadingObj ? (
                          <Space size={4}>
                            {tooltip}
                            <SyncOutlined spin style={{ fontSize: 10, color: "var(--text-muted)" }} />
                          </Space>
                        ) : tooltip}
                      </span>
                    );
                  }
                  return (
                    <span style={selectionStyle}>
                      {tooltip}
                    </span>
                  );
                }
                if (
                  key.startsWith("gitbranches:") ||
                  key.startsWith("gittags:") ||
                  key.startsWith("gitcommits:") ||
                  key.startsWith("gitdir:") ||
                  key.startsWith("stagedir:") ||
                  key.startsWith("dbtversion:") ||
                  key.startsWith("dbtdir:")
                ) {
                  const isLoading = loadingGitNodes.has(key);
                  return (
                    <Space size={4}>
                      <span>{node.title as React.ReactNode}</span>
                      {isLoading && <SyncOutlined spin style={{ fontSize: 10, color: "var(--text-muted)" }} />}
                    </Space>
                  );
                }
                if (key.startsWith("col:") && selectedNodeKeys.has(key)) {
                  return <span style={SELECTED_NODE_STYLE}>{node.title as React.ReactNode}</span>;
                }
                return node.title as React.ReactNode;
              }}
            />
            </div>
          )}
        </div>
      )}

      {/* Resize handle */}
      {!treeCollapsed && isConnected && (
        <div
          style={{
            height: 5,
            cursor: "row-resize",
            background: resizingTree ? "var(--accent)" : "transparent",
            borderBottom: "1px solid var(--border)",
            transition: resizingTree ? "none" : "background 0.15s",
          }}
          onMouseDown={(e) => {
            treeResizeStartY.current = e.clientY;
            treeResizeStartH.current = treeHeight;
            setResizingTree(true);
            e.preventDefault();
          }}
          onMouseEnter={(e) => { if (!resizingTree) e.currentTarget.style.background = "color-mix(in srgb, var(--accent) 26%, transparent)"; }}
          onMouseLeave={(e) => { if (!resizingTree) e.currentTarget.style.background = "transparent"; }}
        />
      )}

      {/* Context menu */}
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
            minWidth: 160,
          }}
          onClick={(e) => e.stopPropagation()}
        >
          {ctxMenu.nodeType === "db" && menuItem("Create Database…", <DatabaseOutlined style={{ fontSize: 12 }} />, () => { setCtxMenu(null); setCreateDbOpen(true); })}
          {ctxMenu.nodeType === "db" && menuItem("Create Schema…", <PartitionOutlined style={{ fontSize: 12 }} />, () => { setCreateSchemaDb(ctxMenu.nodeKey.slice("db:".length)); setCtxMenu(null); }, undefined, userDbs !== null && !userDbs.has(ctxMenu.nodeKey.slice("db:".length)), "Schemas cannot be created in a shared / imported database.")}
          {ctxMenu.nodeType === "db" && menuItem("Insert Name", <CodeOutlined style={{ fontSize: 12 }} />, insertFullName)}
          {ctxMenu.nodeType === "db" && menuItem("Refresh", <ReloadOutlined style={{ fontSize: 12 }} />, refreshDatabase)}
          {ctxMenu.nodeType === "db" && menuItem("Show Dropped Objects…", <RollbackOutlined style={{ fontSize: 12 }} />, showDroppedSchemas)}
          {ctxMenu.nodeType === "db" && menuItem("Export DDL…", <CloudUploadOutlined style={{ fontSize: 12 }} />, exportDatabase, undefined, !featureFlags.ddlExport, "DDL Export is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "db" && menuItem("ER Diagram…", <ApartmentOutlined style={{ fontSize: 12 }} />, generateERDiagram, undefined, !featureFlags.erDiagramDesigner, "ER Diagram & Designer is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "db" && menuItemSub("Reports", <BarChartOutlined style={{ fontSize: 12 }} />, "db-reports", (
            <>
              {menuItem("Tables & Views…", <DashboardOutlined style={{ fontSize: 12 }} />, openObjectSummaries)}
            </>
          ))}
          {ctxMenu.nodeType === "db" && menuItem("Backup Sets…", <SaveOutlined style={{ fontSize: 12 }} />, openBackupSets, undefined, !featureFlags.backupPoliciesAndSets, "Backup Policies & Sets is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "db" && menuItem("Grants & Privileges…", <SafetyCertificateOutlined style={{ fontSize: 12 }} />, openDatabaseGrants)}
          {ctxMenu.nodeType === "db" && menuItem("Tag References…", <TagsOutlined style={{ fontSize: 12 }} />, openDatabaseTagReferences)}
          {ctxMenu.nodeType === "db" && menuItem("Properties", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "db" && menuItem("Copy Thaw Link", <LinkOutlined style={{ fontSize: 12 }} />, copyThawLink)}
          {ctxMenu.nodeType === "db" && <div style={{ borderTop: "1px solid var(--border)", margin: "4px 0" }} />}
          {ctxMenu.nodeType === "db" && menuItem("Drop Database…", <DeleteOutlined style={{ fontSize: 12, color: "#f85149" }} />, dropDatabaseNode, "#f85149")}
          {/* Bulk actions for a multi-database selection (Cmd/Ctrl or Shift+click),
              shown only when the right-clicked database is part of that selection. */}
          {bulkTarget === "db" && selectedNodeKeys.size >= 2 && (
            <>
              <div style={{ borderTop: "1px solid var(--border)", margin: "4px 0" }} />
              {menuItem(
                `Export DDL for ${selectedNodeKeys.size} selected databases…`,
                <CloudUploadOutlined style={{ fontSize: 12 }} />,
                exportSelectedDatabases,
                undefined, !featureFlags.ddlExport, "DDL Export is disabled. Enable it under View → Enabled Features…",
              )}
              {menuItem(
                `Drop ${selectedNodeKeys.size} selected databases…`,
                <DeleteOutlined style={{ fontSize: 12, color: "#f85149" }} />,
                dropSelectedDatabases,
                "#f85149",
              )}
            </>
          )}
          {ctxMenu.nodeType === "schema" && menuItem("Insert Name", <CodeOutlined style={{ fontSize: 12 }} />, insertFullName)}
          {ctxMenu.nodeType === "schema" && !isInfoSchema(ctxMenu.nodeKey) && menuItemSub("Create Object", <PlusSquareOutlined style={{ fontSize: 12 }} />, "create-object", (
            <>
              {menuItemSub("Tables & Views", <TableOutlined style={{ fontSize: 12 }} />, "create-tables", (
                <>
                  {menuItem("Table…", <TableOutlined style={{ fontSize: 12 }} />, openCreateTable)}
                  {menuItem("View…", <EyeOutlined style={{ fontSize: 12 }} />, openCreateView)}
                  {menuItem("Dynamic Table…", <RetweetOutlined style={{ fontSize: 12 }} />, openCreateDynamicTable)}
                  {menuItem("External Table…", <CloudServerOutlined style={{ fontSize: 12 }} />, openCreateExternalTable)}
                  {menuItem("Iceberg Table…", <GoldOutlined style={{ fontSize: 12 }} />, openCreateIcebergTable)}
                  {menuItem("Hybrid Table…", <MergeCellsOutlined style={{ fontSize: 12 }} />, openCreateHybridTable)}
                  {menuItem("Event Table…", <AuditOutlined style={{ fontSize: 12 }} />, openCreateEventTable)}
                  {menuItem("Materialized View…", <BlockOutlined style={{ fontSize: 12 }} />, openCreateMaterializedView)}
                </>
              ), 1)}
              {menuItemSub("Data Loading", <InboxOutlined style={{ fontSize: 12 }} />, "create-data-loading", (
                <>
                  {menuItem("Stage…", <InboxOutlined style={{ fontSize: 12 }} />, openCreateStage)}
                  {menuItem("File Format…", <FileTextOutlined style={{ fontSize: 12 }} />, openCreateFileFormat)}
                  {menuItem("Pipe…", <ApiOutlined style={{ fontSize: 12 }} />, openCreatePipe)}
                </>
              ), 1)}
              {menuItemSub("Automation", <ClockCircleOutlined style={{ fontSize: 12 }} />, "create-automation", (
                <>
                  {menuItem("Task…", <ClockCircleOutlined style={{ fontSize: 12 }} />, openCreateTask)}
                  {menuItem("Alert…", <AlertOutlined style={{ fontSize: 12 }} />, openCreateAlert)}
                </>
              ), 1)}
              {menuItemSub("Security & Governance", <EyeInvisibleOutlined style={{ fontSize: 12 }} />, "create-governance", (
                <>
                  {menuItem("Masking Policy…", <EyeInvisibleOutlined style={{ fontSize: 12 }} />, openCreateMaskingPolicy)}
                  {menuItem("Row Access Policy…", <SafetyOutlined style={{ fontSize: 12 }} />, openCreateRowAccessPolicy)}
                  {menuItem("Join Policy…", <DisconnectOutlined style={{ fontSize: 12 }} />, openCreateJoinPolicy)}
                  {menuItem("Privacy Policy…", <SecurityScanOutlined style={{ fontSize: 12 }} />, openCreatePrivacyPolicy)}
                  {menuItem("Storage Lifecycle Policy…", <HddOutlined style={{ fontSize: 12 }} />, openCreateStorageLifecyclePolicy)}
                  {menuItem("Password Policy…", <SafetyCertificateOutlined style={{ fontSize: 12 }} />, openCreatePasswordPolicy)}
                  {menuItem("Session Policy…", <FieldTimeOutlined style={{ fontSize: 12 }} />, openCreateSessionPolicy)}
                  {menuItem("Aggregation Policy…", <GroupOutlined style={{ fontSize: 12 }} />, openCreateAggregationPolicy)}
                  {menuItem("Projection Policy…", <ColumnWidthOutlined style={{ fontSize: 12 }} />, openCreateProjectionPolicy)}
                  {menuItem("Authentication Policy…", <LoginOutlined style={{ fontSize: 12 }} />, openCreateAuthenticationPolicy)}
                  {menuItem("Packages Policy…", <CodeSandboxOutlined style={{ fontSize: 12 }} />, openCreatePackagesPolicy)}
                  {menuItem("Network Rule…", <GlobalOutlined style={{ fontSize: 12 }} />, openCreateNetworkRule)}
                  {menuItem("Contact…", <ContactsOutlined style={{ fontSize: 12 }} />, openCreateContact)}
                  {menuItem("Tag…", <TagsOutlined style={{ fontSize: 12 }} />, openCreateTag)}
                  {menuItem("Secret…", <KeyOutlined style={{ fontSize: 12 }} />, openCreateSecret)}
                </>
              ), 1)}
              {menuItemSub("Projects", <BranchesOutlined style={{ fontSize: 12 }} />, "create-projects", (
                <>
                  {menuItem("Git Repository…", <BranchesOutlined style={{ fontSize: 12 }} />, openCreateGitRepository)}
                  {menuItem("DBT Project…", <BuildOutlined style={{ fontSize: 12 }} />, openCreateDbtProject, undefined, !featureFlags.dbtProjectBrowser, "DBT Project Browser is disabled. Enable it under View → Enabled Features…")}
                  {menuItem("Image Repository…", <ContainerOutlined style={{ fontSize: 12 }} />, openCreateImageRepository)}
                  {menuItem("Service…", <DeploymentUnitOutlined style={{ fontSize: 12 }} />, openCreateService)}
                  {menuItem("Gateway…", <NodeIndexOutlined style={{ fontSize: 12 }} />, openCreateGateway)}
                  {menuItem("Snapshot…", <CameraOutlined style={{ fontSize: 12 }} />, openSnapshotModal("create"))}
                  {menuItem("Streamlit…", <AppstoreOutlined style={{ fontSize: 12 }} />, openCreateStreamlit)}
                  {menuItem("Deploy local Streamlit…", <CloudUploadOutlined style={{ fontSize: 12 }} />, openDeployStreamlit)}
                  {menuItem("Notebook…", <ExperimentOutlined style={{ fontSize: 12 }} />, openCreateNotebook, undefined, !featureFlags.snowparkNotebooks, "Snowpark & Notebooks is disabled. Enable it under View → Enabled Features…")}
                </>
              ), 1)}
              {menuItemSub("Functions & Procedures", <FunctionOutlined style={{ fontSize: 12 }} />, "create-functions", (
                <>
                  {menuItem("Function…", <FunctionOutlined style={{ fontSize: 12 }} />, openCreateFunction)}
                  {menuItem("Procedure…", <CodeOutlined style={{ fontSize: 12 }} />, openCreateProcedure)}
                  {menuItem("External Function…", <ApiOutlined style={{ fontSize: 12 }} />, openCreateExternalFunction)}
                  {menuItem("Data Metric Function…", <FundOutlined style={{ fontSize: 12 }} />, openCreateDataMetricFunction)}
                </>
              ), 1)}
              {menuItemSub("Sequences & Streams", <NumberOutlined style={{ fontSize: 12 }} />, "create-seq-stream", (
                <>
                  {menuItem("Sequence…", <NumberOutlined style={{ fontSize: 12 }} />, openCreateSequence)}
                  {menuItem("Stream…", <ThunderboltOutlined style={{ fontSize: 12 }} />, openCreateStream)}
                </>
              ), 1)}
              {menuItemSub("Machine Learning", <RobotOutlined style={{ fontSize: 12 }} />, "create-ml", (
                <>
                  {menuItem("Model…", <RobotOutlined style={{ fontSize: 12 }} />, openCreateModel)}
                  {menuItem("Model Monitor…", <LineChartOutlined style={{ fontSize: 12 }} />, openCreateModelMonitor)}
                  {menuItem("Dataset…", <DotChartOutlined style={{ fontSize: 12 }} />, openCreateDataset)}
                  {menuItem("Cortex Search Service…", <FileSearchOutlined style={{ fontSize: 12 }} />, openCreateCortexSearchService)}
                  {menuItem("Agent…", <ApiOutlined style={{ fontSize: 12 }} />, openCreateAgent)}
                  {menuItem("External Agent…", <GlobalOutlined style={{ fontSize: 12 }} />, openCreateExternalAgent)}
                  {menuItem("MCP Server…", <PartitionOutlined style={{ fontSize: 12 }} />, openCreateMCPServer)}
                  {menuItem("Semantic View…", <ApartmentOutlined style={{ fontSize: 12 }} />, openCreateSemanticView)}
                </>
              ), 1)}
            </>
          ))}
          {/* INFORMATION_SCHEMA is read-only: no Time Travel (Show Dropped),
              no tables to export, no writes (Import), nothing backupable, and
              tags can't be set on it — hide them all, leaving Insert Name +
              read-only Properties. See isInfoSchema. */}
          {ctxMenu.nodeType === "schema" && !isInfoSchema(ctxMenu.nodeKey) && menuItem("Show Dropped Objects…", <RollbackOutlined style={{ fontSize: 12 }} />, showDroppedTables)}
          {ctxMenu.nodeType === "schema" && !isInfoSchema(ctxMenu.nodeKey) && menuItem("Export Data…", <DownloadOutlined style={{ fontSize: 12 }} />, openSchemaExportModal, undefined, !featureFlags.exportTableData, "Table Data Export is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "schema" && !isInfoSchema(ctxMenu.nodeKey) && menuItem("Import Data…", <UploadOutlined style={{ fontSize: 12 }} />, openSchemaImportModal, undefined, !featureFlags.tableDataImport, "Table Data Import is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "schema" && !isInfoSchema(ctxMenu.nodeKey) && menuItem("Backup Sets…", <SaveOutlined style={{ fontSize: 12 }} />, openBackupSets, undefined, !featureFlags.backupPoliciesAndSets, "Backup Policies & Sets is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "schema" && !isInfoSchema(ctxMenu.nodeKey) && menuItem("Grants & Privileges…", <SafetyCertificateOutlined style={{ fontSize: 12 }} />, openSchemaGrants)}
          {ctxMenu.nodeType === "schema" && !isInfoSchema(ctxMenu.nodeKey) && menuItem("Tag References…", <TagsOutlined style={{ fontSize: 12 }} />, openSchemaTagReferences)}
          {ctxMenu.nodeType === "schema" && menuItem("Properties", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "schema" && menuItem("Copy Thaw Link", <LinkOutlined style={{ fontSize: 12 }} />, copyThawLink)}
          {ctxMenu.nodeType === "schema" && !isInfoSchema(ctxMenu.nodeKey) && <div style={{ borderTop: "1px solid var(--border)", margin: "4px 0" }} />}
          {ctxMenu.nodeType === "schema" && !isInfoSchema(ctxMenu.nodeKey) && menuItem("Drop Schema…", <DeleteOutlined style={{ fontSize: 12, color: "#f85149" }} />, dropSchemaNode, "#f85149")}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "TASK" &&
            menuItem("Task Statuses…", <DashboardOutlined style={{ fontSize: 12 }} />, openTaskStatuses)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "TASK" &&
            menuItem("Create Task…", <ClockCircleOutlined style={{ fontSize: 12 }} />, openCreateTask)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "STAGE" &&
            menuItem("Create Stage…", <InboxOutlined style={{ fontSize: 12 }} />, openCreateStage)}

          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "TABLE" &&
            menuItem("Create Table…", <TableOutlined style={{ fontSize: 12 }} />, openCreateTable)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "DYNAMIC TABLE" &&
            menuItem("Create Dynamic Table…", <RetweetOutlined style={{ fontSize: 12 }} />, openCreateDynamicTable)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "EXTERNAL TABLE" &&
            menuItem("Create External Table…", <CloudServerOutlined style={{ fontSize: 12 }} />, openCreateExternalTable)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "ICEBERG TABLE" &&
            menuItem("Create Iceberg Table…", <GoldOutlined style={{ fontSize: 12 }} />, openCreateIcebergTable)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "HYBRID TABLE" &&
            menuItem("Create Hybrid Table…", <MergeCellsOutlined style={{ fontSize: 12 }} />, openCreateHybridTable)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "EVENT TABLE" &&
            menuItem("Create Event Table…", <AuditOutlined style={{ fontSize: 12 }} />, openCreateEventTable)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "MATERIALIZED VIEW" &&
            menuItem("Create Materialized View…", <BlockOutlined style={{ fontSize: 12 }} />, openCreateMaterializedView)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "VIEW" &&
            menuItem("Create View…", <EyeOutlined style={{ fontSize: 12 }} />, openCreateView)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "SEQUENCE" &&
            menuItem("Create Sequence…", <NumberOutlined style={{ fontSize: 12 }} />, openCreateSequence)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "STREAM" &&
            menuItem("Create Stream…", <ThunderboltOutlined style={{ fontSize: 12 }} />, openCreateStream)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "FUNCTION" &&
            menuItem("Create Function…", <FunctionOutlined style={{ fontSize: 12 }} />, openCreateFunction)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "PROCEDURE" &&
            menuItem("Create Procedure…", <CodeOutlined style={{ fontSize: 12 }} />, openCreateProcedure)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "ALERT" &&
            menuItem("Create Alert…", <AlertOutlined style={{ fontSize: 12 }} />, openCreateAlert)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "TAG" &&
            menuItem("Create Tag…", <TagsOutlined style={{ fontSize: 12 }} />, openCreateTag)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "TAG" &&
            menuItem("Manage Tags…", <TagsOutlined style={{ fontSize: 12 }} />, openTagManagement)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "MASKING POLICY" &&
            menuItem("Create Masking Policy…", <EyeInvisibleOutlined style={{ fontSize: 12 }} />, openCreateMaskingPolicy)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "ROW ACCESS POLICY" &&
            menuItem("Create Row Access Policy…", <SafetyOutlined style={{ fontSize: 12 }} />, openCreateRowAccessPolicy)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "JOIN POLICY" &&
            menuItem("Create Join Policy…", <DisconnectOutlined style={{ fontSize: 12 }} />, openCreateJoinPolicy)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "PRIVACY POLICY" &&
            menuItem("Create Privacy Policy…", <SecurityScanOutlined style={{ fontSize: 12 }} />, openCreatePrivacyPolicy)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "STORAGE LIFECYCLE POLICY" &&
            menuItem("Create Storage Lifecycle Policy…", <HddOutlined style={{ fontSize: 12 }} />, openCreateStorageLifecyclePolicy)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "PASSWORD POLICY" &&
            menuItem("Create Password Policy…", <SafetyCertificateOutlined style={{ fontSize: 12 }} />, openCreatePasswordPolicy)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "SESSION POLICY" &&
            menuItem("Create Session Policy…", <FieldTimeOutlined style={{ fontSize: 12 }} />, openCreateSessionPolicy)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "AGGREGATION POLICY" &&
            menuItem("Create Aggregation Policy…", <GroupOutlined style={{ fontSize: 12 }} />, openCreateAggregationPolicy)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "PROJECTION POLICY" &&
            menuItem("Create Projection Policy…", <ColumnWidthOutlined style={{ fontSize: 12 }} />, openCreateProjectionPolicy)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "AUTHENTICATION POLICY" &&
            menuItem("Create Authentication Policy…", <LoginOutlined style={{ fontSize: 12 }} />, openCreateAuthenticationPolicy)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "PACKAGES POLICY" &&
            menuItem("Create Packages Policy…", <CodeSandboxOutlined style={{ fontSize: 12 }} />, openCreatePackagesPolicy)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "NETWORK RULE" &&
            menuItem("Create Network Rule…", <GlobalOutlined style={{ fontSize: 12 }} />, openCreateNetworkRule)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "IMAGE REPOSITORY" &&
            menuItem("Create Image Repository…", <ContainerOutlined style={{ fontSize: 12 }} />, openCreateImageRepository)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "SERVICE" &&
            menuItem("Create Service…", <DeploymentUnitOutlined style={{ fontSize: 12 }} />, openCreateService)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "SERVICE" &&
            menuItem("Manage services…", <DeploymentUnitOutlined style={{ fontSize: 12 }} />, openManageServices, undefined, !featureFlags.containerServices, "Container Services is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "GATEWAY" &&
            menuItem("Create Gateway…", <NodeIndexOutlined style={{ fontSize: 12 }} />, openCreateGateway)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "SNAPSHOT" &&
            menuItem("Create Snapshot…", <CameraOutlined style={{ fontSize: 12 }} />, openSnapshotModal("create"))}
          {/* No SHOW SNAPSHOTS HISTORY exists to feed Show Dropped Objects, so restore by name. */}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "SNAPSHOT" &&
            menuItem("Restore dropped snapshot…", <UndoOutlined style={{ fontSize: 12 }} />, openSnapshotModal("restore"))}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "CONTACT" &&
            menuItem("Create Contact…", <ContactsOutlined style={{ fontSize: 12 }} />, openCreateContact)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "STREAMLIT" &&
            menuItem("Create Streamlit…", <AppstoreOutlined style={{ fontSize: 12 }} />, openCreateStreamlit)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "STREAMLIT" &&
            menuItem("Deploy local Streamlit…", <CloudUploadOutlined style={{ fontSize: 12 }} />, openDeployStreamlit)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "PIPE" &&
            menuItem("Create Pipe…", <ApiOutlined style={{ fontSize: 12 }} />, openCreatePipe)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "FILE FORMAT" &&
            menuItem("Create File Format…", <FileTextOutlined style={{ fontSize: 12 }} />, openCreateFileFormat)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "SECRET" &&
            menuItem("Create Secret…", <KeyOutlined style={{ fontSize: 12 }} />, openCreateSecret)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "EXTERNAL FUNCTION" &&
            menuItem("Create External Function…", <ApiOutlined style={{ fontSize: 12 }} />, openCreateExternalFunction)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "DATA METRIC FUNCTION" &&
            menuItem("Create Data Metric Function…", <FundOutlined style={{ fontSize: 12 }} />, openCreateDataMetricFunction)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "MODEL" &&
            menuItem("Create Model…", <RobotOutlined style={{ fontSize: 12 }} />, openCreateModel)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "MODEL MONITOR" &&
            menuItem("Create Model Monitor…", <LineChartOutlined style={{ fontSize: 12 }} />, openCreateModelMonitor)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "DATASET" &&
            menuItem("Create Dataset…", <DotChartOutlined style={{ fontSize: 12 }} />, openCreateDataset)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "CORTEX SEARCH SERVICE" &&
            menuItem("Create Cortex Search Service…", <FileSearchOutlined style={{ fontSize: 12 }} />, openCreateCortexSearchService)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "AGENT" &&
            menuItem("Create Agent…", <ApiOutlined style={{ fontSize: 12 }} />, openCreateAgent)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "EXTERNAL AGENT" &&
            menuItem("Create External Agent…", <GlobalOutlined style={{ fontSize: 12 }} />, openCreateExternalAgent)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "MCP SERVER" &&
            menuItem("Create MCP Server…", <PartitionOutlined style={{ fontSize: 12 }} />, openCreateMCPServer)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "SEMANTIC VIEW" &&
            menuItem("Create Semantic View…", <ApartmentOutlined style={{ fontSize: 12 }} />, openCreateSemanticView)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "FILE FORMAT" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "STAGE" &&
            menuItem("Manage Storage Files…", <SearchOutlined style={{ fontSize: 12 }} />, openStageBrowser)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "STAGE" &&
            menuItem("Upload File to Stage…", <UploadOutlined style={{ fontSize: 12 }} />, uploadToStage)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "STAGE" &&
            menuItem("Properties", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "SECRET" &&
            menuItem("Modify…", <EditOutlined style={{ fontSize: 12 }} />, openModifySecret)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DYNAMIC TABLE" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DYNAMIC TABLE" &&
            menuItem("Refresh…", <SyncOutlined style={{ fontSize: 12 }} />, refreshDynamicTable)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DYNAMIC TABLE" &&
            menuItem("Suspend", <PauseCircleOutlined style={{ fontSize: 12 }} />, suspendDynamicTable)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DYNAMIC TABLE" &&
            menuItem("Resume", <PlayCircleOutlined style={{ fontSize: 12 }} />, resumeDynamicTable)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DYNAMIC TABLE" &&
            menuItem("View Refresh History…", <HistoryOutlined style={{ fontSize: 12 }} />, openDynamicTableRefreshHistory)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DYNAMIC TABLE" && (
            <>
              {menuItem("Refresh (Copy Session)…", <SyncOutlined style={{ fontSize: 12 }} />, refreshDynamicTableCopySession)}
              {menuItem("Swap With…", <SwapOutlined style={{ fontSize: 12 }} />, swapTable)}
              {menuItemSub("Clustering", <ClusterOutlined style={{ fontSize: 12 }} />, "dt-clustering", (
                <>
                  {menuItem("Set Clustering Key…", <EditOutlined style={{ fontSize: 12 }} />, setDynamicTableClusterBy)}
                  {menuItem("Drop Clustering Key…", <DeleteOutlined style={{ fontSize: 12 }} />, dropDynamicTableClusterBy)}
                  {menuItem("Suspend Recluster", <PauseCircleOutlined style={{ fontSize: 12 }} />, recluster("SUSPEND"))}
                  {menuItem("Resume Recluster", <PlayCircleOutlined style={{ fontSize: 12 }} />, recluster("RESUME"))}
                </>
              ))}
              {menuItemSub("Search Optimization", <SearchOutlined style={{ fontSize: 12 }} />, "dt-searchopt", (
                <>
                  {menuItem("Add…", <PlusOutlined style={{ fontSize: 12 }} />, searchOpt("ADD"))}
                  {menuItem("Drop…", <DeleteOutlined style={{ fontSize: 12 }} />, searchOpt("DROP"))}
                  {menuItem("Suspend…", <PauseCircleOutlined style={{ fontSize: 12 }} />, searchOpt("SUSPEND"))}
                  {menuItem("Resume…", <PlayCircleOutlined style={{ fontSize: 12 }} />, searchOpt("RESUME"))}
                </>
              ))}
            </>
          )}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "EXTERNAL TABLE" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "EXTERNAL TABLE" &&
            menuItem("Refresh…", <SyncOutlined style={{ fontSize: 12 }} />, refreshExternalTable)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "EXTERNAL TABLE" &&
            menuItem("Add Column…", <PlusOutlined style={{ fontSize: 12 }} />, addExternalTableColumn, undefined, !featureFlags.columnManagement, "Column Management is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "ICEBERG TABLE" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "ICEBERG TABLE" &&
            menuItem("Refresh…", <SyncOutlined style={{ fontSize: 12 }} />, refreshIcebergTable)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "HYBRID TABLE" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "EVENT TABLE" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "EXTERNAL FUNCTION" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DATA METRIC FUNCTION" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "MATERIALIZED VIEW" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "MATERIALIZED VIEW" &&
            menuItem("Suspend", <PauseCircleOutlined style={{ fontSize: 12 }} />, suspendMaterializedView)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "MATERIALIZED VIEW" &&
            menuItem("Resume", <PlayCircleOutlined style={{ fontSize: 12 }} />, resumeMaterializedView)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "VIEW" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "SEQUENCE" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "STREAM" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "FUNCTION" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PROCEDURE" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "ALERT" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "ALERT" &&
            menuItem("Suspend", <PauseCircleOutlined style={{ fontSize: 12 }} />, suspendAlert)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "ALERT" &&
            menuItem("Resume", <PlayCircleOutlined style={{ fontSize: 12 }} />, resumeAlert)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "ALERT" &&
            menuItem("Execute", <ThunderboltOutlined style={{ fontSize: 12 }} />, executeAlert)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "TAG" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "MASKING POLICY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "ROW ACCESS POLICY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "JOIN POLICY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PRIVACY POLICY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "STORAGE LIFECYCLE POLICY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PASSWORD POLICY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "SESSION POLICY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "AGGREGATION POLICY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PROJECTION POLICY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "AUTHENTICATION POLICY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PACKAGES POLICY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "NETWORK RULE" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "IMAGE REPOSITORY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "MODEL" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "MODEL MONITOR" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "MODEL MONITOR" &&
            menuItem("Suspend", <PauseCircleOutlined style={{ fontSize: 12 }} />, suspendModelMonitor)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "MODEL MONITOR" &&
            menuItem("Resume", <PlayCircleOutlined style={{ fontSize: 12 }} />, resumeModelMonitor)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DATASET" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "CORTEX SEARCH SERVICE" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "AGENT" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "EXTERNAL AGENT" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "MCP SERVER" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "SEMANTIC VIEW" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "SERVICE" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "SERVICE" &&
            menuItem("Suspend", <PauseCircleOutlined style={{ fontSize: 12 }} />, suspendService)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "SERVICE" &&
            menuItem("Resume", <PlayCircleOutlined style={{ fontSize: 12 }} />, resumeService)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "GATEWAY" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "CONTACT" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "STREAMLIT" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "STREAMLIT" &&
            menuItem("Redeploy from local folder…", <CloudUploadOutlined style={{ fontSize: 12 }} />, openRedeployStreamlit)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PIPE" &&
            menuItem("Properties…", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PIPE" &&
            menuItem("Refresh…", <SyncOutlined style={{ fontSize: 12 }} />, openRefreshPipe)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PIPE" &&
            menuItem("View Copy History…", <HistoryOutlined style={{ fontSize: 12 }} />, openPipeCopyHistory)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PIPE" &&
            menuItem("Pause Execution", <PauseCircleOutlined style={{ fontSize: 12 }} />, pausePipeExecution)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PIPE" &&
            menuItem("Resume Execution", <PlayCircleOutlined style={{ fontSize: 12 }} />, unpausePipeExecution)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PIPE" &&
            menuItem("Check Status…", <DashboardOutlined style={{ fontSize: 12 }} />, openPipeStatusModal)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "GIT REPOSITORY" &&
            menuItem("Create Git Repository…", <BranchesOutlined style={{ fontSize: 12 }} />, openCreateGitRepository)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "GIT REPOSITORY" &&
            menuItem("Fetch", <SyncOutlined style={{ fontSize: 12 }} />, fetchGitRepository)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "GIT REPOSITORY" &&
            menuItem("Modify…", <EditOutlined style={{ fontSize: 12 }} />, openModifyGitRepository)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "GIT REPOSITORY" &&
            menuItem("Set Commit Filter…", <EditOutlined style={{ fontSize: 12 }} />, openCommitFilterModal)}
          {ctxMenu.nodeType === "type" && ctxMenu.objKind === "DBT PROJECT" &&
            menuItem("Create DBT Project…", <BuildOutlined style={{ fontSize: 12 }} />, openCreateDbtProject)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DBT PROJECT" &&
            menuItem("Execute…", <PlayCircleOutlined style={{ fontSize: 12 }} />, openExecuteDbtProject)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DBT PROJECT" &&
            menuItem("Show Versions", <EyeOutlined style={{ fontSize: 12 }} />, showDbtProjectVersions)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DBT PROJECT" &&
            menuItem("Describe", <FileOutlined style={{ fontSize: 12 }} />, describeDbtProject)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DBT PROJECT" &&
            menuItem("Modify…", <EditOutlined style={{ fontSize: 12 }} />, openModifyDbtProject)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "DBT PROJECT" &&
            menuItem("Add Version…", <PlusOutlined style={{ fontSize: 12 }} />, openAddDbtProjectVersion)}
          {ctxMenu.nodeType === "gitcommits" &&
            menuItem("Set Commit Filter…", <EditOutlined style={{ fontSize: 12 }} />, openCommitFilterModal)}
          {ctxMenu.nodeType === "gitcommits" &&
            menuItem("Clear Commit Filter", <CloseOutlined style={{ fontSize: 12 }} />, clearGitCommitFilter)}
          {(ctxMenu.nodeKey.startsWith("gitdir:") || ctxMenu.nodeKey.startsWith("gitbranches:") || ctxMenu.nodeKey.startsWith("gittags:") || ctxMenu.nodeKey.startsWith("gitcommits:")) &&
            menuItem("Refresh", <ReloadOutlined style={{ fontSize: 12 }} />, refreshTreeNode)}
          {ctxMenu.nodeType === "gitfile" && menuItem("View Content", <EyeOutlined style={{ fontSize: 12 }} />, viewGitFileContent)}
          {ctxMenu.nodeType === "gitfile" && menuItem("Execute File", <PlayCircleOutlined style={{ fontSize: 12 }} />, executeGitFile)}

          {/* Stage directory/file context menu */}
          {ctxMenu.nodeType === "stagedir" && menuItem("Refresh", <ReloadOutlined style={{ fontSize: 12 }} />, refreshTreeNode)}
          {ctxMenu.nodeType === "stagedir" &&
            menuItem("Upload File…", <UploadOutlined style={{ fontSize: 12 }} />, uploadToStageDir)}
          {ctxMenu.nodeType === "stagefile" && stageFileIsSql &&
            menuItem("Execute File", <PlayCircleOutlined style={{ fontSize: 12 }} />, executeStageFile)}
          {ctxMenu.nodeType === "stagefile" &&
            menuItem("Download…", <DownloadOutlined style={{ fontSize: 12 }} />, downloadStageFile)}
          {ctxMenu.nodeType === "stagefile" && <Divider style={{ margin: "4px 0" }} />}
          {ctxMenu.nodeType === "stagefile" &&
            menuItem("Delete…", <DeleteOutlined style={{ fontSize: 12 }} />, deleteStageFile)}

          {/* DBT Project version/directory/file context menu */}
          {(ctxMenu.nodeType === "dbtversion" || ctxMenu.nodeType === "dbtdir") && menuItem("Refresh", <ReloadOutlined style={{ fontSize: 12 }} />, refreshTreeNode)}

          {/* Plain TABLE — actions grouped into cascading category submenus
              (issue #751). Every entry, its feature-flag gating, and the
              conditional insert-source / compare rows behave exactly as their
              flat counterparts did; only the layout changed. Delete… stays
              top-level (rendered by the shared obj divider + Delete below). */}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "TABLE" && (
            <>
              {menuItemSub("Query", <SearchOutlined style={{ fontSize: 12 }} />, "table-query", (
                <>
                  {menuItem("Select Top 1000 Rows", <TableOutlined style={{ fontSize: 12 }} />, selectTop1000)}
                  {menuItem("Time Travel Query…", <HistoryOutlined style={{ fontSize: 12 }} />, openTimeTravelModal)}
                  {menuItem("Insert Full Name", <CodeOutlined style={{ fontSize: 12 }} />, insertFullName)}
                </>
              ))}
              {menuItemSub("Data", <DatabaseOutlined style={{ fontSize: 12 }} />, "table-data", (
                <>
                  {menuItem("Export Data…", <DownloadOutlined style={{ fontSize: 12 }} />, openExportModal, undefined, !featureFlags.exportTableData, "Table Data Export is disabled. Enable it under View → Enabled Features…")}
                  {menuItem("Import Data…", <UploadOutlined style={{ fontSize: 12 }} />, openImportModal, undefined, !featureFlags.tableDataImport, "Table Data Import is disabled. Enable it under View → Enabled Features…")}
                  {menuItem("Insert Row…", <PlusSquareOutlined style={{ fontSize: 12 }} />, openInsertRowModal, undefined, !featureFlags.insertRow, "Insert Row is disabled. Enable it under View → Enabled Features…")}
                  {menuItem("Select for Insert Target", <SyncOutlined style={{ fontSize: 12 }} />, selectForInsertTarget, undefined, !featureFlags.insertMapping, "Insert Mapping is disabled. Enable it under View → Enabled Features…")}
                  {insertTarget !== null &&
                    menuItem(`Add as Insert Source for ${insertTarget.name}`, <SyncOutlined style={{ fontSize: 12, color: "var(--accent)" }} />, selectAsInsertSource, undefined, !featureFlags.insertMapping, "Insert Mapping is disabled. Enable it under View → Enabled Features…")}
                </>
              ))}
              {menuItemSub("Tools", <BuildOutlined style={{ fontSize: 12 }} />, "table-tools", (
                <>
                  {menuItem("Backup Sets…", <SaveOutlined style={{ fontSize: 12 }} />, openBackupSets, undefined, !featureFlags.backupPoliciesAndSets, "Backup Policies & Sets is disabled. Enable it under View → Enabled Features…")}
                  {menuItem("Grants & Privileges…", <SafetyCertificateOutlined style={{ fontSize: 12 }} />, openObjectGrants)}
                  {menuItem("Tag References…", <TagsOutlined style={{ fontSize: 12 }} />, openTagReferences)}
                  {menuItem("Select for Comparison", <DiffOutlined style={{ fontSize: 12 }} />, selectObjForComparison)}
                  {pendingDiff !== null &&
                    menuItem(`Compare with: ${pendingDiff.label}`, <DiffOutlined style={{ fontSize: 12, color: "var(--accent)" }} />, compareObjWith)}
                </>
              ))}
              {/* Structure actions live at the top level (no submenu). */}
              {menuItem("Add Column…", <PlusOutlined style={{ fontSize: 12 }} />, openAddColumnModal, undefined, !featureFlags.columnManagement, "Column Management is disabled. Enable it under View → Enabled Features…")}
              {menuItem("Rename…", <EditOutlined style={{ fontSize: 12 }} />, renameObject)}
              {menuItem("Swap With…", <SwapOutlined style={{ fontSize: 12 }} />, swapTable)}
              {/* Cluster By / Drop Clustering Key stay in Properties. */}
              {menuItemSub("Clustering", <ClusterOutlined style={{ fontSize: 12 }} />, "table-clustering", (
                <>
                  {menuItem("Suspend Recluster", <PauseCircleOutlined style={{ fontSize: 12 }} />, recluster("SUSPEND"))}
                  {menuItem("Resume Recluster", <PlayCircleOutlined style={{ fontSize: 12 }} />, recluster("RESUME"))}
                </>
              ))}
              {menuItemSub("Search Optimization", <SearchOutlined style={{ fontSize: 12 }} />, "table-searchopt", (
                <>
                  {menuItem("Add…", <PlusOutlined style={{ fontSize: 12 }} />, searchOpt("ADD"))}
                  {menuItem("Drop…", <DeleteOutlined style={{ fontSize: 12 }} />, searchOpt("DROP"))}
                </>
              ))}
              {menuItemSub("Constraints", <KeyOutlined style={{ fontSize: 12 }} />, "table-constraints", (
                <>
                  {menuItem("Add Constraint…", <PlusOutlined style={{ fontSize: 12 }} />, tableConstraint("ADD"))}
                  {menuItem("Drop Constraint…", <DeleteOutlined style={{ fontSize: 12 }} />, tableConstraint("DROP"))}
                  {menuItem("Rename Constraint…", <EditOutlined style={{ fontSize: 12 }} />, tableConstraint("RENAME"))}
                  {menuItem("Alter Constraint…", <SettingOutlined style={{ fontSize: 12 }} />, tableConstraint("ALTER"))}
                </>
              ))}
              {menuItemSub("Data Metric Functions", <DashboardOutlined style={{ fontSize: 12 }} />, "table-dmf", (
                <>
                  {menuItem("Attach…", <PlusOutlined style={{ fontSize: 12 }} />, tableDmf("ADD"))}
                  {menuItem("Detach…", <DeleteOutlined style={{ fontSize: 12 }} />, tableDmf("DROP"))}
                  {menuItem("Set Schedule…", <ClockCircleOutlined style={{ fontSize: 12 }} />, tableDmfSchedule)}
                  {menuItem("Suspend…", <PauseCircleOutlined style={{ fontSize: 12 }} />, tableDmf("SUSPEND"))}
                  {menuItem("Resume…", <PlayCircleOutlined style={{ fontSize: 12 }} />, tableDmf("RESUME"))}
                  {menuItem("Modify…", <EditOutlined style={{ fontSize: 12 }} />, tableDmfModify)}
                </>
              ))}
              {menuItem("View Definition", null, viewDefinition)}
              {menuItem("Properties", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
            </>
          )}
          {ctxMenu.nodeType === "obj" && (ctxMenu.objKind === "VIEW" || ctxMenu.objKind === "DYNAMIC TABLE" || ctxMenu.objKind === "EXTERNAL TABLE" || ctxMenu.objKind === "ICEBERG TABLE" || ctxMenu.objKind === "HYBRID TABLE" || ctxMenu.objKind === "EVENT TABLE" || ctxMenu.objKind === "MATERIALIZED VIEW") &&
            menuItem("Select Top 1000 Rows", <TableOutlined style={{ fontSize: 12 }} />, selectTop1000)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "VIEW" && insertTarget !== null &&
            menuItem(`Add as Insert Source for ${insertTarget.name}`, <SyncOutlined style={{ fontSize: 12, color: "var(--accent)" }} />, selectAsInsertSource, undefined, !featureFlags.insertMapping, "Insert Mapping is disabled. Enable it under View → Enabled Features…")}
          {bulkTarget === "obj" && insertTarget !== null &&
            menuItem(
              `Add ${selectedNodeKeys.size} selected as Insert Sources for ${insertTarget.name}`,
              <SyncOutlined style={{ fontSize: 12, color: "var(--accent)" }} />,
              addSelectedAsInsertSources,
              undefined, !featureFlags.insertMapping, "Insert Mapping is disabled. Enable it under View → Enabled Features…",
            )}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "TASK" &&
            menuItem("Execute Task", <PlayCircleOutlined style={{ fontSize: 12 }} />, executeTask)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "TASK" &&
            menuItem("View Task Graph…", <ShareAltOutlined style={{ fontSize: 12 }} />, openTaskGraph, undefined, !featureFlags.taskGraphVisualizer, "Task Graph Visualizer is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "TASK" &&
            menuItem("View Run History…", <HistoryOutlined style={{ fontSize: 12 }} />, openTaskHistory)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "TASK" && !ctxMenu.isFinalizer &&
            menuItem("Delete Task Graph…", <DeleteOutlined style={{ fontSize: 12, color: "#f85149" }} />, deleteTaskGraph, "#f85149")}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "PROCEDURE" &&
            menuItem("Call Procedure", <PlayCircleOutlined style={{ fontSize: 12 }} />, callProcedure)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "FUNCTION" &&
            menuItem("Call Function…", <FunctionOutlined style={{ fontSize: 12 }} />, selectFunction)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "NOTEBOOK" &&
            menuItem("Open Notebook", <ExperimentOutlined style={{ fontSize: 12 }} />, openNotebookFromSnowflake, undefined, !featureFlags.snowparkNotebooks, "Snowpark & Notebooks is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "NOTEBOOK" &&
            menuItem("Execute Notebook…", <PlayCircleOutlined style={{ fontSize: 12 }} />, executeNotebook, undefined, !featureFlags.snowparkNotebooks, "Snowpark & Notebooks is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind === "NOTEBOOK" &&
            menuItem("Make Live", <CloudUploadOutlined style={{ fontSize: 12 }} />, makeNotebookLive, undefined, !featureFlags.snowparkNotebooks, "Snowpark & Notebooks is disabled. Enable it under View → Enabled Features…")}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind !== "TABLE" && menuItem("Grants & Privileges…", <SafetyCertificateOutlined style={{ fontSize: 12 }} />, openObjectGrants)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind !== "TABLE" && menuItem("Tag References…", <TagsOutlined style={{ fontSize: 12 }} />, openTagReferences)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind !== "TABLE" && menuItem("Insert Full Name", <CodeOutlined style={{ fontSize: 12 }} />, insertFullName)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind !== "TABLE" && kindSupportsDdl(ctxMenu.objKind) && menuItem("View Definition", null, viewDefinition)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind !== "TABLE" && ctxMenu.objKind !== "PIPE" && ctxMenu.objKind !== "STAGE" && ctxMenu.objKind !== "DYNAMIC TABLE" && ctxMenu.objKind !== "EXTERNAL TABLE" && ctxMenu.objKind !== "ICEBERG TABLE" && ctxMenu.objKind !== "HYBRID TABLE" && ctxMenu.objKind !== "EVENT TABLE" && ctxMenu.objKind !== "EXTERNAL FUNCTION" && ctxMenu.objKind !== "DATA METRIC FUNCTION" && ctxMenu.objKind !== "MATERIALIZED VIEW" && ctxMenu.objKind !== "ALERT" && ctxMenu.objKind !== "TAG" && ctxMenu.objKind !== "MASKING POLICY" && ctxMenu.objKind !== "ROW ACCESS POLICY" && ctxMenu.objKind !== "JOIN POLICY" && ctxMenu.objKind !== "PRIVACY POLICY" && ctxMenu.objKind !== "STORAGE LIFECYCLE POLICY" && ctxMenu.objKind !== "PASSWORD POLICY" && ctxMenu.objKind !== "SESSION POLICY" && ctxMenu.objKind !== "AGGREGATION POLICY" && ctxMenu.objKind !== "PROJECTION POLICY" && ctxMenu.objKind !== "AUTHENTICATION POLICY" && ctxMenu.objKind !== "PACKAGES POLICY" && ctxMenu.objKind !== "NETWORK RULE" && ctxMenu.objKind !== "IMAGE REPOSITORY" && ctxMenu.objKind !== "SERVICE" && ctxMenu.objKind !== "GATEWAY" && ctxMenu.objKind !== "CONTACT" && ctxMenu.objKind !== "STREAMLIT" && ctxMenu.objKind !== "MODEL" && ctxMenu.objKind !== "MODEL MONITOR" && ctxMenu.objKind !== "DATASET" && ctxMenu.objKind !== "CORTEX SEARCH SERVICE" && ctxMenu.objKind !== "AGENT" && ctxMenu.objKind !== "EXTERNAL AGENT" && ctxMenu.objKind !== "MCP SERVER" && ctxMenu.objKind !== "SEMANTIC VIEW" && ctxMenu.objKind !== "VIEW" && ctxMenu.objKind !== "SEQUENCE" && ctxMenu.objKind !== "STREAM" && ctxMenu.objKind !== "FUNCTION" && ctxMenu.objKind !== "PROCEDURE" && menuItem("Properties", <FileOutlined style={{ fontSize: 12 }} />, viewProperties)}
          {/* Comparison diffs via GET_DDL, which image repositories, services,
              packages policies, and models don't support — exclude them so the
              diff view can't surface a GET_DDL error for a kind that has no DDL. */}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind !== "TABLE" && kindSupportsDdl(ctxMenu.objKind) &&
            menuItem("Select for Comparison", <DiffOutlined style={{ fontSize: 12 }} />, selectObjForComparison)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind !== "TABLE" && kindSupportsDdl(ctxMenu.objKind) && pendingDiff !== null &&
            menuItem(`Compare with: ${pendingDiff.label}`, <DiffOutlined style={{ fontSize: 12, color: "var(--accent)" }} />, compareObjWith)}
          {ctxMenu.nodeType === "obj" &&
            menuItem("Dependencies & References…", <ShareAltOutlined style={{ fontSize: 12 }} />, viewDependencies)}
          {ctxMenu.nodeType === "obj" &&
            menuItem("Copy Thaw Link", <LinkOutlined style={{ fontSize: 12 }} />, copyThawLink)}
          {ctxMenu.nodeType === "obj" && ctxMenu.objKind !== "TABLE" && ctxMenu.objKind !== "FUNCTION" && ctxMenu.objKind !== "EXTERNAL FUNCTION" && ctxMenu.objKind !== "DATA METRIC FUNCTION" && ctxMenu.objKind !== "PROCEDURE" && ctxMenu.objKind !== "EXTERNAL TABLE" && ctxMenu.objKind !== "ALERT" && ctxMenu.objKind !== "NETWORK RULE" && ctxMenu.objKind !== "IMAGE REPOSITORY" && ctxMenu.objKind !== "SERVICE" && ctxMenu.objKind !== "GATEWAY" && ctxMenu.objKind !== "SNAPSHOT" && ctxMenu.objKind !== "PACKAGES POLICY" && ctxMenu.objKind !== "CORTEX SEARCH SERVICE" && ctxMenu.objKind !== "AGENT" && ctxMenu.objKind !== "EXTERNAL AGENT" && ctxMenu.objKind !== "MCP SERVER" && ctxMenu.objKind !== "MODEL MONITOR" && ctxMenu.objKind !== "DATASET" &&
            menuItem("Rename…", <EditOutlined style={{ fontSize: 12 }} />, renameObject)}
          {ctxMenu.nodeType === "obj" && <div style={{ borderTop: "1px solid var(--border)", margin: "4px 0" }} />}
          {ctxMenu.nodeType === "obj" && menuItem("Delete…", <DeleteOutlined style={{ fontSize: 12, color: "#f85149" }} />, deleteObject, "#f85149")}
          {bulkTarget === "obj" && selectedNodeKeys.size >= 2 && (
            <>
              <div style={{ borderTop: "1px solid var(--border)", margin: "4px 0" }} />
              {menuItem(
                `Delete ${selectedNodeKeys.size} selected objects…`,
                <DeleteOutlined style={{ fontSize: 12, color: "#f85149" }} />,
                deleteSelectedObjects,
                "#f85149",
              )}
            </>
          )}

          {/* Column context menu */}
          {ctxMenu.nodeType === "col" &&
            menuItem("Insert Column Name", <CodeOutlined style={{ fontSize: 12 }} />, insertColumnName)}
          {ctxMenu.nodeType === "col" &&
            menuItem("Tag References…", <TagsOutlined style={{ fontSize: 12 }} />, openColumnTagReferences)}
          {ctxMenu.nodeType === "col" && ctxMenu.colMeta?.parentKind === "DYNAMIC TABLE" && (() => {
            const disabled = !featureFlags.columnManagement;
            const reason = "Column Management is disabled. Enable it under View → Enabled Features…";
            return (
              <>
                <div style={{ borderTop: "1px solid var(--border)", margin: "4px 0" }} />
                {menuItem("Comment…", <EditOutlined style={{ fontSize: 12 }} />, dtColumnComment, undefined, disabled, reason)}
                {menuItemSub("Policies", <SafetyOutlined style={{ fontSize: 12 }} />, "dt-col-policies", (
                  <>
                    {menuItem("Set Masking Policy…", <EyeInvisibleOutlined style={{ fontSize: 12 }} />, dtColumnPolicy("MASKING"), undefined, disabled, reason)}
                    {menuItem("Unset Masking Policy…", <EyeInvisibleOutlined style={{ fontSize: 12 }} />, dtColumnUnsetPolicy("MASKING"), undefined, disabled, reason)}
                    {menuItem("Set Projection Policy…", <ColumnWidthOutlined style={{ fontSize: 12 }} />, dtColumnPolicy("PROJECTION"), undefined, disabled, reason)}
                    {menuItem("Unset Projection Policy…", <ColumnWidthOutlined style={{ fontSize: 12 }} />, dtColumnUnsetPolicy("PROJECTION"), undefined, disabled, reason)}
                  </>
                ))}
                {menuItem("Set Tag…", <TagsOutlined style={{ fontSize: 12 }} />, dtColumnSetTag, undefined, disabled, reason)}
                {menuItem("Unset Tag…", <TagsOutlined style={{ fontSize: 12 }} />, dtColumnUnsetTag, undefined, disabled, reason)}
              </>
            );
          })()}
          {ctxMenu.nodeType === "col" && ctxMenu.colMeta?.parentKind === "TABLE" && (() => {
            const disabled = !featureFlags.columnManagement;
            const reason = "Column Management is disabled. Enable it under View → Enabled Features…";
            return (
              <>
                <div style={{ borderTop: "1px solid var(--border)", margin: "4px 0" }} />
                {menuItem("Properties…", <EditOutlined style={{ fontSize: 12 }} />, openColumnProperties, undefined, disabled, reason)}
                <div style={{ borderTop: "1px solid var(--border)", margin: "4px 0" }} />
                {menuItem(dropColumnTargets().length > 1 ? `Drop ${dropColumnTargets().length} Columns…` : "Drop Column…", <DeleteOutlined style={{ fontSize: 12, color: "#f85149" }} />, dropColumn, "#f85149", disabled, reason)}
              </>
            );
          })()}
          {ctxMenu.nodeType === "col" && ctxMenu.colMeta?.parentKind === "EXTERNAL TABLE" && (() => {
            const disabled = !featureFlags.columnManagement;
            const reason = "Column Management is disabled. Enable it under View → Enabled Features…";
            return (
              <>
                <div style={{ borderTop: "1px solid var(--border)", margin: "4px 0" }} />
                {menuItem("Rename Column…", <EditOutlined style={{ fontSize: 12 }} />, renameExternalTableColumn, undefined, disabled, reason)}
                {menuItem(dropColumnTargets().length > 1 ? `Drop ${dropColumnTargets().length} Columns…` : "Drop Column…", <DeleteOutlined style={{ fontSize: 12, color: "#f85149" }} />, dropColumn, "#f85149", disabled, reason)}
              </>
            );
          })()}
        </div>
      )}

      {/* Definition modal */}
      <Modal
        open={ddlModal !== null}
        title={ddlModal?.title}
        onCancel={() => setDdlModal(null)}
        footer={[
          <Button
            key="copy"
            icon={<CopyOutlined />}
            disabled={!ddlModal?.src || !!ddlModal?.loading}
            onClick={() => {
              if (!ddlModal?.src) return;
              ClipboardSetText(ddlModal.src).then(() => message.success("Copied to clipboard"));
            }}
          >
            Copy
          </Button>,
          <Button key="close" onClick={() => setDdlModal(null)}>
            Close
          </Button>,
        ]}
        width={780}
        styles={{ body: { padding: 0 } }}
      >
        {ddlModal?.loading && (
          <div style={{ padding: 32, textAlign: "center" }}>
            <Spin />
          </div>
        )}
        {ddlModal?.error && (
          <div style={{ padding: 16, color: "#f85149", fontFamily: "monospace", fontSize: 12 }}>
            {ddlModal.error}
          </div>
        )}
        {!ddlModal?.loading && !ddlModal?.error && ddlModal?.src && (
          <pre
            style={{
              margin: 0,
              padding: 16,
              background: "var(--bg)",
              color: "var(--text)",
              fontFamily: "'JetBrains Mono', 'Cascadia Code', monospace",
              fontSize: 12,
              lineHeight: 1.6,
              overflowX: "auto",
              maxHeight: "60vh",
              overflowY: "auto",
              border: "1px solid var(--border)",
              borderRadius: 6,
            }}
          >
            {ddlModal.src}
          </pre>
        )}
      </Modal>

      {!hideAccountPanel && (
        <>
          <Divider style={{ borderColor: "var(--border)", margin: "8px 0 0" }} />
          <AccountPanel />
        </>
      )}

      {/* Task Properties modal */}
      {taskPropsModal && (
        <TaskPropertiesModal
          db={taskPropsModal.db}
          schema={taskPropsModal.schema}
          name={taskPropsModal.name}
          isFinalizer={taskPropsModal.isFinalizer}
          onClose={() => setTaskPropsModal(null)}
        />
      )}

      {/* Task Graph modal */}
      {taskGraphModal && (
        <Suspense fallback={null}>
          <TaskGraphModal
            db={taskGraphModal.db}
            schema={taskGraphModal.schema}
            taskName={taskGraphModal.name}
            onClose={() => setTaskGraphModal(null)}
            onViewProperties={(name, isFinalizer) =>
              setTaskPropsModal({ db: taskGraphModal.db, schema: taskGraphModal.schema, name, isFinalizer })
            }
          />
        </Suspense>
      )}

      {/* Task History modal */}
      {taskHistoryModal && (
        <TaskHistoryModal
          db={taskHistoryModal.db}
          schema={taskHistoryModal.schema}
          name={taskHistoryModal.name}
          isRoot={taskHistoryModal.isRoot}
          onClose={() => setTaskHistoryModal(null)}
        />
      )}

      {/* Task Statuses modal */}
      {taskStatusesModal && (
        <TaskStatusesModal
          db={taskStatusesModal.db}
          schema={taskStatusesModal.schema}
          onClose={() => setTaskStatusesModal(null)}
        />
      )}

      {/* Execute Task modal */}
      {executeTaskModal && (
        <ExecuteTaskModal
          db={executeTaskModal.db}
          schema={executeTaskModal.schema}
          name={executeTaskModal.name}
          onClose={() => setExecuteTaskModal(null)}
        />
      )}

      {/* Execute Notebook modal */}
      {executeNotebookModal && (
        <ExecuteNotebookModal
          db={executeNotebookModal.db}
          schema={executeNotebookModal.schema}
          name={executeNotebookModal.name}
          onClose={() => setExecuteNotebookModal(null)}
        />
      )}

      {/* Call Procedure modal */}
      {callModal && (
        <CallProcedureModal
          db={callModal.db}
          schema={callModal.schema}
          name={callModal.name}
          rawArgs={callModal.rawArgs}
          onClose={() => setCallModal(null)}
        />
      )}

      {/* Select Function modal */}
      {selectFunctionModal && (
        <SelectFunctionModal
          db={selectFunctionModal.db}
          schema={selectFunctionModal.schema}
          name={selectFunctionModal.name}
          rawArgs={selectFunctionModal.rawArgs}
          onClose={() => setSelectFunctionModal(null)}
        />
      )}

      {/* Create Database modal */}
      {createDbOpen && (
        <CreateDatabaseModal
          onClose={() => setCreateDbOpen(false)}
          onSuccess={refreshAllDatabases}
        />
      )}

      {/* Create Schema modal */}
      {createSchemaDb && (
        <CreateSchemaModal
          db={createSchemaDb}
          onClose={() => setCreateSchemaDb(null)}
          onSuccess={(schema) => refreshDatabaseByName(createSchemaDb, { schema })}
        />
      )}

      {/* Create Table modal */}
      {createTableModal && (
        <CreateTableModal
          db={createTableModal.db}
          schema={createTableModal.schema}
          onClose={() => setCreateTableModal(null)}
          onSuccess={() => refreshDatabaseByName(createTableModal.db, { schema: createTableModal.schema, kind: "TABLE" })}
        />
      )}
      {createStageModal && (
        <CreateStageModal
          db={createStageModal.db}
          schema={createStageModal.schema}
          onClose={() => setCreateStageModal(null)}
          onSuccess={() => refreshDatabaseByName(createStageModal.db, { schema: createStageModal.schema, kind: "STAGE" })}
        />
      )}
      {stagePropertiesModal && (
        <StagePropertiesModal
          db={stagePropertiesModal.db}
          schema={stagePropertiesModal.schema}
          name={stagePropertiesModal.name}
          onClose={() => setStagePropertiesModal(null)}
          onSuccess={() => refreshDatabaseByName(stagePropertiesModal.db)}
        />
      )}

      {stageBrowserModal && (
        <StageBrowserModal
          db={stageBrowserModal.db}
          schema={stageBrowserModal.schema}
          name={stageBrowserModal.name}
          onClose={() => setStageBrowserModal(null)}
        />
      )}

      {/* Create File Format modal */}
      {createFileFormatModal && (
        <CreateFileFormatModal
          db={createFileFormatModal.db}
          schema={createFileFormatModal.schema}
          onClose={() => setCreateFileFormatModal(null)}
          onSuccess={() => refreshDatabaseByName(createFileFormatModal.db, { schema: createFileFormatModal.schema, kind: "FILE FORMAT" })}
        />
      )}

      {/* Tables & Views report modal */}
      {objectSummariesModal && (
        <ObjectSummariesModal
          db={objectSummariesModal}
          onClose={() => setObjectSummariesModal(null)}
        />
      )}

      {/* Create Task modal */}
      {createTaskModal && (
        <CreateTaskModal
          db={createTaskModal.db}
          schema={createTaskModal.schema}
          onClose={() => setCreateTaskModal(null)}
          onSuccess={() => refreshDatabaseByName(createTaskModal.db, { schema: createTaskModal.schema, kind: "TASK" })}
        />
      )}

      {createSecretModal && (
        <CreateSecretModal
          db={createSecretModal.db}
          schema={createSecretModal.schema}
          onClose={() => setCreateSecretModal(null)}
          onSuccess={() => refreshDatabaseByName(createSecretModal.db, { schema: createSecretModal.schema, kind: "SECRET" })}
        />
      )}

      {uploadStageModal && (
        <UploadToStageModal
          db={uploadStageModal.db}
          schema={uploadStageModal.schema}
          name={uploadStageModal.name}
          initialPath={uploadStageModal.initialPath}
          onClose={() => setUploadStageModal(null)}
          onSuccess={() => {
            const m = uploadStageModal;
            // Re-fetch the right-clicked directory node (the dir flow). This shows
            // the file when it landed here or in a new sub-path under it, and is
            // never wrong when it landed elsewhere — it just re-lists this dir's
            // real contents. The stage-root flow has no node to refresh.
            if (m.nodeKey) refreshStageDir(m.db, m.schema, m.name, m.initialPath, m.nodeKey);
          }}
        />
      )}

      {modifySecretModal && (
        <ModifySecretModal
          db={modifySecretModal.db}
          schema={modifySecretModal.schema}
          name={modifySecretModal.name}
          onClose={() => setModifySecretModal(null)}
          onSuccess={() => refreshDatabaseByName(modifySecretModal.db)}
        />
      )}

      {createGitRepoModal && (
        <CreateGitRepositoryModal
          db={createGitRepoModal.db}
          schema={createGitRepoModal.schema}
          onClose={() => setCreateGitRepoModal(null)}
          onSuccess={() => refreshDatabaseByName(createGitRepoModal.db, { schema: createGitRepoModal.schema, kind: "GIT REPOSITORY" })}
        />
      )}

      {modifyGitRepoModal && (
        <ModifyGitRepositoryModal
          db={modifyGitRepoModal.db}
          schema={modifyGitRepoModal.schema}
          name={modifyGitRepoModal.name}
          onClose={() => setModifyGitRepoModal(null)}
          onSuccess={() => refreshDatabaseByName(modifyGitRepoModal.db)}
        />
      )}

      {gitCommitFilterModal && (
        <SetGitCommitFilterModal
          db={gitCommitFilterModal.db}
          schema={gitCommitFilterModal.schema}
          name={gitCommitFilterModal.name}
          onClose={() => setGitCommitFilterModal(null)}
          onSuccess={() => setTreeData((prev) => clearNodeChildren(prev, `gitcommits:${gitCommitFilterModal.db}:${gitCommitFilterModal.schema}:${gitCommitFilterModal.name}`))}
        />
      )}

      {createDbtProjectModal && (
        <CreateDbtProjectModal
          db={createDbtProjectModal.db}
          schema={createDbtProjectModal.schema}
          onClose={() => setCreateDbtProjectModal(null)}
          onSuccess={() => refreshDatabaseByName(createDbtProjectModal.db, { schema: createDbtProjectModal.schema, kind: "DBT PROJECT" })}
        />
      )}

      {executeDbtProjectModal && (
        <ExecuteDbtProjectModal
          db={executeDbtProjectModal.db}
          schema={executeDbtProjectModal.schema}
          name={executeDbtProjectModal.name}
          onClose={() => setExecuteDbtProjectModal(null)}
        />
      )}

      {modifyDbtProjectModal && (
        <ModifyDbtProjectModal
          db={modifyDbtProjectModal.db}
          schema={modifyDbtProjectModal.schema}
          name={modifyDbtProjectModal.name}
          onClose={() => setModifyDbtProjectModal(null)}
          onSuccess={() => refreshDatabaseByName(modifyDbtProjectModal.db)}
        />
      )}

      {addDbtProjectVersionModal && (
        <AddDbtProjectVersionModal
          db={addDbtProjectVersionModal.db}
          schema={addDbtProjectVersionModal.schema}
          name={addDbtProjectVersionModal.name}
          onClose={() => setAddDbtProjectVersionModal(null)}
          onSuccess={() => refreshDatabaseByName(addDbtProjectVersionModal.db)}
        />
      )}

      {createDynamicTableModal && (
        <CreateDynamicTableModal
          db={createDynamicTableModal.db}
          schema={createDynamicTableModal.schema}
          onClose={() => setCreateDynamicTableModal(null)}
          onSuccess={() => refreshDatabaseByName(createDynamicTableModal.db, { schema: createDynamicTableModal.schema, kind: "DYNAMIC TABLE" })}
        />
      )}

      {dynamicTablePropsModal && (
        <DynamicTablePropertiesModal
          db={dynamicTablePropsModal.db}
          schema={dynamicTablePropsModal.schema}
          name={dynamicTablePropsModal.name}
          onClose={() => setDynamicTablePropsModal(null)}
        />
      )}

      {dtRefreshHistoryModal && (
        <DynamicTableRefreshHistoryModal
          db={dtRefreshHistoryModal.db}
          schema={dtRefreshHistoryModal.schema}
          name={dtRefreshHistoryModal.name}
          onClose={() => setDtRefreshHistoryModal(null)}
        />
      )}

      {createExternalTableModal && (
        <CreateExternalTableModal
          db={createExternalTableModal.db}
          schema={createExternalTableModal.schema}
          onClose={() => setCreateExternalTableModal(null)}
          onSuccess={() => refreshDatabaseByName(createExternalTableModal.db, { schema: createExternalTableModal.schema, kind: "EXTERNAL TABLE" })}
        />
      )}

      {createMaterializedViewModal && (
        <CreateMaterializedViewModal
          db={createMaterializedViewModal.db}
          schema={createMaterializedViewModal.schema}
          onClose={() => setCreateMaterializedViewModal(null)}
          onSuccess={() => refreshDatabaseByName(createMaterializedViewModal.db, { schema: createMaterializedViewModal.schema, kind: "MATERIALIZED VIEW" })}
        />
      )}

      {materializedViewPropsModal && (
        <MaterializedViewPropertiesModal
          db={materializedViewPropsModal.db}
          schema={materializedViewPropsModal.schema}
          name={materializedViewPropsModal.name}
          onClose={() => setMaterializedViewPropsModal(null)}
        />
      )}

      {createViewModal && (
        <CreateViewModal
          db={createViewModal.db}
          schema={createViewModal.schema}
          onClose={() => setCreateViewModal(null)}
          onSuccess={() => refreshDatabaseByName(createViewModal.db, { schema: createViewModal.schema, kind: "VIEW" })}
        />
      )}

      {viewPropsModal && (
        <ViewPropertiesModal
          db={viewPropsModal.db}
          schema={viewPropsModal.schema}
          name={viewPropsModal.name}
          onClose={() => setViewPropsModal(null)}
          onSuccess={() => refreshDatabaseByName(viewPropsModal.db, { schema: viewPropsModal.schema, kind: "VIEW" })}
        />
      )}

      {createSequenceModal && (
        <CreateSequenceModal
          db={createSequenceModal.db}
          schema={createSequenceModal.schema}
          onClose={() => setCreateSequenceModal(null)}
          onSuccess={() => refreshDatabaseByName(createSequenceModal.db, { schema: createSequenceModal.schema, kind: "SEQUENCE" })}
        />
      )}

      {sequencePropsModal && (
        <SequencePropertiesModal
          db={sequencePropsModal.db}
          schema={sequencePropsModal.schema}
          name={sequencePropsModal.name}
          onClose={() => setSequencePropsModal(null)}
        />
      )}

      {schemaPropsModal && (
        <SchemaPropertiesModal
          db={schemaPropsModal.db}
          schema={schemaPropsModal.schema}
          name={schemaPropsModal.name}
          readOnly={schemaPropsModal.readOnly}
          onClose={() => setSchemaPropsModal(null)}
        />
      )}

      {dbPropsModal && (
        <DatabasePropertiesModal
          db={dbPropsModal.db}
          name={dbPropsModal.name}
          onClose={() => setDbPropsModal(null)}
        />
      )}

      {createStreamModal && (
        <CreateStreamModal
          db={createStreamModal.db}
          schema={createStreamModal.schema}
          onClose={() => setCreateStreamModal(null)}
          onSuccess={() => refreshDatabaseByName(createStreamModal.db, { schema: createStreamModal.schema, kind: "STREAM" })}
        />
      )}

      {streamPropsModal && (
        <StreamPropertiesModal
          db={streamPropsModal.db}
          schema={streamPropsModal.schema}
          name={streamPropsModal.name}
          onClose={() => setStreamPropsModal(null)}
        />
      )}

      {createFunctionModal && (
        <CreateFunctionModal
          db={createFunctionModal.db}
          schema={createFunctionModal.schema}
          onClose={() => setCreateFunctionModal(null)}
          onSuccess={() => refreshDatabaseByName(createFunctionModal.db, { schema: createFunctionModal.schema, kind: "FUNCTION" })}
        />
      )}

      {functionPropsModal && (
        <FunctionPropertiesModal
          db={functionPropsModal.db}
          schema={functionPropsModal.schema}
          name={functionPropsModal.name}
          args={functionPropsModal.args}
          onClose={() => setFunctionPropsModal(null)}
        />
      )}

      {createProcedureModal && (
        <CreateProcedureModal
          db={createProcedureModal.db}
          schema={createProcedureModal.schema}
          onClose={() => setCreateProcedureModal(null)}
          onSuccess={() => refreshDatabaseByName(createProcedureModal.db, { schema: createProcedureModal.schema, kind: "PROCEDURE" })}
        />
      )}

      {procedurePropsModal && (
        <ProcedurePropertiesModal
          db={procedurePropsModal.db}
          schema={procedurePropsModal.schema}
          name={procedurePropsModal.name}
          args={procedurePropsModal.args}
          onClose={() => setProcedurePropsModal(null)}
        />
      )}

      {createAlertModal && (
        <CreateAlertModal
          db={createAlertModal.db}
          schema={createAlertModal.schema}
          onClose={() => setCreateAlertModal(null)}
          onSuccess={() => refreshDatabaseByName(createAlertModal.db, { schema: createAlertModal.schema, kind: "ALERT" })}
        />
      )}

      {alertPropsModal && (
        <AlertPropertiesModal
          db={alertPropsModal.db}
          schema={alertPropsModal.schema}
          name={alertPropsModal.name}
          onClose={() => setAlertPropsModal(null)}
        />
      )}

      {createTagModal && (
        <CreateTagModal
          db={createTagModal.db}
          schema={createTagModal.schema}
          onClose={() => setCreateTagModal(null)}
          onSuccess={() => refreshDatabaseByName(createTagModal.db, { schema: createTagModal.schema, kind: "TAG" })}
        />
      )}

      {tagPropsModal && (
        <TagPropertiesModal
          db={tagPropsModal.db}
          schema={tagPropsModal.schema}
          name={tagPropsModal.name}
          onClose={() => setTagPropsModal(null)}
        />
      )}

      {tagRefsModal && (
        <TagReferencesModal
          db={tagRefsModal.db}
          schema={tagRefsModal.schema}
          name={tagRefsModal.name}
          kind={tagRefsModal.kind}
          args={tagRefsModal.args}
          column={tagRefsModal.column}
          onClose={() => setTagRefsModal(null)}
        />
      )}

      {grantsModal && (
        <ObjectGrantsModal
          target={grantsModal}
          onClose={() => setGrantsModal(null)}
        />
      )}

      {createMaskingPolicyModal && (
        <CreateMaskingPolicyModal
          db={createMaskingPolicyModal.db}
          schema={createMaskingPolicyModal.schema}
          onClose={() => setCreateMaskingPolicyModal(null)}
          onSuccess={() => refreshDatabaseByName(createMaskingPolicyModal.db, { schema: createMaskingPolicyModal.schema, kind: "MASKING POLICY" })}
        />
      )}

      {maskingPolicyPropsModal && (
        <MaskingPolicyPropertiesModal
          db={maskingPolicyPropsModal.db}
          schema={maskingPolicyPropsModal.schema}
          name={maskingPolicyPropsModal.name}
          onClose={() => setMaskingPolicyPropsModal(null)}
        />
      )}

      {createPasswordPolicyModal && (
        <CreatePasswordPolicyModal
          db={createPasswordPolicyModal.db}
          schema={createPasswordPolicyModal.schema}
          onClose={() => setCreatePasswordPolicyModal(null)}
          onSuccess={() => refreshDatabaseByName(createPasswordPolicyModal.db, { schema: createPasswordPolicyModal.schema, kind: "PASSWORD POLICY" })}
        />
      )}

      {passwordPolicyPropsModal && (
        <PasswordPolicyPropertiesModal
          db={passwordPolicyPropsModal.db}
          schema={passwordPolicyPropsModal.schema}
          name={passwordPolicyPropsModal.name}
          onClose={() => setPasswordPolicyPropsModal(null)}
        />
      )}

      {createSessionPolicyModal && (
        <CreateSessionPolicyModal
          db={createSessionPolicyModal.db}
          schema={createSessionPolicyModal.schema}
          onClose={() => setCreateSessionPolicyModal(null)}
          onSuccess={() => refreshDatabaseByName(createSessionPolicyModal.db, { schema: createSessionPolicyModal.schema, kind: "SESSION POLICY" })}
        />
      )}

      {sessionPolicyPropsModal && (
        <SessionPolicyPropertiesModal
          db={sessionPolicyPropsModal.db}
          schema={sessionPolicyPropsModal.schema}
          name={sessionPolicyPropsModal.name}
          onClose={() => setSessionPolicyPropsModal(null)}
        />
      )}

      {createAggregationPolicyModal && (
        <CreateAggregationPolicyModal
          db={createAggregationPolicyModal.db}
          schema={createAggregationPolicyModal.schema}
          onClose={() => setCreateAggregationPolicyModal(null)}
          onSuccess={() => refreshDatabaseByName(createAggregationPolicyModal.db, { schema: createAggregationPolicyModal.schema, kind: "AGGREGATION POLICY" })}
        />
      )}

      {aggregationPolicyPropsModal && (
        <AggregationPolicyPropertiesModal
          db={aggregationPolicyPropsModal.db}
          schema={aggregationPolicyPropsModal.schema}
          name={aggregationPolicyPropsModal.name}
          onClose={() => setAggregationPolicyPropsModal(null)}
        />
      )}

      {createProjectionPolicyModal && (
        <CreateProjectionPolicyModal
          db={createProjectionPolicyModal.db}
          schema={createProjectionPolicyModal.schema}
          onClose={() => setCreateProjectionPolicyModal(null)}
          onSuccess={() => refreshDatabaseByName(createProjectionPolicyModal.db, { schema: createProjectionPolicyModal.schema, kind: "PROJECTION POLICY" })}
        />
      )}

      {projectionPolicyPropsModal && (
        <ProjectionPolicyPropertiesModal
          db={projectionPolicyPropsModal.db}
          schema={projectionPolicyPropsModal.schema}
          name={projectionPolicyPropsModal.name}
          onClose={() => setProjectionPolicyPropsModal(null)}
        />
      )}

      {createAuthenticationPolicyModal && (
        <CreateAuthenticationPolicyModal
          db={createAuthenticationPolicyModal.db}
          schema={createAuthenticationPolicyModal.schema}
          onClose={() => setCreateAuthenticationPolicyModal(null)}
          onSuccess={() => refreshDatabaseByName(createAuthenticationPolicyModal.db, { schema: createAuthenticationPolicyModal.schema, kind: "AUTHENTICATION POLICY" })}
        />
      )}

      {authenticationPolicyPropsModal && (
        <AuthenticationPolicyPropertiesModal
          db={authenticationPolicyPropsModal.db}
          schema={authenticationPolicyPropsModal.schema}
          name={authenticationPolicyPropsModal.name}
          onClose={() => setAuthenticationPolicyPropsModal(null)}
        />
      )}

      {createPackagesPolicyModal && (
        <CreatePackagesPolicyModal
          db={createPackagesPolicyModal.db}
          schema={createPackagesPolicyModal.schema}
          onClose={() => setCreatePackagesPolicyModal(null)}
          onSuccess={() => refreshDatabaseByName(createPackagesPolicyModal.db, { schema: createPackagesPolicyModal.schema, kind: "PACKAGES POLICY" })}
        />
      )}

      {packagesPolicyPropsModal && (
        <PackagesPolicyPropertiesModal
          db={packagesPolicyPropsModal.db}
          schema={packagesPolicyPropsModal.schema}
          name={packagesPolicyPropsModal.name}
          onClose={() => setPackagesPolicyPropsModal(null)}
        />
      )}

      {createRowAccessPolicyModal && (
        <CreateRowAccessPolicyModal
          db={createRowAccessPolicyModal.db}
          schema={createRowAccessPolicyModal.schema}
          onClose={() => setCreateRowAccessPolicyModal(null)}
          onSuccess={() => refreshDatabaseByName(createRowAccessPolicyModal.db, { schema: createRowAccessPolicyModal.schema, kind: "ROW ACCESS POLICY" })}
        />
      )}

      {rowAccessPolicyPropsModal && (
        <RowAccessPolicyPropertiesModal
          db={rowAccessPolicyPropsModal.db}
          schema={rowAccessPolicyPropsModal.schema}
          name={rowAccessPolicyPropsModal.name}
          onClose={() => setRowAccessPolicyPropsModal(null)}
        />
      )}

      {createJoinPolicyModal && (
        <CreateJoinPolicyModal
          db={createJoinPolicyModal.db}
          schema={createJoinPolicyModal.schema}
          onClose={() => setCreateJoinPolicyModal(null)}
          onSuccess={() => refreshDatabaseByName(createJoinPolicyModal.db, { schema: createJoinPolicyModal.schema, kind: "JOIN POLICY" })}
        />
      )}

      {joinPolicyPropsModal && (
        <JoinPolicyPropertiesModal
          db={joinPolicyPropsModal.db}
          schema={joinPolicyPropsModal.schema}
          name={joinPolicyPropsModal.name}
          onClose={() => setJoinPolicyPropsModal(null)}
        />
      )}

      {createPrivacyPolicyModal && (
        <CreatePrivacyPolicyModal
          db={createPrivacyPolicyModal.db}
          schema={createPrivacyPolicyModal.schema}
          onClose={() => setCreatePrivacyPolicyModal(null)}
          onSuccess={() => refreshDatabaseByName(createPrivacyPolicyModal.db, { schema: createPrivacyPolicyModal.schema, kind: "PRIVACY POLICY" })}
        />
      )}

      {privacyPolicyPropsModal && (
        <PrivacyPolicyPropertiesModal
          db={privacyPolicyPropsModal.db}
          schema={privacyPolicyPropsModal.schema}
          name={privacyPolicyPropsModal.name}
          onClose={() => setPrivacyPolicyPropsModal(null)}
        />
      )}

      {createStorageLifecyclePolicyModal && (
        <CreateStorageLifecyclePolicyModal
          db={createStorageLifecyclePolicyModal.db}
          schema={createStorageLifecyclePolicyModal.schema}
          onClose={() => setCreateStorageLifecyclePolicyModal(null)}
          onSuccess={() => refreshDatabaseByName(createStorageLifecyclePolicyModal.db, { schema: createStorageLifecyclePolicyModal.schema, kind: "STORAGE LIFECYCLE POLICY" })}
        />
      )}

      {storageLifecyclePolicyPropsModal && (
        <StorageLifecyclePolicyPropertiesModal
          db={storageLifecyclePolicyPropsModal.db}
          schema={storageLifecyclePolicyPropsModal.schema}
          name={storageLifecyclePolicyPropsModal.name}
          onClose={() => setStorageLifecyclePolicyPropsModal(null)}
        />
      )}

      {createNetworkRuleModal && (
        <CreateNetworkRuleModal
          db={createNetworkRuleModal.db}
          schema={createNetworkRuleModal.schema}
          onClose={() => setCreateNetworkRuleModal(null)}
          onSuccess={() => refreshDatabaseByName(createNetworkRuleModal.db, { schema: createNetworkRuleModal.schema, kind: "NETWORK RULE" })}
        />
      )}

      {networkRulePropsModal && (
        <NetworkRulePropertiesModal
          db={networkRulePropsModal.db}
          schema={networkRulePropsModal.schema}
          name={networkRulePropsModal.name}
          onClose={() => setNetworkRulePropsModal(null)}
        />
      )}

      {createImageRepositoryModal && (
        <CreateImageRepositoryModal
          db={createImageRepositoryModal.db}
          schema={createImageRepositoryModal.schema}
          onClose={() => setCreateImageRepositoryModal(null)}
          onSuccess={() => refreshDatabaseByName(createImageRepositoryModal.db, { schema: createImageRepositoryModal.schema, kind: "IMAGE REPOSITORY" })}
        />
      )}

      {snapshotModal?.mode === "create" && (
        <CreateSnapshotModal
          db={snapshotModal.db}
          schema={snapshotModal.schema}
          onClose={() => setSnapshotModal(null)}
          onSuccess={() => refreshDatabaseByName(snapshotModal.db, { schema: snapshotModal.schema, kind: "SNAPSHOT" })}
        />
      )}

      {snapshotModal?.mode === "restore" && (
        <RestoreSnapshotModal
          db={snapshotModal.db}
          schema={snapshotModal.schema}
          onClose={() => setSnapshotModal(null)}
          onSuccess={(n) => {
            message.success(`Restored snapshot "${n}"`);
            refreshDatabaseByName(snapshotModal.db, { schema: snapshotModal.schema, kind: "SNAPSHOT" });
          }}
        />
      )}

      {snapshotPropsModal && (
        <SnapshotPropertiesModal
          db={snapshotPropsModal.db}
          schema={snapshotPropsModal.schema}
          name={snapshotPropsModal.name}
          onClose={() => setSnapshotPropsModal(null)}
        />
      )}

      {imageRepositoryPropsModal && (
        <ImageRepositoryPropertiesModal
          db={imageRepositoryPropsModal.db}
          schema={imageRepositoryPropsModal.schema}
          name={imageRepositoryPropsModal.name}
          onClose={() => setImageRepositoryPropsModal(null)}
        />
      )}

      {createModelModal && (
        <CreateModelModal
          db={createModelModal.db}
          schema={createModelModal.schema}
          onClose={() => setCreateModelModal(null)}
          onSuccess={() => refreshDatabaseByName(createModelModal.db, { schema: createModelModal.schema, kind: "MODEL" })}
        />
      )}

      {modelPropsModal && (
        <ModelPropertiesModal
          db={modelPropsModal.db}
          schema={modelPropsModal.schema}
          name={modelPropsModal.name}
          onClose={() => setModelPropsModal(null)}
        />
      )}

      {createModelMonitorModal && (
        <CreateModelMonitorModal
          db={createModelMonitorModal.db}
          schema={createModelMonitorModal.schema}
          onClose={() => setCreateModelMonitorModal(null)}
          onSuccess={() => refreshDatabaseByName(createModelMonitorModal.db, { schema: createModelMonitorModal.schema, kind: "MODEL MONITOR" })}
        />
      )}

      {createDatasetModal && (
        <CreateDatasetModal
          db={createDatasetModal.db}
          schema={createDatasetModal.schema}
          onClose={() => setCreateDatasetModal(null)}
          onSuccess={() => refreshDatabaseByName(createDatasetModal.db, { schema: createDatasetModal.schema, kind: "DATASET" })}
        />
      )}

      {datasetPropsModal && (
        <DatasetPropertiesModal
          db={datasetPropsModal.db}
          schema={datasetPropsModal.schema}
          name={datasetPropsModal.name}
          onClose={() => setDatasetPropsModal(null)}
        />
      )}

      {modelMonitorPropsModal && (
        <ModelMonitorPropertiesModal
          db={modelMonitorPropsModal.db}
          schema={modelMonitorPropsModal.schema}
          name={modelMonitorPropsModal.name}
          onClose={() => setModelMonitorPropsModal(null)}
        />
      )}

      {createCortexSearchModal && (
        <CreateCortexSearchServiceModal
          db={createCortexSearchModal.db}
          schema={createCortexSearchModal.schema}
          onClose={() => setCreateCortexSearchModal(null)}
          onSuccess={() => refreshDatabaseByName(createCortexSearchModal.db, { schema: createCortexSearchModal.schema, kind: "CORTEX SEARCH SERVICE" })}
        />
      )}

      {cortexSearchPropsModal && (
        <CortexSearchServicePropertiesModal
          db={cortexSearchPropsModal.db}
          schema={cortexSearchPropsModal.schema}
          name={cortexSearchPropsModal.name}
          onClose={() => setCortexSearchPropsModal(null)}
        />
      )}

      {createAgentModal && (
        <CreateAgentModal
          db={createAgentModal.db}
          schema={createAgentModal.schema}
          onClose={() => setCreateAgentModal(null)}
          onSuccess={() => refreshDatabaseByName(createAgentModal.db, { schema: createAgentModal.schema, kind: "AGENT" })}
        />
      )}

      {agentPropsModal && (
        <AgentPropertiesModal
          db={agentPropsModal.db}
          schema={agentPropsModal.schema}
          name={agentPropsModal.name}
          onClose={() => setAgentPropsModal(null)}
        />
      )}

      {createExternalAgentModal && (
        <CreateExternalAgentModal
          db={createExternalAgentModal.db}
          schema={createExternalAgentModal.schema}
          onClose={() => setCreateExternalAgentModal(null)}
          onSuccess={() => refreshDatabaseByName(createExternalAgentModal.db, { schema: createExternalAgentModal.schema, kind: "EXTERNAL AGENT" })}
        />
      )}

      {externalAgentPropsModal && (
        <ExternalAgentPropertiesModal
          db={externalAgentPropsModal.db}
          schema={externalAgentPropsModal.schema}
          name={externalAgentPropsModal.name}
          onClose={() => setExternalAgentPropsModal(null)}
        />
      )}

      {createMCPServerModal && (
        <CreateMCPServerModal
          db={createMCPServerModal.db}
          schema={createMCPServerModal.schema}
          onClose={() => setCreateMCPServerModal(null)}
          onSuccess={() => refreshDatabaseByName(createMCPServerModal.db, { schema: createMCPServerModal.schema, kind: "MCP SERVER" })}
        />
      )}

      {mcpServerPropsModal && (
        <MCPServerPropertiesModal
          db={mcpServerPropsModal.db}
          schema={mcpServerPropsModal.schema}
          name={mcpServerPropsModal.name}
          onClose={() => setMCPServerPropsModal(null)}
        />
      )}

      {createSemanticViewModal && (
        <CreateSemanticViewModal
          db={createSemanticViewModal.db}
          schema={createSemanticViewModal.schema}
          onClose={() => setCreateSemanticViewModal(null)}
          onSuccess={() => refreshDatabaseByName(createSemanticViewModal.db, { schema: createSemanticViewModal.schema, kind: "SEMANTIC VIEW" })}
        />
      )}

      {semanticViewPropsModal && (
        <SemanticViewPropertiesModal
          db={semanticViewPropsModal.db}
          schema={semanticViewPropsModal.schema}
          name={semanticViewPropsModal.name}
          onClose={() => setSemanticViewPropsModal(null)}
        />
      )}

      {createServiceModal && (
        <CreateServiceModal
          db={createServiceModal.db}
          schema={createServiceModal.schema}
          onClose={() => setCreateServiceModal(null)}
          onSuccess={() => refreshDatabaseByName(createServiceModal.db, { schema: createServiceModal.schema, kind: "SERVICE" })}
        />
      )}

      {servicePropsModal && (
        <ServicePropertiesModal
          db={servicePropsModal.db}
          schema={servicePropsModal.schema}
          name={servicePropsModal.name}
          onClose={() => setServicePropsModal(null)}
        />
      )}

      {createGatewayModal && (
        <CreateGatewayModal
          db={createGatewayModal.db}
          schema={createGatewayModal.schema}
          onClose={() => setCreateGatewayModal(null)}
          onSuccess={() => refreshDatabaseByName(createGatewayModal.db, { schema: createGatewayModal.schema, kind: "GATEWAY" })}
        />
      )}

      {gatewayPropsModal && (
        <GatewayPropertiesModal
          db={gatewayPropsModal.db}
          schema={gatewayPropsModal.schema}
          name={gatewayPropsModal.name}
          onClose={() => setGatewayPropsModal(null)}
        />
      )}

      {createContactModal && (
        <CreateContactModal
          db={createContactModal.db}
          schema={createContactModal.schema}
          onClose={() => setCreateContactModal(null)}
          onSuccess={() => refreshDatabaseByName(createContactModal.db, { schema: createContactModal.schema, kind: "CONTACT" })}
        />
      )}

      {contactPropsModal && (
        <ContactPropertiesModal
          db={contactPropsModal.db}
          schema={contactPropsModal.schema}
          name={contactPropsModal.name}
          onClose={() => setContactPropsModal(null)}
        />
      )}

      {createStreamlitModal && (
        <CreateStreamlitModal
          db={createStreamlitModal.db}
          schema={createStreamlitModal.schema}
          onClose={() => setCreateStreamlitModal(null)}
          onSuccess={() => refreshDatabaseByName(createStreamlitModal.db, { schema: createStreamlitModal.schema, kind: "STREAMLIT" })}
        />
      )}

      {deployStreamlitModal && (
        <DeployStreamlitModal
          db={deployStreamlitModal.db}
          schema={deployStreamlitModal.schema}
          initialName={deployStreamlitModal.name}
          initialLocalDir={deployStreamlitModal.localDir}
          onClose={() => setDeployStreamlitModal(null)}
          onSuccess={() => refreshDatabaseByName(deployStreamlitModal.db, { schema: deployStreamlitModal.schema, kind: "STREAMLIT" })}
        />
      )}

      {templateStreamlitModal && (
        <NewStreamlitFromTemplateModal
          onClose={() => setTemplateStreamlitModal(null)}
          // "Deploy now" needs a target schema; offer it only when the active
          // session has one (the menu-bar launch may not).
          onDeployNow={
            templateStreamlitModal.db && templateStreamlitModal.schema
              ? (destDir) => {
                  const { db, schema } = templateStreamlitModal;
                  setTemplateStreamlitModal(null);
                  setDeployStreamlitModal({ db, schema, localDir: destDir });
                }
              : undefined
          }
        />
      )}

      {streamlitPropsModal && (
        <StreamlitPropertiesModal
          db={streamlitPropsModal.db}
          schema={streamlitPropsModal.schema}
          name={streamlitPropsModal.name}
          onClose={() => setStreamlitPropsModal(null)}
        />
      )}

      {createNotebookModal && (
        <CreateNotebookModal
          db={createNotebookModal.db}
          schema={createNotebookModal.schema}
          onClose={() => setCreateNotebookModal(null)}
          onSuccess={() => refreshDatabaseByName(createNotebookModal.db, { schema: createNotebookModal.schema, kind: "NOTEBOOK" })}
        />
      )}

      {externalTablePropsModal && (
        <ExternalTablePropertiesModal
          db={externalTablePropsModal.db}
          schema={externalTablePropsModal.schema}
          name={externalTablePropsModal.name}
          onClose={() => setExternalTablePropsModal(null)}
        />
      )}

      {createIcebergTableModal && (
        <CreateIcebergTableModal
          db={createIcebergTableModal.db}
          schema={createIcebergTableModal.schema}
          onClose={() => setCreateIcebergTableModal(null)}
          onSuccess={() => refreshDatabaseByName(createIcebergTableModal.db, { schema: createIcebergTableModal.schema, kind: "ICEBERG TABLE" })}
        />
      )}

      {icebergTablePropsModal && (
        <IcebergTablePropertiesModal
          db={icebergTablePropsModal.db}
          schema={icebergTablePropsModal.schema}
          name={icebergTablePropsModal.name}
          onClose={() => setIcebergTablePropsModal(null)}
        />
      )}

      {createHybridTableModal && (
        <CreateHybridTableModal
          db={createHybridTableModal.db}
          schema={createHybridTableModal.schema}
          onClose={() => setCreateHybridTableModal(null)}
          onSuccess={() => refreshDatabaseByName(createHybridTableModal.db, { schema: createHybridTableModal.schema, kind: "HYBRID TABLE" })}
        />
      )}

      {hybridTablePropsModal && (
        <HybridTablePropertiesModal
          db={hybridTablePropsModal.db}
          schema={hybridTablePropsModal.schema}
          name={hybridTablePropsModal.name}
          onClose={() => setHybridTablePropsModal(null)}
        />
      )}

      {createEventTableModal && (
        <CreateEventTableModal
          db={createEventTableModal.db}
          schema={createEventTableModal.schema}
          onClose={() => setCreateEventTableModal(null)}
          onSuccess={() => refreshDatabaseByName(createEventTableModal.db, { schema: createEventTableModal.schema, kind: "EVENT TABLE" })}
        />
      )}

      {eventTablePropsModal && (
        <EventTablePropertiesModal
          db={eventTablePropsModal.db}
          schema={eventTablePropsModal.schema}
          name={eventTablePropsModal.name}
          onClose={() => setEventTablePropsModal(null)}
        />
      )}

      {createExternalFunctionModal && (
        <CreateExternalFunctionModal
          db={createExternalFunctionModal.db}
          schema={createExternalFunctionModal.schema}
          onClose={() => setCreateExternalFunctionModal(null)}
          onSuccess={() => refreshDatabaseByName(createExternalFunctionModal.db, { schema: createExternalFunctionModal.schema, kind: "EXTERNAL FUNCTION" })}
        />
      )}

      {externalFunctionPropsModal && (
        <ExternalFunctionPropertiesModal
          db={externalFunctionPropsModal.db}
          schema={externalFunctionPropsModal.schema}
          name={externalFunctionPropsModal.name}
          args={externalFunctionPropsModal.args}
          onClose={() => setExternalFunctionPropsModal(null)}
        />
      )}

      {createDataMetricFunctionModal && (
        <CreateDataMetricFunctionModal
          db={createDataMetricFunctionModal.db}
          schema={createDataMetricFunctionModal.schema}
          onClose={() => setCreateDataMetricFunctionModal(null)}
          onSuccess={() => refreshDatabaseByName(createDataMetricFunctionModal.db, { schema: createDataMetricFunctionModal.schema, kind: "DATA METRIC FUNCTION" })}
        />
      )}

      {dataMetricFunctionPropsModal && (
        <DataMetricFunctionPropertiesModal
          db={dataMetricFunctionPropsModal.db}
          schema={dataMetricFunctionPropsModal.schema}
          name={dataMetricFunctionPropsModal.name}
          args={dataMetricFunctionPropsModal.args}
          onClose={() => setDataMetricFunctionPropsModal(null)}
          onChanged={() => refreshDatabaseByName(dataMetricFunctionPropsModal.db, { schema: dataMetricFunctionPropsModal.schema, kind: "DATA METRIC FUNCTION" })}
        />
      )}

      {createPipeModal && (
        <CreatePipeModal
          db={createPipeModal.db}
          schema={createPipeModal.schema}
          onClose={() => setCreatePipeModal(null)}
          onSuccess={() => refreshDatabaseByName(createPipeModal.db, { schema: createPipeModal.schema, kind: "PIPE" })}
        />
      )}

      {pipePropsModal && (
        <PipePropertiesModal
          db={pipePropsModal.db}
          schema={pipePropsModal.schema}
          name={pipePropsModal.name}
          onClose={() => setPipePropsModal(null)}
        />
      )}

      {refreshPipeModal && (
        <RefreshPipeModal
          db={refreshPipeModal.db}
          schema={refreshPipeModal.schema}
          name={refreshPipeModal.name}
          onClose={() => setRefreshPipeModal(null)}
        />
      )}

      {pipeCopyHistoryModal && (
        <PipeCopyHistoryModal
          db={pipeCopyHistoryModal.db}
          schema={pipeCopyHistoryModal.schema}
          name={pipeCopyHistoryModal.name}
          onClose={() => setPipeCopyHistoryModal(null)}
        />
      )}

      {pipeStatusModal && (
        <PipeStatusModal
          db={pipeStatusModal.db}
          schema={pipeStatusModal.schema}
          name={pipeStatusModal.name}
          onClose={() => setPipeStatusModal(null)}
        />
      )}

      {/* Backup Sets modal */}
      {backupSetsModal && (
        <BackupSetsModal
          scopeType={backupSetsModal.scopeType}
          db={backupSetsModal.db}
          schema={backupSetsModal.schema}
          table={backupSetsModal.table}
          onClose={() => setBackupSetsModal(null)}
        />
      )}

      {/* Dependencies modal */}
      {depsModal && (
        <DependenciesModal
          open
          database={depsModal.db}
          schema={depsModal.schema}
          kind={depsModal.kind}
          name={depsModal.name}
          arguments={depsModal.args}
          onClose={() => setDepsModal(null)}
        />
      )}

      {/* Show Dropped Objects — schema scope (tables + iceberg tables) */}
      <Modal
        open={undropModal !== null}
        title={undropModal ? `Dropped objects — ${undropModal.db}.${undropModal.schema}` : ""}
        onCancel={() => setUndropModal(null)}
        footer={null}
        width={560}
      >
        {undropModal?.tables === null && !undropModal?.error && (
          <div style={{ textAlign: "center", padding: "24px 0" }}>
            <Spin />
          </div>
        )}
        {undropModal?.error && (
          <div style={{ color: "#f85149", fontFamily: "monospace", fontSize: 12, padding: 8 }}>
            {undropModal.error}
          </div>
        )}
        {undropModal?.tables !== null && !undropModal?.error && undropModal?.tables?.length === 0 && (
          <div style={{ color: "var(--text-muted)", fontSize: 13, padding: "12px 0" }}>
            No dropped objects found within the Time Travel retention window.
          </div>
        )}
        {undropModal?.tables && !undropModal.error && undropModal.tables.length > 0 && (
          <DroppedObjectGroups
            objects={undropModal.tables}
            onUndrop={(obj) => undropSchemaObject(undropModal.db, undropModal.schema, obj)}
          />
        )}
      </Modal>
      {/* Show Dropped Objects — database scope (schemas) */}
      <Modal
        open={undropSchemasModal !== null}
        title={undropSchemasModal ? `Dropped objects — ${undropSchemasModal.db}` : ""}
        onCancel={() => setUndropSchemasModal(null)}
        footer={null}
        width={560}
      >
        {undropSchemasModal?.schemas === null && !undropSchemasModal?.error && (
          <div style={{ textAlign: "center", padding: "24px 0" }}><Spin /></div>
        )}
        {undropSchemasModal?.error && (
          <div style={{ color: "#f85149", fontFamily: "monospace", fontSize: 12, padding: 8 }}>
            {undropSchemasModal.error}
          </div>
        )}
        {undropSchemasModal?.schemas !== null && !undropSchemasModal?.error && undropSchemasModal?.schemas?.length === 0 && (
          <div style={{ color: "var(--text-muted)", fontSize: 13, padding: "12px 0" }}>
            No dropped objects found within the Time Travel retention window.
          </div>
        )}
        {undropSchemasModal?.schemas && !undropSchemasModal.error && undropSchemasModal.schemas.length > 0 && (
          <DroppedObjectGroups
            objects={undropSchemasModal.schemas}
            onUndrop={(obj) => undropSchema(undropSchemasModal.db, obj.name)}
          />
        )}
      </Modal>

      {/* Show Dropped Objects — account scope (databases) */}
      <Modal
        open={undropDatabasesModal !== null}
        title="Dropped objects — account"
        onCancel={() => setUndropDatabasesModal(null)}
        footer={null}
        width={560}
      >
        {undropDatabasesModal?.databases === null && !undropDatabasesModal?.error && (
          <div style={{ textAlign: "center", padding: "24px 0" }}><Spin /></div>
        )}
        {undropDatabasesModal?.error && (
          <div style={{ color: "#f85149", fontFamily: "monospace", fontSize: 12, padding: 8 }}>
            {undropDatabasesModal.error}
          </div>
        )}
        {undropDatabasesModal?.databases !== null && !undropDatabasesModal?.error && undropDatabasesModal?.databases?.length === 0 && (
          <div style={{ color: "var(--text-muted)", fontSize: 13, padding: "12px 0" }}>
            No dropped objects found within the Time Travel retention window.
          </div>
        )}
        {undropDatabasesModal?.databases && !undropDatabasesModal.error && undropDatabasesModal.databases.length > 0 && (
          <DroppedObjectGroups
            objects={undropDatabasesModal.databases}
            onUndrop={(obj) => undropDatabase(obj.name)}
          />
        )}
      </Modal>

      {/* Time Travel modal */}
      <Modal
        open={timeTravelModal !== null}
        title={
          <span>
            <HistoryOutlined style={{ marginRight: 8, color: "var(--link)" }} />
            Time Travel — {timeTravelModal?.db}.{timeTravelModal?.schema}.{timeTravelModal?.name}
          </span>
        }
        onCancel={() => setTimeTravelModal(null)}
        onOk={executeTimeTravel}
        okText="Query"
        okButtonProps={{ disabled: timeTravelModal?.retentionDays === null }}
        width={620}
      >
        {(!timeTravelModal || timeTravelModal.retentionDays === null) ? (
          <div style={{ textAlign: "center", padding: "40px 0" }}>
            <Spin />
            <div style={{ marginTop: 12, fontSize: 12, color: "var(--text-muted)" }}>Loading retention info…</div>
          </div>
        ) : (
          <div style={{ padding: "20px 8px 8px" }}>
            <div style={{ marginBottom: 20, fontSize: 12, color: "var(--text-muted)" }}>
              Data retention window:{" "}
              <strong style={{ color: "var(--text)" }}>
                {timeTravelModal!.retentionDays} {timeTravelModal!.retentionDays === 1 ? "day" : "days"}
              </strong>
              {" · "}drag the handle to choose a point in time
            </div>

            <Slider
              min={timeTravelModal!.minTs}
              max={timeTravelModal!.maxTs}
              value={timeTravelModal!.selectedTs}
              step={60}
              onChange={(v) => setTimeTravelModal((prev) => prev ? { ...prev, selectedTs: v } : null)}
              tooltip={{ formatter: (v) => v ? new Date(v * 1000).toLocaleString() : "" }}
              marks={{
                [timeTravelModal!.minTs]: (
                  <span style={{ fontSize: 10, color: "var(--text-muted)", whiteSpace: "nowrap" }}>
                    {new Date(timeTravelModal!.minTs * 1000).toLocaleDateString(undefined, { month: "short", day: "numeric" })}
                  </span>
                ),
                [timeTravelModal!.maxTs]: (
                  <span style={{ fontSize: 10, color: "var(--text-muted)" }}>Now</span>
                ),
              }}
            />

            <div
              style={{
                marginTop: 28,
                padding: "14px 16px",
                background: "var(--bg)",
                border: "1px solid var(--border)",
                borderRadius: 6,
                textAlign: "center",
              }}
            >
              <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 4 }}>Selected time</div>
              <div style={{ fontFamily: "monospace", fontSize: 13, color: "var(--text)" }}>
                {new Date(timeTravelModal!.selectedTs * 1000).toLocaleString(undefined, {
                  weekday: "short", year: "numeric", month: "short",
                  day: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit",
                })}
              </div>
            </div>

            <div style={{ marginTop: 12, fontSize: 11, color: "var(--text-faint)", fontFamily: "monospace", wordBreak: "break-all" }}>
              AT(TIMESTAMP =&gt; TO_TIMESTAMP_NTZ({timeTravelModal!.selectedTs}))
            </div>
          </div>
        )}
      </Modal>

      {/* Rename modal */}
      <Modal
        open={renameModal !== null}
        title={renameModal ? `Rename ${renameModal.kind.toLowerCase()} "${renameModal.oldName}"` : ""}
        onOk={executeRename}
        onCancel={() => setRenameModal(null)}
        okText="Rename"
        width={460}
      >
        <div style={{ padding: "8px 0" }}>
          <div style={{ fontSize: 12, color: "var(--text-muted)", marginBottom: 4 }}>New name</div>
          <Input
            value={renameModal?.newName ?? ""}
            onChange={(e) => setRenameModal((prev) => prev ? { ...prev, newName: e.target.value } : null)}
            onPressEnter={executeRename}
            autoFocus
            style={{ marginBottom: 8 }}
          />
          <ObjectNameCaseControl
            name={renameModal?.newName ?? ""}
            caseSensitive={renameModal?.caseSensitive ?? false}
            onCaseSensitiveChange={(v) => setRenameModal((prev) => prev ? { ...prev, caseSensitive: v } : null)}
            quotedIdentifiersIgnoreCase={renameQiic}
          />
        </div>
      </Modal>

      {/* Add Column modal */}
      {addColumnModal && (
        <AddColumnModal
          db={addColumnModal.db}
          schema={addColumnModal.schema}
          table={addColumnModal.table}
          onClose={() => setAddColumnModal(null)}
          onSuccess={() => refreshTableColumns(addColumnModal.db, addColumnModal.schema, addColumnModal.table)}
        />
      )}

      {/* Insert Row modal */}
      {insertRowModal && (
        <InsertRowModal
          db={insertRowModal.db}
          schema={insertRowModal.schema}
          table={insertRowModal.table}
          onClose={() => setInsertRowModal(null)}
          onSuccess={(n) => message.success(`${n} row${n === 1 ? "" : "s"} inserted into "${insertRowModal.table}"`)}
        />
      )}

      {/* Column Properties modal */}
      {columnPropertiesModal && (
        <ColumnPropertiesModal
          db={columnPropertiesModal.db}
          schema={columnPropertiesModal.schema}
          table={columnPropertiesModal.table}
          column={columnPropertiesModal.column}
          parentKind={columnPropertiesModal.parentKind}
          initial={columnPropertiesModal.initial}
          onClose={() => setColumnPropertiesModal(null)}
          onChanged={() => refreshTableColumns(columnPropertiesModal.db, columnPropertiesModal.schema, columnPropertiesModal.table)}
        />
      )}

      {/* ER Diagram modal */}
      {erModal && (
        <ERDiagramModal
          database={erModal.database}
          data={erModal.data}
          onClose={() => setErModal(null)}
          onDesignerSuccess={() => refreshDatabaseByName(erModal.database)}
        />
      )}

      {/* MCP ER Designer — opened by the open_er_designer MCP tool */}
      {mcpErDesigner && (
        <ERDesigner
          database={mcpErDesigner.database}
          initialData={mcpErDesigner.baseline}
          mergedData={mcpErDesigner.merged}
          onClose={() => setMcpErDesigner(null)}
          onSuccess={() => {
            refreshDatabaseByName(mcpErDesigner.database);
            setMcpErDesigner(null);
          }}
        />
      )}

      {/* Properties modal */}
      {propsModal && (
        <PropertiesModal
          title={propsModal.title}
          rows={propsModal.rows}
          error={propsModal.error}
          onClose={() => setPropsModal(null)}
          tableContext={propsModal.tableContext}
          onChanged={() => {
            const t = propsModal.tableContext;
            if (!t) return;
            // Drop the hover-tooltip DDL (cached for DDL_CACHE_TTL) and re-read the
            // SHOW rows so the change (e.g. a new comment) is visible right away.
            ddlCache.delete(`obj:${t.db}:${t.schema}:TABLE:${t.table}`);
            GetObjectProperties(t.db, t.schema, "TABLE", t.table)
              .then((rows) => setPropsModal((prev) => prev ? { ...prev, rows: rows ?? [] } : null))
              .catch(() => {});
          }}
        />
      )}

      {/* Export Table Data modal */}
      {exportModal && (
        <ExportTableModal
          db={exportModal.db}
          schema={exportModal.schema}
          table={exportModal.table}
          onClose={() => setExportModal(null)}
        />
      )}

      {/* Import Table Data modal */}
      {importModal && (
        <ImportTableModal
          db={importModal.db}
          schema={importModal.schema}
          table={importModal.table}
          onClose={() => setImportModal(null)}
          onSuccess={() => refreshDatabaseByName(importModal.db)}
        />
      )}

      <InsertMappingModal />

    </div>
  );
}
