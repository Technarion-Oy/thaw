// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"os"
	"path/filepath"

	"thaw/internal/config"
	"thaw/internal/sfconfig"
)

// LoadSnowflakeCLIConfig reads the Snowflake CLI configuration file (either from
// the custom path set by PickSnowflakeCLIConfigPath or the default location)
// and returns all named connection profiles together with the default one.
func (s *ConnectionService) LoadSnowflakeCLIConfig() (sfconfig.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return sfconfig.Config{}, err
	}
	scfg, err := sfconfig.Load(cfg.SnowflakeCLIConfigPath)
	if err != nil {
		return sfconfig.Config{}, err
	}
	return *scfg, nil
}

// GetSnowflakeCLIConfigPath returns the current path from which Snowflake CLI
// connection profiles are being loaded.
func (s *ConnectionService) GetSnowflakeCLIConfigPath() (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	if cfg.SnowflakeCLIConfigPath != "" {
		return cfg.SnowflakeCLIConfigPath, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil
	}
	return filepath.Join(home, ".snowflake", "config.toml"), nil
}

// sfconfigPath returns the Snowflake CLI config path from the app config.
func (s *ConnectionService) sfconfigPath() (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	return cfg.SnowflakeCLIConfigPath, nil
}

// SaveProfile creates or updates a named connection profile in the Snowflake
// CLI configuration file.
func (s *ConnectionService) SaveProfile(profile sfconfig.Connection) error {
	p, err := s.sfconfigPath()
	if err != nil {
		return err
	}
	if err := sfconfig.SaveProfile(p, profile); err != nil {
		return err
	}
	s.app.notifyTrayProfilesChanged()
	return nil
}

// RenameProfile renames an existing connection profile. If the old name was the
// default, the default is updated to the new name.
func (s *ConnectionService) RenameProfile(oldName, newName string) error {
	p, err := s.sfconfigPath()
	if err != nil {
		return err
	}
	if err := sfconfig.RenameProfile(p, oldName, newName); err != nil {
		return err
	}
	s.app.notifyTrayProfilesChanged()
	return nil
}

// DeleteProfile removes a named connection profile from the Snowflake CLI
// configuration file. If it was the default profile, the default is cleared.
func (s *ConnectionService) DeleteProfile(name string) error {
	p, err := s.sfconfigPath()
	if err != nil {
		return err
	}
	if err := sfconfig.DeleteProfile(p, name); err != nil {
		return err
	}
	s.app.notifyTrayProfilesChanged()
	return nil
}

// CloneProfile duplicates an existing profile under a new name.
func (s *ConnectionService) CloneProfile(sourceName, newName string) error {
	p, err := s.sfconfigPath()
	if err != nil {
		return err
	}
	if err := sfconfig.CloneProfile(p, sourceName, newName); err != nil {
		return err
	}
	s.app.notifyTrayProfilesChanged()
	return nil
}

// SetDefaultProfile sets the default_connection_name in the Snowflake CLI
// configuration file.
func (s *ConnectionService) SetDefaultProfile(name string) error {
	p, err := s.sfconfigPath()
	if err != nil {
		return err
	}
	if err := sfconfig.SetDefaultProfile(p, name); err != nil {
		return err
	}
	s.app.notifyTrayProfilesChanged()
	return nil
}

// ClearDefaultProfile removes the default_connection_name value in the
// Snowflake CLI configuration file.
func (s *ConnectionService) ClearDefaultProfile() error {
	p, err := s.sfconfigPath()
	if err != nil {
		return err
	}
	if err := sfconfig.ClearDefaultProfile(p); err != nil {
		return err
	}
	s.app.notifyTrayProfilesChanged()
	return nil
}

// PickSnowflakeCLIConfigPath opens a native file dialog to select a new
// Snowflake CLI configuration file. The selected path is persisted and
// used for all subsequent profile loads.
func (s *ConnectionService) PickSnowflakeCLIConfigPath() (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}

	initialDir := ""
	if cfg.SnowflakeCLIConfigPath != "" {
		initialDir = filepath.Dir(cfg.SnowflakeCLIConfigPath)
	} else {
		home, _ := os.UserHomeDir()
		if home != "" {
			initialDir = filepath.Join(home, ".snowflake")
		}
	}

	path, err := s.app.openFileDialog(openDialogOpts{
		title:            "Select Snowflake CLI Config",
		defaultDirectory: initialDir,
		filters: []fileFilter{
			{displayName: "Snowflake CLI Config (*.toml)", pattern: "*.toml"},
			{displayName: "All Files", pattern: "*.*"},
		},
	})
	if err != nil || path == "" {
		return "", err
	}

	// Re-load fresh inside Update rather than reusing the pre-dialog snapshot — the
	// file dialog can sit open for a while, during which another window may have
	// written config; a whole-struct Save of the stale cfg would revert that.
	if err := config.Update(func(c *config.AppConfig) error {
		c.SnowflakeCLIConfigPath = path
		return nil
	}); err != nil {
		return "", err
	}
	s.app.notifyTrayProfilesChanged()
	return path, nil
}
