// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useRef } from "react";
import {
  Alert,
  App as AntApp,
  Button,
  Checkbox,
  Input,
  Modal,
  Select,
  Space,
  Spin,
  Tag,
  Typography,
  message,
} from "antd";
import {
  CheckOutlined,
  CloseOutlined,
  CopyOutlined,
  FontSizeOutlined,
  MinusOutlined,
  PauseCircleOutlined,
  PlayCircleOutlined,
  PlusOutlined,
  SaveOutlined,
  SyncOutlined,
} from "@ant-design/icons";
import {
  AlterReplicationGroupComment,
  AlterReplicationGroupErrorIntegration,
  AlterReplicationGroupMembers,
  AlterReplicationGroupObjects,
  AlterReplicationGroupSchedule,
  ListExternalVolumes,
  ListNotificationIntegrations,
  ListReplicationGroupObjects,
  ListShares,
  RefreshReplicationGroup,
  RenameReplicationGroup,
  ResumeReplicationGroup,
  SuspendReplicationGroup,
} from "../../../bindings/thaw/internal/app/accountservice";
import { ListDatabases } from "../../../bindings/thaw/internal/app/objectsservice";
import type * as replicationgroup from "../../../bindings/thaw/internal/replicationgroup/models";
import { EditRow, InfoRow, SECTION_HEAD, friendlyError } from "../common/PropertyRows";
import ObjectNameCaseControl from "../shared/ObjectNameCaseControl";
import { useQuotedIdentifiers } from "../shared/createModalHooks";
import {
  REPLICATION_INTEGRATION_TYPES,
  REPLICATION_OBJECT_TYPES,
  buildGroupObjectsAlterParams,
  objectsPreloadWarnings,
  replicationGroupActions,
  resolvedIdentName,
} from "./accountObjectUtils";

const { Text } = Typography;

interface Props {
  initialRow: replicationgroup.ReplicationGroupRow;
  onClose: (changed: boolean) => void;
}

