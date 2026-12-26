package ui

import (
	"slices"
	"testing"
	"time"

	"instantcapture/internal/config"
	"instantcapture/internal/workflow"
)

type fakeNotice struct {
	shown  []int
	closed bool
}

func (n *fakeNotice) Set(seconds int) { n.shown = append(n.shown, seconds) }
func (n *fakeNotice) Close()          { n.closed = true }

func newDelayUI(t *testing.T, notice *fakeNotice, tick time.Duration) *windowUI {
	t.Helper()
	return &windowUI{
		ctx:            t.Context(),
		controller:     workflow.NewController(nil),
		appConfig:      config.Config{CaptureMode: "Region"},
		captureResults: make(chan captureStartResult, 1),
		hideWindow:     func(string) error { return nil },
		windowVisible:  func(string) bool { return false },
		flushDesktop:   func() {},
		delayTick:      tick,
		showCountdown:  func(seconds int) countdownNotice { notice.Set(seconds); return notice },
		captureSnapshot: func() (workflow.CaptureSnapshot, error) {
			if len(notice.shown) > 0 && !notice.closed {
				t.Error("captured while the countdown was on screen")
			}
			return workflow.CaptureSnapshot{}, nil
		},
	}
}

func TestDelayedCaptureCountsDownThenCaptures(t *testing.T) {
	notice := &fakeNotice{}
	u := newDelayUI(t, notice, time.Millisecond)
	u.beginDelayedCapture(nil)
	<-u.captureResults
	if want := []int{3, 2, 1}; !slices.Equal(notice.shown, want) {
		t.Fatalf("countdown = %v, want %v", notice.shown, want)
	}
	if u.nextCaptureDelay != 0 {
		t.Fatal("the next capture would be delayed too")
	}
}

func TestHotkeyDuringDelayCapturesNow(t *testing.T) {
	notice := &fakeNotice{}
	u := newDelayUI(t, notice, time.Hour)
	u.appConfig.CaptureDelay = 5
	u.beginCapture(nil)
	if !u.skipCaptureDelay() {
		t.Fatal("no delay to skip")
	}
	select {
	case <-u.captureResults:
	case <-time.After(5 * time.Second):
		t.Fatal("capture did not start")
	}
}

func TestCaptureWithoutDelayShowsNoCountdown(t *testing.T) {
	notice := &fakeNotice{}
	u := newDelayUI(t, notice, time.Hour)
	u.beginCapture(nil)
	<-u.captureResults
	if len(notice.shown) != 0 || u.skipCaptureDelay() {
		t.Fatalf("countdown = %v", notice.shown)
	}
	u.appConfig.CaptureDelay = 5
	if u.captureDelaySeconds(true) != 0 {
		t.Fatal("remembering a region should not wait")
	}
}

func TestHotkeyWithAltWarnsAboutMenus(t *testing.T) {
	for name, want := range map[string]bool{"Alt+D": true, "Ctrl+Alt+C": true, "Ctrl+Shift+C": false, "PrintScreen": false} {
		if got := hotkeyClosesMenus(name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}
