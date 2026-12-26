//go:build windows

package windows

import (
	"fmt"
	"image"
	"os"
	"runtime"
	"testing"
	"unsafe"

	xwindows "golang.org/x/sys/windows"
)

// openCoverTestWindow creates a fully transparent window in the given state.
func openCoverTestWindow(t *testing.T, title string, normal image.Rectangle, states ...uintptr) uintptr {
	t.Helper()
	ready, closed := make(chan uintptr), make(chan struct{})
	go func() {
		defer close(closed)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		class, _ := xwindows.UTF16PtrFromString("STATIC")
		name, _ := xwindows.UTF16PtrFromString(title)
		const layered, overlappedWindow = 0x00080000, 0x00CF0000
		hwnd, _, _ := countdownCreateWindowExW.Call(layered, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(name)), overlappedWindow,
			uintptr(normal.Min.X), uintptr(normal.Min.Y), uintptr(normal.Dx()), uintptr(normal.Dy()), 0, 0, 0, 0)
		countdownSetLayered.Call(hwnd, 0, 0, 2)
		for _, state := range states {
			countdownShowWindow.Call(hwnd, state)
		}
		ready <- hwnd
		var message countdownMessage
		for hwnd != 0 {
			ret, _, _ := countdownGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
			if ret == 0 || int32(ret) == -1 || message.Message == countdownWMClose {
				break
			}
			countdownDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
		}
		countdownDestroyWindow.Call(hwnd)
	}()
	hwnd := <-ready
	if hwnd == 0 {
		t.Fatal("could not create a window")
	}
	t.Cleanup(func() {
		countdownPostMessageW.Call(hwnd, countdownWMClose, 0, 0)
		<-closed
	})
	return hwnd
}

func TestWindowCoverWorksFromEveryWindowState(t *testing.T) {
	const hide, showNoActivate, maximize, minimize = 0, 4, 3, 6
	normal, target := image.Rect(120, 130, 620, 480), image.Rect(40, 50, 340, 250)
	for name, states := range map[string][]uintptr{
		"hidden":                 {hide},
		"minimized":              {showNoActivate, minimize},
		"minimized, hidden":      {showNoActivate, minimize, hide},
		"maximized, hidden":      {maximize, hide},
		"maximized, minimized":   {maximize, minimize},
		"max, minimized, hidden": {maximize, minimize, hide},
	} {
		t.Run(name, func(t *testing.T) {
			title := fmt.Sprintf("InstantCaptureCoverTest-%d-%s", os.Getpid(), name)
			hwnd := openCoverTestWindow(t, title, normal, states...)
			cover := NewWindowCover(title)
			if err := cover.Cover(target); err != nil {
				t.Fatal(err)
			}
			if got := coverWindowRect(hwnd); got != target {
				t.Errorf("covered %v, want %v", got, target)
			}
			if err := cover.Uncover(false); err != nil {
				t.Fatal(err)
			}
			if got := coverWindowRect(hwnd); got != normal {
				t.Errorf("came back at %v, want %v", got, normal)
			}
			if visible, _, _ := windowIsWindowVisible.Call(hwnd); visible != 0 {
				t.Error("window is still on screen")
			}
		})
	}
}
