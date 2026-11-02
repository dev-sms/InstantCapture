//go:build windows

package exporter

import (
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfDIBV5      = 17
	gmemMoveable = 0x0002
)

var (
	clipboardUser32           = windows.NewLazySystemDLL("user32.dll")
	clipboardKernel32         = windows.NewLazySystemDLL("kernel32.dll")
	procOpenClipboard         = clipboardUser32.NewProc("OpenClipboard")
	procCloseClipboard        = clipboardUser32.NewProc("CloseClipboard")
	procEmptyClipboard        = clipboardUser32.NewProc("EmptyClipboard")
	procSetClipboardData      = clipboardUser32.NewProc("SetClipboardData")
	procRegisterClipboardFmtW = clipboardUser32.NewProc("RegisterClipboardFormatW")
	procGlobalAlloc           = clipboardKernel32.NewProc("GlobalAlloc")
	procGlobalLock            = clipboardKernel32.NewProc("GlobalLock")
	procGlobalUnlock          = clipboardKernel32.NewProc("GlobalUnlock")
	procGlobalFree            = clipboardKernel32.NewProc("GlobalFree")
	procRtlMoveMemory         = clipboardKernel32.NewProc("RtlMoveMemory")
)

func writeClipboard(payload clipboardPayload) error {
	name, err := windows.UTF16PtrFromString(payload.formatName)
	if err != nil {
		return err
	}
	format, _, err := procRegisterClipboardFmtW.Call(uintptr(unsafe.Pointer(name)))
	if format == 0 {
		return fmt.Errorf("register clipboard format %s: %w", payload.formatName, err)
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := openClipboard(); err != nil {
		return err
	}
	defer procCloseClipboard.Call()
	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("empty clipboard: %w", err)
	}
	if err := setClipboardGlobal(format, len(payload.encoded), func(w globalWriter) error {
		_, err := w.WriteAt(payload.encoded, 0)
		return err
	}); err != nil {
		return err
	}
	return setClipboardGlobal(cfDIBV5, dibV5Size(payload.pixels), func(w globalWriter) error {
		return writeDIBV5(w, payload.pixels)
	})
}

// Another process (clipboard managers, RDP) can hold the clipboard briefly.
func openClipboard() error {
	var lastErr error
	for range 20 {
		r, _, err := procOpenClipboard.Call(0)
		if r != 0 {
			return nil
		}
		lastErr = err
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("open clipboard: %w", lastErr)
}

func setClipboardGlobal(format uintptr, size int, fill func(globalWriter) error) error {
	handle, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(size))
	if handle == 0 {
		return fmt.Errorf("allocate clipboard memory: %w", err)
	}
	base, _, err := procGlobalLock.Call(handle)
	if base == 0 {
		procGlobalFree.Call(handle)
		return fmt.Errorf("lock clipboard memory: %w", err)
	}
	fillErr := fill(globalWriter{base: base, size: size})
	procGlobalUnlock.Call(handle)
	if fillErr != nil {
		procGlobalFree.Call(handle)
		return fillErr
	}
	if r, _, err := procSetClipboardData.Call(format, handle); r == 0 {
		procGlobalFree.Call(handle)
		return fmt.Errorf("set clipboard data: %w", err)
	}
	return nil
}

type globalWriter struct {
	base uintptr
	size int
}

func (w globalWriter) WriteAt(data []byte, offset int64) (int, error) {
	if offset < 0 || int(offset)+len(data) > w.size {
		return 0, fmt.Errorf("clipboard write out of range")
	}
	if len(data) > 0 {
		procRtlMoveMemory.Call(w.base+uintptr(offset), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	}
	return len(data), nil
}
