//go:build windows

package windows

import (
	"fmt"
	"runtime"
	"strconv"
	"sync/atomic"
	"syscall"
	"unsafe"

	xwindows "golang.org/x/sys/windows"
)

const (
	countdownWidth  = 260 // At 96 DPI.
	countdownHeight = 96

	countdownExStyle = 0x00000008 | 0x00000020 | 0x00000080 | 0x00080000 | 0x08000000 // TOPMOST | TRANSPARENT | TOOLWINDOW | LAYERED | NOACTIVATE
	countdownPopup   = 0x80000000

	countdownWMDestroy = 0x0002
	countdownWMPaint   = 0x000F
	countdownWMClose   = 0x0010
)

var (
	countdownGDI32               = syscall.NewLazyDLL("gdi32.dll")
	countdownRegisterClassExW    = windowUser32.NewProc("RegisterClassExW")
	countdownCreateWindowExW     = windowUser32.NewProc("CreateWindowExW")
	countdownDefWindowProcW      = windowUser32.NewProc("DefWindowProcW")
	countdownDestroyWindow       = windowUser32.NewProc("DestroyWindow")
	countdownPostQuitMessage     = windowUser32.NewProc("PostQuitMessage")
	countdownPostMessageW        = windowUser32.NewProc("PostMessageW")
	countdownGetMessageW         = windowUser32.NewProc("GetMessageW")
	countdownDispatchMessageW    = windowUser32.NewProc("DispatchMessageW")
	countdownShowWindow          = windowUser32.NewProc("ShowWindow")
	countdownInvalidateRect      = windowUser32.NewProc("InvalidateRect")
	countdownBeginPaint          = windowUser32.NewProc("BeginPaint")
	countdownEndPaint            = windowUser32.NewProc("EndPaint")
	countdownFillRect            = windowUser32.NewProc("FillRect")
	countdownDrawTextW           = windowUser32.NewProc("DrawTextW")
	countdownSetWindowRgn        = windowUser32.NewProc("SetWindowRgn")
	countdownSetLayered          = windowUser32.NewProc("SetLayeredWindowAttributes")
	countdownSetDisplayAffinity  = windowUser32.NewProc("SetWindowDisplayAffinity")
	countdownMonitorFromPoint    = windowUser32.NewProc("MonitorFromPoint")
	countdownGetMonitorInfoW     = windowUser32.NewProc("GetMonitorInfoW")
	countdownGetDpiForWindow     = windowUser32.NewProc("GetDpiForWindow")
	countdownCreateFontW         = countdownGDI32.NewProc("CreateFontW")
	countdownCreateSolidBrush    = countdownGDI32.NewProc("CreateSolidBrush")
	countdownCreateRoundRectRgn  = countdownGDI32.NewProc("CreateRoundRectRgn")
	countdownSelectObject        = countdownGDI32.NewProc("SelectObject")
	countdownDeleteObject        = countdownGDI32.NewProc("DeleteObject")
	countdownSetTextColor        = countdownGDI32.NewProc("SetTextColor")
	countdownSetBkMode           = countdownGDI32.NewProc("SetBkMode")
	countdownWndProcCallback     = syscall.NewCallback(countdownWndProc)
	countdownRemaining, countDPI atomic.Int32
)

type countdownClass struct {
	Size, Style            uint32
	WndProc                uintptr
	ClsExtra, WndExtra     int32
	Instance, Icon, Cursor uintptr
	Background             uintptr
	MenuName, ClassName    *uint16
	IconSm                 uintptr
}

type countdownMessage struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}

type countdownPaint struct {
	HDC         uintptr
	Erase       int32
	Paint       windowRect
	Restore     int32
	IncUpdate   int32
	RGBReserved [32]byte
}

// Countdown is a small notice at the top of the screen. It never takes focus or
// clicks, so menus the user opens stay open, and it is left out of captures.
type Countdown struct {
	hwnd uintptr
	done chan struct{}
}

