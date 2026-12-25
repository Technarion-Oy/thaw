// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useMemo } from "react";
import { Checkbox, Form, Input, InputNumber, Select, Switch, message } from "antd";
import { ThunderboltOutlined } from "@ant-design/icons";
import {
  BuildCreateWarehouseSQL,
  CreateWarehouse,
  ListResourceMonitors,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as warehouse from "../../../bindings/thaw/internal/warehouse/models";
import CreateModalShell from "../shared/CreateModalShell";
import NameWithReplaceOptions from "../shared/NameWithReplaceOptions";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";

const SIZE_OPTIONS = [
  { label: "X-Small", value: "XSMALL" },
  { label: "Small", value: "SMALL" },
  { label: "Medium", value: "MEDIUM" },
  { label: "Large", value: "LARGE" },
  { label: "X-Large", value: "XLARGE" },
  { label: "2X-Large", value: "XXLARGE" },
  { label: "3X-Large", value: "XXXLARGE" },
  { label: "4X-Large", value: "X4LARGE" },
  { label: "5X-Large", value: "X5LARGE" },
  { label: "6X-Large", value: "X6LARGE" },
];

const TYPE_OPTIONS = [
  { label: "Standard", value: "STANDARD" },
  { label: "Snowpark-Optimized", value: "SNOWPARK-OPTIMIZED" },
];

const GENERATION_OPTIONS = [
  { label: "(default)", value: "" },
  { label: "Generation 1", value: "1" },
  { label: "Generation 2", value: "2" },
];

const SCALING_OPTIONS = [
  { label: "(default)", value: "" },
  { label: "Standard", value: "STANDARD" },
  { label: "Economy", value: "ECONOMY" },
];

interface Props {
  onClose: () => void;
  onSuccess: () => void;
}

export default function CreateWarehouseModal({ onClose, onSuccess }: Props) {
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [name, setName] = useState("");
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [orReplace, setOrReplace] = useState(false);
  const [ifNotExists, setIfNotExists] = useState(false);
  const [interactive, setInteractive] = useState(false);
  const [warehouseType, setWarehouseType] = useState("STANDARD");
  const [warehouseSize, setWarehouseSize] = useState("XSMALL");
  const [generation, setGeneration] = useState("");
  const [minClusterCount, setMinClusterCount] = useState<number>(1);
  const [maxClusterCount, setMaxClusterCount] = useState<number>(1);
  const [scalingPolicy, setScalingPolicy] = useState("");
  const [autoSuspend, setAutoSuspend] = useState("300");
  const [autoResume, setAutoResume] = useState(true);
  const [initiallySuspended, setInitiallySuspended] = useState(true);
  const [resourceMonitor, setResourceMonitor] = useState<string>("");
  const [enableQA, setEnableQA] = useState(false);
  const [qaScaleFactor, setQaScaleFactor] = useState<number>(0);
  const [maxConcurrency, setMaxConcurrency] = useState<number>(0);
  const [queuedTimeout, setQueuedTimeout] = useState<number>(0);
  const [stmtTimeout, setStmtTimeout] = useState<number>(0);
  const [comment, setComment] = useState("");

  const [monitorOptions, setMonitorOptions] = useState<{ value: string; label: string }[]>([]);

  useEffect(() => {
    ListResourceMonitors()
      .then((ms) => {
        setMonitorOptions(
          (ms ?? [])
            .map((m) => ({ value: m.name, label: m.name }))
            .sort((a, b) => a.value.localeCompare(b.value)),
        );
      })
      .catch(() => {});
  }, []);

  useMcpFormSync("create-warehouse", form, {
    kind: interactive ? "INTERACTIVE WAREHOUSE" : "WAREHOUSE",
  });

  const params: warehouse.CreateParams = useMemo(() => ({
    name: name.trim(),
    orReplace,
    ifNotExists,
    caseSensitive,
    interactive,
    warehouseType: interactive ? "" : warehouseType,
    warehouseSize,
    generation: interactive ? "" : generation,
    maxClusterCount: maxClusterCount > 1 ? maxClusterCount : 0,
    minClusterCount: maxClusterCount > 1 ? minClusterCount : 0,
    scalingPolicy: !interactive && maxClusterCount > 1 ? scalingPolicy : "",
    autoSuspend: autoSuspend.trim(),
    autoResume,
    initiallySuspended,
    resourceMonitor: resourceMonitor.trim(),
    enableQueryAcceleration: interactive ? false : enableQA,
    queryAccelerationMaxScaleFactor: !interactive && enableQA ? qaScaleFactor : 0,
    maxConcurrencyLevel: maxConcurrency,
    statementQueuedTimeout: queuedTimeout,
    statementTimeout: stmtTimeout,
    comment: comment.trim(),
  }), [
    name, orReplace, ifNotExists, caseSensitive, interactive, warehouseType,
    warehouseSize, generation, minClusterCount, maxClusterCount, scalingPolicy,
    autoSuspend, autoResume, initiallySuspended, resourceMonitor, enableQA,
    qaScaleFactor, maxConcurrency, queuedTimeout, stmtTimeout, comment,
  ]);

  const previewSql = useSqlPreview(
    () => (params.name ? BuildCreateWarehouseSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const handleSubmit = () => submit(async () => {
    await CreateWarehouse(params);
    message.success(`Warehouse "${params.name}" created.`);
    onSuccess();
    onClose();
  });

  return (
    <CreateModalShell
      icon={<ThunderboltOutlined />}
      title="Create Warehouse"
      error={error}
      errorTitle="Warehouse creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(previewSql)}
      width={680}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <NameWithReplaceOptions
          label="Warehouse Name"
          placeholder="compute_wh"
          name={name}
          onNameChange={setName}
          orReplace={orReplace}
          ifNotExists={ifNotExists}
          onOrReplaceChange={setOrReplace}
          onIfNotExistsChange={setIfNotExists}
          extra={
            <Checkbox checked={interactive} onChange={(e) => setInteractive(e.target.checked)}>
              INTERACTIVE
            </Checkbox>
          }
        />
        <Form.Item style={{ marginBottom: 12 }}>
          <ObjectNameCaseControl
            name={name}
            caseSensitive={caseSensitive}
            onCaseSensitiveChange={setCaseSensitive}
            quotedIdentifiersIgnoreCase={quotedIgnoreCase}
          />
        </Form.Item>

        <div style={{ display: "grid", gridTemplateColumns: interactive ? "1fr" : "1fr 1fr 1fr", gap: "0 12px" }}>
          <Form.Item label="Size">
            <Select value={warehouseSize} onChange={setWarehouseSize} options={SIZE_OPTIONS} />
          </Form.Item>
          {!interactive && (
            <>
              <Form.Item label="Type">
                <Select
                  value={warehouseType}
                  onChange={(v) => {
                    setWarehouseType(v);
                    if (v === "SNOWPARK-OPTIMIZED" && generation === "2") {
                      setGeneration("");
                    }
                  }}
                  options={TYPE_OPTIONS}
                />
              </Form.Item>
              <Form.Item label="Generation">
                <Select
                  value={generation}
                  onChange={setGeneration}
                  options={GENERATION_OPTIONS.map((o) => ({
                    ...o,
                    disabled: warehouseType === "SNOWPARK-OPTIMIZED" && o.value === "2",
                  }))}
                />
              </Form.Item>
            </>
          )}
        </div>

        <div style={{ display: "grid", gridTemplateColumns: interactive ? "1fr 1fr" : "1fr 1fr 1fr", gap: "0 12px" }}>
          <Form.Item label="Min Clusters">
            <InputNumber
              min={1}
              max={maxClusterCount}
              value={minClusterCount}
              onChange={(v) => setMinClusterCount(v ?? 1)}
              style={{ width: "100%" }}
            />
          </Form.Item>
          <Form.Item label="Max Clusters">
            <InputNumber
              min={1}
              max={10}
              value={maxClusterCount}
              onChange={(v) => {
                const next = v ?? 1;
                setMaxClusterCount(next);
                if (minClusterCount > next) setMinClusterCount(next);
              }}
              style={{ width: "100%" }}
            />
          </Form.Item>
          {!interactive && (
            <Form.Item label="Scaling Policy">
              <Select
                value={scalingPolicy}
                onChange={setScalingPolicy}
                options={SCALING_OPTIONS}
                disabled={maxClusterCount <= 1}
              />
            </Form.Item>
          )}
        </div>

        <div style={{ display: "grid", gridTemplateColumns: "1fr auto auto", gap: "0 16px", alignItems: "center" }}>
          <Form.Item
            label="Auto Suspend (seconds)"
            tooltip="Seconds of inactivity before auto-suspend. Enter 0 or NULL to disable."
          >
            <Input
              value={autoSuspend}
              onChange={(e) => setAutoSuspend(e.target.value)}
              placeholder="300 (or 0 to disable)"
            />
          </Form.Item>
          <Form.Item label="Auto Resume">
            <Switch size="small" checked={autoResume} onChange={setAutoResume} />
          </Form.Item>
          <Form.Item label="Initially Suspended">
            <Switch size="small" checked={initiallySuspended} onChange={setInitiallySuspended} />
          </Form.Item>
        </div>

        <div style={{ display: "grid", gridTemplateColumns: interactive ? "1fr" : "1fr auto 1fr", gap: "0 12px", alignItems: "center" }}>
          <Form.Item label="Resource Monitor (optional)">
            <Select
              showSearch
              allowClear
              value={resourceMonitor || undefined}
              onChange={(v) => setResourceMonitor(v ?? "")}
              options={monitorOptions}
              placeholder="None"
            />
          </Form.Item>
          {!interactive && (
            <>
              <Form.Item label="Query Acceleration">
                <Switch size="small" checked={enableQA} onChange={setEnableQA} />
              </Form.Item>
              <Form.Item label="QA Max Scale Factor">
                <InputNumber
                  min={0}
                  max={100}
                  value={qaScaleFactor}
                  onChange={(v) => setQaScaleFactor(v ?? 0)}
                  disabled={!enableQA}
                  style={{ width: "100%" }}
                  placeholder="0 (default)"
                />
              </Form.Item>
            </>
          )}
        </div>

        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr 1fr", gap: "0 12px" }}>
          <Form.Item label="Max Concurrency (0=default)">
            <InputNumber min={0} value={maxConcurrency} onChange={(v) => setMaxConcurrency(v ?? 0)} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item label="Queued Timeout s (0=default)">
            <InputNumber min={0} value={queuedTimeout} onChange={(v) => setQueuedTimeout(v ?? 0)} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item label="Statement Timeout s (0=default)">
            <InputNumber min={0} value={stmtTimeout} onChange={(v) => setStmtTimeout(v ?? 0)} style={{ width: "100%" }} />
          </Form.Item>
        </div>

        <Form.Item label="Comment (optional)">
          <Input
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder="Optional description…"
          />
        </Form.Item>

        <SqlPreview sql={previewSql} placeholder="-- Enter a warehouse name" />
      </Form>
    </CreateModalShell>
  );
}
