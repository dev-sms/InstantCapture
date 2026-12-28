//go:build windows

package windows

const (
	vkBackspace = 0x08
	vkControl   = 0x11
	vkMenu      = 0x12
	vkPause     = 0x13
	vkShift     = 0x10
	vkSnapshot  = 0x2C
	vkInsert    = 0x2D
)

var shortcutGetAsyncKeyState = windowUser32.NewProc("GetAsyncKeyState")

// PressedSpecialShortcutKeys polls keys that do not all reach the window as key
// events. A main key tapped and released since the last call counts as pressed
// once, as PrintScreen can be shorter than the polling interval.
func PressedSpecialShortcutKeys() []string {
	keys := make([]string, 0, 6)
	for _, item := range []struct {
		vk   int
		name string
	}{
		{vk: vkControl, name: "Ctrl"},
		{vk: vkMenu, name: "Alt"},
		{vk: vkShift, name: "Shift"},
		{vk: vkSnapshot, name: "PrintScreen"},
		{vk: vkInsert, name: "Insert"},
		{vk: vkPause, name: "Pause"},
		{vk: vkBackspace, name: "Backspace"},
	} {
		state, _, _ := shortcutGetAsyncKeyState.Call(uintptr(item.vk))
		modifier := item.vk == vkControl || item.vk == vkMenu || item.vk == vkShift
		if state&0x8000 != 0 || !modifier && state&1 != 0 {
			keys = append(keys, item.name)
		}
	}
	return keys
}
