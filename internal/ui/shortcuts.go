package ui

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"instantcapture/internal/config"
	"instantcapture/internal/editor"
	"instantcapture/internal/hotkey"
	platformwindows "instantcapture/internal/platform/windows"
)

func (u *windowUI) handleShortcuts(gtx layout.Context) {
	filters := []event.Filter{
		key.Filter{Name: key.NameEscape},
		key.Filter{Name: "1"},
		key.Filter{Name: "2"},
		key.Filter{Name: "3"},
		key.Filter{Name: "4"},
		key.Filter{Name: "5"},
		key.Filter{Name: "6"},
		key.Filter{Name: "S", Required: key.ModShortcut},
		key.Filter{Name: "s", Required: key.ModShortcut},
		key.Filter{Name: "C", Required: key.ModShortcut},
		key.Filter{Name: "c", Required: key.ModShortcut},
		key.Filter{Name: "V", Required: key.ModShortcut},
		key.Filter{Name: "v", Required: key.ModShortcut},
		key.Filter{Name: "Z", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Name: "z", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Name: "Y", Required: key.ModShortcut},
		key.Filter{Name: "y", Required: key.ModShortcut},
		key.Filter{Name: "", Required: key.ModShortcut, Optional: key.ModShift},
	}
	if u.inplace.active {
		filters = append(filters,
			key.Filter{Name: key.NameReturn, Optional: key.ModShift},
			key.Filter{Name: key.NameEnter, Optional: key.ModShift},
		)
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		u.handleShortcutKey(ke)
	}
}

func (u *windowUI) handleHotkeyCapture(gtx layout.Context) {
	filters := hotkeyCaptureFilters(&u.keyTag)
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok {
			continue
		}
		u.handleShortcutKey(ke)
	}
}

func hotkeyCaptureFilters(tag event.Tag) []event.Filter {
	return []event.Filter{
		key.FocusFilter{Target: tag},
		key.Filter{Focus: tag, Name: key.NameEscape, Optional: allShortcutModifiers()},
		key.Filter{Focus: tag, Name: "", Optional: allShortcutModifiers()},
	}
}

func (u *windowUI) handleShortcutKey(ke key.Event) bool {
	if u.rotation.Active {
		if ke.Name == key.NameEscape {
			u.cancelRotation()
			u.status = "회전을 취소했습니다."
		}
		return true
	}
	if u.hotkeyCaptureMode {
		return u.handleHotkeyCaptureKey(ke)
	}
	if u.inplace.active && u.handleInplaceKey(ke) {
		return true
	}
	switch strings.ToUpper(string(ke.Name)) {
	case string(key.NameEscape):
		u.dragging = false
		u.cropDragging = false
		u.hideForEscape()
		return true
	case "1":
		if ke.Modifiers == 0 {
			u.selectNextShapeTool()
			return true
		}
	case "2":
		if ke.Modifiers == 0 {
			return u.handleToolShortcut(editor.ToolPen)
		}
	case "3":
		if ke.Modifiers == 0 {
			return u.handleToolShortcut(editor.ToolArrow)
		}
	case "4":
		if ke.Modifiers == 0 {
			return u.handleToolShortcut(editor.ToolMosaic)
		}
	case "5":
		if ke.Modifiers == 0 {
			return u.handleToolShortcut(editor.ToolHighlight)
		}
	case "6":
		if ke.Modifiers == 0 {
			return u.handleToolShortcut(editor.ToolText)
		}
	case "S":
		if ke.Modifiers.Contain(key.ModShortcut) {
			if ke.Modifiers.Contain(key.ModShift) {
				u.saveCurrentImage()
			} else {
				u.saveCurrentImageAs()
			}
			return true
		}
	case "C":
		if ke.Modifiers.Contain(key.ModShortcut) {
			u.copyCurrentImage()
			return true
		}
	case "V":
		if ke.Modifiers.Contain(key.ModShortcut) {
			u.startClipboardImageLoad()
			return true
		}
	case "Z":
		if ke.Modifiers.Contain(key.ModShortcut) {
			if ke.Modifiers.Contain(key.ModShift) {
				u.redoEdit()
			} else {
				u.undoEdit()
			}
			return true
		}
	case "Y":
		if ke.Modifiers.Contain(key.ModShortcut) {
			u.redoEdit()
			return true
		}
	}
	return false
}

