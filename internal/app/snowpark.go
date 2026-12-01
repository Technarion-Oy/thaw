// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"sync"

	"thaw/internal/config"
	"thaw/internal/snowpark"
)

// SnowparkService exposes Snowpark/Jupyter environment management, local
// notebook kernel execution & debugging, local Streamlit preview, and native
// Snowflake Notebook execution/deployment as a Wails-bound service.
type SnowparkService struct {
	app           *App
	backend       *snowpark.Service
	stoppedTabsMu sync.Mutex
	stoppedTabGen map[string]uint64
}

// NewSnowparkService creates a SnowparkService backed by app. Its inner
// snowpark.Service backend is initialized in App.startup once the Wails
// context is available.
func NewSnowparkService(app *App) *SnowparkService {
	return &SnowparkService{
		app:           app,
		stoppedTabGen: make(map[string]uint64),
	}
}

func (s *SnowparkService) notebookStopGen(tabId string) uint64 {
	s.stoppedTabsMu.Lock()
	defer s.stoppedTabsMu.Unlock()
	return s.stoppedTabGen[tabId]
}

func (s *SnowparkService) markNotebookStopped(tabId string) {
	s.stoppedTabsMu.Lock()
	if s.stoppedTabGen == nil {
		s.stoppedTabGen = make(map[string]uint64)
	}
	s.stoppedTabGen[tabId]++
	s.stoppedTabsMu.Unlock()
}

func (s *SnowparkService) trackSnowparkWork(label string, fn func() error) error {
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindSnowpark,
		Label: label,
	})
	err := fn()
	work.Finish(WorkOutcome{Err: err})
	return err
}

func (s *SnowparkService) IsAppleSilicon() bool { return snowpark.IsAppleSilicon() }

func (s *SnowparkService) GetSnowparkConfig() snowpark.SnowparkConfigResult {
	return s.backend.GetSnowparkConfig()
}

func (s *SnowparkService) SaveSnowparkConfig(backend string) error {
	return s.backend.SaveSnowparkConfig(backend)
}

func (s *SnowparkService) SaveSnowparkVenvPath(path string) error {
	return s.backend.SaveSnowparkVenvPath(path)
}

func (s *SnowparkService) VenvFolderExists() bool { return s.backend.VenvFolderExists() }

func (s *SnowparkService) SaveSnowparkPythonPath(pythonPath string) error {
	return s.backend.SaveSnowparkPythonPath(pythonPath)
}

func (s *SnowparkService) SaveSnowparkCondaPython(version string) error {
	return s.backend.SaveSnowparkCondaPython(version)
}

func (s *SnowparkService) GetPipRegistryConfig() (config.PipRegistryConfig, error) {
	return s.backend.GetPipRegistryConfig()
}

func (s *SnowparkService) SavePipRegistryConfig(cfg config.PipRegistryConfig) error {
	return s.backend.SavePipRegistryConfig(cfg)
}

func (s *SnowparkService) ResetPipRegistryConfig() error { return s.backend.ResetPipRegistryConfig() }

func (s *SnowparkService) PickCACertFile() (string, error) { return s.backend.PickCACertFile() }

func (s *SnowparkService) ListSystemPythons() []snowpark.PythonInfo {
	return s.backend.ListSystemPythons()
}

func (s *SnowparkService) CheckSnowparkEnv() snowpark.SnowparkCheckResult {
	return s.backend.CheckSnowparkEnv()
}

func (s *SnowparkService) ListEnvPackages() ([]snowpark.PackageInfo, error) {
	return s.backend.ListEnvPackages()
}

func (s *SnowparkService) InstallEnvPackage(pkg string) error {
	return s.trackSnowparkWork("Package install", func() error {
		return s.backend.InstallEnvPackage(pkg)
	})
}

func (s *SnowparkService) UninstallEnvPackage(pkg string) error {
	return s.backend.UninstallEnvPackage(pkg)
}

func (s *SnowparkService) PickRequirementsFile() (string, error) {
	return s.backend.PickRequirementsFile()
}

func (s *SnowparkService) PickPyprojectFile() (string, error) {
	return s.backend.PickPyprojectFile()
}

func (s *SnowparkService) InstallRequirementsFile(path string) error {
	return s.trackSnowparkWork("Requirements install", func() error {
		return s.backend.InstallRequirementsFile(path)
	})
}

func (s *SnowparkService) InstallPyprojectFile(path string) error {
	return s.trackSnowparkWork("Project dependencies install", func() error {
		return s.backend.InstallPyprojectFile(path)
	})
}

func (s *SnowparkService) PickFreezeOutputFile() (string, error) {
	return s.backend.PickFreezeOutputFile()
}

func (s *SnowparkService) FreezeRequirements(path string) error {
	return s.backend.FreezeRequirements(path)
}

func (s *SnowparkService) InstallCondaEnv() error {
	return s.trackSnowparkWork("Conda environment setup", s.backend.InstallCondaEnv)
}

func (s *SnowparkService) InstallSnowparkPackage() error {
	return s.trackSnowparkWork("Snowpark package install", s.backend.InstallSnowparkPackage)
}

func (s *SnowparkService) InstallJupyterNotebook() error {
	return s.trackSnowparkWork("Jupyter install", s.backend.InstallJupyterNotebook)
}

func (s *SnowparkService) InstallVenvEnv() error {
	return s.trackSnowparkWork("Python venv setup", s.backend.InstallVenvEnv)
}

func (s *SnowparkService) InstallSnowparkVenv(withPandas bool) error {
	return s.trackSnowparkWork("Snowpark package install", func() error {
		return s.backend.InstallSnowparkVenv(withPandas)
	})
}

