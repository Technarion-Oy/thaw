// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useMemo } from "react";
import { App as AntApp, Checkbox, Form, Input, Segmented, Select } from "antd";
import { ShopOutlined } from "@ant-design/icons";
import {
  BuildCreateListingSQL,
  CreateListing,
  ListApplicationPackages,
  ListShares,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as listing from "../../../bindings/thaw/internal/listing/models";
import CreateModalShell from "../shared/CreateModalShell";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";
import { quoteQualifiedIdent } from "./accountObjectUtils";
import { quoteIdent } from "./userPropertyUtils";

interface Props {
  onClose: () => void;
  onSuccess: () => void;
}

const DEFAULT_MANIFEST = `title: "My Data Product"
subtitle: "Short description"
description: "Detailed description of the dataset or application."
listing_terms:
  type: "STANDARD"`;

export default function CreateListingModal({ onClose, onSuccess }: Props) {
  const { message } = AntApp.useApp();
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [name, setName] = useState("");
  const [ifNotExists, setIfNotExists] = useState(false);
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [targetType, setTargetType] = useState<string>("");
  const [targetName, setTargetName] = useState("");
  const [sourceMode, setSourceMode] = useState<"YAML" | "STAGE">("YAML");
  const [manifestYaml, setManifestYaml] = useState(DEFAULT_MANIFEST);
  const [stageLocation, setStageLocation] = useState("");
  const [publish, setPublish] = useState("FALSE");
  const [review, setReview] = useState("");
  const [comment, setComment] = useState("");

  const [shareOptions, setShareOptions] = useState<{ value: string; label: string }[]>([]);
  const [pkgOptions, setPkgOptions] = useState<{ value: string; label: string }[]>([]);

  useMcpFormSync("create-listing", form, { kind: "LISTING" });

  useEffect(() => {
    let active = true;
    ListShares()
      .then((rows) => { if (active) setShareOptions((rows ?? []).map((s) => ({ value: quoteQualifiedIdent(s), label: s }))); })
      .catch(() => {});
    ListApplicationPackages()
      .then((rows) => { if (active) setPkgOptions((rows ?? []).map((p) => ({ value: quoteIdent(p.name), label: p.name }))); })
      .catch(() => {});
    return () => { active = false; };
  }, []);

  const params: listing.CreateParams = useMemo(() => ({
    name: name.trim(),
    ifNotExists,
    caseSensitive,
    targetType,
    targetName: targetName.trim(),
    sourceMode,
    manifestYaml: sourceMode === "YAML" ? manifestYaml : "",
    stageLocation: sourceMode === "STAGE" ? stageLocation.trim() : "",
    publish,
    review,
    comment: sourceMode === "YAML" ? comment.trim() : "",
  }), [
    name, ifNotExists, caseSensitive, targetType, targetName,
    sourceMode, manifestYaml, stageLocation, publish, review, comment,
  ]);

  const previewSql = useSqlPreview(
    () => (params.name ? BuildCreateListingSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const handleSubmit = () => submit(async () => {
    await CreateListing(params);
    message.success(`Listing "${params.name}" created.`);
    onSuccess();
    onClose();
  });

  const boolOpts = [
    { value: "TRUE", label: "TRUE" },
    { value: "FALSE", label: "FALSE" },
  ];

  return (
    <CreateModalShell
      icon={<ShopOutlined />}
      title="Create External Listing"
      error={error}
      errorTitle="Listing creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(previewSql)}
      width={680}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <div style={{ display: "grid", gridTemplateColumns: "1fr auto", gap: "0 16px", alignItems: "end" }}>
          <Form.Item label="Listing Name" required style={{ marginBottom: 4 }}>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="my_external_listing" />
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

        <div style={{ display: "grid", gridTemplateColumns: "200px 1fr", gap: 12 }}>
          <Form.Item label="Attached Object (optional)">
            <Select
              value={targetType}
              onChange={(v) => { setTargetType(v); setTargetName(""); }}
              options={[
                { value: "", label: "None" },
                { value: "SHARE", label: "SHARE" },
                { value: "APPLICATION_PACKAGE", label: "APPLICATION PACKAGE" },
              ]}
            />
          </Form.Item>
          {targetType && (
            <Form.Item label={targetType === "SHARE" ? "Share Name" : "Application Package"} required>
              <Select
                showSearch
                allowClear
                value={targetName || undefined}
                onChange={(v) => setTargetName(v ?? "")}
                options={targetType === "SHARE" ? shareOptions : pkgOptions}
                placeholder="Select…"
              />
            </Form.Item>
          )}
        </div>

        <Form.Item label="Manifest Source">
          <Segmented
            value={sourceMode}
            onChange={(v) => setSourceMode(v as "YAML" | "STAGE")}
            options={[
              { label: "Inline YAML (AS)", value: "YAML" },
              { label: "Stage Location (FROM)", value: "STAGE" },
            ]}
          />
        </Form.Item>

        {sourceMode === "YAML" ? (
          <Form.Item label="Manifest YAML" required>
            <Input.TextArea
              rows={6}
              value={manifestYaml}
              onChange={(e) => setManifestYaml(e.target.value)}
              style={{ fontFamily: "monospace", fontSize: 12 }}
            />
          </Form.Item>
        ) : (
          <Form.Item label="Stage Location" required>
            <Input
              value={stageLocation}
              onChange={(e) => setStageLocation(e.target.value)}
              placeholder="@my_db.my_schema.my_stage/manifest.yml"
              style={{ fontFamily: "monospace" }}
            />
          </Form.Item>
        )}

        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12 }}>
          <Form.Item label="PUBLISH">
            <Select allowClear value={publish || undefined} onChange={(v) => setPublish(v ?? "")} options={boolOpts} placeholder="Default" />
          </Form.Item>
          <Form.Item label="REVIEW">
            <Select allowClear value={review || undefined} onChange={(v) => setReview(v ?? "")} options={boolOpts} placeholder="Default" />
          </Form.Item>
        </div>

        {sourceMode === "YAML" && (
          <Form.Item label="Comment (optional)">
            <Input value={comment} onChange={(e) => setComment(e.target.value)} placeholder="Optional description…" />
          </Form.Item>
        )}

        <SqlPreview sql={previewSql} placeholder="-- Enter listing name and manifest" />
      </Form>
    </CreateModalShell>
  );
}