func (u *windowUI) handleToolShortcut(tool editor.Tool) bool {
	if u.activeTool == tool {
		switch tool {
		case editor.ToolPen:
			u.penMode = nextPenMode(u.penMode)
			u.status = "펜 방식: " + penModeLabel(u.penMode)
		case editor.ToolMosaic:
			u.mosaicMode = nextMosaicMode(u.mosaicMode)
			u.clearMosaicHoverCache()
			u.status = "모자이크 방식: " + mosaicModeLabel(u.mosaicMode)
		case editor.ToolHighlight:
			u.highlightStraight = !u.highlightStraight
			u.status = "형광펜 방식: " + drawingModeLabel(u.highlightStraight)
		}
		return true
	}
	if !u.commitTextEditing() {
		return true
	}
	u.activeTool = tool
	_ = u.controller.Editor.SetActiveTool(tool)
	u.status = "도구: " + u.activeToolLabel()
	return true
}

func isShapeTool(tool editor.Tool) bool {
	return tool == editor.ToolRectangle || tool == editor.ToolTriangle || tool == editor.ToolCircle
}

func nextShapeTool(tool editor.Tool) editor.Tool {
	switch tool {
	case editor.ToolRectangle:
		return editor.ToolTriangle
	case editor.ToolTriangle:
		return editor.ToolCircle
	case editor.ToolCircle:
		return editor.ToolRectangle
	default:
		return editor.ToolRectangle
	}
}

func (u *windowUI) shapeButtonTool() editor.Tool {
	if isShapeTool(u.activeTool) {
		return u.activeTool
	}
	return editor.ToolRectangle
}

func (u *windowUI) selectNextShapeTool() {
	if !u.commitTextEditing() {
		return
	}
	u.activeTool = nextShapeTool(u.activeTool)
	_ = u.controller.Editor.SetActiveTool(u.activeTool)
	u.status = "도구: " + u.activeToolLabel()
}

func (u *windowUI) handleHotkeyCaptureKey(ke key.Event) bool {
	if ke.Name == key.NameEscape && ke.State == key.Press && ke.Modifiers == 0 {
		u.cancelHotkeyCapture("단축키 지정을 취소했습니다.")
		u.hideForEscape()
		return true
	}
	switch ke.State {
	case key.Press:
		u.recordHotkeyCapturePress(ke)
	case key.Release:
		u.recordHotkeyCaptureRelease(ke)
	default:
		return false
	}
	return true
}

func (u *windowUI) hideForEscape() {
	if u.inplace.active {
		return // Esc only closed a dialog or text box on the capture.
	}
	if u.hideToTrayOnEscape != nil {
		u.hideToTrayOnEscape()
		return
	}
	u.status = "현재 동작을 취소했습니다."
}

func (u *windowUI) recordHotkeyCapturePress(ke key.Event) {
	for _, modifier := range hotkeyCaptureModifierNames(ke.Modifiers) {
		u.hotkeyCaptureEventKeys = appendUniqueKey(u.hotkeyCaptureEventKeys, modifier)
	}
	name := hotkeyCaptureEventKeyName(ke.Name)
	if name != "" {
		u.hotkeyCaptureEventKeys = appendUniqueKey(u.hotkeyCaptureEventKeys, name)
	}
	u.refreshHotkeyCapturePressed()
	u.updateHotkeyCapturePreview()
}

func (u *windowUI) recordHotkeyCaptureRelease(ke key.Event) {
	if name := hotkeyCaptureEventKeyName(ke.Name); name != "" {
		u.hotkeyCaptureEventKeys = removeCapturedKey(u.hotkeyCaptureEventKeys, name)
	}
	u.refreshHotkeyCapturePressed()
	u.finishHotkeyCaptureInput()
}

func (u *windowUI) hotkeyButtonLabel() string {
	if u.hotkeyCaptureMode {
		if u.hotkeyCaptureHasValue {
			return "단축키 입력 중: " + u.hotkeyCaptureCandidate.Name
		}
		if combo := strings.Join(u.hotkeyCapturePressed, "+"); combo != "" {
			return "단축키 입력 중: " + combo
		}
		return "단축키 입력 중..."
	}
	return "단축키: " + u.appConfig.Hotkey
}

