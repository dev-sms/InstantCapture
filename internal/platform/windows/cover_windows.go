//go:build windows

package windows

import (
	"fmt"
	"image"
	"time"
	"unsafe"
)

const (
	coverStyleMask = 0x00CF0000 | 0x01000000 | 0x20000000 // WS_OVERLAPPEDWINDOW | WS_MAXIMIZE | WS_MINIMIZE

	coverNoSize       = 0x0001
	coverNoMove       = 0x0002
	coverNoActivate   = 0x0010
	coverFrameChanged = 0x0020
)

var (
	coverGWLStyle           = ^uintptr(15) // GWL_STYLE (-16)
	coverTopmost            = ^uintptr(0)  // HWND_TOPMOST (-1)
	coverNotTopmost         = ^uintptr(1)  // HWND_NOTOPMOST (-2)
	coverGetWindowLongPtrW  = windowUser32.NewProc("GetWindowLongPtrW")
	coverSetWindowLongPtrW  = windowUser32.NewProc("SetWindowLongPtrW")
	coverSetWindowPos       = windowUser32.NewProc("SetWindowPos")
	coverGetWindowPlacement = windowUser32.NewProc("GetWindowPlacement")
	coverSetWindowPlacement = windowUser32.NewProc("SetWindowPlacement")
	coverIsIconic           = windowUser32.NewProc("IsIconic")
	coverShowWindow         = windowUser32.NewProc("ShowWindow")
	coverSetWindowAttribute = windowDwmapi.NewProc("DwmSetWindowAttribute")
)

type coverPlacement struct {
	Length      uint32
	Flags       uint32
	ShowCmd     uint32
	MinPosition [2]int32
	MaxPosition [2]int32
	Normal      windowRect
}

// WindowCover turns an application window into a borderless topmost window over
// a screen area and back. Its methods send messages to the window's thread, so
// they must not run on the goroutine that serves that window's events.
type WindowCover struct {
	title     string
	covering  bool
	style     uintptr
	placement coverPlacement
}

func NewWindowCover(title string) *WindowCover {
	return &WindowCover{title: title}
}

// Cover resizes the window while it is still hidden, so its first visible frame
// is already drawn for the new size.
func (c *WindowCover) Cover(rect image.Rectangle) error {
	hwnd, err := findWindowByTitle(c.title)
	if err != nil {
		return err
	}
	if iconic, _, _ := coverIsIconic.Call(hwnd); iconic != 0 {
		if err := unminimizeHidden(hwnd); err != nil {
			return err
		}
	}
	if !c.covering {
		c.placement = coverPlacement{Length: uint32(unsafe.Sizeof(coverPlacement{}))}
		if ret, _, err := coverGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&c.placement))); ret == 0 {
			return fmt.Errorf("read window placement: %w", err)
		}
		c.style, _, _ = coverGetWindowLongPtrW.Call(hwnd, coverGWLStyle)
		c.covering = true
	}
	style, _, _ := coverGetWindowLongPtrW.Call(hwnd, coverGWLStyle)
	coverSetWindowLongPtrW.Call(hwnd, coverGWLStyle, style&^uintptr(coverStyleMask))
	ret, _, err := coverSetWindowPos.Call(hwnd, coverTopmost,
		uintptr(rect.Min.X), uintptr(rect.Min.Y), uintptr(rect.Dx()), uintptr(rect.Dy()),
		coverNoActivate|coverFrameChanged)
	if ret == 0 {
		return fmt.Errorf("cover screen: %w", err)
	}
	if got := coverWindowRect(hwnd); got != rect {
		return fmt.Errorf("cover screen: window is at %v instead of %v", got, rect)
	}
	windowShowWindowAsync.Call(hwnd, uintptr(swShow))
	windowSetForegroundWindow.Call(hwnd)
	return nil
}

// Uncover hides the window, gives it back its frame and position, and then
// shows it again if asked.
func (c *WindowCover) Uncover(show bool) error {
	hwnd, err := findWindowByTitle(c.title)
	if err != nil {
		return err
	}
	if c.covering {
		windowShowWindowAsync.Call(hwnd, uintptr(swHide))
		for deadline := time.Now().Add(500 * time.Millisecond); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			if visible, _, _ := windowIsWindowVisible.Call(hwnd); visible == 0 {
				break
			}
		}
		current, _, _ := coverGetWindowLongPtrW.Call(hwnd, coverGWLStyle)
		frame := c.style & coverStyleMask &^ 0x21000000 // Come back as a normal window.
		coverSetWindowLongPtrW.Call(hwnd, coverGWLStyle, current&^uintptr(coverStyleMask)|frame)
		coverSetWindowPos.Call(hwnd, coverNotTopmost, 0, 0, 0, 0, coverNoMove|coverNoSize|coverNoActivate|coverFrameChanged)
		c.placement.ShowCmd = swHide
		if ret, _, err := coverSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&c.placement))); ret == 0 {
			return fmt.Errorf("restore window placement: %w", err)
		}
		c.covering = false
	}
	if show {
		windowShowWindowAsync.Call(hwnd, uintptr(swShow))
		windowSetForegroundWindow.Call(hwnd)
	}
	return nil
}

// unminimizeHidden leaves a minimized window hidden at its normal position.
// Windows ignores moves of a minimized window, and only showing it ends that
// state, so the window is cloaked meanwhile.
func unminimizeHidden(hwnd uintptr) error {
	const cloak, showNoActivate = 13, 4
	setCloaked := func(value int32) {
		coverSetWindowAttribute.Call(hwnd, cloak, uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
	}
	placement := coverPlacement{Length: uint32(unsafe.Sizeof(coverPlacement{}))}
	if ret, _, err := coverGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&placement))); ret == 0 {
		return fmt.Errorf("read minimized window placement: %w", err)
	}
	placement.Flags = 0
	placement.ShowCmd = showNoActivate
	setCloaked(1)
	defer setCloaked(0)
	if ret, _, err := coverSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&placement))); ret == 0 {
		return fmt.Errorf("restore minimized window: %w", err)
	}
	coverShowWindow.Call(hwnd, swHide)
	return nil
}

func coverWindowRect(hwnd uintptr) image.Rectangle {
	var r windowRect
	windowGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom))
}

// DisableWindowAnimation stops Windows from fading the window out when it is
// hidden. The fade lasts well over 100 ms and would show up in captures.
func DisableWindowAnimation(hwnd uintptr) error {
	disabled := int32(1)
	const transitionsForceDisabled = 3
	ret, _, _ := coverSetWindowAttribute.Call(hwnd, transitionsForceDisabled, uintptr(unsafe.Pointer(&disabled)), unsafe.Sizeof(disabled))
	if ret != 0 {
		return fmt.Errorf("disable window animation: HRESULT 0x%08X", uint32(ret))
	}
	return nil
}