func (s *SnowparkService) DeleteVenvFolder() error { return s.backend.DeleteVenvFolder() }

func (s *SnowparkService) InstallJupyterVenv() error {
	return s.trackSnowparkWork("Jupyter install", s.backend.InstallJupyterVenv)
}

func (s *SnowparkService) NewNotebook() (string, error) { return s.backend.NewNotebook() }

func (s *SnowparkService) PickNotebookFile() (string, error) { return s.backend.PickNotebookFile() }

func (s *SnowparkService) ReadNotebook(path string) (string, error) {
	return s.backend.ReadNotebook(path)
}

func (s *SnowparkService) SaveNotebook(path string, content string) error {
	return s.backend.SaveNotebook(path, content)
}

func (s *SnowparkService) SaveNotebookBreakpoints(notebookPath string, bps map[string][]int) error {
	return s.backend.SaveNotebookBreakpoints(notebookPath, bps)
}

func (s *SnowparkService) LoadNotebookBreakpoints(notebookPath string) (map[string][]int, error) {
	return s.backend.LoadNotebookBreakpoints(notebookPath)
}

func (s *SnowparkService) StopDapProxy() { s.backend.StopDapProxy() }

func (s *SnowparkService) StopNotebookSession(tabId string) error {
	s.markNotebookStopped(tabId)
	return s.backend.StopNotebookSession(tabId)
}

func (s *SnowparkService) RunNotebookSql(sql string) (snowpark.NotebookSqlResult, error) {
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindNotebook,
		Label: "Notebook SQL cell",
	})
	res, err := s.backend.RunNotebookSql(s.app.currentClient(), sql)
	work.Finish(WorkOutcome{
		Err: err,
	})
	return res, err
}

func (s *SnowparkService) StartNotebookSession(tabId string) error {
	stopGen := s.notebookStopGen(tabId)
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindNotebook,
		TabID: tabId,
		Label: "Notebook kernel startup",
	})
	err := s.backend.StartNotebookSession(s.app.currentClient(), s.app.currentConnectParams(), tabId)
	work.Finish(WorkOutcome{
		Err:      err,
		Canceled: s.notebookStopGen(tabId) != stopGen,
	})
	return err
}

func (s *SnowparkService) GetKernelPythonVersion(tabId string) string {
	return s.backend.GetKernelPythonVersion(tabId)
}

func (s *SnowparkService) RunNotebookCell(tabId string, cellId string, code string) (snowpark.NotebookCellOutput, error) {
	stopGen := s.notebookStopGen(tabId)
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindNotebook,
		TabID: tabId,
		Label: "Notebook cell",
	})
	out, err := s.backend.RunNotebookCell(tabId, cellId, code)
	work.Finish(WorkOutcome{
		Err:      err,
		Failed:   out.Error != "",
		Canceled: s.notebookStopGen(tabId) != stopGen,
	})
	return out, err
}

func (s *SnowparkService) StartDapProxy() error {
	return s.backend.StartDapProxy()
}

func (s *SnowparkService) DebugNotebookCell(tabId string, cellId string, code string) (snowpark.NotebookCellOutput, error) {
	stopGen := s.notebookStopGen(tabId)
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindNotebook,
		TabID: tabId,
		Label: "Notebook debug run",
	})
	out, err := s.backend.DebugNotebookCell(tabId, cellId, code)
	work.Finish(WorkOutcome{
		Err:      err,
		Failed:   out.Error != "",
		Canceled: s.notebookStopGen(tabId) != stopGen,
	})
	return out, err
}

func (s *SnowparkService) RunNotebookCellSql(tabId, sql string) (snowpark.NotebookSqlResult, error) {
	stopGen := s.notebookStopGen(tabId)
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:  WorkKindNotebook,
		TabID: tabId,
		Label: "Notebook SQL cell",
	})
	res, err := s.backend.RunNotebookCellSql(s.app.currentClient(), tabId, sql)
	work.Finish(WorkOutcome{
		Err:      err,
		Canceled: s.notebookStopGen(tabId) != stopGen,
	})
	return res, err
}

func (s *SnowparkService) NotebookUseContext(tabId, role, warehouse, database, schema string) error {
	return s.backend.NotebookUseContext(tabId, role, warehouse, database, schema)
}

func (s *SnowparkService) GetNotebookCompletions(tabId, code string, line, col int) ([]snowpark.NotebookCompletion, error) {
	return s.backend.GetNotebookCompletions(tabId, code, line, col)
}

func (s *SnowparkService) GetNotebookHover(tabId, code string, line, col int) (string, error) {
	return s.backend.GetNotebookHover(tabId, code, line, col)
}

func (s *SnowparkService) CheckPythonSyntax(tabId, code, mode string) ([]snowpark.NotebookSyntaxError, error) {
	return s.backend.CheckPythonSyntax(tabId, code, mode)
}

// StartStreamlitPreview runs `streamlit run <mainFile>` locally from appDir using
// the Snowpark environment's Python, for a pre-deploy preview. Streams output as
// "snowpark:streamlit-*" events and returns the local URL.
func (s *SnowparkService) StartStreamlitPreview(appDir, mainFile string) (snowpark.StreamlitPreviewResult, error) {
	return s.backend.StartStreamlitPreview(appDir, mainFile)
}

// StopStreamlitPreview terminates the running local Streamlit preview, if any.
func (s *SnowparkService) StopStreamlitPreview() {
	if s.backend != nil {
		s.backend.StopStreamlitPreview()
	}
}
