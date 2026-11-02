package ui

import (
	"testing"

	"instantcapture/internal/config"
	"instantcapture/internal/exporter"
)

func TestCopyPresetKeepsJPEGQualityWhenSwitchingToPNG(t *testing.T) {
	cfg := config.Config{CopyFormat: config.CopyFormatJPEG, CopyJPEGQuality: 67, CopyScalePercent: 40}
	applyCopyPreset(&cfg, copyPresets[0])
	if cfg.CopyFormat != config.CopyFormatPNG || cfg.CopyScalePercent != 100 || cfg.CopyJPEGQuality != 67 {
		t.Fatalf("after PNG preset: %q q=%d scale=%d", cfg.CopyFormat, cfg.CopyJPEGQuality, cfg.CopyScalePercent)
	}
	if !copyPresetMatches(copyPresets[0], cfg) {
		t.Fatal("PNG preset should match regardless of stored JPEG quality")
	}
}

func TestCopyPresetMatchesExactlyOnePreset(t *testing.T) {
	for i, preset := range copyPresets {
		cfg := config.Default()
		applyCopyPreset(&cfg, preset)
		matches := 0
		for j := range copyPresets {
			if copyPresetMatches(copyPresets[j], cfg) {
				matches++
				if j != i {
					t.Fatalf("preset %q also matched %q", preset.label, copyPresets[j].label)
				}
			}
		}
		if matches != 1 {
			t.Fatalf("preset %q matched %d presets", preset.label, matches)
		}
	}
	custom := config.Config{CopyFormat: config.CopyFormatJPEG, CopyJPEGQuality: 70, CopyScalePercent: 35}
	for _, preset := range copyPresets {
		if copyPresetMatches(preset, custom) {
			t.Fatalf("custom settings unexpectedly matched %q", preset.label)
		}
	}
}

func TestCopySliderMappingsRoundTripAndSnap(t *testing.T) {
	for q := config.MinCopyJPEGQuality; q <= config.MaxCopyJPEGQuality; q++ {
		if got := copySliderToQuality(copyQualityToSlider(q)); got != q {
			t.Fatalf("quality %d round trip = %d", q, got)
		}
	}
	for s := config.MinCopyScalePercent; s <= config.MaxCopyScalePercent; s += copyScaleStep {
		if got := copySliderToScale(copyScaleToSlider(s)); got != s {
			t.Fatalf("scale %d round trip = %d", s, got)
		}
	}
	if got := copySliderToScale(0.51); got%copyScaleStep != 0 {
		t.Fatalf("scale should snap to %d%% steps, got %d", copyScaleStep, got)
	}
	if copySliderToQuality(0) != config.MinCopyJPEGQuality || copySliderToQuality(1) != config.MaxCopyJPEGQuality {
		t.Fatal("quality slider ends do not reach the configured range")
	}
}

func TestCopyFormatLabels(t *testing.T) {
	cases := []struct {
		cfg     config.Config
		summary string
		button  string
	}{
		{config.Config{CopyFormat: config.CopyFormatPNG, CopyScalePercent: 100}, "PNG 원본", "PNG  ▾"},
		{config.Config{}, "PNG 원본", "PNG  ▾"},
		{config.Config{CopyFormat: config.CopyFormatPNG, CopyScalePercent: 50}, "PNG · 50%", "PNG 50%  ▾"},
		{config.Config{CopyFormat: config.CopyFormatJPEG, CopyJPEGQuality: 80, CopyScalePercent: 100}, "JPEG 품질 80", "JPEG 80  ▾"},
		{config.Config{CopyFormat: config.CopyFormatJPEG, CopyJPEGQuality: 80, CopyScalePercent: 50}, "JPEG 품질 80 · 50%", "JPEG 80 50%  ▾"},
	}
	for _, tc := range cases {
		if got := copyFormatSummary(tc.cfg); got != tc.summary {
			t.Fatalf("summary(%+v) = %q, want %q", tc.cfg, got, tc.summary)
		}
		if got := copyFormatButtonLabel(tc.cfg); got != tc.button {
			t.Fatalf("button(%+v) = %q, want %q", tc.cfg, got, tc.button)
		}
	}
}

func TestClipboardOptionsFromConfig(t *testing.T) {
	got := clipboardOptions(config.Config{CopyFormat: config.CopyFormatJPEG, CopyJPEGQuality: 72, CopyScalePercent: 60})
	want := exporter.ClipboardOptions{Format: exporter.ClipboardJPEG, JPEGQuality: 72, ScalePercent: 60}
	if got != want {
		t.Fatalf("options = %+v, want %+v", got, want)
	}
	if clipboardOptions(config.Config{}).Format != exporter.ClipboardPNG {
		t.Fatal("unset format should copy PNG")
	}
}

func TestCopyFormatDetailsSyncSlidersAndPersistOnClose(t *testing.T) {
	u := &windowUI{appConfig: config.Default(), saveConfig: func(config.Config) error { return nil }}
	u.copyFormat.menuOpen = true
	u.closeCopyFormatMenu()
	if u.copyFormat.menuOpen {
		t.Fatal("menu should close")
	}
	u.appConfig.CopyScalePercent = 50
	u.openCopyFormatDetails()
	if !u.copyFormat.detailsOpen || copySliderToScale(u.copyFormat.scaleSlider.Value) != 50 {
		t.Fatal("details should open with sliders synced to the config")
	}
	saved := false
	u.saveConfig = func(cfg config.Config) error {
		saved = cfg.CopyScalePercent == 50
		return nil
	}
	u.copyFormat.dirty = true
	u.closeCopyFormatDetails()
	if u.copyFormat.detailsOpen || !saved {
		t.Fatalf("closing dirty details should persist: open=%v saved=%v", u.copyFormat.detailsOpen, saved)
	}
}