func (u *windowUI) hotkeyActionLabel() string {
	return "단축키 동작: " + u.hotkeyActionValueLabel()
}

func (u *windowUI) hotkeyActionValueLabel() string {
	if u.appConfig.HotkeyOpensWindow {
		return "프로그램 열기"
	}
	return "즉시 캡처"
}

func (u *windowUI) beginHotkeyCapture() {
	u.hotkeyCaptureSuppressed.Store(true)
	for u.hotkeyEvents != nil {
		select {
		case <-u.hotkeyEvents:
		default:
			goto drained
		}
	}
drained:
	u.hotkeyCaptureMode = true
	u.resetHotkeyCaptureInput()
	platformwindows.PressedSpecialShortcutKeys() // Forget taps from before.
	u.status = "새 단축키를 눌러주세요. Esc로 취소할 수 있습니다."
	u.showToast("새 단축키를 눌러주세요")
}

// enterCurrentHotkey handles the current shortcut being pressed while assigning
// one. Windows sends a registered shortcut only as a hotkey message, so its main
// key never arrives as a key event.
func (u *windowUI) enterCurrentHotkey(pressed []string) {
	if !u.hotkeyCaptureMode {
		return
	}
	current, ok := hotkey.ParseBinding(u.appConfig.Hotkey)
	if !ok {
		return
	}
	if len(pressed) == 0 {
		u.applyHotkeyBinding(current)
		return
	}
	// Accept it on release: ending now would let key repeat start a capture.
	u.hotkeyCaptureCandidate = current
	u.hotkeyCaptureHasValue = true
	u.hotkeyCapturePeak = strings.Split(current.Name, "+")
	u.hotkeyCaptureNativeKeys = pressed // Letting go of these is the release.
	u.refreshHotkeyCapturePressed()
	u.status = "단축키 입력 중: " + current.Name
}

func (u *windowUI) cancelHotkeyCapture(message string) {
	if !u.hotkeyCaptureMode {
		return
	}
	u.hotkeyCaptureMode = false
	u.resetHotkeyCaptureInput()
	u.hotkeyCaptureSuppressed.Store(false)
	u.status = message
}

func (u *windowUI) applyHotkeyBinding(binding hotkey.Binding) {
	current, currentOK := hotkey.ParseBinding(u.appConfig.Hotkey)
	if currentOK && binding.Name == current.Name {
		u.hotkeyCaptureMode = false
		u.resetHotkeyCaptureInput()
		u.hotkeyCaptureSuppressed.Store(false)
		u.status = "지금 쓰는 단축키와 같습니다: " + binding.Name
		u.showToast(u.status)
		return
	}
	rebind := u.rebindHotkey
	if rebind == nil && u.registrar != nil {
		rebind = u.registrar.RebindCapture
	}
	if rebind != nil {
		if err := rebind(binding, u.captureHotkey); err != nil {
			u.resetHotkeyCaptureInput()
			u.status = "단축키 변경 실패: " + err.Error()
			u.showToastDetail("단축키 변경 실패: "+binding.Name, "다른 프로그램이 쓰는 조합일 수 있습니다")
			return
		}
	}
	nextConfig := u.appConfig
	nextConfig.Hotkey = binding.Name
	nextConfig.PrintScreenTaken = false // Set only while PrintScreen is the shortcut.
	returnKey := u.appConfig.PrintScreenTaken
	save := u.saveConfig
	if save == nil {
		save = config.Save
	}
	if err := save(nextConfig); err != nil {
		rollbackMessage := ""
		if rebind != nil && currentOK {
			if rollbackErr := rebind(current, u.captureHotkey); rollbackErr != nil {
				rollbackMessage = " · 기존 단축키 복구 실패: " + rollbackErr.Error()
			}
		}
		u.status = "단축키 설정 저장 실패: " + err.Error() + rollbackMessage
		u.showToastDetail("단축키 설정 저장 실패", err.Error()+rollbackMessage)
		return
	}
	u.hotkeyCaptureMode = false
	u.resetHotkeyCaptureInput()
	u.hotkeyCaptureSuppressed.Store(false)
	u.appConfig = nextConfig
	u.status = "단축키 변경: " + binding.Name
	if hotkeyClosesMenus(binding.Name) {
		u.showToastDetail(u.status, "Alt를 누르면 열려 있던 우클릭 메뉴가 닫힙니다")
	} else if u.printScreenConflict() {
		u.showToastDetail(u.status, "Windows 캡처 도구도 이 키를 씁니다")
	} else {
		u.showToast(u.status)
	}
	if returnKey {
		u.returnPrintScreen()
	}
}