// ShowCountdown shows the notice on the monitor under the pointer.
func ShowCountdown(seconds int) (*Countdown, error) {
	countdownRemaining.Store(int32(seconds))
	c := &Countdown{done: make(chan struct{})}
	ready := make(chan error, 1)
	go c.run(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Countdown) Set(seconds int) {
	countdownRemaining.Store(int32(seconds))
	countdownInvalidateRect.Call(c.hwnd, 0, 1)
}

// Close returns after the notice has left the screen.
func (c *Countdown) Close() {
	countdownPostMessageW.Call(c.hwnd, countdownWMClose, 0, 0)
	<-c.done
}

func (c *Countdown) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(c.done)
	name, _ := xwindows.UTF16PtrFromString("InstantCaptureCountdown")
	class := countdownClass{WndProc: countdownWndProcCallback, ClassName: name}
	class.Size = uint32(unsafe.Sizeof(class))
	if atom, _, err := countdownRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); atom == 0 && err != xwindows.ERROR_CLASS_ALREADY_EXISTS {
		ready <- fmt.Errorf("register countdown class: %w", err)
		return
	}
	cursor := CursorPosition()
	monitor, _, _ := countdownMonitorFromPoint.Call(uintptr(uint32(int32(cursor.X)))|uintptr(uint32(int32(cursor.Y)))<<32, 2)
	info := struct {
		Size          uint32
		Monitor, Work windowRect
		Flags         uint32
	}{}
	info.Size = uint32(unsafe.Sizeof(info))
	countdownGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info)))
	hwnd, _, err := countdownCreateWindowExW.Call(countdownExStyle, uintptr(unsafe.Pointer(name)), 0, countdownPopup,
		uintptr(info.Work.Left), uintptr(info.Work.Top), 1, 1, 0, 0, 0, 0)
	if hwnd == 0 {
		ready <- fmt.Errorf("create countdown window: %w", err)
		return
	}
	c.hwnd = hwnd
	dpi, _, _ := countdownGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		dpi = 96
	}
	countDPI.Store(int32(dpi))
	width, height := countdownScale(countdownWidth), countdownScale(countdownHeight)
	x := (info.Work.Left + info.Work.Right - width) / 2
	y := info.Work.Top + countdownScale(24)
	coverSetWindowPos.Call(hwnd, coverTopmost, uintptr(x), uintptr(y), uintptr(width), uintptr(height), coverNoActivate)
	radius := uintptr(countdownScale(24))
	region, _, _ := countdownCreateRoundRectRgn.Call(0, 0, uintptr(width+1), uintptr(height+1), radius, radius)
	countdownSetWindowRgn.Call(hwnd, region, 0)
	countdownSetLayered.Call(hwnd, 0, 240, 2)
	countdownSetDisplayAffinity.Call(hwnd, 0x11) // WDA_EXCLUDEFROMCAPTURE
	countdownShowWindow.Call(hwnd, 4)            // SW_SHOWNOACTIVATE
	ready <- nil

	var message countdownMessage
	for {
		ret, _, _ := countdownGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if ret == 0 || int32(ret) == -1 {
			return
		}
		countdownDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
	}
}

func countdownScale(value int32) int32 { return value * countDPI.Load() / 96 }

func countdownWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case countdownWMPaint:
		paintCountdown(hwnd)
		return 0
	case countdownWMClose:
		countdownDestroyWindow.Call(hwnd)
		return 0
	case countdownWMDestroy:
		countdownPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := countdownDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func paintCountdown(hwnd uintptr) {
	var ps countdownPaint
	hdc, _, _ := countdownBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer countdownEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	width, height := countdownScale(countdownWidth), countdownScale(countdownHeight)
	all := windowRect{Right: width, Bottom: height}
	brush, _, _ := countdownCreateSolidBrush.Call(0x251D1B)
	countdownFillRect.Call(hdc, uintptr(unsafe.Pointer(&all)), brush)
	countdownDeleteObject.Call(brush)
	countdownSetBkMode.Call(hdc, 1)
	split := countdownScale(60)
	drawCountdownText(hdc, strconv.Itoa(int(countdownRemaining.Load())), 38, 600, 0xFFFFFF, windowRect{Top: countdownScale(6), Right: width, Bottom: split})
	drawCountdownText(hdc, "단축키를 다시 누르면 바로 찍습니다", 13, 400, 0xC4B9B4, windowRect{Top: split, Right: width, Bottom: height - countdownScale(8)})
}

func drawCountdownText(hdc uintptr, text string, size int32, weight, color uintptr, rect windowRect) {
	face, _ := xwindows.UTF16PtrFromString("Malgun Gothic")
	value, _ := xwindows.UTF16PtrFromString(text)
	font, _, _ := countdownCreateFontW.Call(uintptr(-countdownScale(size)), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)))
	previous, _, _ := countdownSelectObject.Call(hdc, font)
	countdownSetTextColor.Call(hdc, color)
	countdownDrawTextW.Call(hdc, uintptr(unsafe.Pointer(value)), ^uintptr(0), uintptr(unsafe.Pointer(&rect)), 0x25) // CENTER | VCENTER | SINGLELINE
	countdownSelectObject.Call(hdc, previous)
	countdownDeleteObject.Call(font)
}
