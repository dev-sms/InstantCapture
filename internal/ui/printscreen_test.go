package ui

import (
	"errors"
	"strings"
	"testing"

	"instantcapture/internal/config"
	"instantcapture/internal/hotkey"
)

type printScreenHarness struct {
	*windowUI
	windowsUses  bool
	reregistered int
	saveErr      error
}

func newPrintScreenHarness(current string) *printScreenHarness {
	h := &printScreenHarness{windowsUses: true}
	h.windowUI = &windowUI{
		appConfig:          config.Config{Hotkey: current},
		rebindHotkey:       func(hotkey.Binding, func()) error { return nil },
		saveConfig:         func(config.Config) error { return h.saveErr },
		snippingUsesKey:    func() bool { return h.windowsUses },
		setSnippingUsesKey: func(on bool) error { h.windowsUses = on; return nil },
		reregisterHotkey:   func() error { h.reregistered++; return nil },
	}
	return h
}

func (h *printScreenHarness) assign(t *testing.T, name string) {
	t.Helper()
	binding, ok := hotkey.ParseBinding(name)
	if !ok {
		t.Fatalf("bad binding %q", name)
	}
	h.applyHotkeyBinding(binding)
}

func TestPrintScreenIsTakenOnlyAfterConsentAndGivenBack(t *testing.T) {
	h := newPrintScreenHarness("Alt+D")
	if h.printScreenConflict() {
		t.Fatal("another shortcut does not conflict")
	}
	h.assign(t, "PrintScreen")
	if !h.windowsUses || !h.printScreenConflict() || h.appConfig.PrintScreenTaken {
		t.Fatal("the Windows setting changed without consent, or the conflict is not shown")
	}
	h.takePrintScreen()
	if h.windowsUses || h.printScreenConflict() || !h.appConfig.PrintScreenTaken || h.reregistered != 1 {
		t.Fatalf("windows=%v taken=%v reregistered=%d", h.windowsUses, h.appConfig.PrintScreenTaken, h.reregistered)
	}
	h.assign(t, "Alt+D")
	if !h.windowsUses || h.appConfig.PrintScreenTaken {
		t.Fatal("the key was not given back to Windows")
	}
}

func TestPrintScreenSettingTheUserTurnedOffStaysOff(t *testing.T) {
	h := newPrintScreenHarness("PrintScreen")
	h.windowsUses = false
	if h.printScreenConflict() {
		t.Fatal("no conflict when Windows does not use the key")
	}
	h.assign(t, "Alt+D")
	if h.windowsUses {
		t.Fatal("turned on a setting the app never changed")
	}
}

func TestPrintScreenChangesAreUndoneWhenSavingFails(t *testing.T) {
	h := newPrintScreenHarness("PrintScreen")
	h.saveErr = errors.New("disk full")
	h.takePrintScreen()
	if !h.windowsUses || h.appConfig.PrintScreenTaken {
		t.Fatal("Windows setting stayed off with nothing to restore it later")
	}

	h = newPrintScreenHarness("PrintScreen")
	h.takePrintScreen()
	h.saveErr = errors.New("disk full")
	h.assign(t, "Alt+D")
	if h.windowsUses || !h.appConfig.PrintScreenTaken || h.appConfig.Hotkey != "PrintScreen" {
		t.Fatal("gave the key back although the shortcut did not change")
	}
}

func TestPrintScreenFailureIsShown(t *testing.T) {
	h := newPrintScreenHarness("PrintScreen")
	h.setSnippingUsesKey = func(bool) error { return errors.New("denied") }
	h.takePrintScreen()
	if h.appConfig.PrintScreenTaken || !strings.Contains(h.toastMessage, "denied") {
		t.Fatalf("taken=%v toast=%q", h.appConfig.PrintScreenTaken, h.toastMessage)
	}
}
