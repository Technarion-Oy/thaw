// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useMemo } from "react";
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Form,
  Input,
  Select,
  Space,
  Switch,
  Typography,
  message,
} from "antd";
import {
  CloudOutlined,
  CopyOutlined,
  DeleteOutlined,
  PlusOutlined,
} from "@ant-design/icons";
import {
  BuildCreateExternalVolumeSQL,
  CreateExternalVolume,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as externalvolume from "../../../bindings/thaw/internal/externalvolume/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import CreateModalShell from "../shared/CreateModalShell";
import NameWithReplaceOptions from "../shared/NameWithReplaceOptions";
import ObjectNameCaseControl, { identToken } from "../shared/ObjectNameCaseControl";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useQuotedIdentifiers, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";

const { Text } = Typography;

export const STORAGE_PROVIDERS = [
  { value: "S3", label: "Amazon S3 (S3)" },
  { value: "S3GOV", label: "AWS GovCloud (S3GOV)" },
  { value: "S3CHINA", label: "AWS China (S3CHINA)" },
  { value: "S3COMPAT", label: "S3-Compatible (S3COMPAT)" },
  { value: "GCS", label: "Google Cloud Storage (GCS)" },
  { value: "AZURE", label: "Microsoft Azure (AZURE)" },
];

const S3_ENCRYPTION_OPTIONS = [
  { value: "", label: "(default / omit)" },
  { value: "NONE", label: "NONE" },
  { value: "AWS_SSE_S3", label: "AWS_SSE_S3" },
  { value: "AWS_SSE_KMS", label: "AWS_SSE_KMS" },
];

const GCS_ENCRYPTION_OPTIONS = [
  { value: "", label: "(default / omit)" },
  { value: "NONE", label: "NONE" },
  { value: "GCS_SSE_KMS", label: "GCS_SSE_KMS" },
];

export function emptyStorageLocation(index = 1): externalvolume.StorageLocation {
  return {
    name: `loc_${index}`,
    storageProvider: "S3",
    storageBaseUrl: "",
    storageAwsRoleArn: "",
    storageAwsAccessPointArn: "",
    storageAwsExternalId: "",
    azureTenantId: "",
    storageEndpoint: "",
    awsKeyId: "",
    awsSecretKey: "",
    encryptionType: "",
    kmsKeyId: "",
    usePrivatelinkEndpoint: false,
  };
}

export function isS3Family(provider: string): boolean {
  return provider === "S3" || provider === "S3GOV" || provider === "S3CHINA";
}

function baseUrlPlaceholder(provider: string): string {
  switch (provider) {
    case "S3":       return "s3://my-bucket/iceberg/";
    case "S3GOV":    return "s3gov://my-bucket/iceberg/";
    case "S3CHINA":  return "s3china://my-bucket/iceberg/";
    case "S3COMPAT": return "s3compat://my-bucket/iceberg/";
    case "GCS":      return "gcs://my-bucket/iceberg/";
    case "AZURE":    return "azure://myaccount.blob.core.windows.net/mycontainer/";
    default:         return "s3://my-bucket/path/";
  }
}

interface LocationEditorProps {
  loc: externalvolume.StorageLocation;
  onChange: (next: externalvolume.StorageLocation) => void;
}

/**
 * Reusable provider-aware fields for one STORAGE_LOCATION entry (used in both
 * CreateExternalVolumeModal and ExternalVolumePropertiesModal's Add Location form).
 */
export function StorageLocationFields({ loc, onChange }: LocationEditorProps) {
  const patch = (p: Partial<externalvolume.StorageLocation>) => onChange({ ...loc, ...p });
  const provider = loc.storageProvider;
  const s3 = isS3Family(provider);
  const showKms =
    (s3 && loc.encryptionType === "AWS_SSE_KMS") ||
    (provider === "GCS" && loc.encryptionType === "GCS_SSE_KMS");

  return (
    <>
      <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: "0 12px" }}>
        <Form.Item label="Location Name" required style={{ marginBottom: 8 }}>
          <Input
            size="small"
            value={loc.name}
            onChange={(e) => patch({ name: e.target.value })}
            placeholder="my-s3-us-east-1"
          />
        </Form.Item>
        <Form.Item label="Storage Provider" required style={{ marginBottom: 8 }}>
          <Select
            size="small"
            value={provider}
            onChange={(v) => patch({ storageProvider: v, encryptionType: "", kmsKeyId: "" })}
            options={STORAGE_PROVIDERS}
          />
        </Form.Item>
      </div>

      <Form.Item label="Storage Base URL" required style={{ marginBottom: 8 }}>
        <Input
          size="small"
          value={loc.storageBaseUrl}
          onChange={(e) => patch({ storageBaseUrl: e.target.value })}
          placeholder={baseUrlPlaceholder(provider)}
        />
      </Form.Item>

      {s3 && (
        <>
          <Form.Item
            label="AWS IAM Role ARN"
            required
            tooltip="ARN of the IAM role granted access to the S3 bucket (STORAGE_AWS_ROLE_ARN)."
            style={{ marginBottom: 8 }}
          >
            <Input
              size="small"
              value={loc.storageAwsRoleArn}
              onChange={(e) => patch({ storageAwsRoleArn: e.target.value })}
              placeholder="arn:aws:iam::123456789012:role/snowflake-ext-vol-role"
            />
          </Form.Item>
          <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: "0 12px" }}>
            <Form.Item
              label="AWS External ID (optional)"
              tooltip="Custom STORAGE_AWS_EXTERNAL_ID; leave blank to let Snowflake generate one."
              style={{ marginBottom: 8 }}
            >
              <Input
                size="small"
                value={loc.storageAwsExternalId}
                onChange={(e) => patch({ storageAwsExternalId: e.target.value })}
                placeholder="Auto-generated if blank"
              />
            </Form.Item>
            <Form.Item
              label="AWS Access Point ARN (optional)"
              tooltip="Optional STORAGE_AWS_ACCESS_POINT_ARN for S3 access points."
              style={{ marginBottom: 8 }}
            >
              <Input
                size="small"
                value={loc.storageAwsAccessPointArn}
                onChange={(e) => patch({ storageAwsAccessPointArn: e.target.value })}
                placeholder="arn:aws:s3:region:acct:accesspoint/name"
              />
            </Form.Item>
          </div>
          <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: "0 12px" }}>
            <Form.Item label="Encryption" style={{ marginBottom: 8 }}>
              <Select
                size="small"
                value={loc.encryptionType}
                onChange={(v) => patch({ encryptionType: v, kmsKeyId: v === "AWS_SSE_KMS" ? loc.kmsKeyId : "" })}
                options={S3_ENCRYPTION_OPTIONS}
              />
            </Form.Item>
            {showKms && (
              <Form.Item label="KMS Key ID (optional)" style={{ marginBottom: 8 }}>
                <Input
                  size="small"
                  value={loc.kmsKeyId}
                  onChange={(e) => patch({ kmsKeyId: e.target.value })}
                  placeholder="arn:aws:kms:region:acct:key/..."
                />
              </Form.Item>
            )}
          </div>
          <Form.Item style={{ marginBottom: 4 }}>
            <Checkbox
              checked={loc.usePrivatelinkEndpoint}
              onChange={(e) => patch({ usePrivatelinkEndpoint: e.target.checked })}
            >
              Use PrivateLink Endpoint (USE_PRIVATELINK_ENDPOINT = TRUE)
            </Checkbox>
          </Form.Item>
        </>
      )}

      {provider === "S3COMPAT" && (
        <>
          <Form.Item label="Storage Endpoint" required style={{ marginBottom: 8 }}>
            <Input
              size="small"
              value={loc.storageEndpoint}
              onChange={(e) => patch({ storageEndpoint: e.target.value })}
              placeholder="s3.example.com"
            />
          </Form.Item>
          <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: "0 12px" }}>
            <Form.Item label="AWS Key ID" required style={{ marginBottom: 8 }}>
              <Input
                size="small"
                value={loc.awsKeyId}
                onChange={(e) => patch({ awsKeyId: e.target.value })}
                placeholder="Access key ID"
              />
            </Form.Item>
            <Form.Item label="AWS Secret Key" required style={{ marginBottom: 8 }}>
              <Input.Password
                size="small"
                value={loc.awsSecretKey}
                onChange={(e) => patch({ awsSecretKey: e.target.value })}
                placeholder="Secret access key"
                autoComplete="new-password"
              />
            </Form.Item>
          </div>
        </>
      )}

      {provider === "GCS" && (
        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: "0 12px" }}>
          <Form.Item label="Encryption" style={{ marginBottom: 8 }}>
            <Select
              size="small"
              value={loc.encryptionType}
              onChange={(v) => patch({ encryptionType: v, kmsKeyId: v === "GCS_SSE_KMS" ? loc.kmsKeyId : "" })}
              options={GCS_ENCRYPTION_OPTIONS}
            />
          </Form.Item>
          {showKms && (
            <Form.Item label="KMS Key ID (optional)" style={{ marginBottom: 8 }}>
              <Input
                size="small"
                value={loc.kmsKeyId}
                onChange={(e) => patch({ kmsKeyId: e.target.value })}
                placeholder="projects/.../locations/.../keyRings/.../cryptoKeys/..."
              />
            </Form.Item>
          )}
        </div>
      )}

      {provider === "AZURE" && (
        <>
          <Form.Item
            label="Azure Tenant ID"
            required
            tooltip="Microsoft Entra ID (Azure AD) tenant UUID (AZURE_TENANT_ID)."
            style={{ marginBottom: 8 }}
          >
            <Input
              size="small"
              value={loc.azureTenantId}
              onChange={(e) => patch({ azureTenantId: e.target.value })}
              placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
            />
          </Form.Item>
          <Form.Item style={{ marginBottom: 4 }}>
            <Checkbox
              checked={loc.usePrivatelinkEndpoint}
              onChange={(e) => patch({ usePrivatelinkEndpoint: e.target.checked })}
            >
              Use PrivateLink Endpoint (USE_PRIVATELINK_ENDPOINT = TRUE)
            </Checkbox>
          </Form.Item>
        </>
      )}
    </>
  );
}

