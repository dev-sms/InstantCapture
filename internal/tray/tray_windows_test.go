//go:build windows

package tray

import (
	"testing"
	"unsafe"
)

func iconRegistered(hwnd uintptr) bool {
	data := notifyIconData{CbSize: uint32(unsafe.Sizeof(notifyIconData{})), HWnd: hwnd, UID: 1}
	ret, _, _ := procShellNotifyIconW.Call(uintptr(nimModify), uintptr(unsafe.Pointer(&data)))
	return ret != 0
}

func TestTrayIconReturnsAfterExplorerRestart(t *testing.T) {
	icon, err := Start(make(chan Event, 1))
	if err != nil {
		t.Skipf("no notification area in this session: %v", err)
	}
	defer icon.Stop()

	deleteIcon(icon.hwnd)
	if iconRegistered(icon.hwnd) {
		t.Fatal("icon still registered after removal")
	}
	user32.NewProc("SendMessageW").Call(icon.hwnd, uintptr(taskbarCreatedMessage()), 0, 0)
	if !iconRegistered(icon.hwnd) {
		t.Fatal("icon was not registered again after TaskbarCreated")
	}
}
