// SPDX-License-Identifier: GPL-3.0-or-later

import { useState, useEffect, useRef, useCallback } from "react";
import {
  Form, Input, Select, Checkbox, Radio, Space,
  Typography, Divider, Button, Alert, Tooltip,
} from "antd";
import {
  InboxOutlined, PlusOutlined, FileSearchOutlined,
  CloudOutlined, FileOutlined, InfoCircleOutlined,
} from "@ant-design/icons";
import {
  ExecDDL,
  ListFileFormats,
  GetLocalFilePreview,
  GetStageFilePreview,
} from "../../../bindings/thaw/internal/app/objectsservice";
import { ListIntegrations } from "../../../bindings/thaw/internal/app/accountservice";
import { BuildCreateStageSql } from "../../../bindings/thaw/internal/app/ddlservice";
import { PickFileForFormatPreview } from "../../../bindings/thaw/internal/app/filesystemservice";

import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import CreateModalShell from "../shared/CreateModalShell";
import NameWithReplaceOptions from "../shared/NameWithReplaceOptions";
import SqlPreview from "../shared/SqlPreview";
import { useQuotedIdentifiers, useSqlPreview, useCreateSubmit } from "../shared/createModalHooks";
import FileFormatFields, { BASE_DEFAULTS } from "./FileFormatFields";
import FormatPreviewTable from "./FormatPreviewTable";
import type * as snowflake from "../../../bindings/thaw/internal/snowflake/models";
import type * as stage from "../../../bindings/thaw/internal/stage/models";
import type * as fileformat from "../../../bindings/thaw/internal/fileformat/models";

const { Text } = Typography;

const DEFAULTS = {
  name: "",
  database: "",
  schema: "",
  caseSensitive: false,
  orReplace: false,
  ifNotExists: false,
  type: "INTERNAL",
  url: "",
  storageIntegration: "",
  usePrivatelinkEndpoint: false,
  encryptionType: "SNOWFLAKE_FULL",
  kmsKeyId: "",
  directoryEnabled: false,
  directoryAutoRefresh: false,
  directoryRefreshOnCreate: false,
  directoryNotificationIntegration: "",
  fileFormatName: "",
  fileFormat: BASE_DEFAULTS,
  comment: "",
  tags: "",
};

interface Props {
  db: string;
  schema: string;
  onClose: () => void;
  onSuccess?: () => void;
}

