//go:build windows

package windows

import (
	"fmt"
	"image"
	"runtime"
	"sync/atomic"
	"unsafe"

	xwindows "golang.org/x/sys/windows"
)

const (
	outlineGreen = 0x58D130 // COLORREF of the green used to pick a region.
	outlineDark  = 0x251D1B
)

var (
	outlineGetDC            = windowUser32.NewProc("GetDC")
	outlineReleaseDC        = windowUser32.NewProc("ReleaseDC")
	outlineCreateRectRgn    = countdownGDI32.NewProc("CreateRectRgn")
	outlineCombineRgn       = countdownGDI32.NewProc("CombineRgn")
	outlineWndProcCallback  = xwindows.NewCallback(outlineWndProc)
	outlineCurrent          atomic.Pointer[outlineLabel]
	outlineBackgroundBrush  uintptr
	outlineClassInitialized atomic.Bool
)

type outlineLabel struct {
	hwnd uintptr
	dpi  int32
	text string
	rect image.Rectangle // Relative to the outline window.
}

// RegionOutline marks a screen area with a border, a light tint, and a label. It
// ignores the mouse, never takes focus, and is left out of captures.
type RegionOutline struct {
	fill, frame uintptr
	done        chan struct{}
}

func ShowRegionOutline(rect image.Rectangle, text string) (*RegionOutline, error) {
	o := &RegionOutline{done: make(chan struct{})}
	ready := make(chan error, 1)
	go o.run(rect, text, ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return o, nil
}

// Close returns after the outline has left the screen.
func (o *RegionOutline) Close() {
	countdownPostMessageW.Call(o.frame, countdownWMClose, 0, 0)
	<-o.done
}

func (o *RegionOutline) run(rect image.Rectangle, text string, ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(o.done)
	name, _ := xwindows.UTF16PtrFromString("InstantCaptureRegionOutline")
	if outlineClassInitialized.CompareAndSwap(false, true) {
		outlineBackgroundBrush, _, _ = countdownCreateSolidBrush.Call(outlineGreen)
		class := countdownClass{WndProc: outlineWndProcCallback, Background: outlineBackgroundBrush, ClassName: name}
		class.Size = uint32(unsafe.Sizeof(class))
		if atom, _, err := countdownRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
			outlineClassInitialized.Store(false)
			ready <- fmt.Errorf("register outline class: %w", err)
			return
		}
	}
	create := func(alpha uintptr) (uintptr, error) {
		hwnd, _, err := countdownCreateWindowExW.Call(countdownExStyle, uintptr(unsafe.Pointer(name)), 0, countdownPopup,
			uintptr(rect.Min.X), uintptr(rect.Min.Y), uintptr(rect.Dx()), uintptr(rect.Dy()), 0, 0, 0, 0)
		if hwnd == 0 {
			return 0, fmt.Errorf("create outline window: %w", err)
		}
		countdownSetLayered.Call(hwnd, 0, alpha, 2)
		countdownSetDisplayAffinity.Call(hwnd, 0x11) // WDA_EXCLUDEFROMCAPTURE
		return hwnd, nil
	}
	var err error
	if o.fill, err = create(44); err != nil {
		ready <- err
		return
	}
	defer countdownDestroyWindow.Call(o.fill)
	if o.frame, err = create(255); err != nil {
		ready <- err
		return
	}

	dpi, _, _ := countdownGetDpiForWindow.Call(o.frame)
	label := &outlineLabel{hwnd: o.frame, dpi: max(int32(dpi), 96), text: text}
	thickness := int(label.scale(3))
	window, inner, labelRect := outlineGeometry(rect, label.measure(), outlineWorkArea(rect), thickness)
	label.rect = labelRect.Sub(window.Min)
	outlineCurrent.Store(label)
	coverSetWindowPos.Call(o.frame, coverTopmost, uintptr(window.Min.X), uintptr(window.Min.Y), uintptr(window.Dx()), uintptr(window.Dy()), coverNoActivate)

	// The window has a hole where the region is, so only the border and the
	// label cover the screen.
	local := func(r image.Rectangle) uintptr {
		r = r.Sub(window.Min)
		region, _, _ := outlineCreateRectRgn.Call(uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Max.X), uintptr(r.Max.Y))
		return region
	}
	shape, hole, tag := local(rect), local(inner), local(labelRect)
	outlineCombineRgn.Call(shape, shape, hole, 4) // RGN_DIFF
	outlineCombineRgn.Call(shape, shape, tag, 2)  // RGN_OR
	countdownDeleteObject.Call(hole)
	countdownDeleteObject.Call(tag)
	countdownSetWindowRgn.Call(o.frame, shape, 0)
	countdownShowWindow.Call(o.fill, 4) // SW_SHOWNOACTIVATE
	countdownShowWindow.Call(o.frame, 4)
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

