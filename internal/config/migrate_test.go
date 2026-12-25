package config

import (
	"os"
	"testing"
)

func TestAfterCaptureMigration(t *testing.T) {
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
	for _, tt := range []struct {
		name, data, after string
		autoSave          bool
	}{
		{"editing was on", `{"edit_after_capture":true,"auto_save":false,"tray_settings_version":2}`, AfterCaptureInplace, false},
		{"editing was off", `{"edit_after_capture":false,"auto_save":true,"tray_settings_version":2}`, AfterCaptureHidden, true},
		{"current value is kept", `{"after_capture":"editor","auto_save":true,"tray_settings_version":3}`, AfterCaptureEditor, true},
		{"unknown value", `{"after_capture":"?","auto_save":true,"tray_settings_version":3}`, AfterCaptureInplace, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tt.data), 0o644); err != nil {
				t.Fatal(err)
			}
			for range 2 { // The migrated file must load the same way.
				cfg, err := Load()
				if err != nil {
					t.Fatal(err)
				}
				if cfg.AfterCapture != tt.after || cfg.AutoSave != tt.autoSave {
					t.Fatalf("after=%q autosave=%v, want %q %v", cfg.AfterCapture, cfg.AutoSave, tt.after, tt.autoSave)
				}
				if err := Save(cfg); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
