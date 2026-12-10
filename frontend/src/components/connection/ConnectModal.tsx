// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: Core IPC & App Lifecycle

import { useState, useEffect, useCallback, useRef } from "react";
import { App as AntApp, Form, Input, InputNumber, Button, Alert, Space, Typography, Select, Divider, Tooltip, Modal, Popconfirm, Switch, Collapse, message } from "antd";
import { CloudServerOutlined, FolderOpenOutlined, SaveOutlined, CopyOutlined, DeleteOutlined, StarOutlined, PlusOutlined, EditOutlined, ApiOutlined } from "@ant-design/icons";
import UserAgreementModal from "./UserAgreementModal";
import {
  Connect,
  TestConnection,
  CancelConnect,
  LoadSnowflakeCLIConfig,
  GetSnowflakeCLIConfigPath,
  PickSnowflakeCLIConfigPath,
  SaveProfile,
  DeleteProfile,
  CloneProfile,
  SetDefaultProfile,
  ClearDefaultProfile,
  RenameProfile,
} from "../../../bindings/thaw/internal/app/connectionservice";
import { HasRunningQueries } from "../../../bindings/thaw/internal/app/queryservice";
import { PickPrivateKeyFile } from "../../../bindings/thaw/internal/app/filesystemservice";
import type * as sfconfig from "../../../bindings/thaw/internal/sfconfig/models";
import { useConnectionStore, type ConnectionParams } from "../../store/connectionStore";
import { useFeatureFlagsStore } from "../../store/featureFlagsStore";
import { useDeepLinkStore } from "../../store/deepLinkStore";
import { describeDeepLink } from "../../utils/deepLink";
import { getPlatformOS, getCachedPlatformOS } from "../files/platformUtil";

const { Title, Text } = Typography;

const AUTH_OPTIONS = [
  {
    value: "username_password_mfa",
    label: "Password + MFA push",
    description: "Approve a push notification on your MFA device",
  },
  {
    value: "externalbrowser",
    label: "Browser SSO",
    description: "Opens a browser window for SSO / MFA",
  },
  {
    value: "snowflake",
    label: "Password only",
    description: "Classic username + password (optionally with a TOTP code)",
  },
  {
    value: "okta",
    label: "Okta native SSO",
    description: "Authenticates directly against your Okta tenant",
  },
  {
    value: "snowflake_jwt",
    label: "Key pair (JWT)",
    description: "RSA private key — no password needed",
  },
  {
    value: "programmatic_access_token",
    label: "Programmatic access token (PAT)",
    description: "Snowflake-native token for automation / CI-CD",
  },
  {
    value: "oauth",
    label: "OAuth token",
    description: "Pass an externally-issued OAuth access token",
  },
  {
    value: "oauth_client_credentials",
    label: "OAuth client credentials",
    description: "Non-interactive OAuth2 flow for service accounts",
  },
  {
    value: "oauth_authorization_code",
    label: "OAuth authorization code",
    description: "Browser-based OAuth2 authorization-code flow",
  },
  {
    value: "workload_identity",
    label: "Workload identity federation",
    description: "Cloud-native identity (AWS / Azure / GCP)",
  },
];

// Authenticators that require a password field. Token-based, key-pair, browser,
// and OAuth/WIF flows do not (mirrors the driver's authRequiresPassword).
const PASSWORDLESS_AUTH = new Set([
  "externalbrowser",
  "snowflake_jwt",
  "programmatic_access_token",
  "oauth",
  "oauth_client_credentials",
  "oauth_authorization_code",
  "workload_identity",
]);

// Authenticators that do not require a username (mirrors the driver's
// authRequiresUser): browser SSO, PAT, all OAuth flows, and WIF.
const USERLESS_AUTH = new Set([
  "externalbrowser",
  "programmatic_access_token",
  "oauth",
  "oauth_client_credentials",
  "oauth_authorization_code",
  "workload_identity",
]);

// Auth-specific field names reset whenever the user switches authenticator, so
// stale values from a previous selection are never submitted.
const AUTH_SPECIFIC_FIELDS = [
  "passcode", "oktaUrl", "privateKeyPath", "privateKeyPassphrase",
  "token", "tokenFilePath", "oauthClientId", "oauthClientSecret",
  "oauthTokenRequestUrl", "oauthAuthorizationUrl", "oauthRedirectUri",
  "oauthScope", "enableSingleUseRefreshTokens", "workloadIdentityProvider",
  "workloadIdentityEntraResource", "workloadIdentityImpersonationPath",
] as const;

const needsPassword = (auth: string) => !PASSWORDLESS_AUTH.has(auth);
const needsUsername = (auth: string) => !USERLESS_AUTH.has(auth);

