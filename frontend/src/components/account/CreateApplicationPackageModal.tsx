// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useMemo } from "react";
import { App as AntApp, Checkbox, Form, Input, Select } from "antd";
import { InboxOutlined } from "@ant-design/icons";
import {
  BuildCreateApplicationPackageSQL,
  CreateApplicationPackage,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as nativeapp from "../../../bindings/thaw/internal/nativeapp/models";
import CreateModalShell from "../shared/CreateModalShell";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";

interface Props {
  onClose: () => void;
  onSuccess: () => void;
}

export default function CreateApplicationPackageModal({ onClose, onSuccess }: Props) {
  const { message } = AntApp.useApp();
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [name, setName] = useState("");
  const [ifNotExists, setIfNotExists] = useState(false);
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [distribution, setDistribution] = useState("");
  const [retention, setRetention] = useState("");
  const [maxExt, setMaxExt] = useState("");
  const [collation, setCollation] = useState("");
  const [multipleInstances, setMultipleInstances] = useState("");
  const [enableReleaseChannels, setEnableReleaseChannels] = useState("");
  const [listingAutoRefresh, setListingAutoRefresh] = useState("");
  const [comment, setComment] = useState("");

  useMcpFormSync("create-application-package", form, { kind: "APPLICATION PACKAGE" });

  const params: nativeapp.CreatePackageParams = useMemo(() => ({
    name: name.trim(),
    ifNotExists,
    caseSensitive,
    distribution,
    dataRetentionTimeInDays: retention.trim(),
    maxDataExtensionTimeDays: maxExt.trim(),
    defaultDdlCollation: collation.trim(),
    multipleInstances,
    enableReleaseChannels,
    listingAutoRefresh,
    comment: comment.trim(),
  }), [
    name, ifNotExists, caseSensitive, distribution, retention, maxExt,
    collation, multipleInstances, enableReleaseChannels, listingAutoRefresh, comment,
  ]);

  const previewSql = useSqlPreview(
    () => (params.name ? BuildCreateApplicationPackageSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const handleSubmit = () => submit(async () => {
    await CreateApplicationPackage(params);
    message.success(`Application package "${params.name}" created.`);
    onSuccess();
    onClose();
  });

  const boolOptions = [
    { value: "TRUE", label: "TRUE" },
    { value: "FALSE", label: "FALSE" },
  ];

  return (
    <CreateModalShell
      icon={<InboxOutlined />}
      title="Create Application Package"
      error={error}
      errorTitle="Application package creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(previewSql)}
      width={620}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <div style={{ display: "grid", gridTemplateColumns: "1fr auto", gap: "0 16px", alignItems: "end" }}>
          <Form.Item label="Package Name" required style={{ marginBottom: 4 }}>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="my_app_pkg" />
          </Form.Item>
          <Form.Item style={{ marginBottom: 4 }}>
            <Checkbox checked={ifNotExists} onChange={(e) => setIfNotExists(e.target.checked)}>
              IF NOT EXISTS
            </Checkbox>
          </Form.Item>
        </div>

        <Form.Item style={{ marginBottom: 12 }}>
          <ObjectNameCaseControl
            name={name}
            caseSensitive={caseSensitive}
            onCaseSensitiveChange={setCaseSensitive}
            quotedIdentifiersIgnoreCase={quotedIgnoreCase}
          />
        </Form.Item>

        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12 }}>
          <Form.Item label="DISTRIBUTION">
            <Select
              allowClear
              value={distribution || undefined}
              onChange={(v) => setDistribution(v ?? "")}
              placeholder="Default (INTERNAL)"
              options={[
                { value: "INTERNAL", label: "INTERNAL" },
                { value: "EXTERNAL", label: "EXTERNAL" },
              ]}
            />
          </Form.Item>
          <Form.Item label="DEFAULT_DDL_COLLATION">
            <Input value={collation} onChange={(e) => setCollation(e.target.value)} placeholder="e.g. en-ci" />
          </Form.Item>
        </div>

        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12 }}>
          <Form.Item label="DATA_RETENTION_TIME_IN_DAYS">
            <Input value={retention} onChange={(e) => setRetention(e.target.value)} placeholder="1" />
          </Form.Item>
          <Form.Item label="MAX_DATA_EXTENSION_TIME_IN_DAYS">
            <Input value={maxExt} onChange={(e) => setMaxExt(e.target.value)} placeholder="14" />
          </Form.Item>
        </div>

        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr 1fr", gap: 12, alignItems: "end" }}>
          <Form.Item label="LISTING_AUTO_REFRESH">
            <Select allowClear value={listingAutoRefresh || undefined} onChange={(v) => setListingAutoRefresh(v ?? "")} options={boolOptions} placeholder="Default" />
          </Form.Item>
          <Form.Item tooltip="One-way setting: once enabled (TRUE), MULTIPLE_INSTANCES cannot be disabled.">
            <Checkbox
              checked={multipleInstances === "TRUE"}
              onChange={(e) => setMultipleInstances(e.target.checked ? "TRUE" : "")}
            >
              MULTIPLE_INSTANCES = TRUE
            </Checkbox>
          </Form.Item>
          <Form.Item tooltip="One-way setting: once enabled (TRUE), release channels cannot be disabled.">
            <Checkbox
              checked={enableReleaseChannels === "TRUE"}
              onChange={(e) => setEnableReleaseChannels(e.target.checked ? "TRUE" : "")}
            >
              ENABLE_RELEASE_CHANNELS = TRUE
            </Checkbox>
          </Form.Item>
        </div>

        <Form.Item label="Comment (optional)">
          <Input value={comment} onChange={(e) => setComment(e.target.value)} placeholder="Optional description…" />
        </Form.Item>

        <SqlPreview sql={previewSql} placeholder="-- Enter an application package name" />
      </Form>
    </CreateModalShell>
  );
}