export default function ReplicationGroupPropertiesModal({ initialRow, onClose }: Props) {
  const { modal } = AntApp.useApp();
  const quotedIgnoreCase = useQuotedIdentifiers();

  const isLocal = Boolean(initialRow.isLocal);
  const isPrimary = initialRow.isPrimary;
  const [name, setName] = useState(initialRow.name);
  const [comment, setComment] = useState(initialRow.comment);
  const [schedule, setSchedule] = useState(initialRow.replicationSchedule);
  const [errorInt, setErrorInt] = useState(initialRow.errorIntegration);
  const [secondaryState, setSecondaryState] = useState(initialRow.secondaryState);

  const [objectTypes, setObjectTypes] = useState<string[]>(initialRow.objectTypes ?? []);
  const [allowedIntTypes, setAllowedIntTypes] = useState<string[]>(initialRow.allowedIntegrationTypes ?? []);
  const [allowedAccounts, setAllowedAccounts] = useState<string[]>(initialRow.allowedAccounts ?? []);
  const [allowedDbs, setAllowedDbs] = useState<string[]>([]);
  const [allowedShares, setAllowedShares] = useState<string[]>([]);
  const [allowedVols, setAllowedVols] = useState<string[]>([]);
  const [updateVols, setUpdateVols] = useState(false);

  const [loadingObjs, setLoadingObjs] = useState(isLocal);
  const [preloadWarnings, setPreloadWarnings] = useState<string[]>([]);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [errMsg, setErrMsg] = useState<string | null>(null);

  const [addAcctInput, setAddAcctInput] = useState<string[]>([]);
  const [addIgnoreEdition, setAddIgnoreEdition] = useState(false);

  const [dbOptions, setDbOptions] = useState<string[]>([]);
  const [shareOptions, setShareOptions] = useState<string[]>([]);
  const [volOptions, setVolOptions] = useState<string[]>([]);
  const [notifOptions, setNotifOptions] = useState<string[]>([]);

  const [renaming, setRenaming] = useState(false);
  const [renameVal, setRenameVal] = useState("");
  const [renameCS, setRenameCS] = useState(false);
  const [renameSaving, setRenameSaving] = useState(false);
  const [renameErr, setRenameErr] = useState<string | null>(null);

  const changed = useRef(false);
  const actions = replicationGroupActions({ isLocal, isPrimary });
  const savedObjectTypesRef = useRef<string[]>(initialRow.objectTypes ?? []);
  const savedIntTypesRef = useRef<string[]>(initialRow.allowedIntegrationTypes ?? []);
  const savedDbsRef = useRef<string[]>([]);
  const savedSharesRef = useRef<string[]>([]);

  const loadObjects = useCallback(async (rgName: string, typesForWarn: string[]) => {
    if (!isLocal) {
      setLoadingObjs(false);
      return;
    }
    setLoadingObjs(true);
    try {
      const res = await ListReplicationGroupObjects(rgName);
      const dbs = res.databases ?? [];
      const shares = res.shares ?? [];
      savedDbsRef.current = dbs;
      savedSharesRef.current = shares;
      setAllowedDbs(dbs);
      setAllowedShares(shares);
      setPreloadWarnings(objectsPreloadWarnings(typesForWarn, res));
    } catch (e) {
      setPreloadWarnings([`Could not pre-load assigned databases/shares: ${friendlyError(e)}`]);
    } finally {
      setLoadingObjs(false);
    }
  }, [isLocal]);

  useEffect(() => {
    loadObjects(name, savedObjectTypesRef.current);
  }, [name, loadObjects]);

  useEffect(() => {
    if (!isLocal) return;
    ListDatabases().then((v) => setDbOptions(v ?? [])).catch(() => {});
    ListShares().then((v) => setShareOptions(v ?? [])).catch(() => {});
    ListExternalVolumes().then((v) => setVolOptions(v ?? [])).catch(() => {});
    ListNotificationIntegrations().then((v) => setNotifOptions(v ?? [])).catch(() => {});
  }, [isLocal]);

  const runAction = async (key: string, fn: () => Promise<void>, okMsg: string) => {
    setBusyAction(key);
    setErrMsg(null);
    try {
      await fn();
      changed.current = true;
      message.success(okMsg);
    } catch (e) {
      setErrMsg(friendlyError(e));
    } finally {
      setBusyAction(null);
    }
  };

  const handleSaveObjects = () =>
    runAction(
      "objects",
      async () => {
        const payload = buildGroupObjectsAlterParams({
          name,
          initialObjectTypes: savedObjectTypesRef.current,
          objectTypes,
          initialDatabases: savedDbsRef.current,
          allowedDatabases: allowedDbs,
          initialShares: savedSharesRef.current,
          allowedShares,
          initialIntegrationTypes: savedIntTypesRef.current,
          allowedIntegrationTypes: allowedIntTypes,
          updateExternalVolumes: updateVols,
          allowedExternalVolumes: allowedVols,
        });
        await AlterReplicationGroupObjects(payload);
        savedObjectTypesRef.current = [...objectTypes];
        savedIntTypesRef.current = [...allowedIntTypes];
        await loadObjects(name, objectTypes);
      },
      "Replication group object lists updated",
    );

  const handleAddAccounts = () => {
    if (addAcctInput.length === 0) return;
    runAction(
      "add-acct",
      async () => {
        await AlterReplicationGroupMembers(name, "ADD", "ALLOWED_ACCOUNTS", addAcctInput, addIgnoreEdition);
        const merged = Array.from(new Set([...allowedAccounts, ...addAcctInput]));
        setAllowedAccounts(merged);
        setAddAcctInput([]);
      },
      "Target account(s) added",
    );
  };

  const handleRemoveAccount = (acct: string) => {
    modal.confirm({
      title: `Remove "${acct}" from ALLOWED_ACCOUNTS?`,
      content: "The account will no longer be authorized to replicate this group.",
      okText: "Remove",
      okButtonProps: { danger: true },
      onOk: async () => {
        setErrMsg(null);
        try {
          await AlterReplicationGroupMembers(name, "REMOVE", "ALLOWED_ACCOUNTS", [acct], false);
          setAllowedAccounts((prev) => prev.filter((a) => a !== acct));
          changed.current = true;
          message.success(`Removed "${acct}"`);
        } catch (e) {
          const msg = friendlyError(e);
          setErrMsg(msg);
          message.error(msg);
        }
      },
    });
  };

  const saveRename = async () => {
    const trimmed = renameVal.trim();
    if (!trimmed || trimmed === name) {
      setRenaming(false);
      return;
    }
    setRenameSaving(true);
    setRenameErr(null);
    try {
      await RenameReplicationGroup(name, trimmed, renameCS);
      changed.current = true;
      const nextName = resolvedIdentName(trimmed, renameCS);
      message.success(`Renamed to ${nextName}`);
      setName(nextName);
      setRenaming(false);
    } catch (e) {
      setRenameErr(friendlyError(e));
    } finally {
      setRenameSaving(false);
    }
  };

  const tableStyle: React.CSSProperties = { width: "100%", borderCollapse: "collapse", fontSize: 12 };
  const remoteAccountLabel = [initialRow.organizationName, initialRow.accountName].filter(Boolean).join(".") || "another account";

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <CopyOutlined style={{ color: "var(--link)" }} />
          <span>Replication Group: {name}</span>
          {!isLocal && <Tag style={{ margin: 0 }}>REMOTE (READ-ONLY)</Tag>}
          <Tag color={isPrimary ? "blue" : "default"} style={{ margin: 0 }}>
            {isPrimary ? "PRIMARY" : "SECONDARY"}
          </Tag>
        </Space>
      }
      onCancel={() => onClose(changed.current)}
      width={760}
      styles={{ body: { maxHeight: "78vh", overflowY: "auto" } }}
      footer={[
        <Button key="close" onClick={() => onClose(changed.current)}>Close</Button>,
      ]}
    >
      {!isLocal && (
        <Alert
          type="info"
          showIcon
          message={`This replication group row belongs to ${remoteAccountLabel}. Connect to that account to modify or drop it.`}
          style={{ marginBottom: 12 }}
        />
      )}

      {(actions.canRefresh || actions.canSuspendResume || actions.canRename) && (
        <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "space-between", gap: 8, marginBottom: 10 }}>
          <Space wrap size={6}>
            {actions.canRefresh && (
              <Button
                size="small"
                icon={<SyncOutlined />}
                loading={busyAction === "refresh"}
                onClick={() => runAction("refresh", () => RefreshReplicationGroup(name), "Refresh completed")}
              >
                Refresh
              </Button>
            )}
            {actions.canSuspendResume && (
              <>
                <Button
                  size="small"
                  icon={<PauseCircleOutlined />}
                  loading={busyAction === "suspend"}
                  onClick={() =>
                    runAction("suspend", async () => {
                      await SuspendReplicationGroup(name, false);
                      setSecondaryState("SUSPENDED");
                    }, "Scheduled refresh suspended")
                  }
                >
                  Suspend
                </Button>
                <Button
                  size="small"
                  icon={<PauseCircleOutlined />}
                  loading={busyAction === "suspend-imm"}
                  onClick={() =>
                    runAction("suspend-imm", async () => {
                      await SuspendReplicationGroup(name, true);
                      setSecondaryState("SUSPENDED");
                    }, "Refresh suspended immediately")
                  }
                >
                  Suspend Immediate
                </Button>
                <Button
                  size="small"
                  icon={<PlayCircleOutlined />}
                  loading={busyAction === "resume"}
                  onClick={() =>
                    runAction("resume", async () => {
                      await ResumeReplicationGroup(name);
                      setSecondaryState("STARTED");
                    }, "Scheduled refresh resumed")
                  }
                >
                  Resume
                </Button>
              </>
            )}
          </Space>
          {actions.canRename && (
            <Button
              size="small"
              icon={<FontSizeOutlined />}
              onClick={() => { setRenaming((v) => !v); setRenameVal(name); setRenameCS(false); setRenameErr(null); }}
            >
              Rename
            </Button>
          )}
        </div>
      )}

      {actions.canRename && renaming && (
        <div style={{ marginBottom: 12, padding: 10, border: "1px solid var(--border)", borderRadius: 6 }}>
          <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
            <Input
              size="small"
              value={renameVal}
              onChange={(e) => { setRenameVal(e.target.value); setRenameErr(null); }}
              onPressEnter={saveRename}
              autoFocus
              addonBefore="New name:"
              style={{ maxWidth: 320, fontFamily: "monospace", fontSize: 12 }}
              status={renameErr ? "error" : undefined}
            />
            <Button size="small" type="primary" icon={<CheckOutlined />} loading={renameSaving} onClick={saveRename} />
            <Button size="small" icon={<CloseOutlined />} disabled={renameSaving} onClick={() => setRenaming(false)} />
          </div>
          <ObjectNameCaseControl
            name={renameVal}
            caseSensitive={renameCS}
            onCaseSensitiveChange={setRenameCS}
            quotedIdentifiersIgnoreCase={quotedIgnoreCase}
          />
          {renameErr && (
            <div style={{ color: "#f85149", fontSize: 11, fontFamily: "monospace", marginTop: 4 }}>{renameErr}</div>
          )}
        </div>
      )}

      {errMsg && (
        <Alert
          type="error"
          showIcon
          closable
          onClose={() => setErrMsg(null)}
          message={errMsg}
          style={{ marginBottom: 10 }}
        />
      )}

      {preloadWarnings.length > 0 && (
        <Alert
          type="warning"
          showIcon
          message="Object list pre-load incomplete"
          description={
            <div>
              {preloadWarnings.map((w, i) => (
                <div key={i} style={{ fontSize: 12 }}>{w}</div>
              ))}
              <div style={{ fontSize: 11, marginTop: 4 }}>
                Leaving an empty list skips overwriting that property; selecting items replaces the full list.
              </div>
            </div>
          }
          style={{ marginBottom: 10 }}
        />
      )}

      <div style={SECTION_HEAD}>Object Lists</div>
      {loadingObjs && <Spin size="small" style={{ display: "block", margin: "4px 0 8px" }} />}

      {actions.canEditPrimary ? (
        <div style={{ display: "flex", flexDirection: "column", gap: 10, marginBottom: 12 }}>
          <div>
            <Text type="secondary" style={{ fontSize: 11, display: "block", marginBottom: 4 }}>OBJECT_TYPES</Text>
            <Select
              size="small"
              mode="multiple"
              value={objectTypes}
              onChange={setObjectTypes}
              options={REPLICATION_OBJECT_TYPES.map((t) => ({ value: t, label: t }))}
              style={{ width: "100%" }}
            />
          </div>

          {objectTypes.includes("DATABASES") && (
            <div>
              <Text type="secondary" style={{ fontSize: 11, display: "block", marginBottom: 4 }}>ALLOWED_DATABASES</Text>
              <Select
                size="small"
                mode="tags"
                showSearch
                allowClear
                value={allowedDbs}
                onChange={setAllowedDbs}
                options={dbOptions.map((d) => ({ value: d, label: d }))}
                placeholder="Select or type databases…"
                style={{ width: "100%" }}
              />
            </div>
          )}

          {objectTypes.includes("SHARES") && (
            <div>
              <Text type="secondary" style={{ fontSize: 11, display: "block", marginBottom: 4 }}>ALLOWED_SHARES</Text>
              <Select
                size="small"
                mode="tags"
                showSearch
                allowClear
                value={allowedShares}
                onChange={setAllowedShares}
                options={shareOptions.map((s) => ({ value: s, label: s }))}
                placeholder="Select or type shares…"
                style={{ width: "100%" }}
              />
            </div>
          )}

          {objectTypes.includes("INTEGRATIONS") && (
            <div>
              <Text type="secondary" style={{ fontSize: 11, display: "block", marginBottom: 4 }}>ALLOWED_INTEGRATION_TYPES</Text>
              <Select
                size="small"
                mode="multiple"
                allowClear
                value={allowedIntTypes}
                onChange={setAllowedIntTypes}
                options={REPLICATION_INTEGRATION_TYPES.map((t) => ({ value: t, label: t }))}
                style={{ width: "100%" }}
              />
            </div>
          )}

          {objectTypes.includes("EXTERNAL VOLUMES") && (
            <div>
              <Checkbox
                checked={updateVols}
                onChange={(e) => setUpdateVols(e.target.checked)}
                style={{ fontSize: 11, marginBottom: 4 }}
              >
                Update ALLOWED_EXTERNAL_VOLUMES (SHOW does not list existing volumes; check to overwrite)
              </Checkbox>
              {updateVols && (
                <Select
                  size="small"
                  mode="tags"
                  showSearch
                  allowClear
                  value={allowedVols}
                  onChange={setAllowedVols}
                  options={[{ value: "ALL", label: "ALL" }, ...volOptions.map((v) => ({ value: v, label: v }))]}
                  placeholder="Select external volumes or ALL…"
                  style={{ width: "100%" }}
                />
              )}
            </div>
          )}

          <div>
            <Button
              size="small"
              type="primary"
              icon={<SaveOutlined />}
              loading={busyAction === "objects"}
              onClick={handleSaveObjects}
            >
              Save Object Lists
            </Button>
          </div>
        </div>
      ) : (
        <table style={{ ...tableStyle, marginBottom: 12 }}>
          <tbody>
            <InfoRow label="object_types" value={objectTypes.join(", ")} />
            {isLocal && objectTypes.includes("DATABASES") && (
              <InfoRow label="databases" value={allowedDbs.join(", ")} />
            )}
            {isLocal && objectTypes.includes("SHARES") && (
              <InfoRow label="shares" value={allowedShares.join(", ")} />
            )}
            {allowedIntTypes.length > 0 && (
              <InfoRow label="allowed_integration_types" value={allowedIntTypes.join(", ")} />
            )}
          </tbody>
        </table>
      )}

      <div style={SECTION_HEAD}>Allowed Target Accounts</div>
      <div style={{ marginBottom: 12 }}>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 6, marginBottom: actions.canEditPrimary ? 8 : 0 }}>
          {allowedAccounts.length === 0 ? (
            <Text type="secondary" style={{ fontSize: 12 }}>No allowed target accounts.</Text>
          ) : (
            allowedAccounts.map((acct) => (
              <Tag
                key={acct}
                closable={actions.canEditPrimary}
                closeIcon={actions.canEditPrimary ? <MinusOutlined /> : undefined}
                onClose={(e) => {
                  e.preventDefault();
                  if (actions.canEditPrimary) handleRemoveAccount(acct);
                }}
                style={{ fontFamily: "monospace" }}
              >
                {acct}
              </Tag>
            ))
          )}
        </div>
        {actions.canEditPrimary && (
          <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
            <Select
              size="small"
              mode="tags"
              tokenSeparators={[",", "\n", " "]}
              value={addAcctInput}
              onChange={setAddAcctInput}
              placeholder="ORG.ACCOUNT to add…"
              style={{ flex: 1, minWidth: 220 }}
            />
            <Checkbox checked={addIgnoreEdition} onChange={(e) => setAddIgnoreEdition(e.target.checked)}>
              IGNORE EDITION CHECK
            </Checkbox>
            <Button
              size="small"
              icon={<PlusOutlined />}
              disabled={addAcctInput.length === 0}
              loading={busyAction === "add-acct"}
              onClick={handleAddAccounts}
            >
              Add
            </Button>
          </div>
        )}
      </div>

      <div style={SECTION_HEAD}>Schedule & Settings</div>
      <table style={tableStyle}>
        <tbody>
          {actions.canEditPrimary ? (
            <>
              <EditRow
                label="Replication Schedule"
                value={schedule}
                type="text"
                hint="e.g. 30 MINUTE or USING CRON 0 2 * * * UTC — clear to unset"
                onSave={async (v) => {
                  await AlterReplicationGroupSchedule(name, v);
                  setSchedule(v);
                  changed.current = true;
                  message.success(v ? "Schedule updated" : "Schedule unset");
                }}
              />
              <EditRow
                label="Error Integration"
                value={errorInt}
                type="select"
                options={[
                  { value: "", label: "(none / unset)" },
                  ...notifOptions.map((n) => ({ value: n, label: n })),
                ]}
                onSave={async (v) => {
                  await AlterReplicationGroupErrorIntegration(name, v);
                  setErrorInt(v);
                  changed.current = true;
                  message.success(v ? "Error integration updated" : "Error integration unset");
                }}
              />
              <EditRow
                label="Comment"
                value={comment}
                type="text"
                hint="Clear to unset"
                onSave={async (v) => {
                  await AlterReplicationGroupComment(name, v);
                  setComment(v);
                  changed.current = true;
                  message.success(v ? "Comment updated" : "Comment unset");
                }}
              />
            </>
          ) : (
            <>
              <InfoRow label="replication_schedule" value={schedule} />
              <InfoRow label="error_integration" value={errorInt} />
              <InfoRow label="comment" value={comment} />
            </>
          )}
        </tbody>
      </table>

      <div style={SECTION_HEAD}>Metadata</div>
      <table style={tableStyle}>
        <tbody>
          <InfoRow label="type" value={initialRow.type || "REPLICATION"} />
          <InfoRow label="primary" value={initialRow.primary} />
          <InfoRow label="organization_name" value={initialRow.organizationName} />
          <InfoRow label="account_name" value={initialRow.accountName} />
          <InfoRow label="account_locator" value={initialRow.accountLocator} />
          <InfoRow label="snowflake_region" value={initialRow.snowflakeRegion} />
          <InfoRow label="secondary_state" value={secondaryState} />
          <InfoRow label="next_scheduled_refresh" value={initialRow.nextScheduledRefresh} />
          <InfoRow label="owner" value={initialRow.owner} />
          <InfoRow label="created_on" value={initialRow.createdOn} />
        </tbody>
      </table>
    </Modal>
  );
}
