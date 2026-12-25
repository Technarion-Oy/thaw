// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useMemo } from "react";
import { App as AntApp, Checkbox, Form, Input, Select } from "antd";
import { DashboardOutlined } from "@ant-design/icons";
import {
  BuildCreateProvisionedThroughputSQL,
  CreateProvisionedThroughput,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as provisionedthroughput from "../../../bindings/thaw/internal/provisionedthroughput/models";
import CreateModalShell from "../shared/CreateModalShell";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";

interface Props {
  initial?: Partial<provisionedthroughput.CreateParams>;
  onClose: () => void;
  onSuccess: (createdName: string) => void;
}

export default function CreateProvisionedThroughputModal({ initial, onClose, onSuccess }: Props) {
  const { modal, message } = AntApp.useApp();
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [name, setName] = useState(initial?.name ?? "");
  const [orReplace, setOrReplace] = useState(Boolean(initial?.orReplace));
  const [caseSensitive, setCaseSensitive] = useState(Boolean(initial?.caseSensitive));
  const [cloudProvider, setCloudProvider] = useState(initial?.cloudProvider || "aws");
  const [model, setModel] = useState(initial?.model ?? "");
  const [ptus, setPtus] = useState(initial?.ptus || "10");
  const [termStart, setTermStart] = useState(initial?.termStart ?? "");
  const [termEnd, setTermEnd] = useState(initial?.termEnd ?? "");

  useMcpFormSync("create-provisioned-throughput", form, { kind: "PROVISIONED THROUGHPUT" });

  const params: provisionedthroughput.CreateParams = useMemo(() => ({
    name: name.trim(),
    orReplace,
    caseSensitive,
    cloudProvider: cloudProvider.trim(),
    model: model.trim(),
    ptus: ptus.trim(),
    termStart: termStart.trim(),
    termEnd: termEnd.trim(),
  }), [name, orReplace, caseSensitive, cloudProvider, model, ptus, termStart, termEnd]);

  const previewSql = useSqlPreview(
    () => (params.name ? BuildCreateProvisionedThroughputSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const runCreate = () => submit(async () => {
    const renderedName = await CreateProvisionedThroughput(params);
    const targetName = renderedName || params.name;
    message.success(`Provisioned throughput ${targetName} ${orReplace ? "saved" : "created"}.`);
    onSuccess(targetName);
    onClose();
  });

  const handleSubmit = () => {
    if (orReplace) {
      modal.confirm({
        title: `Replace provisioned throughput "${params.name}"?`,
        content: "CREATE OR REPLACE PROVISIONED THROUGHPUT replaces the existing reservation specification and may affect billing/capacity terms.",
        okText: "Replace",
        okButtonProps: { danger: true },
        onOk: runCreate,
      });
      return;
    }
    runCreate();
  };

  return (
    <CreateModalShell
      icon={<DashboardOutlined />}
      title={initial?.orReplace ? `Replace Provisioned Throughput: ${initial.name}` : "Create Provisioned Throughput"}
      error={error}
      errorTitle="Provisioned throughput creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(previewSql)}
      width={600}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <div style={{ display: "grid", gridTemplateColumns: "1fr auto", gap: "0 16px", alignItems: "end" }}>
          <Form.Item label="Name (or DB.SCHEMA.NAME)" required style={{ marginBottom: 4 }}>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="cortex_llama_prod" />
          </Form.Item>
          <Form.Item style={{ marginBottom: 4 }}>
            <Checkbox checked={orReplace} onChange={(e) => setOrReplace(e.target.checked)}>
              OR REPLACE
            </Checkbox>
          </Form.Item>
        </div>

        {!name.includes(".") && !name.trim().startsWith('"') && (
          <Form.Item style={{ marginBottom: 12 }}>
            <ObjectNameCaseControl
              name={name}
              caseSensitive={caseSensitive}
              onCaseSensitiveChange={setCaseSensitive}
              quotedIdentifiersIgnoreCase={quotedIgnoreCase}
            />
          </Form.Item>
        )}

        <div style={{ display: "grid", gridTemplateColumns: "160px 1fr 110px", gap: 12 }}>
          <Form.Item label="CLOUD_PROVIDER" required>
            <Select
              value={cloudProvider}
              onChange={setCloudProvider}
              options={[
                { value: "aws", label: "aws" },
                { value: "azure", label: "azure" },
                { value: "gcp", label: "gcp" },
              ]}
            />
          </Form.Item>
          <Form.Item label="MODEL" required>
            <Input value={model} onChange={(e) => setModel(e.target.value)} placeholder="llama3.1-70b" />
          </Form.Item>
          <Form.Item label="PTUS" required>
            <Input value={ptus} onChange={(e) => setPtus(e.target.value)} placeholder="10" />
          </Form.Item>
        </div>

        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12 }}>
          <Form.Item label="TERM_START (YYYY-MM-DD)" required>
            <Input value={termStart} onChange={(e) => setTermStart(e.target.value)} placeholder="2026-06-01" style={{ fontFamily: "monospace" }} />
          </Form.Item>
          <Form.Item label="TERM_END (YYYY-MM-DD)" required>
            <Input value={termEnd} onChange={(e) => setTermEnd(e.target.value)} placeholder="2026-07-01" style={{ fontFamily: "monospace" }} />
          </Form.Item>
        </div>

        <SqlPreview sql={previewSql} placeholder="-- Fill in name, model, PTUs, and term dates" />
      </Form>
    </CreateModalShell>
  );
}
