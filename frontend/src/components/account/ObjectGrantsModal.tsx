// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useCallback, useMemo } from "react";
import { Alert, Button, Empty, Input, Modal, Space, Spin, Table, Tabs, Tag, Tooltip, Typography } from "antd";
import {
  DeleteOutlined,
  PlusOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import {
  ListFutureGrantsInContainer,
  ListGrantsOnObject,
} from "../../../bindings/thaw/internal/app/accountservice";
import type * as grants from "../../../bindings/thaw/internal/grants/models";
import GrantPrivilegeModal from "./GrantPrivilegeModal";
import RevokeGrantModal, { type RevokeRequest } from "./RevokeGrantModal";
import {
  buildRevokeParamsFromGrant,
  formatGrantTime,
  formatObjectTargetLabel,
  isRevocablePrivilege,
} from "./grantUtils";

const { Text } = Typography;

interface Props {
  target: grants.ObjectTarget;
  onClose: () => void;
}

/**
 * Unified Grants & Privileges inspector and manager for any Snowflake object
 * (ACCOUNT, DATABASE, SCHEMA, WAREHOUSE, TABLE, VIEW, FUNCTION, STAGE, …).
 *
 * Shows `SHOW GRANTS ON <object>` and, for DATABASE and SCHEMA containers, a
 * second tab for `SHOW FUTURE GRANTS IN DATABASE|SCHEMA`. Supports explicit
 * Grant Privilege and Revoke actions, each with live SQL preview.
 */
export default function ObjectGrantsModal({ target: rawTarget, onClose }: Props) {
  // Stabilize by primitive fields so an inline `target={{ ... }}` prop in a
  // parent component never triggers redundant SHOW GRANTS reloads on re-render.
  const target = useMemo<grants.ObjectTarget>(
    () => ({
      objectType: rawTarget.objectType,
      database: rawTarget.database,
      schema: rawTarget.schema,
      name: rawTarget.name,
      args: rawTarget.args,
      rawName: rawTarget.rawName,
    }),
    [
      rawTarget.objectType,
      rawTarget.database,
      rawTarget.schema,
      rawTarget.name,
      rawTarget.args,
      rawTarget.rawName,
    ],
  );
  const kindUpper = target.objectType.toUpperCase();
  const hasFutureTab = kindUpper === "DATABASE" || kindUpper === "SCHEMA";

  const [activeTab, setActiveTab] = useState<"current" | "future">("current");
  const [search, setSearch] = useState("");

  const [rows, setRows] = useState<grants.PrivilegeGrant[] | null>(null);
  const [loadErr, setLoadErr] = useState<string | null>(null);

  const [futureRows, setFutureRows] = useState<grants.PrivilegeGrant[] | null>(null);
  const [futureErr, setFutureErr] = useState<string | null>(null);

  const [grantOpen, setGrantOpen] = useState(false);
  const [revokeReq, setRevokeReq] = useState<RevokeRequest | null>(null);

  const loadCurrent = useCallback(async () => {
    setRows(null);
    setLoadErr(null);
    try {
      const res = await ListGrantsOnObject(target);
      setRows(res ?? []);
    } catch (e) {
      setLoadErr(String(e));
    }
  }, [target]);

  const loadFuture = useCallback(async () => {
    if (!hasFutureTab) return;
    setFutureRows(null);
    setFutureErr(null);
    try {
      const db = target.database || target.name;
      const sch = kindUpper === "SCHEMA" ? (target.schema || target.name) : "";
      const res = await ListFutureGrantsInContainer(kindUpper, db, sch);
      setFutureRows(res ?? []);
    } catch (e) {
      setFutureErr(String(e));
    }
  }, [hasFutureTab, kindUpper, target]);

  const reloadAll = useCallback(() => {
    void loadCurrent();
    if (hasFutureTab) void loadFuture();
  }, [loadCurrent, loadFuture, hasFutureTab]);

  useEffect(() => {
    reloadAll();
  }, [reloadAll]);

  const filterGrants = useCallback(
    (list: grants.PrivilegeGrant[]) => {
      const q = search.trim().toLowerCase();
      if (!q) return list;
      return list.filter(
        (g) =>
          g.privilege.toLowerCase().includes(q) ||
          g.granteeName.toLowerCase().includes(q) ||
          g.grantedTo.toLowerCase().includes(q) ||
          g.grantedOn.toLowerCase().includes(q) ||
          g.grantedBy.toLowerCase().includes(q),
      );
    },
    [search],
  );

  const filteredCurrent = useMemo(() => filterGrants(rows ?? []), [rows, filterGrants]);
  const filteredFuture = useMemo(() => filterGrants(futureRows ?? []), [futureRows, filterGrants]);

  const openRevoke = (g: grants.PrivilegeGrant) => {
    const params = buildRevokeParamsFromGrant(g, {
      explicitTarget: g.isFuture ? undefined : target,
    });
    const summary = g.isFuture
      ? `Revoke ${g.privilege} on future ${g.grantedOn} objects in ${formatObjectTargetLabel(target)} from ${g.grantedTo || "ROLE"} ${g.granteeName}?`
      : `Revoke ${g.privilege} on ${kindUpper} ${formatObjectTargetLabel(target)} from ${g.grantedTo || "ROLE"} ${g.granteeName}?`;
    setRevokeReq({
      kind: "privilege",
      params,
      hasGrantOption: g.grantOption,
      summary,
    });
  };

  const renderCurrentTable = () => {
    if (loadErr) {
      return (
        <Alert
          type="error"
          showIcon
          message="Could not list grants"
          description={loadErr}
        />
      );
    }
    if (rows === null) {
      return <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>;
    }
    if (filteredCurrent.length === 0) {
      return (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={search ? "No matching grants" : "No grants found"}
        />
      );
    }
    return (
      <Table<grants.PrivilegeGrant>
        size="small"
        rowKey={(r, i) => `${r.privilege}:${r.grantedTo}:${r.granteeName}:${r.grantOption}:${i}`}
        dataSource={filteredCurrent}
        pagination={filteredCurrent.length > 15 ? { pageSize: 15, size: "small" } : false}
        columns={[
          {
            title: "Privilege",
            dataIndex: "privilege",
            key: "privilege",
            render: (v: string, r) => (
              <Space size={4}>
                <Text code style={{ fontSize: 11 }}>{v}</Text>
                {r.grantOption && <Tag color="blue" style={{ fontSize: 10, margin: 0 }}>GRANT OPTION</Tag>}
              </Space>
            ),
          },
          {
            title: "Grantee",
            dataIndex: "granteeName",
            key: "granteeName",
            render: (v: string, r) => (
              <Space size={4}>
                <Tag style={{ fontSize: 10, margin: 0 }}>{r.grantedTo || "ROLE"}</Tag>
                <span style={{ fontFamily: "monospace", fontSize: 12 }}>{v}</span>
              </Space>
            ),
          },
          {
            title: "Granted By",
            dataIndex: "grantedBy",
            key: "grantedBy",
            width: 140,
            render: (v: string) => <span style={{ fontFamily: "monospace", fontSize: 11, color: "var(--text-muted)" }}>{v}</span>,
          },
          {
            title: "Created",
            dataIndex: "createdOn",
            key: "createdOn",
            width: 125,
            render: (v: string) => <span style={{ fontSize: 11, color: "var(--text-muted)" }}>{formatGrantTime(v)}</span>,
          },
          {
            title: "",
            key: "actions",
            width: 82,
            align: "right",
            render: (_v, r) => {
              const revocable = isRevocablePrivilege(r);
              return (
                <Tooltip title={revocable ? "Revoke privilege…" : "Ownership cannot be revoked — transfer it with GRANT OWNERSHIP"}>
                  <Button
                    size="small"
                    type="text"
                    danger={revocable}
                    disabled={!revocable}
                    icon={<DeleteOutlined />}
                    onClick={() => openRevoke(r)}
                  >
                    Revoke
                  </Button>
                </Tooltip>
              );
            },
          },
        ]}
      />
    );
  };

  const renderFutureTable = () => {
    if (futureErr) {
      return (
        <Alert
          type="error"
          showIcon
          message="Could not list future grants"
          description={futureErr}
        />
      );
    }
    if (futureRows === null) {
      return <div style={{ textAlign: "center", padding: "32px 0" }}><Spin /></div>;
    }
    if (filteredFuture.length === 0) {
      return (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={search ? "No matching future grants" : "No future grants configured"}
        />
      );
    }
    return (
      <Table<grants.PrivilegeGrant>
        size="small"
        rowKey={(r, i) => `future:${r.grantedOn}:${r.privilege}:${r.grantedTo}:${r.granteeName}:${i}`}
        dataSource={filteredFuture}
        pagination={filteredFuture.length > 15 ? { pageSize: 15, size: "small" } : false}
        columns={[
          {
            title: "Future Object Type",
            dataIndex: "grantedOn",
            key: "grantedOn",
            width: 160,
            render: (v: string) => <Tag style={{ fontSize: 10, margin: 0 }}>{v}</Tag>,
          },
          {
            title: "Privilege",
            dataIndex: "privilege",
            key: "privilege",
            render: (v: string, r) => (
              <Space size={4}>
                <Text code style={{ fontSize: 11 }}>{v}</Text>
                {r.grantOption && <Tag color="blue" style={{ fontSize: 10, margin: 0 }}>GRANT OPTION</Tag>}
              </Space>
            ),
          },
          {
            title: "Grantee",
            dataIndex: "granteeName",
            key: "granteeName",
            render: (v: string, r) => (
              <Space size={4}>
                <Tag style={{ fontSize: 10, margin: 0 }}>{r.grantedTo || "ROLE"}</Tag>
                <span style={{ fontFamily: "monospace", fontSize: 12 }}>{v}</span>
              </Space>
            ),
          },
          {
            title: "Created",
            dataIndex: "createdOn",
            key: "createdOn",
            width: 125,
            render: (v: string) => <span style={{ fontSize: 11, color: "var(--text-muted)" }}>{formatGrantTime(v)}</span>,
          },
          {
            title: "",
            key: "actions",
            width: 82,
            align: "right",
            render: (_v, r) => (
              <Button
                size="small"
                type="text"
                danger
                icon={<DeleteOutlined />}
                onClick={() => openRevoke(r)}
              >
                Revoke
              </Button>
            ),
          },
        ]}
      />
    );
  };

  return (
    <Modal
      open
      title={
        <Space size={6}>
          <SafetyCertificateOutlined style={{ color: "var(--link)" }} />
          <span>Grants &amp; Privileges: {kindUpper}</span>
          {kindUpper !== "ACCOUNT" && (
            <Text type="secondary" style={{ fontSize: 12, fontWeight: 400 }}>
              {formatObjectTargetLabel(target)}
            </Text>
          )}
        </Space>
      }
      onCancel={onClose}
      width={780}
      styles={{ body: { maxHeight: "74vh", overflowY: "auto" } }}
      footer={[
        <Button key="refresh" icon={<ReloadOutlined />} onClick={reloadAll}>
          Refresh
        </Button>,
        <Button key="close" onClick={onClose}>
          Close
        </Button>,
      ]}
    >
      <div style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 12 }}>
        <Input
          size="small"
          prefix={<SearchOutlined style={{ color: "var(--text-faint)" }} />}
          placeholder="Filter by privilege, grantee, object type…"
          allowClear
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          style={{ flex: 1 }}
        />
        <Button
          size="small"
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => setGrantOpen(true)}
        >
          {activeTab === "future" ? "Grant Future Privilege…" : "Grant Privilege…"}
        </Button>
      </div>

      {hasFutureTab ? (
        <Tabs
          size="small"
          activeKey={activeTab}
          onChange={(k) => setActiveTab(k as "current" | "future")}
          items={[
            {
              key: "current",
              label: `Object Privileges${rows ? ` (${rows.length})` : ""}`,
              children: renderCurrentTable(),
            },
            {
              key: "future",
              label: `Future Grants${futureRows ? ` (${futureRows.length})` : ""}`,
              children: renderFutureTable(),
            },
          ]}
        />
      ) : (
        renderCurrentTable()
      )}

      {grantOpen && (
        <GrantPrivilegeModal
          initialTarget={target}
          lockTarget
          initialIsFuture={hasFutureTab && activeTab === "future"}
          onClose={() => setGrantOpen(false)}
          onSuccess={reloadAll}
        />
      )}

      {revokeReq && (
        <RevokeGrantModal
          request={revokeReq}
          onClose={() => setRevokeReq(null)}
          onSuccess={reloadAll}
        />
      )}
    </Modal>
  );
}
