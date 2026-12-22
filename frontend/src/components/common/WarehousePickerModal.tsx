// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: Core IPC & App Lifecycle

import { useEffect, useState } from "react";
import { Alert, Button, Modal, Select, Space, Typography } from "antd";
import { WarningOutlined } from "@ant-design/icons";
import { useSessionStore } from "../../store/sessionStore";
import { useWarehousePromptStore } from "../../store/warehousePromptStore";
import { friendlyError } from "./errors";

const { Text } = Typography;

/**
 * Compact modal prompting the user to select an active Snowflake warehouse.
 * Mounted conditionally in App.tsx (unmounts on close) and driven by
 * useWarehousePromptStore — triggered either right after connecting as a user
 * with no default warehouse, or when a non-banner action hits Snowflake 000606.
 */
export default function WarehousePickerModal() {
  const reason = useWarehousePromptStore((s) => s.reason);
  const onSelected = useWarehousePromptStore((s) => s.onSelected);
  const close = useWarehousePromptStore((s) => s.close);

  const activeWarehouse = useSessionStore((s) => s.warehouse);
  const warehouses = useSessionStore((s) => s.warehouses);
  const loadingWarehouses = useSessionStore((s) => s.loadingWarehouses);
  const loadWarehouses = useSessionStore((s) => s.loadWarehouses);
  const switchWarehouse = useSessionStore((s) => s.switchWarehouse);

  const [selected, setSelected] = useState<string | undefined>(undefined);
  const [applying, setApplying] = useState(false);
  const [applyError, setApplyError] = useState<string | null>(null);

  useEffect(() => {
    void loadWarehouses(true);
  }, [loadWarehouses]);

  // If a connect-time prompt is open and a warehouse becomes active (e.g.
  // picked in the toolbar or resolved by initial session context), close it.
  useEffect(() => {
    if (reason === "connect" && activeWarehouse && !applying) {
      close();
    }
  }, [reason, activeWarehouse, applying, close]);

  // Pre-select when exactly one warehouse is accessible so single-warehouse
  // accounts can confirm in one click or Enter.
  useEffect(() => {
    if (!selected && warehouses.length === 1) {
      setSelected(warehouses[0]);
    }
  }, [warehouses, selected]);

  const handleConfirm = async () => {
    if (!selected) return;
    setApplying(true);
    setApplyError(null);
    const ok = await switchWarehouse(selected);
    setApplying(false);
    if (!ok) {
      const err = useSessionStore.getState().error;
      setApplyError(err ? friendlyError(err) : "Failed to switch warehouse.");
      return;
    }
    const cb = onSelected;
    close();
    cb?.();
  };

  return (
    <Modal
      open
      title={
        <Space size={8}>
          <WarningOutlined style={{ color: "var(--warning, #d29922)" }} />
          <span>No active warehouse selected</span>
        </Space>
      }
      onCancel={close}
      footer={
        <Space>
          <Button onClick={close} disabled={applying}>
            {reason === "connect" ? "Skip for now" : "Cancel"}
          </Button>
          <Button
            type="primary"
            onClick={() => void handleConfirm()}
            disabled={!selected}
            loading={applying}
          >
            {onSelected ? "Use Warehouse & Retry" : "Use Warehouse"}
          </Button>
        </Space>
      }
      width={460}
      destroyOnClose
    >
      <Space direction="vertical" size={12} style={{ width: "100%" }}>
        <Text>
          {reason === "connect"
            ? "Your Snowflake user has no default warehouse. Queries, reports, and metadata views that require compute will fail until you select one."
            : "This operation requires an active warehouse. Select one below to continue."}
        </Text>

        <Select
          style={{ width: "100%" }}
          placeholder={loadingWarehouses ? "Loading warehouses…" : "Select a warehouse…"}
          loading={loadingWarehouses}
          value={selected}
          onChange={(v) => {
            setSelected(v);
            setApplyError(null);
          }}
          showSearch
          optionFilterProp="label"
          options={warehouses.map((w) => ({ value: w, label: w }))}
          notFoundContent={loadingWarehouses ? "Loading…" : "No warehouses available"}
        />

        {!loadingWarehouses && warehouses.length === 0 && (
          <Alert
            type="warning"
            showIcon
            message="No warehouses are available for your current role. Switch to a role with warehouse access or ask an administrator to grant USAGE on a warehouse."
          />
        )}

        {applyError && <Alert type="error" showIcon message={applyError} />}
      </Space>
    </Modal>
  );
}
