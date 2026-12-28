package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"instantcapture/internal/atomicfile"
)

type ScreenRegion struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type SavedRegionPreset struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Region ScreenRegion `json:"region"`
}

func ScreenRegionFromRect(rect image.Rectangle) ScreenRegion {
	rect = rect.Canon()
	return ScreenRegion{X: rect.Min.X, Y: rect.Min.Y, Width: rect.Dx(), Height: rect.Dy()}
}

func (r ScreenRegion) Rect() image.Rectangle {
	if r.Width <= 0 || r.Height <= 0 {
		return image.Rectangle{}
	}
	return image.Rect(r.X, r.Y, r.X+r.Width, r.Y+r.Height)
}

type Config struct {
	Hotkey            string `json:"hotkey"`
	PrintScreenTaken  bool   `json:"print_screen_taken,omitempty"`
	HotkeyOpensWindow bool   `json:"hotkey_opens_window"`
	// EditAfterCapture is only read, to migrate configs older than version 3.
	EditAfterCapture    *bool               `json:"edit_after_capture,omitempty"`
	AfterCapture        string              `json:"after_capture"`
	QuickCopy           bool                `json:"quick_copy"`
	CaptureDelay        int                 `json:"capture_delay"`
	SavedRegionEnabled  bool                `json:"saved_region_enabled"`
	SavedRegion         ScreenRegion        `json:"saved_region,omitempty"`
	SavedRegions        []SavedRegionPreset `json:"saved_regions,omitempty"`
	ActiveSavedRegionID string              `json:"active_saved_region_id,omitempty"`
	HideOnFocusLoss     bool                `json:"hide_on_focus_loss"`
	HideOnMinimize      bool                `json:"hide_on_minimize"`
	CaptureMode         string              `json:"capture_mode"`
	AutoSave            bool                `json:"auto_save"`
	SaveDir             string              `json:"save_dir"`
	StrokeColor         string              `json:"stroke_color"`
	StrokeWidth         int                 `json:"stroke_width"`
	OutputBorderEnabled bool                `json:"output_border_enabled"`
	OutputBorderColor   string              `json:"output_border_color"`
	OutputBorderWidth   int                 `json:"output_border_width"`
	HighlighterWidth    int                 `json:"highlighter_width"`
	HighlighterAlpha    int                 `json:"highlighter_alpha"`
	HighlighterColor    string              `json:"highlighter_color,omitempty"`
	MosaicBlockSize     int                 `json:"mosaic_block_size"`
	MosaicWidth         int                 `json:"mosaic_width"`
	CopyFormat          string              `json:"copy_format"`
	CopyJPEGQuality     int                 `json:"copy_jpeg_quality"`
	CopyScalePercent    int                 `json:"copy_scale_percent"`
	TextSize            int                 `json:"text_size"`
	TextColor           string              `json:"text_color"`
	TextFont            string              `json:"text_font"`
	RecentColors        []string            `json:"recent_colors,omitempty"`
	TraySettingsVersion int                 `json:"tray_settings_version"`
}

// AfterCapture values: edit on the frozen screen, open the editor window, or
// copy and save without showing anything.
const (
	AfterCaptureInplace = "inplace"
	AfterCaptureEditor  = "editor"
	AfterCaptureHidden  = "hidden"
)

const (
	MaxStrokeWidth      = 100
	MaxHighlighterWidth = 100
	MinMosaicWidth      = 8
	MaxMosaicWidth      = 200
)

const (
	CopyFormatPNG  = "png"
	CopyFormatJPEG = "jpeg"

	MinCopyJPEGQuality  = 30
	MaxCopyJPEGQuality  = 100
	MinCopyScalePercent = 10
	MaxCopyScalePercent = 100
)

func Default() Config {
	return Config{Hotkey: "Ctrl+Shift+C", AfterCapture: AfterCaptureInplace, HideOnFocusLoss: false, HideOnMinimize: true, CaptureMode: "Region", AutoSave: true, SaveDir: "", StrokeColor: "Red", StrokeWidth: 3, OutputBorderEnabled: false, OutputBorderColor: "Black", OutputBorderWidth: 4, HighlighterWidth: 14, HighlighterAlpha: 180, MosaicBlockSize: 12, MosaicWidth: 24, CopyFormat: CopyFormatPNG, CopyJPEGQuality: 85, CopyScalePercent: 100, TextSize: 32, TextColor: "Black", TraySettingsVersion: 3}
}