interface Props {
  onClose: () => void;
  onSuccess: () => void;
}

export default function CreateExternalVolumeModal({ onClose, onSuccess }: Props) {
  const [form] = Form.useForm();
  const quotedIgnoreCase = useQuotedIdentifiers();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [name, setName] = useState("");
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [orReplace, setOrReplace] = useState(false);
  const [ifNotExists, setIfNotExists] = useState(false);
  const [allowWrites, setAllowWrites] = useState(true);
  const [comment, setComment] = useState("");
  const [locations, setLocations] = useState<externalvolume.StorageLocation[]>(() => [
    emptyStorageLocation(1),
  ]);

  useMcpFormSync("create-external-volume", form, {
    kind: "EXTERNAL VOLUME",
    provider: locations[0]?.storageProvider,
  });

  const params: externalvolume.CreateParams = useMemo(() => ({
    name: name.trim(),
    orReplace,
    ifNotExists,
    caseSensitive,
    storageLocations: locations,
    allowWrites,
    comment: comment.trim(),
  }), [name, orReplace, ifNotExists, caseSensitive, locations, allowWrites, comment]);

  const previewSql = useSqlPreview(
    () => (params.name ? BuildCreateExternalVolumeSQL(params) : ""),
    [params],
    { blankOnError: true, debounceMs: 120 },
  );

  const canSubmit = Boolean(params.name) && Boolean(previewSql);

  const updateLocation = (idx: number, next: externalvolume.StorageLocation) => {
    setLocations((prev) => prev.map((l, i) => (i === idx ? next : l)));
  };

  const addLocation = () => {
    setLocations((prev) => [...prev, emptyStorageLocation(prev.length + 1)]);
  };

  const removeLocation = (idx: number) => {
    setLocations((prev) => prev.filter((_, i) => i !== idx));
  };

  const handleSubmit = () => submit(async () => {
    await CreateExternalVolume(params);
    message.success(`External volume "${params.name}" created.`);
    onSuccess();
    onClose();
  });

  const describeCmd = `DESCRIBE EXTERNAL VOLUME ${identToken(name.trim() || "my_ext_vol", caseSensitive)};`;

  return (
    <CreateModalShell
      icon={<CloudOutlined />}
      title="Create External Volume"
      error={error}
      errorTitle="External volume creation failed"
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={canSubmit}
      width={720}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <NameWithReplaceOptions
          label="External Volume Name"
          placeholder="my_iceberg_volume"
          name={name}
          onNameChange={setName}
          orReplace={orReplace}
          ifNotExists={ifNotExists}
          onOrReplaceChange={setOrReplace}
          onIfNotExistsChange={setIfNotExists}
        />
        <Form.Item style={{ marginBottom: 12 }}>
          <ObjectNameCaseControl
            name={name}
            caseSensitive={caseSensitive}
            onCaseSensitiveChange={setCaseSensitive}
            quotedIdentifiersIgnoreCase={quotedIgnoreCase}
          />
        </Form.Item>

        <div style={{ display: "grid", gridTemplateColumns: "auto 1fr", gap: "0 16px", alignItems: "center", marginBottom: 12 }}>
          <Form.Item
            label="Allow Writes"
            tooltip="When enabled, Snowflake can perform write operations on this external volume (ALLOW_WRITES)."
            style={{ marginBottom: 0 }}
          >
            <Switch size="small" checked={allowWrites} onChange={setAllowWrites} />
          </Form.Item>
          <Form.Item label="Comment (optional)" style={{ marginBottom: 0 }}>
            <Input
              value={comment}
              onChange={(e) => setComment(e.target.value)}
              placeholder="Optional description…"
            />
          </Form.Item>
        </div>

        <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 8 }}>
          <Text strong style={{ fontSize: 12 }}>
            Storage Locations ({locations.length})
          </Text>
          <Button size="small" icon={<PlusOutlined />} onClick={addLocation}>
            Add Location
          </Button>
        </div>

        <Space direction="vertical" size={10} style={{ width: "100%", marginBottom: 12 }}>
          {locations.map((loc, idx) => (
            <Card
              key={idx}
              size="small"
              title={<span style={{ fontSize: 12 }}>{`Location #${idx + 1}${loc.name ? ` — ${loc.name}` : ""}`}</span>}
              extra={
                locations.length > 1 && (
                  <Button
                    size="small"
                    type="text"
                    danger
                    icon={<DeleteOutlined />}
                    onClick={() => removeLocation(idx)}
                  />
                )
              }
              styles={{ body: { padding: "10px 12px" } }}
            >
              <StorageLocationFields
                loc={loc}
                onChange={(next) => updateLocation(idx, next)}
              />
            </Card>
          ))}
        </Space>

        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12, fontSize: 12 }}
          message="Next step after creation"
          description={
            <div>
              <div>
                Run <Text code>{describeCmd}</Text> (or open <b>Properties…</b>) to retrieve Snowflake's
                generated IAM User ARN / External ID, GCS Service Account, or Azure Consent URL for your
                cloud trust policy.
              </div>
              <Button
                size="small"
                icon={<CopyOutlined />}
                style={{ marginTop: 6 }}
                onClick={() => {
                  ClipboardSetText(describeCmd).then(() => message.success("Copied DESCRIBE command"));
                }}
              >
                Copy DESCRIBE command
              </Button>
            </div>
          }
        />

        <SqlPreview sql={previewSql} placeholder="-- Fill in volume name and required storage location fields" />
      </Form>
    </CreateModalShell>
  );
}