// hotkeyClosesMenus reports whether the shortcut uses Alt, which makes Windows
// close an open menu before the rest of the shortcut is pressed.
func hotkeyClosesMenus(name string) bool {
	return slices.Contains(strings.Split(name, "+"), "Alt")
}

func hotkeyBindingFromKeyEvent(ke key.Event) (hotkey.Binding, bool) {
	keyName := hotkeyCaptureKeyName(ke.Name)
	if keyName == "" {
		return hotkey.Binding{}, false
	}
	return hotkey.BindingFromNames(hotkeyCaptureModifierNames(ke.Modifiers), keyName)
}

func appendUniqueKey(keys []string, name string) []string {
	if name == "" {
		return keys
	}
	for _, keyName := range keys {
		if keyName == name {
			return keys
		}
	}
	return append(keys, name)
}

func removeCapturedKey(keys []string, name string) []string {
	for i, keyName := range keys {
		if keyName == name {
			return append(keys[:i], keys[i+1:]...)
		}
	}
	return keys
}

func (u *windowUI) resetHotkeyCaptureInput() {
	u.hotkeyCapturePressed = nil
	u.hotkeyCaptureEventKeys = nil
	u.hotkeyCaptureNativeKeys = nil
	u.hotkeyCaptureCandidate = hotkey.Binding{}
	u.hotkeyCaptureHasValue = false
	u.hotkeyCaptureInvalid = false
	u.hotkeyCapturePeak = nil
}

func (u *windowUI) refreshHotkeyCapturePressed() {
	pressed := make([]string, 0, len(u.hotkeyCaptureEventKeys)+len(u.hotkeyCaptureNativeKeys))
	for _, name := range u.hotkeyCaptureEventKeys {
		pressed = appendUniqueKey(pressed, name)
	}
	for _, name := range u.hotkeyCaptureNativeKeys {
		pressed = appendUniqueKey(pressed, name)
	}
	u.hotkeyCapturePressed = pressed
}

func (u *windowUI) updateHotkeyCapturePreview() {
	if u.hotkeyCaptureHasValue && !slices.ContainsFunc(u.hotkeyCapturePressed, func(name string) bool {
		return !slices.Contains(u.hotkeyCapturePeak, name)
	}) {
		return // Keys are only being let go; their order must not shrink the combination.
	}
	if invalidCapturedKeys(u.hotkeyCapturePressed) {
		u.hotkeyCaptureInvalid = true
		u.hotkeyCaptureCandidate = hotkey.Binding{}
		u.hotkeyCaptureHasValue = false
		u.status = fmt.Sprintf("단축키는 보조키 포함 최대 %d개와 일반 키 1개만 사용할 수 있습니다.", maxHotkeyCaptureKeys)
		return
	}
	if u.hotkeyCaptureInvalid {
		u.hotkeyCaptureCandidate = hotkey.Binding{}
		u.hotkeyCaptureHasValue = false
		u.status = "잘못된 키 조합입니다. 모든 키를 놓고 다시 입력해주세요."
		return
	}
	if binding, ok := bindingFromCapturedKeys(u.hotkeyCapturePressed); ok {
		u.hotkeyCaptureCandidate = binding
		u.hotkeyCaptureHasValue = true
		u.hotkeyCapturePeak = u.hotkeyCapturePressed
		u.status = "단축키 입력 중: " + binding.Name
		return
	}
	if combo := strings.Join(u.hotkeyCapturePressed, "+"); combo != "" {
		u.status = "단축키 입력 중: " + combo
		return
	}
	u.status = "새 단축키를 눌러주세요. Esc로 취소할 수 있습니다."
}

func invalidCapturedKeys(keys []string) bool {
	if len(keys) > maxHotkeyCaptureKeys {
		return true
	}
	mainKeys := 0
	for _, name := range keys {
		if !isHotkeyModifierName(name) {
			mainKeys++
		}
	}
	return mainKeys > 1
}

