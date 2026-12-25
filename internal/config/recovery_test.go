package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnreadableConfigIsBackedUpBeforeDefaultsAreSaved(t *testing.T) {
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	pattern := filepath.Join(filepath.Dir(path), "config.broken-*.json")
	t.Cleanup(func() {
		_ = os.Remove(path)
		backups, _ := filepath.Glob(pattern)
		for _, backup := range backups {
			_ = os.Remove(backup)
		}
	})
	const broken = `{"hotkey":"Alt+Q","saved_regions":[{"id":"mine"`
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load()
	if err == nil {
		t.Fatal("a broken config should be reported")
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}

	backups, err := filepath.Glob(pattern)
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %v, err = %v", backups, err)
	}
	if data, err := os.ReadFile(backups[0]); err != nil || string(data) != broken {
		t.Fatalf("backup = %q, err = %v", data, err)
	}
	if _, err := Load(); err != nil {
		t.Fatalf("config saved after recovery does not load: %v", err)
	}
}
