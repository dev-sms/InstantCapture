package ui

import (
	"image"
	"strings"
	"testing"

	"instantcapture/internal/config"
	"instantcapture/internal/workflow"
)

type fakeOutline struct{ open *int }

func (o fakeOutline) Close() { *o.open-- }

func newRegionPreviewUI(t *testing.T) (*windowUI, *int, *[]string) {
	t.Helper()
	open := 0
	var shown []string
	u := &windowUI{
		ctx:            t.Context(),
		captureResults: make(chan captureStartResult, 1),
		controller:     workflow.NewController(&uiFakeCapturer{displays: []image.Rectangle{image.Rect(0, 0, 1000, 800)}}),
		appConfig: config.Config{SavedRegions: []config.SavedRegionPreset{
			{ID: "a", Name: "영역 1", Region: config.ScreenRegionFromRect(image.Rect(10, 20, 310, 220))},
			{ID: "edge", Name: "영역 2", Region: config.ScreenRegionFromRect(image.Rect(900, 0, 1100, 100))},
			{ID: "gone", Name: "영역 3", Region: config.ScreenRegionFromRect(image.Rect(2000, 0, 2100, 100))},
		}},
		captureSnapshot: func() (workflow.CaptureSnapshot, error) {
			if open != 0 {
				t.Error("captured with the outline on screen")
			}
			return workflow.CaptureSnapshot{}, nil
		},
		hideWindow:    func(string) error { return nil },
		windowVisible: func(string) bool { return false },
		flushDesktop:  func() {},
	}
	u.showOutline = func(_ image.Rectangle, label string) regionOutline {
		open++
		shown = append(shown, label)
		return fakeOutline{&open}
	}
	return u, &open, &shown
}

func TestRegionPreviewShowsOneOutlineAtATime(t *testing.T) {
	u, open, shown := newRegionPreviewUI(t)
	u.previewSavedRegion("a")
	u.previewSavedRegion("a")
	if *open != 1 || len(*shown) != 1 || (*shown)[0] != "영역 1 · 300×200" {
		t.Fatalf("open=%d shown=%q", *open, *shown)
	}
	u.previewSavedRegion("edge")
	if *open != 1 || !strings.Contains((*shown)[1], "캡처할 수 없음") {
		t.Fatalf("open=%d shown=%q", *open, *shown)
	}
	u.previewSavedRegion("gone")
	if *open != 0 || len(*shown) != 2 || !strings.Contains(u.toastMessage, "영역 3") {
		t.Fatalf("open=%d shown=%q toast=%q", *open, *shown, u.toastMessage)
	}
	u.previewSavedRegion("")
	if *open != 0 {
		t.Fatal("outline left behind")
	}
}

func TestCaptureRemovesRegionPreview(t *testing.T) {
	u, open, _ := newRegionPreviewUI(t)
	u.previewSavedRegion("a")
	u.beginCaptureRequest(nil, "Region", false, false)
	<-u.captureResults
	if *open != 0 || u.previewedRegion != "" {
		t.Fatalf("open=%d previewed=%q", *open, u.previewedRegion)
	}
}