func (u *windowUI) finishHotkeyCaptureInput() {
	if len(u.hotkeyCapturePressed) != 0 {
		u.updateHotkeyCapturePreview()
		return
	}
	if u.hotkeyCaptureInvalid {
		u.resetHotkeyCaptureInput()
		u.status = "잘못된 조합은 저장하지 않았습니다. 새 단축키를 다시 눌러주세요."
		return
	}
	if u.hotkeyCaptureHasValue {
		u.applyHotkeyBinding(u.hotkeyCaptureCandidate)
		return
	}
	u.status = "Ctrl/Alt/Shift와 함께 사용할 키를 눌러주세요. Esc로 취소할 수 있습니다."
}

func (u *windowUI) syncNativeHotkeyCaptureKeys(keys []string) {
	native := make([]string, 0, len(keys))
	for _, name := range keys {
		if !isNativeHotkeyCaptureKey(name) {
			continue
		}
		native = appendUniqueKey(native, name)
	}
	if slices.Equal(native, u.hotkeyCaptureNativeKeys) {
		return
	}
	for _, name := range nativeHotkeyCaptureKeys() {
		if !slices.Contains(native, name) {
			u.hotkeyCaptureEventKeys = removeCapturedKey(u.hotkeyCaptureEventKeys, name)
		}
	}
	u.hotkeyCaptureNativeKeys = native
	u.refreshHotkeyCapturePressed()
	u.finishHotkeyCaptureInput()
}

func nativeHotkeyCaptureKeys() []string {
	return []string{"Ctrl", "Alt", "Shift", "PrintScreen", "Insert", "Pause", "Backspace"}
}

func isNativeHotkeyCaptureKey(name string) bool {
	for _, keyName := range nativeHotkeyCaptureKeys() {
		if name == keyName {
			return true
		}
	}
	return false
}

func bindingFromCapturedKeys(keys []string) (hotkey.Binding, bool) {
	modifiers := make([]string, 0, len(keys))
	var keyName string
	for _, name := range keys {
		if isHotkeyModifierName(name) {
			modifiers = append(modifiers, name)
			continue
		}
		if keyName != "" {
			return hotkey.Binding{}, false
		}
		keyName = name
	}
	if keyName == "" {
		return hotkey.Binding{}, false
	}
	return hotkey.BindingFromNames(modifiers, keyName)
}

func isHotkeyModifierName(name string) bool {
	switch name {
	case "Ctrl", "Alt", "Shift":
		return true
	default:
		return false
	}
}

func hotkeyCaptureEventKeyName(name key.Name) string {
	switch name {
	case key.NameCtrl:
		return "Ctrl"
	case key.NameShift:
		return "Shift"
	case key.NameAlt:
		return "Alt"
	case key.NameSuper, key.NameCommand:
		return ""
	default:
		return hotkeyCaptureKeyName(name)
	}
}

func hotkeyCaptureModifierNames(modifiers key.Modifiers) []string {
	names := make([]string, 0, 4)
	if modifiers.Contain(key.ModCtrl) {
		names = append(names, "Ctrl")
	}
	if modifiers.Contain(key.ModAlt) {
		names = append(names, "Alt")
	}
	if modifiers.Contain(key.ModShift) {
		names = append(names, "Shift")
	}
	return names
}

func hotkeyCaptureKeyName(name key.Name) string {
	switch name {
	case key.NameCtrl, key.NameShift, key.NameAlt, key.NameSuper, key.NameCommand:
		return ""
	case key.NameSpace:
		return "Space"
	case key.NameReturn, key.NameEnter:
		return "Enter"
	case key.NameEscape:
		return "Escape"
	case key.NameHome:
		return "Home"
	case key.NameEnd:
		return "End"
	case key.NamePageUp:
		return "PageUp"
	case key.NamePageDown:
		return "PageDown"
	case key.NameDeleteBackward:
		return "Backspace"
	case key.NameDeleteForward:
		return "Delete"
	case key.NameTab:
		return "Tab"
	case key.NameLeftArrow:
		return "Left"
	case key.NameRightArrow:
		return "Right"
	case key.NameUpArrow:
		return "Up"
	case key.NameDownArrow:
		return "Down"
	default:
		return strings.TrimSpace(string(name))
	}
}

func allShortcutModifiers() key.Modifiers {
	return key.ModCtrl | key.ModAlt | key.ModShift | key.ModSuper | key.ModCommand
}
