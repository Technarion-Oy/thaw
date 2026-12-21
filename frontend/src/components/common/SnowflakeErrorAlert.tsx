// SPDX-License-Identifier: GPL-3.0-or-later
//
// @thaw-domain: Core IPC & App Lifecycle

import { useEffect, useRef, useState } from "react";
import { Alert, Button, Select, Space, Typography } from "antd";
import { useSessionStore } from "../../store/sessionStore";
import { friendlyError, isNoActiveWarehouseError } from "./errors";

const { Text } = Typography;

export interface SnowflakeErrorAlertProps {
  /** Error string (or null/undefined when no error is active). */
  error: string | null | undefined;
  /** Optional retry callback invoked when the user clicks "Use & Retry". */
  onRetry?: () => void;
  /**
   * When true, automatically invokes `onRetry` if `sessionStore.warehouse`
   * changes externally (e.g. via the toolbar) while this alert is visible.
   * Defaults to `false` so mutating/arbitrary SQL buffers never re-run without
   * an explicit click; enable only for idempotent read-only report/metadata
   * loaders.
   */
  autoRetryOnWarehouseChange?: boolean;
  /** Alert type for non-warehouse errors (defaults to "error"). */
  type?: "error" | "warning";
  /** Optional heading for non-warehouse errors; when set, `error` renders as description. */
  title?: string;
  closable?: boolean;
  onClose?: () => void;
  style?: React.CSSProperties;
}

/**
 * Drop-in replacement for Ant Design <Alert> when surfacing Snowflake IPC
 * errors. When `error` is Snowflake 000606 (no active warehouse), renders an
 * actionable warning banner with an inline warehouse selector that calls
 * UseWarehouse and retries via `onRetry` on click. Read-only views may also
 * opt into `autoRetryOnWarehouseChange` so picking a warehouse in the toolbar
 * reloads them automatically.
 */
export default function SnowflakeErrorAlert({
  error,
  onRetry,
  autoRetryOnWarehouseChange = false,
  type = "error",
  title,
  closable,
  onClose,
  style,
}: SnowflakeErrorAlertProps) {
  const isNoWarehouse = isNoActiveWarehouseError(error);

  const sessionWarehouse = useSessionStore((s) => s.warehouse);
  const warehouses = useSessionStore((s) => s.warehouses);
  const loadingWarehouses = useSessionStore((s) => s.loadingWarehouses);
  const loadWarehouses = useSessionStore((s) => s.loadWarehouses);
  const switchWarehouse = useSessionStore((s) => s.switchWarehouse);

  const [selected, setSelected] = useState<string | undefined>(undefined);
  const [applying, setApplying] = useState(false);
  const [applyError, setApplyError] = useState<string | null>(null);
  const [resolvedWarehouse, setResolvedWarehouse] = useState<string | null>(null);

  // Track the warehouse that was active when this no-warehouse error appeared
  // so picking a warehouse via the toolbar either auto-retries (read-only
  // views) or updates the banner instead of still claiming no warehouse is set.
  const prevWarehouseRef = useRef(sessionWarehouse);
  const onRetryRef = useRef(onRetry);
  useEffect(() => {
    onRetryRef.current = onRetry;
  });

  useEffect(() => {
    setResolvedWarehouse(null);
  }, [error]);

  useEffect(() => {
    if (isNoWarehouse) {
      void loadWarehouses(true);
    }
  }, [isNoWarehouse, loadWarehouses]);

  useEffect(() => {
    if (isNoWarehouse && !selected && warehouses.length === 1) {
      setSelected(warehouses[0]);
    }
  }, [isNoWarehouse, warehouses, selected]);

  useEffect(() => {
    const prev = prevWarehouseRef.current;
    prevWarehouseRef.current = sessionWarehouse;
    if (isNoWarehouse && !applying && sessionWarehouse && sessionWarehouse !== prev) {
      if (autoRetryOnWarehouseChange && onRetryRef.current) {
        onRetryRef.current();
      } else {
        setResolvedWarehouse(sessionWarehouse);
      }
    }
  }, [sessionWarehouse, autoRetryOnWarehouseChange, isNoWarehouse, applying]);

  if (!error) return null;

  if (!isNoWarehouse) {
    return (
      <Alert
        type={type}
        showIcon
        message={title ?? error}
        description={title ? error : undefined}
        closable={closable}
        onClose={onClose}
        style={style}
      />
    );
  }

  if (resolvedWarehouse) {
    return (
      <Alert
        type="info"
        showIcon
        message={`Warehouse ${resolvedWarehouse} is now active`}
        action={
          onRetry ? (
            <Button size="small" type="primary" onClick={() => onRetryRef.current?.()}>
              Retry
            </Button>
          ) : undefined
        }
        closable={closable}
        onClose={onClose}
        style={style}
      />
    );
  }

  const handleApply = async () => {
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
    onRetryRef.current?.();
  };

  return (
    <Alert
      type="warning"
      showIcon
      message="No warehouse selected — pick one to continue"
      description={
        <Space direction="vertical" size={8} style={{ width: "100%", marginTop: 4 }}>
          <Text type="secondary" style={{ fontSize: 12 }}>
            This operation requires an active Snowflake warehouse. Select a warehouse below to activate it
            {onRetry ? " and retry." : "."}
          </Text>
          <Space wrap size={8}>
            <Select
              size="small"
              style={{ minWidth: 200 }}
              placeholder={loadingWarehouses ? "Loading warehouses…" : "Select warehouse…"}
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
            <Button
              size="small"
              type="primary"
              disabled={!selected}
              loading={applying}
              onClick={() => void handleApply()}
            >
              {onRetry ? "Use & Retry" : "Use Warehouse"}
            </Button>
          </Space>
          {!loadingWarehouses && warehouses.length === 0 && (
            <Text type="secondary" style={{ fontSize: 11 }}>
              No warehouses available for your current role. Switch roles or ask an administrator for USAGE on a warehouse.
            </Text>
          )}
          {applyError && (
            <Text type="danger" style={{ fontSize: 11 }}>
              {applyError}
            </Text>
          )}
        </Space>
      }
      closable={closable}
      onClose={onClose}
      style={style}
    />
  );
}
