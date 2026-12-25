// SPDX-License-Identifier: GPL-3.0-or-later
// @thaw-domain: Object Browser & Administration

import { useState, useEffect, useMemo } from "react";
import { App as AntApp, Checkbox, Form, Input, Segmented, Select } from "antd";
import { SafetyCertificateOutlined } from "@ant-design/icons";
import {
  BuildSetAccountPolicySQL,
  BuildUnsetAccountPolicySQL,
  ListNetworkPolicies,
  SetAccountPolicy,
  UnsetAccountPolicy,
} from "../../../bindings/thaw/internal/app/accountservice";
import {
  ListAccountAuthenticationPolicies,
  ListAccountFeaturePolicies,
  ListAccountMaintenancePolicies,
  ListAccountPackagesPolicies,
  ListAccountPasswordPolicies,
  ListAccountSessionPolicies,
} from "../../../bindings/thaw/internal/app/policyservice";
import type * as accountpolicy from "../../../bindings/thaw/internal/accountpolicy/models";
import CreateModalShell from "../shared/CreateModalShell";
import SqlPreview from "../shared/SqlPreview";
import { useCreateSubmit, useSqlPreview } from "../shared/createModalHooks";
import { useMcpFormSync } from "../shared/useMcpFormSync";
import { ACCOUNT_POLICY_KINDS, accountPolicyKindLabel } from "./accountObjectUtils";
import { nameOptionsFromShow, quoteIdent } from "./userPropertyUtils";

interface Props {
  initialMode?: "set" | "unset";
  onClose: () => void;
  onSuccess: () => void;
}