func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Default(), err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Default(), errors.Join(fmt.Errorf("read config: %w", err), setAsideUnreadable(path))
	}

	cfg := Default()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), errors.Join(fmt.Errorf("parse config: %w", err), setAsideUnreadable(path))
	}
	if cfg.TraySettingsVersion == 0 {
		cfg.HideOnFocusLoss = false
		cfg.HideOnMinimize = true
		cfg.TraySettingsVersion = 1
	}
	if cfg.TraySettingsVersion < 2 {
		cfg.EditAfterCapture = nil
		cfg.TraySettingsVersion = 2
	}
	if cfg.TraySettingsVersion < 3 {
		if cfg.EditAfterCapture != nil && !*cfg.EditAfterCapture {
			cfg.AfterCapture = AfterCaptureHidden
		}
		cfg.TraySettingsVersion = 3
	}
	cfg.EditAfterCapture = nil
	switch cfg.AfterCapture {
	case AfterCaptureInplace, AfterCaptureEditor, AfterCaptureHidden:
	default:
		cfg.AfterCapture = Default().AfterCapture
	}
	migrateSavedRegions(&cfg)
	if cfg.StrokeColor == "" {
		cfg.StrokeColor = Default().StrokeColor
	}
	if cfg.CaptureMode == "" {
		cfg.CaptureMode = Default().CaptureMode
	}
	cfg.SaveDir = NormalizeSaveDir(cfg.SaveDir)
	if cfg.StrokeWidth <= 0 {
		cfg.StrokeWidth = Default().StrokeWidth
	}
	if cfg.OutputBorderColor == "" {
		cfg.OutputBorderColor = Default().OutputBorderColor
	}
	if cfg.OutputBorderWidth <= 0 {
		cfg.OutputBorderWidth = Default().OutputBorderWidth
	}
	if cfg.HighlighterWidth <= 0 {
		cfg.HighlighterWidth = Default().HighlighterWidth
	}
	if cfg.HighlighterAlpha <= 0 || cfg.HighlighterAlpha > 255 {
		cfg.HighlighterAlpha = Default().HighlighterAlpha
	}
	if cfg.MosaicBlockSize < 4 || cfg.MosaicBlockSize > 40 {
		cfg.MosaicBlockSize = Default().MosaicBlockSize
	}
	if cfg.MosaicWidth < MinMosaicWidth || cfg.MosaicWidth > MaxMosaicWidth {
		cfg.MosaicWidth = Default().MosaicWidth
	}
	if cfg.CaptureDelay < 0 || cfg.CaptureDelay > 10 {
		cfg.CaptureDelay = 0
	}
	if cfg.TextSize < 1 || cfg.TextSize > 512 {
		cfg.TextSize = Default().TextSize
	}
	if cfg.TextColor == "" {
		cfg.TextColor = Default().TextColor
	}
	normalizeCopySettings(&cfg)
	return cfg, nil
}

// setAsideUnreadable renames a config file that could not be loaded, because
// the next Save would otherwise replace it with defaults.
func setAsideUnreadable(path string) error {
	backup := strings.TrimSuffix(path, ".json") + ".broken-" + time.Now().Format("20060102-150405.000") + ".json"
	if err := os.Rename(path, backup); err != nil {
		return fmt.Errorf("back up config: %w", err)
	}
	return nil
}

func normalizeCopySettings(cfg *Config) {
	if cfg.CopyFormat != CopyFormatPNG && cfg.CopyFormat != CopyFormatJPEG {
		cfg.CopyFormat = Default().CopyFormat
	}
	if cfg.CopyJPEGQuality < MinCopyJPEGQuality || cfg.CopyJPEGQuality > MaxCopyJPEGQuality {
		cfg.CopyJPEGQuality = Default().CopyJPEGQuality
	}
	if cfg.CopyScalePercent < MinCopyScalePercent || cfg.CopyScalePercent > MaxCopyScalePercent {
		cfg.CopyScalePercent = Default().CopyScalePercent
	}
}

func Save(cfg Config) error {
	path, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	cfg.SaveDir = NormalizeSaveDir(cfg.SaveDir)
	cfg.SavedRegion = ScreenRegion{}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	return atomicfile.Write(path, data, 0o644)
}

func normalizeSavedRegions(regions []SavedRegionPreset) []SavedRegionPreset {
	normalized := make([]SavedRegionPreset, 0, len(regions))
	seen := make(map[string]bool, len(regions))
	for _, preset := range regions {
		preset.ID = strings.TrimSpace(preset.ID)
		preset.Name = strings.TrimSpace(preset.Name)
		if preset.ID == "" || seen[preset.ID] || preset.Region.Rect().Empty() {
			continue
		}
		if preset.Name == "" {
			preset.Name = fmt.Sprintf("영역 %d", len(normalized)+1)
		}
		seen[preset.ID] = true
		normalized = append(normalized, preset)
	}
	return normalized
}

func migrateSavedRegions(cfg *Config) {
	legacy := cfg.SavedRegion
	cfg.SavedRegion = ScreenRegion{}
	cfg.SavedRegions = normalizeSavedRegions(cfg.SavedRegions)
	if len(cfg.SavedRegions) == 0 && !legacy.Rect().Empty() {
		cfg.SavedRegions = []SavedRegionPreset{{ID: "legacy-region", Name: "영역 1", Region: legacy}}
		if cfg.SavedRegionEnabled {
			cfg.ActiveSavedRegionID = "legacy-region"
		}
	}
	if !savedRegionIDExists(cfg.SavedRegions, cfg.ActiveSavedRegionID) {
		cfg.ActiveSavedRegionID = ""
		if cfg.SavedRegionEnabled && len(cfg.SavedRegions) > 0 {
			cfg.ActiveSavedRegionID = cfg.SavedRegions[0].ID
		}
	}
	if len(cfg.SavedRegions) == 0 {
		cfg.SavedRegionEnabled = false
	}
}

func savedRegionIDExists(regions []SavedRegionPreset, id string) bool {
	for _, preset := range regions {
		if preset.ID == id {
			return true
		}
	}
	return false
}

func NormalizeSaveDir(dir string) string {
	dir = strings.TrimSpace(dir)
	dir = strings.Trim(dir, "\"")
	if dir == "" {
		return ""
	}
	return filepath.Clean(dir)
}

func Path() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return filepath.Join(filepath.Dir(exePath), "config.json"), nil
}
