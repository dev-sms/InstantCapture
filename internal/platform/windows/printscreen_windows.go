//go:build windows

package windows

import (
	"fmt"

	xwindows "golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	keyboardSettingsKey     = `Control Panel\Keyboard`
	printScreenSnippingName = "PrintScreenKeyForSnippingEnabled"
	// From this Windows 11 build on, a missing value means the setting is on.
	printScreenSnippingDefaultBuild = 22621
)

// SnippingToolUsesPrintScreen reports whether Windows opens its own capture tool
// with PrintScreen. Registering the key as a hotkey succeeds either way, so the
// setting is the only way to notice the conflict.
func SnippingToolUsesPrintScreen() bool {
	return printScreenSnipping(keyboardSettingsKey, xwindows.RtlGetVersion().BuildNumber)
}

func printScreenSnipping(path string, build uint32) bool {
	byDefault := build >= printScreenSnippingDefaultBuild
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return byDefault
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue(printScreenSnippingName)
	if err != nil {
		return byDefault
	}
	return value != 0
}

func SetSnippingToolUsesPrintScreen(on bool) error {
	return setPrintScreenSnipping(keyboardSettingsKey, on)
}

func setPrintScreenSnipping(path string, on bool) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open keyboard settings: %w", err)
	}
	defer key.Close()
	value := uint32(0)
	if on {
		value = 1
	}
	if err := key.SetDWordValue(printScreenSnippingName, value); err != nil {
		return fmt.Errorf("change the PrintScreen setting: %w", err)
	}
	return nil
}
