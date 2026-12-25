// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useMemo } from "react";
import { App as AntApp, Checkbox, Form, Input, Segmented, Select } from "antd";
import { AppstoreOutlined } from "@ant-design/icons";
import {
  BuildCreateApplicationSQL,
  CreateApplication,
  ListApplicationPackages,
  ListAvailableListings,
} from "../../../bindings/thaw/internal/app/accountservice";
import { ListAccountFeaturePolicies } from "../../../bindings/thaw/internal/app/policyservice";
import type * as nativeapp from "../../../bindings/thaw/internal/nativeapp/models";
import CreateModalShell from "../shared/CreateModalShell";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";
import { nameOptionsFromShow, quoteIdent } from "./userPropertyUtils";

interface Props {
  initialPackageName?: string;
  initialListingName?: string;
  onClose: () => void;
  onSuccess: () => void;
}

export default function CreateApplicationModal({
  initialPackageName,
  initialListingName,
  onClose,
  onSuccess,
}: Props) {
  const { message } = AntApp.useApp();
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [sourceType, setSourceType] = useState<"APPLICATION_PACKAGE" | "LISTING">(
    initialListingName ? "LISTING" : "APPLICATION_PACKAGE",
  );
  const [name, setName] = useState("");
  const [orReplace, setOrReplace] = useState(false);
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [sourceName, setSourceName] = useState(initialListingName ?? initialPackageName ?? "");
  const [usingMode, setUsingMode] = useState<string>("");
  const [releaseChannel, setReleaseChannel] = useState("DEFAULT");
  const [version, setVersion] = useState("");
  const [patch, setPatch] = useState("");
  const [stagePath, setStagePath] = useState("");
  const [debugMode, setDebugMode] = useState("");
  const [backgroundInstall, setBackgroundInstall] = useState("");
  const [authorizeTelemetry, setAuthorizeTelemetry] = useState("");
  const [featurePolicy, setFeaturePolicy] = useState("");
  const [comment, setComment] = useState("");

  const [pkgOptions, setPkgOptions] = useState<{ value: string; label: string }[]>([]);
  const [listingOptions, setListingOptions] = useState<{ value: string; label: string }[]>([]);
  const [featurePolicyOptions, setFeaturePolicyOptions] = useState<{ value: string; label: string }[]>([]);

  useMcpFormSync("create-application", form, { kind: "APPLICATION" });

  useEffect(() => {
    let active = true;
    ListApplicationPackages()
      .then((rows) => {
        if (!active) return;
        setPkgOptions((rows ?? []).map((p) => ({ value: quoteIdent(p.name), label: p.name })));
      })
      .catch(() => {});
    ListAvailableListings("ALL", 200)
      .then((rows) => {
        if (!active) return;
        setListingOptions(
          (rows ?? [])
            .filter((r) => r.isApplication)
            .map((r) => ({
              value: quoteIdent(r.globalName),
              label: r.title ? `${r.title} (${r.globalName})` : r.globalName,
            })),
        );
      })
      .catch(() => {});
    ListAccountFeaturePolicies()
      .then((res) => {
        if (!active) return;
        setFeaturePolicyOptions(
          nameOptionsFromShow(res).map((o) => ({ value: o.value, label: o.label })),
        );
      })
      .catch(() => {});
    return () => { active = false; };
  }, []);

  const supportsDebugMode =
    sourceType === "APPLICATION_PACKAGE" && (usingMode === "VERSION" || usingMode === "STAGE_PATH");

  const params: nativeapp.CreateApplicationParams = useMemo(() => ({
    name: name.trim(),
    orReplace,
    caseSensitive,
    sourceType,
    sourceName: sourceName.trim(),
    usingMode,
    releaseChannel: usingMode === "RELEASE_CHANNEL" ? releaseChannel : "",
    version: usingMode === "VERSION" ? version.trim() : "",
    patch: usingMode === "VERSION" ? patch.trim() : "",
    stagePath: usingMode === "STAGE_PATH" ? stagePath.trim() : "",
    debugMode: supportsDebugMode ? debugMode : "",
    backgroundInstall: sourceType === "LISTING" ? backgroundInstall : "",
    authorizeTelemetryEventSharing: authorizeTelemetry,
    featurePolicy: featurePolicy.trim(),
    comment: comment.trim(),
  }), [
    name, orReplace, caseSensitive, sourceType, sourceName, usingMode,
    releaseChannel, version, patch, stagePath, supportsDebugMode, debugMode,
    backgroundInstall, authorizeTelemetry, featurePolicy, comment,
  ]);

  const previewSql = useSqlPreview(
    () => (params.name && params.sourceName ? BuildCreateApplicationSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const handleSubmit = () => submit(async () => {
    await CreateApplication(params);
    message.success(`Application "${params.name}" created.`);
    onSuccess();
    onClose();
  });

  const usingOptions = sourceType === "APPLICATION_PACKAGE"
    ? [
        { value: "", label: "Default release directive" },
        { value: "RELEASE_CHANNEL", label: "RELEASE CHANNEL (QA / ALPHA / DEFAULT)" },
        { value: "VERSION", label: "VERSION [PATCH]" },
        { value: "STAGE_PATH", label: "Stage path (@pkg.schema.stage/path)" },
      ]
    : [
        { value: "", label: "Default release directive" },
        { value: "RELEASE_CHANNEL", label: "RELEASE CHANNEL (QA / ALPHA / DEFAULT)" },
      ];

  return (
    <CreateModalShell
      icon={<AppstoreOutlined />}
      title="Create Application"
      error={error}
      errorTitle="Application creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={Boolean(params.name) && Boolean(params.sourceName) && Boolean(previewSql)}
      width={660}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <Form.Item label="Install Source">
          <Segmented
            value={sourceType}
            onChange={(v) => {
              const next = v as "APPLICATION_PACKAGE" | "LISTING";
              setSourceType(next);
              setSourceName("");
              if (next === "LISTING" && (usingMode === "VERSION" || usingMode === "STAGE_PATH")) {
                setUsingMode("");
              }
            }}
            options={[
              { label: "From Application Package", value: "APPLICATION_PACKAGE" },
              { label: "From Listing", value: "LISTING" },
            ]}
          />
        </Form.Item>

        <div style={{ display: "grid", gridTemplateColumns: "1fr auto", gap: "0 16px", alignItems: "end" }}>
          <Form.Item label="Application Name" required style={{ marginBottom: 4 }}>
            <Input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="my_native_app"
            />
          </Form.Item>
          <Form.Item style={{ marginBottom: 4 }}>
            <Checkbox checked={orReplace} onChange={(e) => setOrReplace(e.target.checked)}>
              OR REPLACE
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

        <Form.Item
          label={sourceType === "APPLICATION_PACKAGE" ? "Application Package" : "Listing Name / Global Name"}
          required
        >
          <Select
            showSearch
            allowClear
            mode={undefined}
            value={sourceName || undefined}
            onChange={(v) => setSourceName(v ?? "")}
            onSearch={(v) => { if (v) setSourceName(v); }}
            options={sourceType === "APPLICATION_PACKAGE" ? pkgOptions : listingOptions}
            placeholder={sourceType === "APPLICATION_PACKAGE" ? "Select or type package name…" : "Select or type listing global name…"}
            filterOption={(input, opt) => (opt?.label ?? "").toLowerCase().includes(input.toLowerCase())}
          />
        </Form.Item>

        <Form.Item label="Version / Release Selection (USING)">
          <Select value={usingMode} onChange={setUsingMode} options={usingOptions} />
        </Form.Item>

        {usingMode === "RELEASE_CHANNEL" && (
          <Form.Item label="Release Channel">
            <Select
              value={releaseChannel}
              onChange={setReleaseChannel}
              options={[
                { value: "DEFAULT", label: "DEFAULT" },
                { value: "QA", label: "QA" },
                { value: "ALPHA", label: "ALPHA" },
              ]}
            />
          </Form.Item>
        )}

        {usingMode === "VERSION" && (
          <div style={{ display: "grid", gridTemplateColumns: "1fr 140px", gap: 12 }}>
            <Form.Item label="Version Identifier" required>
              <Input value={version} onChange={(e) => setVersion(e.target.value)} placeholder="v1_0" />
            </Form.Item>
            <Form.Item label="Patch (optional)">
              <Input value={patch} onChange={(e) => setPatch(e.target.value)} placeholder="0" />
            </Form.Item>
          </div>
        )}

        {usingMode === "STAGE_PATH" && (
          <Form.Item label="Stage Path" required>
            <Input
              value={stagePath}
              onChange={(e) => setStagePath(e.target.value)}
              placeholder="@my_pkg.stage_schema.app_stage/v1"
              style={{ fontFamily: "monospace" }}
            />
          </Form.Item>
        )}

        <div style={{ display: "grid", gridTemplateColumns: supportsDebugMode ? "1fr 1fr" : "1fr", gap: 12 }}>
          {supportsDebugMode && (
            <Form.Item label="DEBUG_MODE (optional)">
              <Select
                allowClear
                value={debugMode || undefined}
                onChange={(v) => setDebugMode(v ?? "")}
                placeholder="Snowflake default"
                options={[
                  { value: "TRUE", label: "TRUE" },
                  { value: "FALSE", label: "FALSE" },
                ]}
              />
            </Form.Item>
          )}
          <Form.Item label="AUTHORIZE_TELEMETRY_EVENT_SHARING">
            <Select
              allowClear
              value={authorizeTelemetry || undefined}
              onChange={(v) => setAuthorizeTelemetry(v ?? "")}
              placeholder="Snowflake default"
              options={[
                { value: "TRUE", label: "TRUE" },
                { value: "FALSE", label: "FALSE" },
              ]}
            />
          </Form.Item>
        </div>

        {sourceType === "LISTING" && (
          <Form.Item label="BACKGROUND_INSTALL (optional)">
            <Select
              allowClear
              value={backgroundInstall || undefined}
              onChange={(v) => setBackgroundInstall(v ?? "")}
              placeholder="Snowflake default"
              options={[
                { value: "TRUE", label: "TRUE" },
                { value: "FALSE", label: "FALSE" },
              ]}
            />
          </Form.Item>
        )}

        <Form.Item label="WITH FEATURE POLICY (optional)">
          <Select
            showSearch
            allowClear
            value={featurePolicy || undefined}
            onChange={(v) => setFeaturePolicy(v ?? "")}
            options={featurePolicyOptions}
            placeholder="None"
            filterOption={(input, opt) => (opt?.label ?? "").toLowerCase().includes(input.toLowerCase())}
          />
        </Form.Item>

        <Form.Item label="Comment (optional)">
          <Input value={comment} onChange={(e) => setComment(e.target.value)} placeholder="Optional description…" />
        </Form.Item>

        <SqlPreview sql={previewSql} placeholder="-- Enter application name and source" />
      </Form>
    </CreateModalShell>
  );
}
