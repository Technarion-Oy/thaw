// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useRef } from "react";
import {
  Alert,
  Button,
  Card,
  Form,
  Modal,
  Popconfirm,
  Space,
  Spin,
  Tag,
  Typography,
  message,
} from "antd";
import {
  CheckCircleOutlined,
  CloudOutlined,
  CopyOutlined,
  DeleteOutlined,
  PlusOutlined,
  SafetyCertificateOutlined,
} from "@ant-design/icons";
import {
  AddExternalVolumeStorageLocation,
  AlterExternalVolumeProperty,
  DescribeExternalVolume,
  RemoveExternalVolumeStorageLocation,
  VerifyExternalVolume,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as externalvolume from "../../../bindings/thaw/internal/externalvolume/models";
import { ClipboardSetText } from "../../utils/wailsRuntime";
import { EditRow, InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import { StorageLocationFields, emptyStorageLocation } from "./CreateExternalVolumeModal";

const { Text } = Typography;

function CopyableInfoRow({ label, value }: { label: string; value: string }) {
  if (!value) return null;
  return (
    <InfoRow
      label={label}
      value={value}
      extra={
        <Button
          size="small"
          type="text"
          icon={<CopyOutlined style={{ fontSize: 11 }} />}
          title={`Copy ${label}`}
          style={{ marginLeft: 6, height: 18, padding: "0 4px" }}
          onClick={() => {
            ClipboardSetText(value).then(() => message.success(`Copied ${label}`));
          }}
        />
      }
    />
  );
}

interface Props {
  name: string;
  onClose: (changed: boolean) => void;
}

export default function ExternalVolumePropertiesModal({ name, onClose }: Props) {
  const [desc, setDesc] = useState<externalvolume.DescribeResult | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [verifying, setVerifying] = useState(false);
  const [verifyRes, setVerifyRes] = useState<externalvolume.VerifyResult | null>(null);
  const [verifyErr, setVerifyErr] = useState<string | null>(null);

  // Add storage location inline form
  const [addingLoc, setAddingLoc] = useState(false);
  const [newLoc, setNewLoc] = useState<externalvolume.StorageLocation>(() => emptyStorageLocation(1));
  const [savingLoc, setSavingLoc] = useState(false);
  const [locErr, setLocErr] = useState<string | null>(null);

  const changed = useRef(false);

  const load = useCallback(async () => {
    setLoadError(null);
    try {
      const res = await DescribeExternalVolume(name);
      setDesc(res);
    } catch (e) {
      setLoadError(friendlyError(e));
    }
  }, [name]);

  useEffect(() => { load(); }, [load]);

  const saveProp = (property: "allowWrites" | "comment", label: string) => async (val: string) => {
    await AlterExternalVolumeProperty(name, property, val);
    changed.current = true;
    message.success(`${label} updated`);
    await load();
  };

  const handleVerify = async () => {
    setVerifying(true);
    setVerifyRes(null);
    setVerifyErr(null);
    try {
      const res = await VerifyExternalVolume(name);
      setVerifyRes(res);
    } catch (e) {
      setVerifyErr(friendlyError(e));
    } finally {
      setVerifying(false);
    }
  };

  const handleAddLocation = async () => {
    setSavingLoc(true);
    setLocErr(null);
    try {
      await AddExternalVolumeStorageLocation(name, newLoc);
      changed.current = true;
      message.success(`Storage location "${newLoc.name}" added`);
      setAddingLoc(false);
      setNewLoc(emptyStorageLocation((desc?.locations?.length ?? 0) + 2));
      await load();
    } catch (e) {
      setLocErr(friendlyError(e));
    } finally {
      setSavingLoc(false);
    }
  };

  const handleRemoveLocation = async (locName: string) => {
    try {
      await RemoveExternalVolumeStorageLocation(name, locName);
      changed.current = true;
      message.success(`Storage location "${locName}" removed`);
      await load();
    } catch (e) {
      message.error(friendlyError(e));
    }
  };

  const locations = desc?.locations ?? [];
  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <CloudOutlined style={{ color: "var(--link)" }} />
          <span>External Volume: {name}</span>
        </Space>
      }
      onCancel={() => onClose(changed.current)}
      width={760}
      styles={{ body: { maxHeight: "76vh", overflowY: "auto" } }}
      footer={[
        <Button
          key="verify"
          icon={<SafetyCertificateOutlined />}
          loading={verifying}
          onClick={handleVerify}
          style={{ float: "left" }}
        >
          Verify Volume
        </Button>,
        <Button key="close" onClick={() => onClose(changed.current)}>
          Close
        </Button>,
      ]}
    >
      {!desc && !loadError && (
        <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>
      )}
      {loadError && (
        <Alert type="error" showIcon message="Failed to describe external volume" description={loadError} />
      )}

      {verifyErr && (
        <Alert
          type="error"
          showIcon
          closable
          onClose={() => setVerifyErr(null)}
          style={{ marginBottom: 12 }}
          message="Verification query failed"
          description={verifyErr}
        />
      )}

      {verifyRes && (
        <Alert
          type={verifyRes.success ? "success" : "error"}
          showIcon
          closable
          onClose={() => setVerifyRes(null)}
          style={{ marginBottom: 12 }}
          message={
            <Space size={6}>
              <span>{verifyRes.success ? "Verification succeeded" : "Verification failed"}</span>
              {verifyRes.errorCode && <Tag color="red">{verifyRes.errorCode}</Tag>}
            </Space>
          }
          description={
            <div style={{ fontSize: 12 }}>
              {verifyRes.storageLocation && (
                <div><b>Storage location:</b> <Text code>{verifyRes.storageLocation}</Text></div>
              )}
              {verifyRes.message && <div style={{ marginTop: 4 }}>{verifyRes.message}</div>}
              {verifyRes.rawJson && (
                <Button
                  size="small"
                  icon={<CopyOutlined />}
                  style={{ marginTop: 6 }}
                  onClick={() => ClipboardSetText(verifyRes.rawJson).then(() => message.success("Copied JSON"))}
                >
                  Copy raw diagnostic JSON
                </Button>
              )}
            </div>
          }
        />
      )}

      {desc && (
        <>
          <div style={SECTION_HEAD}>General</div>
          <table style={tableStyle}>
            <tbody>
              <EditRow
                label="Allow Writes"
                value={desc.allowWrites || "false"}
                type="boolean"
                onSave={saveProp("allowWrites", "Allow Writes")}
              />
              <EditRow
                label="Comment"
                value={desc.comment}
                type="text"
                onSave={saveProp("comment", "Comment")}
              />
              {desc.active && <InfoRow label="Active Location" value={desc.active} />}
            </tbody>
          </table>

          <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginTop: 18, marginBottom: 8 }}>
            <div style={{ ...SECTION_HEAD, margin: 0 }}>
              Storage Locations ({locations.length})
            </div>
            <Button
              size="small"
              icon={<PlusOutlined />}
              onClick={() => {
                setAddingLoc((v) => !v);
                setLocErr(null);
                setNewLoc(emptyStorageLocation(locations.length + 1));
              }}
            >
              {addingLoc ? "Cancel Add" : "Add Storage Location"}
            </Button>
          </div>

          {addingLoc && (
            <Card size="small" style={{ marginBottom: 12 }} title="New Storage Location">
              {locErr && (
                <Alert type="error" showIcon message={locErr} style={{ marginBottom: 10 }} />
              )}
              <Form layout="vertical" size="small">
                <StorageLocationFields loc={newLoc} onChange={setNewLoc} />
              </Form>
              <div style={{ display: "flex", justifyContent: "flex-end", gap: 8, marginTop: 8 }}>
                <Button size="small" onClick={() => setAddingLoc(false)} disabled={savingLoc}>
                  Cancel
                </Button>
                <Button size="small" type="primary" loading={savingLoc} onClick={handleAddLocation}>
                  Add Location
                </Button>
              </div>
            </Card>
          )}

          {locations.length === 0 ? (
            <Text type="secondary" style={{ fontSize: 12 }}>No storage locations reported by DESCRIBE.</Text>
          ) : (
            <Space direction="vertical" size={10} style={{ width: "100%" }}>
              {locations.map((loc) => {
                const isActive = desc.active && loc.name && desc.active.toLowerCase() === loc.name.toLowerCase();
                return (
                  <Card
                    key={loc.propertyName}
                    size="small"
                    title={
                      <Space size={6}>
                        <Text strong style={{ fontSize: 12 }}>{loc.name || loc.propertyName}</Text>
                        {loc.storageProvider && <Tag color="blue">{loc.storageProvider}</Tag>}
                        {isActive && (
                          <Tag color="green" icon={<CheckCircleOutlined />}>Active</Tag>
                        )}
                      </Space>
                    }
                    extra={
                      loc.name && (
                        <Popconfirm
                          title={`Remove storage location "${loc.name}"?`}
                          description="Snowflake requires at least one storage location on an external volume."
                          okText="Remove"
                          okButtonProps={{ danger: true }}
                          onConfirm={() => handleRemoveLocation(loc.name)}
                        >
                          <Button size="small" type="text" danger icon={<DeleteOutlined />}>
                            Remove
                          </Button>
                        </Popconfirm>
                      )
                    }
                    styles={{ body: { padding: "6px 12px" } }}
                  >
                    <table style={tableStyle}>
                      <tbody>
                        {loc.storageBaseUrl && <CopyableInfoRow label="STORAGE_BASE_URL" value={loc.storageBaseUrl} />}
                        {loc.storageAwsRoleArn && <CopyableInfoRow label="STORAGE_AWS_ROLE_ARN" value={loc.storageAwsRoleArn} />}
                        {loc.storageAwsIamUserArn && <CopyableInfoRow label="STORAGE_AWS_IAM_USER_ARN" value={loc.storageAwsIamUserArn} />}
                        {loc.storageAwsExternalId && <CopyableInfoRow label="STORAGE_AWS_EXTERNAL_ID" value={loc.storageAwsExternalId} />}
                        {loc.storageAwsAccessPointArn && <CopyableInfoRow label="STORAGE_AWS_ACCESS_POINT_ARN" value={loc.storageAwsAccessPointArn} />}
                        {loc.storageGcpServiceAccount && <CopyableInfoRow label="STORAGE_GCP_SERVICE_ACCOUNT" value={loc.storageGcpServiceAccount} />}
                        {loc.azureTenantId && <CopyableInfoRow label="AZURE_TENANT_ID" value={loc.azureTenantId} />}
                        {loc.azureConsentUrl && <CopyableInfoRow label="AZURE_CONSENT_URL" value={loc.azureConsentUrl} />}
                        {loc.azureMultiTenantAppName && <CopyableInfoRow label="AZURE_MULTI_TENANT_APP_NAME" value={loc.azureMultiTenantAppName} />}
                        {loc.storageEndpoint && <CopyableInfoRow label="STORAGE_ENDPOINT" value={loc.storageEndpoint} />}
                        {loc.encryptionType && <InfoRow label="ENCRYPTION_TYPE" value={loc.encryptionType} />}
                        {loc.encryptionKmsKeyId && <CopyableInfoRow label="ENCRYPTION_KMS_KEY_ID" value={loc.encryptionKmsKeyId} />}
                        {loc.usePrivatelinkEndpoint && <InfoRow label="USE_PRIVATELINK_ENDPOINT" value={loc.usePrivatelinkEndpoint} />}
                      </tbody>
                    </table>
                  </Card>
                );
              })}
            </Space>
          )}
        </>
      )}
    </Modal>
  );
}
