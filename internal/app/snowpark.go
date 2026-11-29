// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/config"
	"thaw/internal/snowpark"
)

// SnowparkService exposes Snowpark/Jupyter environment management, local
// notebook kernel execution & debugging, local Streamlit preview, and native
// Snowflake Notebook execution/deployment as a Wails-bound service.
type SnowparkService struct {
	app     *App
	backend *snowpark.Service
}

// NewSnowparkService creates a SnowparkService backed by app. Its inner
// snowpark.Service backend is initialized in App.startup once the Wails
// context is available.
func NewSnowparkService(app *App) *SnowparkService {
	return &SnowparkService{app: app}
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
	return s.backend.InstallEnvPackage(pkg)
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
	return s.backend.InstallRequirementsFile(path)
}

func (s *SnowparkService) InstallPyprojectFile(path string) error {
	return s.backend.InstallPyprojectFile(path)
}

func (s *SnowparkService) PickFreezeOutputFile() (string, error) {
	return s.backend.PickFreezeOutputFile()
}

func (s *SnowparkService) FreezeRequirements(path string) error {
	return s.backend.FreezeRequirements(path)
}

func (s *SnowparkService) InstallCondaEnv() error { return s.backend.InstallCondaEnv() }

func (s *SnowparkService) InstallSnowparkPackage() error { return s.backend.InstallSnowparkPackage() }

func (s *SnowparkService) InstallJupyterNotebook() error { return s.backend.InstallJupyterNotebook() }

func (s *SnowparkService) InstallVenvEnv() error { return s.backend.InstallVenvEnv() }

func (s *SnowparkService) InstallSnowparkVenv(withPandas bool) error {
	return s.backend.InstallSnowparkVenv(withPandas)
}

func (s *SnowparkService) DeleteVenvFolder() error { return s.backend.DeleteVenvFolder() }

func (s *SnowparkService) InstallJupyterVenv() error { return s.backend.InstallJupyterVenv() }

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
	return s.backend.StopNotebookSession(tabId)
}

func (s *SnowparkService) RunNotebookSql(sql string) (snowpark.NotebookSqlResult, error) {
	return s.backend.RunNotebookSql(s.app.currentClient(), sql)
}

func (s *SnowparkService) StartNotebookSession(tabId string) error {
	return s.backend.StartNotebookSession(s.app.currentClient(), s.app.currentConnectParams(), tabId)
}

func (s *SnowparkService) GetKernelPythonVersion(tabId string) string {
	return s.backend.GetKernelPythonVersion(tabId)
}

func (s *SnowparkService) RunNotebookCell(tabId string, cellId string, code string) (snowpark.NotebookCellOutput, error) {
	return s.backend.RunNotebookCell(tabId, cellId, code)
}

func (s *SnowparkService) StartDapProxy() error {
	return s.backend.StartDapProxy()
}

func (s *SnowparkService) DebugNotebookCell(tabId string, cellId string, code string) (snowpark.NotebookCellOutput, error) {
	return s.backend.DebugNotebookCell(tabId, cellId, code)
}

func (s *SnowparkService) RunNotebookCellSql(tabId, sql string) (snowpark.NotebookSqlResult, error) {
	return s.backend.RunNotebookCellSql(s.app.currentClient(), tabId, sql)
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