export default function CreateStageModal({ db, schema, onClose, onSuccess }: Props) {
  const [cfg, setCfg] = useState<any>({ ...DEFAULTS, database: db, schema });
  const quotedIdentifiersIgnoreCase = useQuotedIdentifiers();
  const { creating, error: createError, setError: setCreateError, submit } = useCreateSubmit();
  const [integrations, setIntegrations] = useState<snowflake.IntegrationRow[]>([]);
  const [fileFormats, setFileFormats] = useState<string[]>([]);
  const preview = useSqlPreview(() => BuildCreateStageSql(cfg as stage.StageConfig), [cfg]);
  const [formatSource, setFormatSource] = useState<"named" | "inline" | "none">("none");

  // Preview state
  const [previewSource, setPreviewSource] = useState<"LOCAL" | "STAGE">("LOCAL");
  const [localPath, setLocalPath] = useState("");
  const [stagePath, setStagePath] = useState("");
  const [previewData, setPreviewData] = useState<fileformat.PreviewResult | null>(null);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [previewError, setPreviewError] = useState<string | null>(null);
  const hasPreviewRef = useRef(false);

  useEffect(() => {
    ListIntegrations("STORAGE").then((rows) => setIntegrations(rows ?? [])).catch(() => {});
    ListFileFormats(db, schema).then((rows) => setFileFormats(rows ?? [])).catch(() => {});
  }, [db, schema]);

  const handlePickFile = async () => {
    const path = await PickFileForFormatPreview();
    if (path) setLocalPath(path);
  };

  const runPreview = useCallback(async (
    path: string,
    stagePth: string,
    source: "LOCAL" | "STAGE",
    currentCfg: fileformat.FileFormatConfig,
  ) => {
    setCreateError(null);
    setPreviewLoading(true);
    try {
      let res: fileformat.PreviewResult;
      if (source === "LOCAL") {
        if (!path) throw new Error("Please select a local file first.");
        res = await GetLocalFilePreview(path, currentCfg as any);
      } else {
        if (!stagePth.trim()) throw new Error("Please enter a stage path, e.g. @MY_STAGE/path/file.csv");
        res = await GetStageFilePreview(stagePth.trim(), currentCfg as any);
      }
      if (res.error) {
        setCreateError(res.error);
        setPreviewData(null);
      } else {
        setPreviewData(res);
      }
    } catch (err) {
      setCreateError(String(err));
      setPreviewData(null);
    } finally {
      setPreviewLoading(false);
    }
  }, []);

  const handlePreview = () => {
    hasPreviewRef.current = true;
    runPreview(localPath, stagePath, previewSource, cfg.fileFormat);
  };

  useEffect(() => {
    if (!hasPreviewRef.current) return;
    const hasTarget = previewSource === "LOCAL" ? !!localPath : !!stagePath.trim();
    if (!hasTarget) return;
    const timer = setTimeout(() => {
      runPreview(localPath, stagePath, previewSource, cfg.fileFormat);
    }, 500);
    return () => clearTimeout(timer);
  }, [cfg.fileFormat, previewSource, localPath, stagePath, runPreview]);

  const set = <K extends keyof stage.StageConfig>(key: K, value: stage.StageConfig[K]) =>
    setCfg((prev: any) => ({ ...prev, [key]: value }));

  const setFormatField = <K extends keyof fileformat.FileFormatConfig>(key: K, value: fileformat.FileFormatConfig[K]) =>
    setCfg((prev: any) => ({ ...prev, fileFormat: { ...prev.fileFormat, [key]: value } }));

  const canSubmit = cfg.name.trim() !== "" && (cfg.type === "INTERNAL" || cfg.url.trim() !== "");

  const handleCreate = () => {
    if (!canSubmit) return;
    submit(async () => {
      const sql = await BuildCreateStageSql(cfg as stage.StageConfig);
      await ExecDDL(sql);
      onSuccess?.();
      onClose();
    });
  };

  const divider = (label: string) => (
    <Divider titlePlacement="left" orientationMargin={0} style={{ fontSize: 11, color: "var(--text-muted)", margin: "16px 0 8px" }}>
      {label}
    </Divider>
  );

  return (
    <CreateModalShell
      icon={<InboxOutlined />}
      okIcon={<PlusOutlined />}
      title="Create stage"
      subtitle={`${db}.${schema}`}
      width={formatSource === "inline" ? 1040 : 600}
      bodyMaxHeight="85vh"
      error={createError}
      errorTitle="Stage creation failed"
      onErrorClose={() => setCreateError(null)}
      creating={creating}
      canSubmit={canSubmit}
      onClose={onClose}
      onSubmit={handleCreate}
    >
      <Form layout="vertical" size="small">
        <div style={formatSource === "inline" ? { display: "grid", gridTemplateColumns: "380px minmax(0, 1fr)", gap: 24 } : {}}>
          {/* ── Left Column: Configuration ─────────────────────────────────── */}
          <div>
            <NameWithReplaceOptions
              label="Stage name"
              placeholder="MY_STAGE"
              name={cfg.name}
              onNameChange={(v) => set("name", v)}
              orReplace={cfg.orReplace}
              ifNotExists={cfg.ifNotExists}
              onOrReplaceChange={(v) => set("orReplace", v)}
              onIfNotExistsChange={(v) => set("ifNotExists", v)}
            />
            <Form.Item style={{ marginBottom: 12 }}>
              <ObjectNameCaseControl
                name={cfg.name}
                caseSensitive={cfg.caseSensitive}
                onCaseSensitiveChange={(v) => set("caseSensitive", v)}
                quotedIdentifiersIgnoreCase={quotedIdentifiersIgnoreCase}
              />
            </Form.Item>

            <Form.Item label="Stage type" style={{ marginBottom: 12 }}>
              <Radio.Group
                value={cfg.type}
                onChange={(e) => set("type", e.target.value)}
                size="small"
              >
                <Radio value="INTERNAL">Internal</Radio>
                <Radio value="EXTERNAL">External</Radio>
              </Radio.Group>
            </Form.Item>

            {cfg.type === "EXTERNAL" && (
              <>
                {divider("External Location")}
                <Form.Item label="URL" required style={{ marginBottom: 12 }} help="e.g. s3://bucket/path/ or gcs://bucket/path/">
                  <Input 
                    value={cfg.url} 
                    onChange={(e) => set("url", e.target.value)} 
                    placeholder="s3://my-bucket/data/" 
                  />
                </Form.Item>
                <Form.Item label="Storage Integration" style={{ marginBottom: 12 }}>
                  <Select
                    value={cfg.storageIntegration}
                    onChange={(v) => set("storageIntegration", v)}
                    placeholder="Select an integration"
                    allowClear
                    options={(integrations || []).map(i => ({ value: i.name, label: i.name }))}
                  />
                </Form.Item>
              </>
            )}

            {divider("Encryption")}
            <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: "0 16px" }}>
              <Form.Item label="Type" style={{ marginBottom: 12 }}>
                <Select
                  value={cfg.encryptionType}
                  onChange={(v) => set("encryptionType", v)}
                  options={[
                    { value: "SNOWFLAKE_FULL", label: "Snowflake Full" },
                    { value: "SNOWFLAKE_SSE", label: "Snowflake SSE" },
                    { value: "AWS_SSE_S3", label: "AWS SSE-S3" },
                    { value: "AWS_SSE_KMS", label: "AWS SSE-KMS" },
                    { value: "GCS_SSE_KMS", label: "GCS SSE-KMS" },
                    { value: "AZURE_SSE_S3", label: "Azure SSE-S3" },
                    { value: "NONE", label: "None" },
                  ]}
                />
              </Form.Item>
              <Form.Item label="KMS Key ID" style={{ marginBottom: 12 }}>
                <Input 
                  value={cfg.kmsKeyId} 
                  onChange={(e) => set("kmsKeyId", e.target.value)} 
                  placeholder="Optional KMS key ID"
                  disabled={cfg.encryptionType === "NONE"}
                />
              </Form.Item>
            </div>

            {divider("Directory Settings")}
            <Space size={24} style={{ marginBottom: 12 }}>
              <Checkbox checked={cfg.directoryEnabled} onChange={e => set("directoryEnabled", e.target.checked)}>
                Enable directory
              </Checkbox>
              <Checkbox 
                checked={cfg.directoryAutoRefresh} 
                onChange={e => set("directoryAutoRefresh", e.target.checked)}
                disabled={!cfg.directoryEnabled || cfg.type === "INTERNAL"}
              >
                Auto refresh
              </Checkbox>
              <Checkbox 
                checked={cfg.directoryRefreshOnCreate} 
                onChange={e => set("directoryRefreshOnCreate", e.target.checked)}
                disabled={!cfg.directoryEnabled || cfg.type === "EXTERNAL"}
              >
                Refresh on create
              </Checkbox>
            </Space>

            {divider("File Format")}
            <Form.Item style={{ marginBottom: 12 }}>
              <Radio.Group
                value={formatSource}
                onChange={(e) => {
                  setFormatSource(e.target.value);
                  if (e.target.value === "none") {
                    set("fileFormatName", "");
                    set("fileFormat", BASE_DEFAULTS);
                  } else if (e.target.value === "named") {
                    set("fileFormat", BASE_DEFAULTS);
                  } else {
                    set("fileFormatName", "");
                  }
                  setPreviewData(null);
                  hasPreviewRef.current = false;
                }}
                size="small"
              >
                <Radio value="none">None</Radio>
                <Radio value="named">Named Format</Radio>
                <Radio value="inline">Inline Format</Radio>
              </Radio.Group>
            </Form.Item>

            {formatSource === "named" && (
              <Form.Item style={{ marginBottom: 12 }}>
                <Select
                  showSearch
                  placeholder="Select a format in this schema"
                  value={cfg.fileFormatName || undefined}
                  onChange={(v) => set("fileFormatName", v)}
                  options={(fileFormats || []).map((f) => ({ value: f, label: f }))}
                  allowClear
                />
              </Form.Item>
            )}

            {formatSource === "inline" && (
              <div style={{ paddingLeft: 12, borderLeft: "2px solid var(--border)", marginBottom: 12 }}>
                <FileFormatFields cfg={cfg.fileFormat} set={setFormatField} hideNameFields />
              </div>
            )}

            <Form.Item label="Comment" style={{ marginBottom: 12 }}>
              <Input value={cfg.comment} onChange={e => set("comment", e.target.value)} placeholder="Stage comment" />
            </Form.Item>

            {formatSource !== "inline" && <SqlPreview sql={preview} />}
          </div>

          {/* ── Right Column: Preview & SQL (Inline Mode Only) ──────────────── */}
          {formatSource === "inline" && (
            <div style={{ display: "flex", flexDirection: "column", gap: 16, minWidth: 0 }}>
              {/* Data Preview */}
              <div style={{
                padding: 14,
                background: "color-mix(in srgb, var(--text) 2%, transparent)",
                borderRadius: 8,
                border: "1px solid var(--border)",
              }}>
                <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 10 }}>
                  <Space size={6}>
                    <FileSearchOutlined style={{ color: "var(--accent)" }} />
                    <span style={{ fontWeight: 600, fontSize: 13 }}>Data Preview</span>
                    <Text type="secondary" style={{ fontSize: 11 }}>up to 50 rows</Text>
                  </Space>
                  <Radio.Group
                    value={previewSource}
                    onChange={e => { setPreviewSource(e.target.value); setPreviewData(null); hasPreviewRef.current = false; }}
                    size="small"
                  >
                    <Radio.Button value="LOCAL"><FileOutlined /> Local file</Radio.Button>
                    <Radio.Button value="STAGE">
                      <Tooltip title="Stage preview uses Snowflake's compute engine and consumes warehouse credits.">
                        <CloudOutlined /> Stage
                      </Tooltip>
                    </Radio.Button>
                  </Radio.Group>
                </div>

                <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
                  {previewSource === "LOCAL" ? (
                    <Input
                      size="small"
                      value={localPath}
                      placeholder="Click to select a local CSV or JSON file…"
                      readOnly
                      style={{ cursor: "pointer", flex: 1 }}
                      onClick={handlePickFile}
                    />
                  ) : (
                    <Input
                      size="small"
                      value={stagePath}
                      placeholder="@DB.SCHEMA.STAGE/path/to/file.csv"
                      onChange={(e) => setStagePath(e.target.value)}
                      style={{ flex: 1 }}
                    />
                  )}
                  <Button type="primary" size="small" loading={previewLoading} onClick={handlePreview}>
                    Preview
                  </Button>
                </div>

                {previewSource === "STAGE" && (
                  <div style={{ marginTop: 6, fontSize: 11, color: "var(--text-muted)" }}>
                    <InfoCircleOutlined style={{ marginRight: 4 }} />
                    Stage preview requires an active warehouse and consumes compute credits.
                  </div>
                )}

                {previewError && (
                  <Alert
                    type="error"
                    message="Preview failed"
                    description={previewError}
                    showIcon
                    closable
                    onClose={() => setPreviewError(null)}
                    style={{ marginTop: 10 }}
                  />
                )}

                <FormatPreviewTable previewData={previewData} />
              </div>

              {/* Generated SQL */}
              <SqlPreview sql={preview} label="Generated SQL" variant="prominent" style={{ flexGrow: 1 }} />
            </div>
          )}
        </div>
      </Form>
    </CreateModalShell>
  );
}

// @thaw-domain: Object Browser & Administration
