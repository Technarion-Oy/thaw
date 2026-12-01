// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"testing"
)

func TestNotificationConfigDefaults(t *testing.T) {
	// Zero-value struct (e.g. legacy config.json without "notifications" key)
	// must resolve to defaults.
	got := NotificationConfigWithDefaults(NotificationConfig{})
	want := DefaultNotificationConfig()
	if got != want {
		t.Fatalf("NotificationConfigWithDefaults(zero) = %+v, want %+v", got, want)
	}
	if !got.Enabled || !got.DockBadgeEnabled || got.ThresholdSeconds != DefaultNotificationThresholdSeconds || !got.Initialized {
		t.Fatalf("unexpected default notification config: %+v", got)
	}
}

func TestNotificationConfigExplicitDisabledPreserved(t *testing.T) {
	// Once saved (Initialized=true), explicit false / 0 values must not be
	// overwritten back to defaults.
	saved := NotificationConfig{
		Initialized:      true,
		Enabled:          false,
		ThresholdSeconds: 0,
		DockBadgeEnabled: false,
	}
	got := NotificationConfigWithDefaults(saved)
	if got != saved {
		t.Fatalf("NotificationConfigWithDefaults(saved) = %+v, want %+v", got, saved)
	}
}

func TestValidateNotificationConfigClampsThreshold(t *testing.T) {
	neg := ValidateNotificationConfig(NotificationConfig{
		Enabled:          true,
		ThresholdSeconds: -5,
		DockBadgeEnabled: true,
	})
	if neg.ThresholdSeconds != 0 || !neg.Initialized {
		t.Errorf("negative threshold: got %+v, want ThresholdSeconds=0, Initialized=true", neg)
	}

	over := ValidateNotificationConfig(NotificationConfig{
		Enabled:          true,
		ThresholdSeconds: MaxNotificationThresholdSeconds + 999,
		DockBadgeEnabled: false,
	})
	if over.ThresholdSeconds != MaxNotificationThresholdSeconds {
		t.Errorf("over-max threshold: got %d, want %d", over.ThresholdSeconds, MaxNotificationThresholdSeconds)
	}
}

func TestAppConfigNotificationsJSONRoundTrip(t *testing.T) {
	raw := `{"notifications":{"initialized":true,"enabled":true,"thresholdSeconds":30,"dockBadgeEnabled":false}}`
	var cfg AppConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got := NotificationConfigWithDefaults(cfg.Notifications)
	if !got.Enabled || got.ThresholdSeconds != 30 || got.DockBadgeEnabled {
		t.Fatalf("round-trip mismatch: %+v", got)
	}

	// Absent key in JSON -> defaults.
	var legacy AppConfig
	if err := json.Unmarshal([]byte(`{}`), &legacy); err != nil {
		t.Fatalf("unmarshal legacy: %v", err)
	}
	gotLegacy := NotificationConfigWithDefaults(legacy.Notifications)
	if gotLegacy != DefaultNotificationConfig() {
		t.Fatalf("legacy config = %+v, want defaults %+v", gotLegacy, DefaultNotificationConfig())
	}
}