export default function AttachAccountPolicyModal({ initialMode = "set", onClose, onSuccess }: Props) {
  const { message } = AntApp.useApp();
  const [form] = Form.useForm();
  const { creating, error, setError, submit } = useCreateSubmit();

  const [mode, setMode] = useState<"set" | "unset">(initialMode);
  const [kind, setKind] = useState<string>("NETWORK");
  const [policyName, setPolicyName] = useState("");
  const [userScope, setUserScope] = useState("");
  const [force, setForce] = useState(false);

  const [policyOptions, setPolicyOptions] = useState<{ value: string; label: string }[]>([]);
  const [loadingOpts, setLoadingOpts] = useState(false);

  useMcpFormSync("attach-account-policy", form, { kind: "ACCOUNT POLICY" });

  useEffect(() => {
    if (mode !== "set") return;
    let active = true;
    setLoadingOpts(true);
    setPolicyOptions([]);

    const loadOpts = async () => {
      try {
        if (kind === "NETWORK") {
          const rows = await ListNetworkPolicies();
          if (active) {
            setPolicyOptions((rows ?? []).map((r) => ({ value: quoteIdent(r.name), label: r.name })));
          }
          return;
        }
        const fetcher = {
          AUTHENTICATION: ListAccountAuthenticationPolicies,
          SESSION: ListAccountSessionPolicies,
          PASSWORD: ListAccountPasswordPolicies,
          PACKAGES: ListAccountPackagesPolicies,
          FEATURE: ListAccountFeaturePolicies,
          MAINTENANCE: ListAccountMaintenancePolicies,
        }[kind];
        if (!fetcher) return;
        const res = await fetcher();
        if (active) {
          setPolicyOptions(nameOptionsFromShow(res).map((o) => ({ value: o.value, label: o.label })));
        }
      } catch {
        // Unprivileged roles may not be able to list; manual input remains available.
      } finally {
        if (active) setLoadingOpts(false);
      }
    };
    loadOpts();
    return () => { active = false; };
  }, [kind, mode]);

  const supportsUserScope = kind === "AUTHENTICATION" || kind === "SESSION";
  const supportsForce = kind !== "NETWORK";

  const setParams: accountpolicy.SetPolicyParams = useMemo(() => ({
    kind,
    policyName: policyName.trim(),
    userScope: supportsUserScope ? userScope : "",
    force: supportsForce ? force : false,
  }), [kind, policyName, supportsUserScope, userScope, supportsForce, force]);

  const unsetParams: accountpolicy.UnsetPolicyParams = useMemo(() => ({
    kind,
    userScope: supportsUserScope ? userScope : "",
  }), [kind, supportsUserScope, userScope]);

  const previewSql = useSqlPreview(
    () => {
      if (mode === "set") {
        return setParams.policyName ? BuildSetAccountPolicySQL(setParams) : "";
      }
      return BuildUnsetAccountPolicySQL(unsetParams);
    },
    [mode, setParams, unsetParams],
    { blankOnError: true, debounceMs: 80 },
  );

  const handleSubmit = () => submit(async () => {
    const label = accountPolicyKindLabel(kind);
    if (mode === "set") {
      await SetAccountPolicy(setParams);
      message.success(`${label} policy attached to account.`);
    } else {
      await UnsetAccountPolicy({
        kind,
        userScope: supportsUserScope ? userScope : "",
      });
      message.success(`${label} policy detached from account.`);
    }
    onSuccess();
    onClose();
  });

  return (
    <CreateModalShell
      icon={<SafetyCertificateOutlined />}
      title={mode === "set" ? "Attach Account Policy" : "Detach Account Policy"}
      okText={mode === "set" ? "Attach Policy" : "Detach Policy"}
      error={error}
      errorTitle={mode === "set" ? "Failed to attach account policy" : "Failed to detach account policy"}
      onErrorClose={() => setError(null)}
      creating={creating}
      canSubmit={mode === "unset" || (Boolean(setParams.policyName) && Boolean(previewSql))}
      width={600}
      onClose={onClose}
      onSubmit={handleSubmit}
    >
      <Form form={form} layout="vertical" size="small">
        <Form.Item label="Operation">
          <Segmented
            value={mode}
            onChange={(v) => setMode(v as "set" | "unset")}
            options={[
              { label: "Attach (SET)", value: "set" },
              { label: "Detach (UNSET)", value: "unset" },
            ]}
          />
        </Form.Item>

        <Form.Item label="Policy Type" required>
          <Select
            value={kind}
            onChange={(v) => {
              setKind(v);
              setPolicyName("");
              setUserScope("");
            }}
            options={ACCOUNT_POLICY_KINDS.map((k) => ({
              value: k,
              label: `${accountPolicyKindLabel(k)} Policy`,
            }))}
          />
        </Form.Item>

        {supportsUserScope && (
          <Form.Item label="User Scope (optional)">
            <Select
              allowClear
              value={userScope || undefined}
              onChange={(v) => setUserScope(v ?? "")}
              placeholder="Entire account (default)"
              options={[
                { value: "PERSON", label: "FOR ALL PERSON USERS" },
                { value: "SERVICE", label: "FOR ALL SERVICE USERS" },
              ]}
            />
          </Form.Item>
        )}

        {mode === "set" && (
          <>
            <Form.Item label="Policy" required tooltip="Pick a visible policy or enter a qualified policy name below">
              <Select
                showSearch
                allowClear
                loading={loadingOpts}
                value={policyOptions.some((o) => o.value === policyName) ? policyName : undefined}
                onChange={(v) => setPolicyName(v ?? "")}
                options={policyOptions}
                placeholder={policyOptions.length ? "Select policy…" : "No policies visible — enter name below"}
                filterOption={(input, opt) => (opt?.label ?? "").toLowerCase().includes(input.toLowerCase())}
              />
            </Form.Item>
            <Form.Item label="Policy Name / FQN (editable)">
              <Input
                value={policyName}
                onChange={(e) => setPolicyName(e.target.value)}
                placeholder={kind === "NETWORK" ? "MY_NETWORK_POLICY" : "DB.SCHEMA.MY_POLICY"}
                style={{ fontFamily: "monospace" }}
              />
            </Form.Item>
            {supportsForce && (
              <Form.Item>
                <Checkbox checked={force} onChange={(e) => setForce(e.target.checked)}>
                  FORCE (replace any existing policy of the same type)
                </Checkbox>
              </Form.Item>
            )}
          </>
        )}

        <SqlPreview
          sql={previewSql}
          placeholder="-- Select a policy to preview the ALTER ACCOUNT statement"
        />
      </Form>
    </CreateModalShell>
  );
}