func outlineWorkArea(rect image.Rectangle) image.Rectangle {
	center := rect.Min.Add(rect.Size().Div(2))
	monitor, _, _ := countdownMonitorFromPoint.Call(uintptr(uint32(int32(center.X)))|uintptr(uint32(int32(center.Y)))<<32, 2)
	info := struct {
		Size          uint32
		Monitor, Work windowRect
		Flags         uint32
	}{}
	info.Size = uint32(unsafe.Sizeof(info))
	countdownGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info)))
	m := info.Monitor
	return image.Rect(int(m.Left), int(m.Top), int(m.Right), int(m.Bottom))
}

func (l *outlineLabel) scale(value int32) int32 { return value * l.dpi / 96 }

func (l *outlineLabel) withFont(hdc uintptr, draw func()) {
	face, _ := xwindows.UTF16PtrFromString("Malgun Gothic")
	font, _, _ := countdownCreateFontW.Call(uintptr(-l.scale(14)), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)))
	previous, _, _ := countdownSelectObject.Call(hdc, font)
	draw()
	countdownSelectObject.Call(hdc, previous)
	countdownDeleteObject.Call(font)
}

func (l *outlineLabel) measure() image.Point {
	hdc, _, _ := outlineGetDC.Call(0)
	defer outlineReleaseDC.Call(0, hdc)
	value, _ := xwindows.UTF16PtrFromString(l.text)
	var size windowRect
	l.withFont(hdc, func() {
		countdownDrawTextW.Call(hdc, uintptr(unsafe.Pointer(value)), ^uintptr(0), uintptr(unsafe.Pointer(&size)), 0x420) // CALCRECT | SINGLELINE
	})
	return image.Pt(int(size.Right+l.scale(24)), int(size.Bottom+l.scale(12)))
}

func outlineWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	label := outlineCurrent.Load()
	isFrame := label != nil && label.hwnd == hwnd
	switch message {
	case countdownWMPaint:
		if isFrame {
			label.paint()
			return 0
		}
	case countdownWMClose:
		countdownDestroyWindow.Call(hwnd)
		return 0
	case countdownWMDestroy:
		if isFrame {
			countdownPostQuitMessage.Call(0)
		}
		return 0
	}
	ret, _, _ := countdownDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func (l *outlineLabel) paint() {
	var ps countdownPaint
	hdc, _, _ := countdownBeginPaint.Call(l.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer countdownEndPaint.Call(l.hwnd, uintptr(unsafe.Pointer(&ps)))
	rect := windowRect{Left: int32(l.rect.Min.X), Top: int32(l.rect.Min.Y), Right: int32(l.rect.Max.X), Bottom: int32(l.rect.Max.Y)}
	brush, _, _ := countdownCreateSolidBrush.Call(outlineDark)
	countdownFillRect.Call(hdc, uintptr(unsafe.Pointer(&rect)), brush)
	countdownDeleteObject.Call(brush)
	countdownSetBkMode.Call(hdc, 1)
	countdownSetTextColor.Call(hdc, 0xFFFFFF)
	value, _ := xwindows.UTF16PtrFromString(l.text)
	l.withFont(hdc, func() {
		countdownDrawTextW.Call(hdc, uintptr(unsafe.Pointer(value)), ^uintptr(0), uintptr(unsafe.Pointer(&rect)), 0x25) // CENTER | VCENTER | SINGLELINE
	})
}

// CursorInWindow reports whether the pointer is within the window's bounds.
func CursorInWindow(title string) bool {
	hwnd, err := findWindowByTitle(title)
	if err != nil {
		return false
	}
	rect, ok := hwndWindowRect(hwnd)
	return ok && CursorPosition().In(rect)
}
