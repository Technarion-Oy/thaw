// SPDX-License-Identifier: GPL-3.0-or-later

import { useEffect, useRef, useState } from "react";
import { App as AntApp, Modal, Button, Steps, Typography, Alert, Space, Tag, Radio, Divider, Select, Input, List, Spin } from "antd";
import {
  CheckCircleOutlined,
  CloseCircleOutlined,
  ExportOutlined,
  FileTextOutlined,
  FolderOpenOutlined,
  LoadingOutlined,
  SettingOutlined,
  WarningOutlined,
} from "@ant-design/icons";
import PipRegistryModal from "./PipRegistryModal";
import {
  IsAppleSilicon,
  GetSnowparkConfig,
  SaveSnowparkConfig,
  SaveSnowparkPythonPath,
  SaveSnowparkCondaPython,
  ListSystemPythons,
  CheckSnowparkEnv,
  InstallCondaEnv,
  InstallSnowparkPackage,
  InstallJupyterNotebook,
  InstallVenvEnv,
  InstallSnowparkVenv,
  InstallJupyterVenv,
  DeleteVenvFolder,
  SaveSnowparkVenvPath,
  VenvFolderExists,
  ListEnvPackages,
  InstallEnvPackage,
  UninstallEnvPackage,
  PickRequirementsFile,
  PickPyprojectFile,
  InstallRequirementsFile,
  InstallPyprojectFile,
  PickFreezeOutputFile,
  FreezeRequirements,
} from "../../../bindings/thaw/internal/app/snowparkservice";
import { PickDirectory } from "../../../bindings/thaw/internal/app/filesystemservice";
import type * as snowpark from "../../../bindings/thaw/internal/snowpark/models";
import { EventsOn } from "../../utils/wailsRuntime";
import { useGitStore } from "../../store/gitStore";

const { Text } = Typography;

interface Props {
  onClose: () => void;
}

type Backend = "conda" | "venv";
type StepStatus = "idle" | "running" | "done" | "error";

interface StepState {
  status: StepStatus;
  log: string[];
  error: string | null;
}

interface StepDef {
  title: string;
  description: string;
  command: string;
}

function makeStepState(): StepState {
  return { status: "idle", log: [], error: null };
}

// Wails v3 rejects a failing IPC call with a RuntimeError carrying the Go error
// message (wailsRuntime.ts overrides toString() to return the clean message).
// Backend pip errors are two blocks — "install from requirements.txt failed: …"
// then a blank line and the explanation — so the text must survive intact.
function errText(e: unknown): string {
  if (typeof e === "string") return e.trim();
  if (e instanceof Error) return e.message.trim();
  return String(e).trim();
}

// splitErr peels off the first line as the alert headline, leaving the rest
// (the actionable explanation, when the backend recognized the failure) as the
// description.
function splitErr(msg: string): { head: string; body: string } {
  const nl = msg.indexOf("\n");
  if (nl === -1) return { head: msg, body: "" };
  return { head: msg.slice(0, nl).trim(), body: msg.slice(nl + 1).trim() };
}

function stepsFromEnvCheck(env: snowpark.SnowparkCheckResult): { steps: StepState[]; firstIncomplete: number } {
  const newSteps: StepState[] = [
    { status: "done", log: [], error: null },
    { status: env.hasSnowpark ? "done" : "idle", log: [], error: null },
    { status: env.hasNotebook ? "done" : "idle", log: [], error: null },
  ];
  const first = newSteps.findIndex((s) => s.status !== "done");
  return { steps: newSteps, firstIncomplete: first === -1 ? 3 : first };
}

function CheckItem({ ok, label }: { ok: boolean; label: string }) {
  return (
    <div>
      {ok
        ? <CheckCircleOutlined style={{ color: "#52c41a" }} />
        : <CloseCircleOutlined style={{ color: "#ff4d4f" }} />}
      {" "}{label}
    </div>
  );
}

function condaSteps(isM1: boolean, pyVersion: string): StepDef[] {
  const create =
    `conda create -n thaw_snowpark -y \\\n  --override-channels -c https://repo.anaconda.com/pkgs/snowflake \\\n  python=${pyVersion} numpy pandas pyarrow`;
  return [
    {
      title: "Create Conda Environment",
      description: `thaw_snowpark  ·  Python ${pyVersion}`,
      command: isM1 ? `CONDA_SUBDIR=osx-64 ${create}` : create,
    },
    {
      title: "Install Snowpark",
      description: "snowflake-snowpark-python  ·  pandas  ·  pyarrow",
      command: "conda install -n thaw_snowpark -y snowflake-snowpark-python pandas pyarrow",
    },
    {
      title: "Install Jupyter & SQL",
      description: "notebook  ·  ipython-sql  ·  sqlalchemy  ·  pyflakes  (via pip)",
      command: "conda run -n thaw_snowpark pip install notebook ipython-sql sqlalchemy pyflakes",
    },
  ];
}