export default function ConnectModal({
  onClose,
  initialProfile,
  initialError,
}: {
  onClose?: () => void;
  initialProfile?: string;
  initialError?: string;
}) {
  const { modal } = AntApp.useApp();
  const [form] = Form.useForm<ConnectionParams>();
  const [loading, setLoading]   = useState(false);
  const [testing, setTesting]   = useState(false);
  const [error, setError]       = useState<string | null>(initialError || null);
  const [testResult, setTestResult] = useState<{ type: "success" | "error"; message: string } | null>(null);
  const [auth, setAuth]         = useState("username_password_mfa");
  // Drives conditional WIF sub-fields (Entra resource for Azure; impersonation
  // path for AWS/GCP).
  const wifProvider             = Form.useWatch("workloadIdentityProvider", form);
  const [agreementOpen, setAgreementOpen] = useState(false);
  // Proxy panel is collapsed by default; auto-expands when a loaded profile
  // carries proxy settings so they are visible rather than silently applied.
  const [proxyOpen, setProxyOpen] = useState(false);
  const profileManagerEnabled   = useFeatureFlagsStore((s) => s.flags.snowflakeCLIProfileManager);
  const pendingDeepLink         = useDeepLinkStore((s) => s.pendingAfterConnect);

  const [cliConfig, setCliConfig] = useState<sfconfig.Config | null>(null);
  const [cliConfigPath, setCliConfigPath] = useState<string>("");
  const [selectedProfile, setSelectedProfile] = useState<string | undefined>(undefined);
  const [nameModalOpen, setNameModalOpen] = useState(false);
  const [nameModalMode, setNameModalMode] = useState<"new" | "clone" | "rename">("new");
  const [nameModalValue, setNameModalValue] = useState("");
  const [profileBusy, setProfileBusy] = useState(false);
  const profileBusyRef = useRef(false);
  const appliedInitialProfileRef = useRef<string | undefined>(undefined);

  useEffect(() => {
    if (initialError) {
      setError(initialError);
    }
  }, [initialError]);

  const applyConnectionRecord = useCallback((conn: sfconfig.Connection) => {
    setSelectedProfile(conn.name);
    setTestResult(null);
    const authValue = (conn.authenticator || "username_password_mfa").toLowerCase();
    setAuth(authValue);

    form.setFieldsValue({
      account:                           conn.account,
      user:                              conn.user,
      password:                          conn.password,
      role:                              conn.role,
      warehouse:                         conn.warehouse,
      database:                          conn.database,
      schema:                            conn.schema,
      authenticator:                     authValue,
      passcode:                          conn.passcode,
      oktaUrl:                           conn.oktaUrl,
      privateKeyPath:                    conn.privateKeyPath,
      privateKeyPassphrase:              conn.privateKeyPassphrase,
      token:                             conn.token,
      tokenFilePath:                     conn.tokenFilePath,
      oauthClientId:                     conn.oauthClientId,
      oauthClientSecret:                 conn.oauthClientSecret,
      oauthTokenRequestUrl:              conn.oauthTokenRequestUrl,
      oauthAuthorizationUrl:             conn.oauthAuthorizationUrl,
      oauthRedirectUri:                  conn.oauthRedirectUri,
      oauthScope:                        conn.oauthScope,
      enableSingleUseRefreshTokens:      conn.enableSingleUseRefreshTokens,
      workloadIdentityProvider:          conn.workloadIdentityProvider,
      workloadIdentityEntraResource:     conn.workloadIdentityEntraResource,
      workloadIdentityImpersonationPath: conn.workloadIdentityImpersonationPath,
      proxyHost:                         conn.proxyHost,
      proxyPort:                         conn.proxyPort,
      proxyUser:                         conn.proxyUser,
      proxyPassword:                     conn.proxyPassword,
      proxyProtocol:                     conn.proxyProtocol || "http",
      noProxy:                           conn.noProxy,
    });
    setProxyOpen(!!conn.proxyHost);
  }, [form]);

  const refreshCliConfig = useCallback((selectAfter?: string) => {
    LoadSnowflakeCLIConfig()
      .then((cfg) => {
        const hasCfg = cfg.connections?.length ? cfg : null;
        setCliConfig(hasCfg);
        if (selectAfter && hasCfg?.connections?.find((c) => c.name === selectAfter)) {
          setSelectedProfile(selectAfter);
        } else if (selectAfter === undefined && hasCfg?.defaultConnection) {
          // Initial load: auto-select the default profile.
          setSelectedProfile(hasCfg.defaultConnection);
        }
      })
      .catch(() => {
        setCliConfig(null);
      });
  }, []);

  // Load Snowflake CLI config and path once on mount.
  useEffect(() => {
    GetSnowflakeCLIConfigPath().then(setCliConfigPath);
    refreshCliConfig(initialProfile);
  }, [refreshCliConfig, initialProfile]);

  // When opened from the system tray for a specific profile, populate the form
  // fields as soon as cliConfig is loaded so the user only needs to enter
  // missing credentials or adjust settings.
  useEffect(() => {
    if (!initialProfile || !cliConfig?.connections?.length) return;
    if (appliedInitialProfileRef.current === initialProfile) return;
    const conn = cliConfig.connections.find((c) => c.name === initialProfile);
    if (conn) {
      appliedInitialProfileRef.current = initialProfile;
      applyConnectionRecord(conn);
    }
  }, [initialProfile, cliConfig, applyConnectionRecord]);

  // The TCC scoped-access caveat on the private-key field only applies on macOS.
  const [platformOS, setPlatformOS] = useState<string | null>(getCachedPlatformOS());
  useEffect(() => { getPlatformOS().then(setPlatformOS); }, []);

  const changeCliConfigPath = async () => {
    try {
      const path = await PickSnowflakeCLIConfigPath();
      if (path) {
        setCliConfigPath(path);
        setSelectedProfile(undefined);
        refreshCliConfig();
      }
    } catch (e) {
      console.error("Failed to pick config path", e);
    }
  };

  // Selecting the key through the native panel (rather than typing a path) is
  // what grants macOS path-scoped read consent, so a key in a TCC-protected
  // folder such as ~/Documents loads on connect and later reconnects. See the
  // macOS TCC note in docs/concepts/gotchas.md.
  const pickPrivateKey = async () => {
    try {
      const path = await PickPrivateKeyFile();
      if (path) form.setFieldValue("privateKeyPath", path);
    } catch (e) {
      console.error("Failed to pick private key", e);
    }
  };

  const clearProfileSelection = () => {
    setSelectedProfile(undefined);
    setTestResult(null);
    form.resetFields();
    setAuth("username_password_mfa");
    setProxyOpen(false);
  };

  const applyCliConnection = (name: string) => {
    setSelectedProfile(name);
    const conn = cliConfig?.connections?.find((c) => c.name === name);
    if (!conn) return;
    applyConnectionRecord(conn);
  };

  const profileNameIsValid = (name: string) =>
    /^[A-Za-z0-9_-]+$/.test(name);

  const existingProfileNames = new Set(
    cliConfig?.connections?.map((c) => c.name) ?? [],
  );

  /** True when the name modal should block submission due to a duplicate. */
  const nameModalHasDuplicate = (() => {
    const name = nameModalValue.trim();
    if (!name) return false;
    // In rename mode, the current profile name is not a conflict.
    if (nameModalMode === "rename" && name === selectedProfile) return false;
    return existingProfileNames.has(name);
  })();

  const buildConnectionFromForm = (profileName: string): sfconfig.Connection => {
    const values = form.getFieldsValue(true);
    return {
      name:                              profileName,
      account:                           values.account || "",
      user:                              values.user || "",
      password:                          values.password || "",
      role:                              values.role || "",
      warehouse:                         values.warehouse || "",
      database:                          values.database || "",
      schema:                            values.schema || "",
      authenticator:                     values.authenticator || "",
      passcode:                          values.passcode || "",
      oktaUrl:                           values.oktaUrl || "",
      privateKeyPath:                    values.privateKeyPath || "",
      privateKeyPassphrase:              values.privateKeyPassphrase || "",
      token:                             values.token || "",
      tokenFilePath:                     values.tokenFilePath || "",
      oauthClientId:                     values.oauthClientId || "",
      oauthClientSecret:                 values.oauthClientSecret || "",
      oauthTokenRequestUrl:              values.oauthTokenRequestUrl || "",
      oauthAuthorizationUrl:             values.oauthAuthorizationUrl || "",
      oauthRedirectUri:                  values.oauthRedirectUri || "",
      oauthScope:                        values.oauthScope || "",
      enableSingleUseRefreshTokens:      values.enableSingleUseRefreshTokens || false,
      workloadIdentityProvider:          values.workloadIdentityProvider || "",
      workloadIdentityEntraResource:     values.workloadIdentityEntraResource || "",
      workloadIdentityImpersonationPath: values.workloadIdentityImpersonationPath || "",
      proxyHost:                         values.proxyHost || "",
      proxyPort:                         values.proxyPort || 0,
      proxyUser:                         values.proxyUser || "",
      proxyPassword:                     values.proxyPassword || "",
      proxyProtocol:                     values.proxyProtocol || "",
      noProxy:                           values.noProxy || "",
    };
  };

  /** Wraps an async profile operation with a ref-based busy guard. */
  const withProfileBusy = <T extends unknown[]>(
    fn: (...args: T) => Promise<void>,
  ) => async (...args: T) => {
    if (profileBusyRef.current) return;
    profileBusyRef.current = true;
    setProfileBusy(true);
    try { await fn(...args); } finally {
      profileBusyRef.current = false;
      setProfileBusy(false);
    }
  };

  const handleSaveProfile = withProfileBusy(async (profileName: string) => {
    try {
      await SaveProfile(buildConnectionFromForm(profileName));
      message.success(`Profile "${profileName}" saved`);
      refreshCliConfig(profileName);
    } catch (e) {
      message.error(`Failed to save profile: ${e}`);
    }
  });

  const handleCloneProfile = withProfileBusy(async (newName: string) => {
    if (!selectedProfile) return;
    try {
      await CloneProfile(selectedProfile, newName);
      message.success(`Profile "${selectedProfile}" cloned as "${newName}"`);
      refreshCliConfig(newName);
    } catch (e) {
      message.error(`Failed to clone profile: ${e}`);
    }
  });

  const handleRenameProfile = withProfileBusy(async (newName: string) => {
    if (!selectedProfile) return;
    try {
      await RenameProfile(selectedProfile, newName);
      message.success(`Profile renamed to "${newName}"`);
      refreshCliConfig(newName);
    } catch (e) {
      message.error(`Failed to rename profile: ${e}`);
    }
  });

  const isSelectedDefault = !!(selectedProfile && cliConfig?.defaultConnection === selectedProfile);

  const handleToggleDefault = withProfileBusy(async () => {
    if (!selectedProfile) return;
    try {
      if (isSelectedDefault) {
        await ClearDefaultProfile();
        message.success(`"${selectedProfile}" is no longer the default`);
      } else {
        await SetDefaultProfile(selectedProfile);
        message.success(`"${selectedProfile}" set as default`);
      }
      refreshCliConfig(selectedProfile);
    } catch (e) {
      message.error(`Failed to update default: ${e}`);
    }
  });

  const handleDeleteProfile = withProfileBusy(async () => {
    if (!selectedProfile) return;
    const name = selectedProfile;
    try {
      await DeleteProfile(name);
      message.success(`Profile "${name}" deleted`);
      setSelectedProfile(undefined);
      form.resetFields();
      setAuth("username_password_mfa");
      refreshCliConfig();
    } catch (e) {
      message.error(`Failed to delete profile: ${e}`);
    }
  });

  const openNameModal = (mode: "new" | "clone" | "rename") => {
    setNameModalMode(mode);
    setNameModalValue(mode === "rename" ? (selectedProfile || "") : "");
    setNameModalOpen(true);
  };

  const confirmNameModal = () => {
    const name = nameModalValue.trim();
    if (!name || !profileNameIsValid(name) || nameModalHasDuplicate) return;
    setNameModalOpen(false);
    if (nameModalMode === "new") {
      handleSaveProfile(name);
    } else if (nameModalMode === "clone") {
      handleCloneProfile(name);
    } else if (nameModalMode === "rename") {
      handleRenameProfile(name);
    }
  };

  const handleTestConnection = async () => {
    let values: ConnectionParams;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setError(null);
    setTestResult(null);
    setTesting(true);
    try {
      await TestConnection(values);
      setTestResult({ type: "success", message: "Connection succeeded" });
    } catch (e) {
      setTestResult({ type: "error", message: String(e) });
    } finally {
      setTesting(false);
    }
  };

  const handleModalCancel = () => {
    if (loading || testing) {
      CancelConnect();
    }
    onClose?.();
  };

  const onFinish = async (values: ConnectionParams) => {
    setError(null);
    setTestResult(null);
    if (useConnectionStore.getState().isConnected) {
      let running = false;
      try {
        running = await HasRunningQueries();
      } catch {
        running = false;
      }
      if (running) {
        const confirmed = await new Promise<boolean>((resolve) => {
          modal.confirm({
            title: "Switch connection while query is running?",
            content:
              "A query is currently running. Switching connections will cancel it and discard any pending results.",
            okText: "Switch anyway",
            okButtonProps: { danger: true },
            cancelText: "Cancel",
            onOk: () => resolve(true),
            onCancel: () => resolve(false),
          });
        });
        if (!confirmed) return;
      }
    }
    setLoading(true);
    try {
      // ConnectionService.Connect authenticates the new client before tearing
      // down any previous connection, so a mistyped password keeps the existing
      // working session intact. Connect emits sanitized "connection:changed",
      // which App.tsx handles as the single source of truth (updating
      // connectionStore without putting raw credentials in memory, invalidating
      // the models cache, and refreshing MCP status once).
      await Connect(values);
      onClose?.();
    } catch (e) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  };

  const busy = loading || testing;

  return (
    <Modal
      open
      centered
      width={540}
      maskClosable={false}
      closable={!!onClose}
      onCancel={handleModalCancel}
      styles={{ body: { maxHeight: "60vh", overflowY: "auto" } }}
      footer={
        <div style={{ display: "flex", flexDirection: "column", alignItems: "stretch", gap: 0 }}>
          {testResult && (
            <Alert
              type={testResult.type}
              message={testResult.message}
              showIcon
              closable
              onClose={() => setTestResult(null)}
              style={{ marginBottom: 12, textAlign: "left" }}
            />
          )}
          {loading ? (
            <Button danger block onClick={() => CancelConnect()}>
              Cancel
            </Button>
          ) : testing ? (
            <Button danger block onClick={() => CancelConnect()}>
              Cancel test
            </Button>
          ) : (
            <div style={{ display: "flex", gap: 8 }}>
              <Button
                icon={<ApiOutlined />}
                onClick={handleTestConnection}
                disabled={profileBusy}
              >
                Test connection
              </Button>
              {profileManagerEnabled && (
                selectedProfile ? (
                  <Popconfirm
                    title={`Overwrite profile "${selectedProfile}" with current form values?`}
                    onConfirm={() => handleSaveProfile(selectedProfile)}
                    okText="Overwrite"
                    disabled={profileBusy}
                  >
                    <Tooltip title={`Save current form values to "${selectedProfile}"`}>
                      <Button icon={<SaveOutlined />} disabled={profileBusy} loading={profileBusy}>
                        Save profile
                      </Button>
                    </Tooltip>
                  </Popconfirm>
                ) : (
                  <Tooltip title="Save current form values as a new profile">
                    <Button
                      icon={<SaveOutlined />}
                      disabled={profileBusy}
                      loading={profileBusy}
                      onClick={() => openNameModal("new")}
                    >
                      Save profile
                    </Button>
                  </Tooltip>
                )
              )}
              <Button type="primary" style={{ flex: 1 }} onClick={() => form.submit()}>
                {auth === "externalbrowser" || auth === "oauth_authorization_code"
                  ? "Connect (opens browser)"
                  : "Connect"}
              </Button>
            </div>
          )}
          <div style={{ textAlign: "center", marginTop: 12 }}>
            <Button
              type="link"
              size="small"
              onClick={() => setAgreementOpen(true)}
              style={{ fontSize: 12, color: "var(--text-muted)" }}
            >
              License
            </Button>
          </div>
        </div>
      }
    >
      <Space direction="vertical" size={24} style={{ width: "100%" }}>
          <Space align="center">
            <CloudServerOutlined style={{ fontSize: 28, color: "#29B6F6" }} />
            <Title level={3} style={{ margin: 0, color: "var(--text)" }}>
              Connect to Snowflake
            </Title>
          </Space>

          {pendingDeepLink && (
            <Alert
              type="info"
              showIcon
              message={`Connect to open ${describeDeepLink(pendingDeepLink)}`}
              description={
                pendingDeepLink.account
                  ? `Requested account: ${pendingDeepLink.account}`
                  : undefined
              }
              action={
                <Button
                  size="small"
                  type="link"
                  onClick={() => useDeepLinkStore.getState().setPendingAfterConnect(null)}
                >
                  Dismiss
                </Button>
              }
            />
          )}

          {/* ── Snowflake CLI profiles ──────────────────────────────────── */}
          {profileManagerEnabled && <div>
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-end", marginBottom: 6 }}>
              <Text type="secondary" style={{ fontSize: 12 }}>
                Snowflake CLI profiles
              </Text>
              <Tooltip title={cliConfigPath}>
                <Button
                  type="link"
                  size="small"
                  icon={<FolderOpenOutlined />}
                  onClick={changeCliConfigPath}
                  style={{ fontSize: 11, padding: 0, height: "auto" }}
                >
                  Change config…
                </Button>
              </Tooltip>
            </div>

            {cliConfig && (cliConfig.connections?.length ?? 0) > 0 ? (
              <Select
                style={{ width: "100%" }}
                placeholder="Select a connection profile…"
                onChange={applyCliConnection}
                onClear={clearProfileSelection}
                value={selectedProfile}
                allowClear
                options={(cliConfig.connections ?? []).map((c) => ({
                  value: c.name,
                  label: cliConfig.defaultConnection === c.name ? `${c.name} (default)` : c.name,
                }))}
              />
            ) : (
              <div style={{
                padding: "8px 12px",
                background: "var(--bg-faint)",
                border: "1px dashed var(--border)",
                borderRadius: 6,
                textAlign: "center"
              }}>
                <Text type="secondary" style={{ fontSize: 12 }}>
                  No profiles found in {cliConfigPath.split("/").pop() || "config.toml"}
                </Text>
              </div>
            )}

            {/* ── Profile action buttons ─────────────────────────────── */}
            <div style={{ display: "flex", gap: 4, marginTop: 6 }}>
              <Tooltip title="New profile from current form values">
                <Button
                  size="small"
                  icon={<PlusOutlined />}
                  disabled={profileBusy || busy}
                  onClick={() => openNameModal("new")}
                />
              </Tooltip>
              {cliConfig && (
                <>
                  <Popconfirm
                    title={`Overwrite profile "${selectedProfile}" with current form values?`}
                    onConfirm={() => selectedProfile && handleSaveProfile(selectedProfile)}
                    okText="Overwrite"
                    disabled={!selectedProfile || profileBusy || busy}
                  >
                    <Tooltip title="Save current form values to selected profile">
                      <Button
                        size="small"
                        icon={<SaveOutlined />}
                        disabled={!selectedProfile || profileBusy || busy}
                      />
                    </Tooltip>
                  </Popconfirm>
                  <Tooltip title="Rename selected profile">
                    <Button
                      size="small"
                      icon={<EditOutlined />}
                      disabled={!selectedProfile || profileBusy || busy}
                      onClick={() => openNameModal("rename")}
                    />
                  </Tooltip>
                  <Tooltip title="Clone selected profile">
                    <Button
                      size="small"
                      icon={<CopyOutlined />}
                      disabled={!selectedProfile || profileBusy || busy}
                      onClick={() => openNameModal("clone")}
                    />
                  </Tooltip>
                  <Tooltip title={isSelectedDefault ? "Remove as default profile" : "Set as default profile"}>
                    <Button
                      size="small"
                      icon={<StarOutlined />}
                      disabled={!selectedProfile || profileBusy || busy}
                      type={isSelectedDefault ? "primary" : "default"}
                      onClick={handleToggleDefault}
                    />
                  </Tooltip>
                  <Popconfirm
                    title={`Delete profile "${selectedProfile}"?`}
                    onConfirm={handleDeleteProfile}
                    okText="Delete"
                    okType="danger"
                    disabled={!selectedProfile || profileBusy || busy}
                  >
                    <Tooltip title="Delete selected profile">
                      <Button
                        size="small"
                        danger
                        icon={<DeleteOutlined />}
                        disabled={!selectedProfile || profileBusy || busy}
                      />
                    </Tooltip>
                  </Popconfirm>
                </>
              )}
            </div>

            <Divider style={{ borderColor: "var(--border)", margin: "16px 0 4px" }} />
          </div>}

          {error && <Alert type="error" message={error} showIcon />}

          <Form
            form={form}
            layout="vertical"
            onFinish={onFinish}
            onValuesChange={() => setTestResult(null)}
            requiredMark={false}
            initialValues={{ authenticator: "username_password_mfa" }}
          >
            {/* ── Connection details ─────────────────────────────────── */}
            <Form.Item name="account" label="Account" rules={[{ required: true }]}>
              <Input placeholder="myorg-account  or  locator.region (e.g. xy12345.eu-north-1)" />
            </Form.Item>

            <Space.Compact style={{ width: "100%", gap: 8, display: "flex" }}>
              <Form.Item name="role" label="Role" style={{ flex: 1 }}>
                <Input placeholder="SYSADMIN" />
              </Form.Item>
              <Form.Item name="warehouse" label="Warehouse" style={{ flex: 1 }}>
                <Input placeholder="COMPUTE_WH" />
              </Form.Item>
            </Space.Compact>

            <Space.Compact style={{ width: "100%", gap: 8, display: "flex" }}>
              <Form.Item name="database" label="Database" style={{ flex: 1 }}>
                <Input placeholder="optional" />
              </Form.Item>
              <Form.Item name="schema" label="Schema" style={{ flex: 1 }}>
                <Input placeholder="optional" />
              </Form.Item>
            </Space.Compact>

            <Divider style={{ borderColor: "var(--border)", margin: "4px 0 16px" }} />

            {/* ── Authentication ─────────────────────────────────────── */}
            <Form.Item name="authenticator" label="Authentication method">
              <Select
                onChange={(v) => {
                  setAuth(v);
                  form.resetFields([...AUTH_SPECIFIC_FIELDS]);
                }}
                options={AUTH_OPTIONS.map((o) => ({ value: o.value, label: o.label }))}
                optionRender={(option) => {
                  const o = AUTH_OPTIONS.find((x) => x.value === option.value)!;
                  return (
                    <div>
                      <div>{o.label}</div>
                      <div style={{ fontSize: 11, color: "var(--text-muted)", marginTop: 2 }}>
                        {o.description}
                      </div>
                    </div>
                  );
                }}
              />
            </Form.Item>

            {/* MFA recommendation. Thaw now caches the MFA token itself, so MFA
                works without any account-level change. Enabling MFA token caching
                on the account is still recommended: it lets Snowflake skip repeat
                prompts across connections for a smoother sign-in. Shown for MFA and
                for password auth (which usually needs a TOTP code when MFA is
                enforced). See issue #804. */}
            {(auth === "username_password_mfa" || auth === "snowflake") && (
              <Alert
                type="info"
                showIcon
                style={{ marginBottom: 16 }}
                message="Using MFA? Enable MFA token caching for the smoothest sign-in"
                description={
                  <span style={{ fontSize: 12 }}>
                    Thaw caches the MFA token so MFA works reliably out of the box — no
                    account-level change required. For an even smoother experience with
                    fewer prompts, ask an ACCOUNTADMIN to enable MFA token caching on the
                    account:
                    <br />
                    <code style={{ userSelect: "text" }}>
                      ALTER ACCOUNT SET ALLOW_CLIENT_MFA_CACHING = TRUE;
                    </code>
                  </span>
                }
              />
            )}

            {/* Username */}
            {needsUsername(auth) && (
              <Form.Item name="user" label="Username" rules={[{ required: true }]}>
                <Input autoComplete="username" />
              </Form.Item>
            )}

            {/* Password */}
            {needsPassword(auth) && (
              <Form.Item name="password" label="Password" rules={[{ required: true }]}>
                <Input.Password autoComplete="current-password" />
              </Form.Item>
            )}

            {/* TOTP passcode (snowflake authenticator only) */}
            {auth === "snowflake" && (
              <Form.Item name="passcode" label="TOTP passcode (optional)">
                <Input placeholder="6-digit code" maxLength={8} />
              </Form.Item>
            )}

            {/* Okta URL */}
            {auth === "okta" && (
              <Form.Item
                name="oktaUrl"
                label="Okta account URL"
                rules={[{ required: true, type: "url" }]}
              >
                <Input placeholder="https://mycompany.okta.com" />
              </Form.Item>
            )}

            {/* Key pair */}
            {auth === "snowflake_jwt" && (
              <>
                <Form.Item
                  name="privateKeyPath"
                  label="Private key path"
                  rules={[{ required: true }]}
                  extra={platformOS === "darwin"
                    ? "On macOS, use Browse to pick a key in Documents / Desktop / Downloads — selecting it grants Thaw access that a typed path does not."
                    : undefined}
                >
                  <Input
                    placeholder="/path/to/rsa_key.p8"
                    addonAfter={
                      <Tooltip title="Browse for key file…">
                        <FolderOpenOutlined onClick={pickPrivateKey} style={{ cursor: "pointer" }} />
                      </Tooltip>
                    }
                  />
                </Form.Item>
                <Form.Item name="privateKeyPassphrase" label="Key passphrase (if encrypted)">
                  <Input.Password />
                </Form.Item>
              </>
            )}

            {/* Token-based: PAT and OAuth token pass-through. The driver requires
                at least one of token / tokenFilePath, so validate one-of here. */}
            {(auth === "programmatic_access_token" || auth === "oauth") && (
              <>
                <Form.Item
                  name="token"
                  label={auth === "oauth" ? "OAuth token" : "Programmatic access token"}
                  dependencies={["tokenFilePath"]}
                  rules={[({ getFieldValue }) => ({
                    validator(_, value) {
                      if (value || getFieldValue("tokenFilePath")) return Promise.resolve();
                      return Promise.reject(new Error("Provide a token or a token file path"));
                    },
                  })]}
                >
                  <Input.Password autoComplete="off" placeholder="Paste token, or use a token file below" />
                </Form.Item>
                <Form.Item name="tokenFilePath" label="…or token file path">
                  <Input placeholder="/path/to/token" />
                </Form.Item>
              </>
            )}

            {/* OAuth2 client-credentials and authorization-code flows */}
            {(auth === "oauth_client_credentials" || auth === "oauth_authorization_code") && (
              <>
                <Form.Item name="oauthClientId" label="OAuth client ID" rules={[{ required: true }]}>
                  <Input autoComplete="off" />
                </Form.Item>
                <Form.Item name="oauthClientSecret" label="OAuth client secret" rules={[{ required: true }]}>
                  <Input.Password autoComplete="off" />
                </Form.Item>
                <Form.Item
                  name="oauthTokenRequestUrl"
                  label="Token request URL"
                  rules={[{ required: true, type: "url" }]}
                >
                  <Input placeholder="https://idp.example.com/oauth/token" />
                </Form.Item>
                {auth === "oauth_authorization_code" && (
                  <>
                    <Form.Item
                      name="oauthAuthorizationUrl"
                      label="Authorization URL"
                      rules={[{ required: true, type: "url" }]}
                    >
                      <Input placeholder="https://idp.example.com/oauth/authorize" />
                    </Form.Item>
                    <Form.Item name="oauthRedirectUri" label="Redirect URI (optional)">
                      <Input placeholder="default: http://127.0.0.1:<random port>" />
                    </Form.Item>
                  </>
                )}
                <Form.Item name="oauthScope" label="Scope (optional)">
                  <Input placeholder="comma-separated; derived from role if empty" />
                </Form.Item>
                <Form.Item
                  name="enableSingleUseRefreshTokens"
                  label="Single-use refresh tokens"
                  valuePropName="checked"
                >
                  <Switch />
                </Form.Item>
              </>
            )}

            {/* Workload Identity Federation */}
            {auth === "workload_identity" && (
              <>
                <Form.Item
                  name="workloadIdentityProvider"
                  label="Cloud provider"
                  rules={[{ required: true }]}
                >
                  <Select
                    placeholder="Select provider"
                    options={[
                      { value: "AWS", label: "AWS" },
                      { value: "AZURE", label: "Azure" },
                      { value: "GCP", label: "GCP" },
                    ]}
                  />
                </Form.Item>
                {wifProvider === "AZURE" && (
                  <Form.Item
                    name="workloadIdentityEntraResource"
                    label="Entra resource (optional)"
                  >
                    <Input placeholder="api://<your-snowflake-app-id>" />
                  </Form.Item>
                )}
                {(wifProvider === "AWS" || wifProvider === "GCP") && (
                  <Form.Item
                    name="workloadIdentityImpersonationPath"
                    label="Impersonation path (optional)"
                  >
                    <Input placeholder="comma-separated (AWS: role ARNs; GCP: delegation chain → target SA)" />
                  </Form.Item>
                )}
              </>
            )}

            {/* ── Proxy (collapsed by default) ───────────────────────── */}
            <Collapse
              ghost
              size="small"
              style={{ marginTop: 4 }}
              activeKey={proxyOpen ? ["proxy"] : []}
              onChange={(keys) => setProxyOpen((Array.isArray(keys) ? keys : [keys]).includes("proxy"))}
              items={[
                {
                  key: "proxy",
                  label: "Proxy (optional)",
                  children: (
                    <>
                      <Space.Compact style={{ width: "100%", gap: 8, display: "flex" }}>
                        <Form.Item name="proxyHost" label="Host" style={{ flex: 2 }}>
                          <Input placeholder="proxy.example.com" />
                        </Form.Item>
                        <Form.Item name="proxyPort" label="Port" style={{ flex: 1 }}>
                          <InputNumber
                            min={0}
                            max={65535}
                            controls={false}
                            placeholder="8080"
                            style={{ width: "100%" }}
                          />
                        </Form.Item>
                        <Form.Item
                          name="proxyProtocol"
                          label="Protocol"
                          initialValue="http"
                          style={{ flex: 1 }}
                        >
                          <Select
                            options={[
                              { value: "http", label: "http" },
                              { value: "https", label: "https" },
                            ]}
                          />
                        </Form.Item>
                      </Space.Compact>
                      <Space.Compact style={{ width: "100%", gap: 8, display: "flex" }}>
                        <Form.Item name="proxyUser" label="Username (optional)" style={{ flex: 1 }}>
                          <Input autoComplete="off" />
                        </Form.Item>
                        <Form.Item name="proxyPassword" label="Password (optional)" style={{ flex: 1 }}>
                          <Input.Password autoComplete="off" />
                        </Form.Item>
                      </Space.Compact>
                      <Form.Item name="noProxy" label="No-proxy hosts (optional)">
                        <Input placeholder="comma-separated, e.g. localhost,*.internal" />
                      </Form.Item>
                    </>
                  ),
                },
              ]}
            />

          </Form>

          <UserAgreementModal open={agreementOpen} onClose={() => setAgreementOpen(false)} />

          {/* ── Profile name sub-modal ──────────────────────────── */}
          <Modal
            open={nameModalOpen}
            title={
              nameModalMode === "new" ? "New Profile"
                : nameModalMode === "clone" ? "Clone Profile"
                : "Rename Profile"
            }
            okText={
              nameModalMode === "new" ? "Create"
                : nameModalMode === "clone" ? "Clone"
                : "Rename"
            }
            onOk={confirmNameModal}
            onCancel={() => setNameModalOpen(false)}
            okButtonProps={{
              disabled:
                !nameModalValue.trim()
                || !profileNameIsValid(nameModalValue.trim())
                || nameModalHasDuplicate,
            }}
            destroyOnClose
            width={360}
          >
            <div style={{ marginBottom: 8 }}>
              <Text type="secondary" style={{ fontSize: 12 }}>
                {nameModalMode === "new"
                  ? "Enter a name for the new profile. The current form values will be saved."
                  : nameModalMode === "clone"
                  ? `Cloning "${selectedProfile}". Enter a name for the new profile.`
                  : `Renaming "${selectedProfile}". Enter the new name.`}
              </Text>
            </div>
            <Input
              autoFocus
              placeholder="profile-name"
              value={nameModalValue}
              onChange={(e) => setNameModalValue(e.target.value)}
              onPressEnter={confirmNameModal}
              status={
                nameModalValue.trim() && (!profileNameIsValid(nameModalValue.trim()) || nameModalHasDuplicate)
                  ? "error"
                  : undefined
              }
            />
            {nameModalValue.trim() && !profileNameIsValid(nameModalValue.trim()) && (
              <Text type="danger" style={{ fontSize: 11, marginTop: 4, display: "block" }}>
                Only letters, numbers, hyphens, and underscores are allowed.
              </Text>
            )}
            {nameModalHasDuplicate && (
              <Text type="danger" style={{ fontSize: 11, marginTop: 4, display: "block" }}>
                A profile named "{nameModalValue.trim()}" already exists.
              </Text>
            )}
          </Modal>
      </Space>
    </Modal>
  );
}
