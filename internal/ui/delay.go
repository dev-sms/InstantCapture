package ui

import (
	"time"

	"gioui.org/app"

	platformwindows "instantcapture/internal/platform/windows"
)

// oneShotDelay is the wait of the "capture in 3 seconds" commands.
const oneShotDelay = 3

// beginDelayedCapture captures once after a wait, whatever the delay setting is.
func (u *windowUI) beginDelayedCapture(w *app.Window) {
	u.nextCaptureDelay = oneShotDelay
	u.beginCapture(w)
	u.nextCaptureDelay = 0
}

// captureDelaySeconds returns the wait for the capture being started.
func (u *windowUI) captureDelaySeconds(rememberRegion bool) int {
	if rememberRegion {
		return 0 // Picking a region to remember does not depend on what is open.
	}
	if u.nextCaptureDelay > 0 {
		return u.nextCaptureDelay
	}
	return u.appConfig.CaptureDelay
}

// skipCaptureDelay ends a running wait early and reports whether there was one.
func (u *windowUI) skipCaptureDelay() bool {
	if u.captureDelaySkip == nil {
		return false
	}
	select {
	case u.captureDelaySkip <- struct{}{}:
	default:
	}
	return true
}

type countdownNotice interface {
	Set(int)
	Close()
}

func showCountdownNotice(seconds int) countdownNotice {
	notice, err := platformwindows.ShowCountdown(seconds)
	if err != nil {
		return nil // The capture still happens on time.
	}
	return notice
}

// waitCaptureDelay gives the user time to open menus. The app window is hidden
// first so they can reach what is behind it.
func (u *windowUI) waitCaptureDelay(seconds int, skip <-chan struct{}) {
	if u.windowOps != nil {
		u.windowOps.wait()
	}
	hide, visible := u.hideWindow, u.windowVisible
	if hide == nil {
		hide = platformwindows.HideWindowByTitle
	}
	if visible == nil {
		visible = platformwindows.WindowVisibleByTitle
	}
	if visible(windowTitle) {
		_ = hide(windowTitle) // Reported when the capture itself hides the window.
	}
	var notice countdownNotice
	if u.showCountdown != nil {
		notice = u.showCountdown(seconds)
	}
	if notice != nil {
		defer notice.Close()
	}
	tick := u.delayTick
	if tick <= 0 {
		tick = time.Second
	}
	for left := seconds; left > 0; left-- {
		if notice != nil && left != seconds {
			notice.Set(left)
		}
		select {
		case <-skip:
			return
		case <-u.ctx.Done():
			return
		case <-time.After(tick):
		}
	}
}
