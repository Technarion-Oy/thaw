// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"testing"
)

func TestSystemTrayConfigDefaults(t *testing.T) {
	got := DefaultSystemTrayConfig()
	if got.Enabled {
		t.Fatalf("DefaultSystemTrayConfig().Enabled = true, want false (opt-in)")
	}
}

func TestAppConfigSystemTrayJSONRoundTrip(t *testing.T) {
	// Absent key in JSON -> opt-in default (false).
	var legacy AppConfig
	if err := json.Unmarshal([]byte(`{}`), &legacy); err != nil {
		t.Fatalf("unmarshal legacy: %v", err)
	}
	if legacy.SystemTray != DefaultSystemTrayConfig() {
		t.Fatalf("legacy config SystemTray = %+v, want %+v", legacy.SystemTray, DefaultSystemTrayConfig())
	}

	// Explicit enabled=true round-trips cleanly.
	raw, err := json.Marshal(AppConfig{
		SystemTray: SystemTrayConfig{Enabled: true},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded AppConfig
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !decoded.SystemTray.Enabled {
		t.Fatalf("round-trip SystemTray.Enabled = false, want true")
	}
}