function venvSteps(venvPath: string, withPandas: boolean, pythonBin: string): StepDef[] {
  return [
    {
      title: "Create Virtual Environment",
      description: venvPath,
      command: `"${pythonBin || "python3"}" -m venv "${venvPath}"`,
    },
    {
      title: "Install Snowpark",
      description: withPandas
        ? "snowflake-snowpark-python[pandas]"
        : "snowflake-snowpark-python",
      command: withPandas
        ? `"${venvPath}/bin/pip" install "snowflake-snowpark-python[pandas]"`
        : `"${venvPath}/bin/pip" install snowflake-snowpark-python`,
    },
    {
      title: "Install Jupyter & SQL",
      description: "notebook  ·  ipython-sql  ·  sqlalchemy  ·  pyflakes  (via pip)",
      command: `"${venvPath}/bin/pip" install notebook ipython-sql sqlalchemy pyflakes`,
    },
  ];
}

export default function SnowparkSetupModal({ onClose }: Props) {
  // Hook-based modal instance — the static `Modal.confirm` renders in its own
  // React root outside <ConfigProvider>, so it would ignore the app's dark
  // theme and come up white. See frontend/src/components/README.md.
  const { modal } = AntApp.useApp();
  const [backend, setBackend]         = useState<Backend>("conda");
  const [withPandas, setWithPandas]   = useState(true);
  const [registryOpen, setRegistryOpen] = useState(false);
  const [isAppleSilicon, setIsAppleSilicon] = useState(false);
  const [venvPath, setVenvPath]     = useState("");
  const [pythonPath, setPythonPath] = useState("");
  // Python version for a new conda env. Selectable because a requirements file
  // pinning pre-3.12 releases can't be installed on 3.12+ — those pins ship no
  // wheel for it and fail to build from source (issue #885).
  const [condaPython, setCondaPython] = useState("3.12");
  const [condaPythonOptions, setCondaPythonOptions] = useState<string[]>([]);
  const [availablePythons, setAvailablePythons] = useState<snowpark.PythonInfo[]>([]);
  const [current, setCurrent]       = useState(0);
  const [steps, setSteps]           = useState<StepState[]>([makeStepState(), makeStepState(), makeStepState()]);
  const [, setConfigLoaded] = useState(false);
  const [venvFolderExists, setVenvFolderExists] = useState(false);
  const [useExisting, setUseExisting] = useState(false);
  const [validating, setValidating] = useState(false);
  const [validationResult, setValidationResult] = useState<snowpark.SnowparkCheckResult | null>(null);
  const logEndRef = useRef<HTMLDivElement | null>(null);

  // Package management (step 3)
  const [packages, setPackages]           = useState<snowpark.PackageInfo[]>([]);
  const [packagesLoading, setPackagesLoading] = useState(false);
  const [packagesError, setPackagesError] = useState<string | null>(null);
  const [packageInput, setPackageInput]   = useState("");
  const [packageLog, setPackageLog]       = useState<string[]>([]);
  const [packageOpRunning, setPackageOpRunning] = useState(false);
  const [uninstallingPkg, setUninstallingPkg] = useState<string | null>(null);
  // Which dependency-file operation is in flight (drives per-button spinners); null = idle.
  const [depFileOp, setDepFileOp] = useState<"requirements" | "pyproject" | "freeze" | null>(null);
  // Last package-operation failure (install, uninstall, dependency file). Shown
  // in its own alert because the backend's explanation (e.g. "pandas==2.0.3
  // ships no prebuilt wheel for Python 3.14…") is the actionable part and would
  // otherwise be lost at the tail of a several-hundred-line pip build trace.
  const [packageOpError, setPackageOpError] = useState<string | null>(null);
  const depFileRunning = depFileOp !== null;
  // Synchronous guard against a rapid double-click opening two pickers before the
  // disabled prop has re-rendered (state updates are async).
  const depFileGuard = useRef(false);
  const pkgLogEndRef = useRef<HTMLDivElement | null>(null);

  const exportDir    = useGitStore((s) => s.exportDir);
  const gitConfigLoaded = useGitStore((s) => s.configLoaded);
  const loadConfig   = useGitStore((s) => s.loadConfig);

  // Load saved config + detect machine on mount.
  useEffect(() => {
    IsAppleSilicon().then(setIsAppleSilicon);
    if (!gitConfigLoaded) loadConfig();
    GetSnowparkConfig().then((cfg) => {
      setBackend((cfg.backend as Backend) || "conda");
      setVenvPath(cfg.venvPath);
      setPythonPath(cfg.pythonPath || "");
      if (cfg.condaPythonVersion) setCondaPython(cfg.condaPythonVersion);
      setCondaPythonOptions(cfg.condaPythonVersions || []);
      setConfigLoaded(true);
    });
    ListSystemPythons().then((pythons) => setAvailablePythons(pythons ?? []));
    // If the environment is already fully set up, pre-mark all steps done
    // and go straight to the package manager. If partially configured (has
    // venv but missing packages), auto-enter "use existing" mode.
    CheckSnowparkEnv().then((env) => {
      if (env.isReady) {
        setSteps([
          { status: "done", log: [], error: null },
          { status: "done", log: [], error: null },
          { status: "done", log: [], error: null },
        ]);
        setCurrent(3);
      } else if (env.hasVenv) {
        setUseExisting(true);
        setValidationResult(env);
        setVenvFolderExists(true);
        const result = stepsFromEnvCheck(env);
        setSteps(result.steps);
        setCurrent(result.firstIncomplete);
      }
    });
  }, []);

  // Check whether the venv folder exists on disk.
  useEffect(() => {
    if (backend !== "venv") return;
    VenvFolderExists().then(setVenvFolderExists).catch(() => setVenvFolderExists(false));
  }, [backend, venvPath]);

  // Reset steps when backend changes.
  const handleBackendChange = (b: Backend) => {
    setBackend(b);
    setCurrent(0);
    setSteps([makeStepState(), makeStepState(), makeStepState()]);
    setUseExisting(false);
    setValidationResult(null);
  };

  const handleBrowseVenv = async () => {
    let dir: string;
    try {
      dir = await PickDirectory();
    } catch {
      return;
    }
    if (!dir || dir === venvPath) return;
    setVenvPath(dir);
    await SaveSnowparkVenvPath(dir).catch(() => {});
    setValidationResult(null);
    if (useExisting) {
      setUseExisting(false);
      setCurrent(0);
      setSteps([makeStepState(), makeStepState(), makeStepState()]);
    }
  };

  const handleUseExisting = async () => {
    setValidating(true);
    setValidationResult(null);
    patch(0, { status: "idle", error: null });
    const trimmed = venvPath.trim();
    try {
      await SaveSnowparkVenvPath(trimmed);
      await SaveSnowparkConfig(backend);
      setVenvPath(trimmed);
      const env = await CheckSnowparkEnv();
      setValidationResult(env);
      if (!env.hasVenv) {
        // Path is invalid — show error but don't switch to "use existing" mode.
        return;
      }
      setUseExisting(true);
      setVenvFolderExists(true);
      const result = stepsFromEnvCheck(env);
      setSteps(result.steps);
      setCurrent(result.firstIncomplete);
    } catch (e) {
      setValidationResult(null);
      setSteps((prev) => {
        const next = [...prev];
        next[0] = { ...next[0], status: "error", error: String(e) };
        return next;
      });
    } finally {
      setValidating(false);
    }
  };

  // Stream install output from Go backend.
  useEffect(() => {
    const off = EventsOn("snowpark:install-output", (line) => {
      setSteps((prev) => {
        const next = [...prev];
        next[current] = { ...next[current], log: [...next[current].log, line] };
        return next;
      });
    });
    return () => off();
  }, [current]);

  // Auto-scroll install log.
  useEffect(() => {
    logEndRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [steps[Math.min(current, 2)].log]);

  // Stream package operation output.
  useEffect(() => {
    const off = EventsOn("snowpark:package-output", (line) => {
      setPackageLog((prev) => [...prev, line]);
    });
    return () => off();
  }, []);

  // Auto-scroll package log.
  useEffect(() => {
    pkgLogEndRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [packageLog]);

  // Load installed packages when entering step 3.
  useEffect(() => {
    if (current !== 3) return;
    setPackagesLoading(true);
    setPackagesError(null);
    ListEnvPackages()
      .then((pkgs) => { setPackages(pkgs ?? []); setPackagesError(null); })
      .catch((e) => { setPackages([]); setPackagesError(String(e)); })
      .finally(() => setPackagesLoading(false));
  }, [current]);

  const patch = (idx: number, p: Partial<StepState>) =>
    setSteps((prev) => prev.map((s, i) => (i === idx ? { ...s, ...p } : s)));

  const runStep = async (idx: number) => {
    if (useExisting && idx === 0) return; // existing venv — use handleUseExisting instead
    patch(idx, { status: "running", log: [], error: null });
    // Persist the backend choice on the first step so subsequent checks use it.
    if (idx === 0) await SaveSnowparkConfig(backend).catch(() => {});
    try {
      if (backend === "conda") {
        await [InstallCondaEnv, InstallSnowparkPackage, InstallJupyterNotebook][idx]();
      } else {
        const venvRunners = [
          () => InstallVenvEnv(),
          () => InstallSnowparkVenv(withPandas),
          () => InstallJupyterVenv(),
        ];
        await venvRunners[idx]();
      }
      patch(idx, { status: "done" });
      if (backend === "venv" && idx === 0) VenvFolderExists().then(setVenvFolderExists).catch(() => {});
      if (idx < 2) setCurrent(idx + 1);
    } catch (e) {
      patch(idx, { status: "error", error: String(e) });
    }
  };

  const handleDeleteVenv = () => {
    const venvPathDisplay = venvPath || `${exportDir || "~"}/snowpark_venv`;
    modal.confirm({
      title: "Delete venv folder?",
      content: `This will permanently delete the virtual environment at:\n${venvPathDisplay}`,
      okText: "Delete",
      okButtonProps: { danger: true },
      onOk: async () => {
        await DeleteVenvFolder();
        setVenvFolderExists(false);
        setCurrent(0);
        setSteps([makeStepState(), makeStepState(), makeStepState()]);
      },
    });
  };

  const antdStatus = (s: StepStatus): "process" | "finish" | "error" | "wait" =>
    s === "running" ? "process" : s === "done" ? "finish" : s === "error" ? "error" : "wait";

  const stepIcons = steps.map((s) =>
    s.status === "running" ? <LoadingOutlined />
    : s.status === "done"  ? <CheckCircleOutlined />
    : s.status === "error" ? <CloseCircleOutlined />
    : undefined,
  );

  // refreshPackages reloads the package list without letting a transient list
  // failure masquerade as an operation failure. The failure is surfaced both in
  // the Alert (packagesError) and appended to the output log the user is
  // watching, so a stale package table can't be mistaken for fresh data.
  const refreshPackages = async () => {
    try {
      setPackages((await ListEnvPackages()) ?? []);
      setPackagesError(null);
    } catch (e) {
      setPackagesError(String(e));
      setPackageLog((prev) => [...prev, `⚠ Package list refresh failed: ${String(e)}`]);
    }
  };

  const handleInstallPackage = async () => {
    const pkg = packageInput.trim();
    if (!pkg) return;
    setPackageOpRunning(true);
    setPackageLog([]);
    setPackageOpError(null);
    try {
      await InstallEnvPackage(pkg);
      setPackageInput("");
      await refreshPackages();
    } catch (e) {
      setPackageLog((prev) => [...prev, String(e)]);
      setPackageOpError(errText(e));
    } finally {
      setPackageOpRunning(false);
    }
  };

  const handleUninstallPackage = (name: string) => {
    modal.confirm({
      title: `Uninstall ${name}?`,
      content: `This will remove ${name} from the Snowpark environment.`,
      okText: "Uninstall",
      okButtonProps: { danger: true },
      onOk: async () => {
        setUninstallingPkg(name);
        setPackageLog([]);
        setPackageOpError(null);
        try {
          await UninstallEnvPackage(name);
          await refreshPackages();
        } catch (e) {
          setPackageLog((prev) => [...prev, String(e)]);
          setPackageOpError(errText(e));
        } finally {
          setUninstallingPkg(null);
        }
      },
    });
  };

  // runDepFileOp handles the shared shape of every dependency-file flow: pick a
  // file (detecting cancel before touching the log), then run the backend op.
  // The backend emits the authoritative command (`$ pip install …` / `$ pip
  // freeze`) and its output — including the final summary line — via
  // "snowpark:package-output", so the frontend only manages the log around the
  // picker and never appends its own success line (avoiding an ordering race).
  const runDepFileOp = async (
    op: "requirements" | "pyproject" | "freeze",
    pick: () => Promise<string>,
    run: (path: string) => Promise<void>,
    refresh = true,
  ) => {
    if (depFileGuard.current) return; // synchronous re-entry guard (double-click)
    depFileGuard.current = true;
    const prevLog = packageLog;
    setDepFileOp(op);
    setPackageOpError(null);
    try {
      let path: string;
      try {
        path = await pick();
      } catch (e) {
        // The picker itself failed — keep the prior log and surface the error.
        setPackageLog([...prevLog, String(e)]);
        setPackageOpError(errText(e));
        return;
      }
      if (!path) return; // canceled — leave the prior log untouched
      setPackageLog([]);
      try {
        await run(path);
        if (refresh) await refreshPackages();
      } catch (e) {
        setPackageLog((prev) => [...prev, String(e)]);
        setPackageOpError(errText(e));
      }
    } finally {
      setDepFileOp(null);
      depFileGuard.current = false;
    }
  };

  const handleInstallRequirements = () =>
    runDepFileOp("requirements", PickRequirementsFile, InstallRequirementsFile);

  const handleInstallPyproject = () =>
    runDepFileOp("pyproject", PickPyprojectFile, InstallPyprojectFile);

  // Freeze doesn't change the installed set, so skip the package-list refresh.
  const handleFreezeRequirements = () =>
    runDepFileOp("freeze", PickFreezeOutputFile, FreezeRequirements, false);

  const rawDefs = backend === "conda" ? condaSteps(isAppleSilicon, condaPython) : venvSteps(venvPath, withPandas, pythonPath);
  const defs = useExisting
    ? rawDefs.map((d, i) =>
        i === 0
          ? { ...d, title: "Detect Virtual Environment", command: `# Existing venv detected at "${venvPath}"` }
          : d,
      )
    : rawDefs;
  const setupDone = steps.every((s) => s.status === "done");
  // cur is only valid for setup steps 0-2; use a safe fallback for step 3.
  const cur    = steps[Math.min(current, 2)];
  const anyRunning = steps.some((s) => s.status === "running");

  return (
    <Modal
      title="Snowpark Environment Setup"
      open
      onCancel={onClose}
      width={620}
      footer={[
        current === 3
          ? <Button key="back" onClick={() => setCurrent(2)} style={{ float: "left" }}>Back</Button>
          : null,
        current < 3
          ? <Button key="manage" onClick={() => setCurrent(3)}>Manage Packages</Button>
          : null,
        setupDone
          ? <Button key="done" type="primary" onClick={onClose}>Done</Button>
          : <Button key="close" onClick={onClose}>Cancel</Button>,
      ]}
    >
      <Space direction="vertical" style={{ width: "100%" }} size={14}>

        {/* ── Backend choice ─────────────────────────────────────────────── */}
        <div>
          <Text type="secondary" style={{ fontSize: 12, display: "block", marginBottom: 6 }}>
            Environment type
          </Text>
          <Radio.Group
            value={backend}
            onChange={(e) => handleBackendChange(e.target.value as Backend)}
            disabled={anyRunning || validating}
          >
            <Radio value="conda">conda</Radio>
            <Radio value="venv">venv  <Text type="secondary" style={{ fontSize: 11 }}>(uses system Python)</Text></Radio>
          </Radio.Group>
        </div>

        {/* ── Python version (conda only) ─────────────────────────────────── */}
        {backend === "conda" && (
          <div>
            <Text type="secondary" style={{ fontSize: 12, display: "block", marginBottom: 6 }}>
              Python version
            </Text>
            <Select
              style={{ width: "100%" }}
              size="small"
              value={condaPython}
              disabled={anyRunning || steps[0].status === "done"}
              onChange={(v: string) => {
                setCondaPython(v);
                SaveSnowparkCondaPython(v).catch(() => {});
              }}
              options={(condaPythonOptions.length ? condaPythonOptions : [condaPython]).map((v) => ({
                value: v,
                label: `Python ${v}`,
              }))}
            />
            <Text type="secondary" style={{ fontSize: 11, display: "block", marginTop: 4 }}>
              Pick an older version if your requirements.txt pins releases that predate it — old pins
              ship no wheel for a newer Python and fail to build from source.
            </Text>
          </div>
        )}

        {/* ── Pandas option (venv only) ───────────────────────────────────── */}
        {backend === "venv" && (
          <div>
            <Text type="secondary" style={{ fontSize: 12, display: "block", marginBottom: 6 }}>
              Snowpark extras
            </Text>
            <Radio.Group
              value={withPandas}
              onChange={(e) => setWithPandas(e.target.value as boolean)}
              disabled={anyRunning || validating || steps[1].status === "done"}
            >
              <Radio value={true}>
                Include pandas{" "}
                <Text type="secondary" style={{ fontSize: 11 }}>
                  (pip install "snowflake-snowpark-python[pandas]")
                </Text>
              </Radio>
              <Radio value={false}>
                Without pandas{" "}
                <Text type="secondary" style={{ fontSize: 11 }}>
                  (pip install snowflake-snowpark-python)
                </Text>
              </Radio>
            </Radio.Group>
          </div>
        )}

        {/* ── Venv location (venv only) ──────────────────────────────────── */}
        {backend === "venv" && (
          <div>
            <Text type="secondary" style={{ fontSize: 12, display: "block", marginBottom: 6 }}>
              Virtual environment location
            </Text>
            <div style={{ display: "flex", gap: 8 }}>
              <Input
                size="small"
                value={venvPath}
                disabled={anyRunning || validating || steps[0].status === "done"}
                style={{ fontFamily: "monospace", fontSize: 12, flex: 1 }}
                onChange={(e) => {
                  setVenvPath(e.target.value);
                  setValidationResult(null);
                  if (useExisting) {
                    setUseExisting(false);
                    setCurrent(0);
                    setSteps([makeStepState(), makeStepState(), makeStepState()]);
                  }
                }}
                onBlur={() => {
                  const trimmed = venvPath.trim();
                  if (trimmed !== venvPath) setVenvPath(trimmed);
                  SaveSnowparkVenvPath(trimmed).catch(() => {});
                }}
                onPressEnter={(e) => {
                  (e.target as HTMLInputElement).blur();
                }}
              />
              <Button
                size="small"
                icon={<FolderOpenOutlined />}
                disabled={anyRunning || validating || steps[0].status === "done"}
                onClick={handleBrowseVenv}
              >
                Browse
              </Button>
            </div>
          </div>
        )}

        {/* ── Use Existing venv (venv only) ─────────────────────────────── */}
        {backend === "venv" && (
          <div>
            {!useExisting && (
              <Button
                size="small"
                loading={validating}
                disabled={anyRunning || !venvPath.trim()}
                onClick={handleUseExisting}
              >
                Use Existing
              </Button>
            )}
            {validationResult && !validationResult.hasVenv && current === 0 && (
              <Alert
                type="error"
                showIcon
                style={{ fontSize: 12, marginTop: 8 }}
                message="No virtual environment found at this path."
              />
            )}
            {validationResult && validationResult.hasVenv && current === 0 && (
              <Alert
                type={validationResult.isReady ? "success" : "info"}
                showIcon
                style={{ fontSize: 12, marginTop: 8 }}
                message={
                  <div style={{ fontSize: 12 }}>
                    <div style={{ marginBottom: 4 }}>
                      {validationResult.version
                        ? `Python ${validationResult.version} detected`
                        : "Virtual environment detected"}
                    </div>
                    <CheckItem ok={validationResult.hasSnowpark} label="snowflake-snowpark-python" />
                    <CheckItem ok={validationResult.hasNotebook} label="notebook" />
                  </div>
                }
              />
            )}
          </div>
        )}

        {/* ── Python interpreter (venv only, create-new mode) ─────────────── */}
        {backend === "venv" && !useExisting && (
          <div>
            <Text type="secondary" style={{ fontSize: 12, display: "block", marginBottom: 6 }}>
              Python interpreter
            </Text>
            <Select
              style={{ width: "100%" }}
              size="small"
              value={pythonPath || undefined}
              placeholder="Auto-detect (python3 on PATH)"
              allowClear
              disabled={anyRunning || steps[0].status === "done"}
              onChange={(val: string | undefined) => {
                const v = val ?? "";
                setPythonPath(v);
                SaveSnowparkPythonPath(v).catch(() => {});
              }}
              options={availablePythons.map((p) => ({
                value: p.path,
                label: `Python ${p.version}  —  ${p.path}`,
              }))}
            />
          </div>
        )}

        {/* ── pip Registry ────────────────────────────────────────────── */}
        <div style={{ display: "flex", justifyContent: "flex-end" }}>
          <Button
            size="small"
            icon={<SettingOutlined />}
            onClick={() => setRegistryOpen(true)}
          >
            Configure pip Registry…
          </Button>
        </div>

        <Text type="secondary" style={{ fontSize: 11 }}>
          This wizard does not cover all{" "}
          {backend === "conda" ? "conda" : "venv"} operations. See the{" "}
          {backend === "conda" ? (
            <a href="https://docs.conda.io/projects/conda/en/stable/" target="_blank" rel="noreferrer">
              conda documentation
            </a>
          ) : (
            <a href="https://docs.python.org/3/library/venv.html" target="_blank" rel="noreferrer">
              Python venv documentation
            </a>
          )}{" "}
          for the full reference.
        </Text>

        <Divider style={{ margin: "2px 0" }} />

        {/* ── Apple Silicon warning (conda only) ─────────────────────────── */}
        {backend === "conda" && isAppleSilicon && (
          <Alert
            type="warning"
            icon={<WarningOutlined />}
            showIcon
            message="Apple Silicon detected"
            description={
              "The conda environment will be created with CONDA_SUBDIR=osx-64 " +
              "to work around a known pyOpenSSL incompatibility on Apple M-series chips."
            }
            style={{ fontSize: 12 }}
          />
        )}

        {/* ── Project directory ──────────────────────────────────────────── */}
        <div style={{
          display: "flex",
          alignItems: "center",
          gap: 8,
          padding: "6px 10px",
          background: "var(--bg-raised)",
          borderRadius: 6,
          border: "1px solid var(--border)",
        }}>
          <Text type="secondary" style={{ fontSize: 12, whiteSpace: "nowrap" }}>
            Project directory:
          </Text>
          <Text
            style={{ fontSize: 12, fontFamily: "monospace", flex: 1, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}
            title={exportDir || undefined}
          >
            {exportDir || (
              <Text type="secondary" style={{ fontSize: 12 }}>Not set — configure in the DDL Export panel</Text>
            )}
          </Text>
        </div>

        {/* ── Delete venv / Create new (venv only) ──────────────────────── */}
        {backend === "venv" && (
          <div style={{ display: "flex", justifyContent: "flex-end", gap: 8 }}>
            {useExisting && (
              <Button
                size="small"
                disabled={anyRunning}
                onClick={() => {
                  setUseExisting(false);
                  setValidationResult(null);
                  setCurrent(0);
                  setSteps([makeStepState(), makeStepState(), makeStepState()]);
                }}
              >
                Create New Instead
              </Button>
            )}
            {!useExisting && (
              <Button
                danger
                size="small"
                disabled={anyRunning || !venvFolderExists}
                onClick={handleDeleteVenv}
              >
                Delete venv folder…
              </Button>
            )}
          </div>
        )}

        {/* ── Steps ──────────────────────────────────────────────────────── */}
        <Steps
          current={current}
          size="small"
          items={[
            ...defs.map((s, i) => ({
              title: s.title,
              description: s.description,
              status: antdStatus(steps[i].status),
              icon: stepIcons[i],
            })),
            {
              title: "Manage Packages",
              description: "Install or remove libraries",
              status: current === 3 ? "process" as const : "wait" as const,
            },
          ]}
          onChange={(idx) => {
            if (idx < 3) setCurrent(idx);
            else setCurrent(3);
          }}
        />

        {/* ── Package manager (step 3) ────────────────────────────────────── */}
        {current === 3 && (
          <Space direction="vertical" style={{ width: "100%" }} size={10}>
            {/* Install input */}
            <div style={{ display: "flex", gap: 8 }}>
              <Input
                placeholder="Package name (e.g. scikit-learn)"
                size="small"
                value={packageInput}
                onChange={(e) => setPackageInput(e.target.value)}
                onPressEnter={handleInstallPackage}
                disabled={packageOpRunning || depFileRunning}
                style={{ flex: 1, fontFamily: "monospace", fontSize: 12 }}
              />
              <Button
                type="primary"
                size="small"
                loading={packageOpRunning && !uninstallingPkg}
                disabled={!packageInput.trim() || !!uninstallingPkg || depFileRunning}
                onClick={handleInstallPackage}
              >
                Install
              </Button>
            </div>

            {/* Dependency files */}
            <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
              <Button
                size="small"
                icon={<FileTextOutlined />}
                loading={depFileOp === "requirements"}
                disabled={packageOpRunning || !!uninstallingPkg || depFileRunning}
                onClick={handleInstallRequirements}
              >
                Install requirements.txt
              </Button>
              <Button
                size="small"
                icon={<FileTextOutlined />}
                loading={depFileOp === "pyproject"}
                disabled={packageOpRunning || !!uninstallingPkg || depFileRunning}
                onClick={handleInstallPyproject}
              >
                Install pyproject.toml
              </Button>
              <Button
                size="small"
                icon={<ExportOutlined />}
                loading={depFileOp === "freeze"}
                disabled={packageOpRunning || !!uninstallingPkg || depFileRunning || packages.length === 0}
                onClick={handleFreezeRequirements}
              >
                Freeze to requirements.txt
              </Button>
            </div>

            {/* Package-operation failure — surfaced here so the backend's
                explanation isn't buried under pip's build trace in the log. */}
            {packageOpError && (
              <Alert
                type="error"
                showIcon
                closable
                onClose={() => setPackageOpError(null)}
                message={splitErr(packageOpError).head}
                description={
                  splitErr(packageOpError).body
                    ? <span style={{ fontSize: 12, whiteSpace: "pre-wrap" }}>{splitErr(packageOpError).body}</span>
                    : undefined
                }
                style={{ fontSize: 12 }}
              />
            )}

            {/* Output log */}
            {(packageLog.length > 0 || packageOpRunning || depFileRunning) && (
              <div style={{
                border: "1px solid var(--border)",
                borderRadius: 6,
                overflow: "hidden",
              }}>
                <div style={{
                  height: 120,
                  overflowY: "auto",
                  padding: "6px 10px",
                  background: "var(--bg)",
                  fontFamily: "monospace",
                  fontSize: 11,
                }}>
                  {packageLog.map((line, i) => (
                    <div key={i} style={{ whiteSpace: "pre-wrap", lineHeight: "1.5", color: "var(--text)" }}>
                      {line}
                    </div>
                  ))}
                  <div ref={pkgLogEndRef} />
                </div>
              </div>
            )}

            {/* Package list */}
            {packagesError && (
              <Alert
                type="error"
                message={packagesError}
                showIcon
                closable
                onClose={() => setPackagesError(null)}
                style={{ fontSize: 12 }}
              />
            )}
            <div style={{
              border: "1px solid var(--border)",
              borderRadius: 6,
              maxHeight: 260,
              overflowY: "auto",
            }}>
              {packagesLoading
                ? <div style={{ padding: 16, textAlign: "center" }}><Spin size="small" /></div>
                : (
                  <List
                    size="small"
                    dataSource={packages}
                    renderItem={(pkg) => (
                      <List.Item
                        style={{ padding: "4px 10px" }}
                        actions={[
                          <Button
                            key="uninstall"
                            danger
                            size="small"
                            loading={uninstallingPkg === pkg.name}
                            disabled={packageOpRunning && uninstallingPkg !== pkg.name}
                            onClick={() => handleUninstallPackage(pkg.name)}
                          >
                            Uninstall
                          </Button>,
                        ]}
                      >
                        <span style={{ fontFamily: "monospace", fontSize: 12 }}>
                          {pkg.name}
                        </span>
                        <span style={{ fontFamily: "monospace", fontSize: 11, color: "var(--text-muted)", marginLeft: 8 }}>
                          {pkg.version}
                        </span>
                      </List.Item>
                    )}
                  />
                )
              }
            </div>
          </Space>
        )}

        {/* ── Command + log (setup steps 0-2) ────────────────────────────── */}
        {current < 3 && (
          <>
            <div style={{ border: "1px solid var(--border)", borderRadius: 6, overflow: "hidden" }}>
              <div style={{
                padding: "6px 10px",
                background: "var(--bg-raised)",
                borderBottom: "1px solid var(--border)",
                fontFamily: "monospace",
                fontSize: 11,
                color: "var(--text-muted)",
                whiteSpace: "pre",
              }}>
                {defs[current].command}
              </div>
              <div style={{
                height: 180,
                overflowY: "auto",
                padding: "6px 10px",
                background: "var(--bg)",
                fontFamily: "monospace",
                fontSize: 11,
              }}>
                {cur.log.length === 0 && cur.status === "idle" && (
                  <Text type="secondary" style={{ fontSize: 11 }}>
                    {useExisting && current === 0
                      ? "Press Validate to check the existing virtual environment."
                      : "Press Run to start this step."}
                  </Text>
                )}
                {cur.log.map((line, i) => (
                  <div key={i} style={{ whiteSpace: "pre-wrap", lineHeight: "1.5", color: "var(--text)" }}>
                    {line}
                  </div>
                ))}
                <div ref={logEndRef} />
              </div>
            </div>

            {/* ── Error ────────────────────────────────────────────────────── */}
            {cur.error && (
              <Alert type="error" message={cur.error} showIcon style={{ fontSize: 12 }} />
            )}

            {/* ── Step controls ────────────────────────────────────────────── */}
            <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
              {useExisting && current === 0 ? (
                <Button
                  type="primary"
                  loading={validating}
                  disabled={cur.status === "done" || !venvPath.trim()}
                  onClick={handleUseExisting}
                >
                  {cur.status === "done" ? "Done" : "Validate"}
                </Button>
              ) : (
                <Button
                  type="primary"
                  loading={cur.status === "running"}
                  disabled={cur.status === "done"}
                  onClick={() => runStep(current)}
                >
                  {cur.status === "idle"    ? "Run"
                   : cur.status === "running" ? "Running…"
                   : cur.status === "error"   ? "Retry"
                   : "Done"}
                </Button>
              )}
              {current > 0 && cur.status !== "running" && (
                <Button onClick={() => setCurrent((c) => c - 1)}>Back</Button>
              )}
              {cur.status === "done" && current < 2 && (
                <Button onClick={() => setCurrent((c) => c + 1)}>Next step</Button>
              )}
            </div>

            {setupDone && (
              <Tag color="success" style={{ fontSize: 12 }}>
                ✓ All steps completed — environment is ready
              </Tag>
            )}
          </>
        )}

      </Space>

      <PipRegistryModal open={registryOpen} onClose={() => setRegistryOpen(false)} />
    </Modal>
  );
}
