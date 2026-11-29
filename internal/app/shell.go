// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"bufio"
	"encoding/base64"
	"os"
	"os/exec"
	"strings"

	"github.com/creack/pty"
)

type windowPTY struct {
	ptmx *os.File
	cmd  *exec.Cmd
}

func (p *windowPTY) close() {
	if p == nil {
		return
	}
	if p.ptmx != nil {
		_ = p.ptmx.Close()
	}
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
}

// GetAvailableShells reads /etc/shells and returns the list of valid shells.
// Lines starting with '#' are skipped, as are paths that do not exist on disk.
// Falls back to ["/bin/zsh", "/bin/bash", "/bin/sh"] when the file cannot be read.
func (a *App) GetAvailableShells() []string {
	f, err := os.Open("/etc/shells")
	if err != nil {
		return []string{"/bin/zsh", "/bin/bash", "/bin/sh"}
	}
	defer f.Close() //nolint:errcheck

	var shells []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if _, err := os.Stat(line); err == nil {
			shells = append(shells, line)
		}
	}
	if len(shells) == 0 {
		return []string{"/bin/zsh", "/bin/bash", "/bin/sh"}
	}
	return shells
}

func (a *App) resolveShellWindowID(windowID string) string {
	if windowID != "" {
		return windowID
	}
	if a.windowMgr != nil {
		return a.windowMgr.activeWindowID()
	}
	return MainWindowID
}

// StartShell launches the given shell in a pseudo-terminal for the active window.
func (a *App) StartShell(shell, dir string) error {
	return a.StartShellForWindow("", shell, dir)
}

// StartShellForWindow launches the given shell in a pseudo-terminal owned by
// windowID. Any previously running shell for that window is stopped first.
// Output is emitted as base64-encoded "terminal:data" events targeted solely to
// windowID; process exit is signaled by a "terminal:exit" event to windowID.
func (a *App) StartShellForWindow(windowID, shell, dir string) error {
	winID := a.resolveShellWindowID(windowID)

	a.ptyMu.Lock()
	if a.ptys == nil {
		a.ptys = make(map[string]*windowPTY)
	}
	old := a.ptys[winID]
	delete(a.ptys, winID)
	a.ptyMu.Unlock()
	if old != nil {
		old.close()
	}

	cmd := exec.Command(shell)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	if dir != "" {
		cmd.Dir = dir
	}

	ptmx, err := pty.Start(cmd)
	if err != nil {
		return err
	}
	entry := &windowPTY{ptmx: ptmx, cmd: cmd}

	a.ptyMu.Lock()
	// If another StartShellForWindow raced while pty.Start ran, close the older one.
	prev := a.ptys[winID]
	a.ptys[winID] = entry
	a.ptyMu.Unlock()
	if prev != nil {
		prev.close()
	}

	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				encoded := base64.StdEncoding.EncodeToString(buf[:n])
				a.emitToWindow(winID, "terminal:data", encoded)
			}
			if err != nil {
				a.ptyMu.Lock()
				stillCurrent := a.ptys[winID] == entry
				if stillCurrent {
					delete(a.ptys, winID)
				}
				a.ptyMu.Unlock()
				if stillCurrent {
					a.emitToWindow(winID, "terminal:exit")
				}
				return
			}
		}
	}()

	return nil
}

// WriteShell sends data (keystrokes) to the active window's running shell stdin.
func (a *App) WriteShell(data string) error {
	return a.WriteShellForWindow("", data)
}

// WriteShellForWindow sends data (keystrokes) to windowID's running shell stdin.
func (a *App) WriteShellForWindow(windowID, data string) error {
	winID := a.resolveShellWindowID(windowID)
	a.ptyMu.Lock()
	entry := a.ptys[winID]
	a.ptyMu.Unlock()
	if entry == nil || entry.ptmx == nil {
		return nil
	}
	_, err := entry.ptmx.Write([]byte(data))
	return err
}

// ResizeShell updates the terminal window size of the active window's PTY.
func (a *App) ResizeShell(cols, rows int) error {
	return a.ResizeShellForWindow("", cols, rows)
}

// ResizeShellForWindow updates the terminal window size of windowID's PTY.
func (a *App) ResizeShellForWindow(windowID string, cols, rows int) error {
	winID := a.resolveShellWindowID(windowID)
	a.ptyMu.Lock()
	entry := a.ptys[winID]
	a.ptyMu.Unlock()
	if entry == nil || entry.ptmx == nil {
		return nil
	}
	return pty.Setsize(entry.ptmx, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
}

// StopShell kills the active window's running shell and closes its PTY.
func (a *App) StopShell() error {
	return a.StopShellForWindow("")
}

// StopShellForWindow kills windowID's running shell and closes its PTY.
// It is a no-op when no shell is running for windowID.
func (a *App) StopShellForWindow(windowID string) error {
	winID := a.resolveShellWindowID(windowID)
	a.ptyMu.Lock()
	entry := a.ptys[winID]
	delete(a.ptys, winID)
	a.ptyMu.Unlock()
	if entry != nil {
		entry.close()
	}
	return nil
}

// stopAllShells terminates every open window's embedded terminal PTY on app shutdown.
func (a *App) stopAllShells() {
	a.ptyMu.Lock()
	entries := make([]*windowPTY, 0, len(a.ptys))
	for id, entry := range a.ptys {
		entries = append(entries, entry)
		delete(a.ptys, id)
	}
	a.ptyMu.Unlock()
	for _, entry := range entries {
		entry.close()
	}
}
