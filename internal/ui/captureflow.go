package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/app"

	"instantcapture/internal/config"
	"instantcapture/internal/nativeoverlay"
	"instantcapture/internal/overlay"
	platformwindows "instantcapture/internal/platform/windows"
	"instantcapture/internal/workflow"
)

func (u *windowUI) beginCapture(w *app.Window) {
	u.beginCaptureRequest(w, u.appConfig.CaptureMode, false, false)
}

func (u *windowUI) beginCaptureRequest(w *app.Window, mode string, rememberRegion, useSavedRegion bool) {
	if !u.commitTextEditing() {
		return
	}
	if u.overlayActive || u.captureActive {
		u.status = "이미 캡처가 진행 중입니다."
		return
	}

	if u.inplace.active {
		u.finishInplace(inplaceDone)
		if u.exports != nil {
			u.exports.wait()
			u.applyFinishedExports()
		}
		if u.inplace.active {
			return
		}
	}
	u.captureFromTray = u.trayHidden
	u.previewSavedRegion("")
	u.wasForeground = false
	u.releaseTransientImageCaches()
	u.imageLoadGeneration++
	u.imageLoadActive = false
	u.dragging = false
	// Keep the view, history, and pending auto-copy: canceling the capture
	// returns to the current edit.
	u.cancelCanvasGestures()
	u.captureActive = true
	u.suppressFocusLossUntil = time.Now().Add(10 * time.Second)
	u.status = "프로그램을 숨기고 화면을 캡처하는 중..."
	if rememberRegion || useSavedRegion {
		mode = "Region"
	}
	recentlyOnScreen := time.Since(u.leftScreenAt) < afterimageWindow
	delay := u.captureDelaySeconds(rememberRegion)
	var skip chan struct{}
	if delay > 0 {
		skip = make(chan struct{}, 1)
		recentlyOnScreen = true // The window and the countdown leave just before.
	}
	u.captureDelaySkip = skip
	go func() {
		if delay > 0 {
			u.waitCaptureDelay(delay, skip)
		}
		done := make(chan captureStartResult, 1)
		go func() {
			snapshot, err := u.captureSnapshotAfterHiding(recentlyOnScreen)
			var windowTargets []platformwindows.WindowTarget
			if err == nil && (mode == "Window" || mode == "Scroll") {
				windowTargets = platformwindows.VisibleWindowTargets(windowTitle)
			}
			done <- captureStartResult{mode: mode, rememberRegion: rememberRegion, useSavedRegion: useSavedRegion, snapshot: snapshot, windowTargets: windowTargets, err: err}
		}()
		select {
		case result := <-done:
			u.captureResults <- result
		case <-time.After(8 * time.Second):
			u.captureResults <- captureStartResult{mode: mode, rememberRegion: rememberRegion, useSavedRegion: useSavedRegion, err: fmt.Errorf("화면 캡처 시간이 초과되었습니다")}
		case <-u.ctx.Done():
			return
		}
		if w != nil {
			w.Invalidate()
		}
	}()
	if w != nil {
		w.Invalidate()
	}
}

// A window that just left the screen can still show for a few frames.
const afterimageWindow = time.Second

// captureSnapshotAfterHiding waits only if one of the app's windows is, or just
// was, on screen. Otherwise it captures at once, so short-lived things such as
// tooltips are still there.
func (u *windowUI) captureSnapshotAfterHiding(recentlyOnScreen bool) (workflow.CaptureSnapshot, error) {
	if u.windowOps != nil {
		u.windowOps.wait()
	}
	visible := u.windowVisible
	if visible == nil {
		visible = platformwindows.WindowVisibleByTitle
	}
	if !recentlyOnScreen && !visible(windowTitle) {
		return u.captureSnapshotExternal()
	}
	hide := u.hideWindow
	if hide == nil {
		hide = platformwindows.HideWindowByTitle
	}
	if err := hide(windowTitle); err != nil {
		return workflow.CaptureSnapshot{}, fmt.Errorf("프로그램 숨기기: %w", err)
	}
	deadline := time.Now().Add(750 * time.Millisecond)
	for visible(windowTitle) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if visible(windowTitle) {
		return workflow.CaptureSnapshot{}, fmt.Errorf("프로그램 창이 숨겨지지 않았습니다")
	}
	flush := u.flushDesktop
	if flush == nil {
		flush = platformwindows.FlushDesktopComposition
	}
	flush()
	time.Sleep(u.hideSettle)
	return u.captureSnapshotExternal()
}

func (u *windowUI) captureSnapshotExternal() (workflow.CaptureSnapshot, error) {
	if u.captureSnapshot != nil {
		return u.captureSnapshot()
	}
	return workflow.CaptureScreen(u.controller.Capturer)
}

func (u *windowUI) handleCaptureStartResult(result captureStartResult, w *app.Window) {
	u.captureActive = false
	u.captureDelaySkip = nil
	if result.err != nil {
		u.status = "캡처 실패: " + result.err.Error()
		u.restoreFromTray(w)
		u.schedulePostCaptureMemoryCleanup()
		return
	}
	u.trayHidden = true
	if err := u.controller.BeginCaptureFromSnapshot(result.snapshot); err != nil {
		u.status = "캡처 실패: " + err.Error()
		u.restoreFromTray(w)
		u.schedulePostCaptureMemoryCleanup()
		return
	}
	if screen, ok := u.controller.FullScreenImage.(*image.RGBA); ok {
		u.capturedScreen = capturedScreen{img: screen, virtual: u.controller.VirtualScreen, displays: result.snapshot.Displays, dimAlpha: selectionDimAlpha(result.mode)}
	}
	if result.useSavedRegion {
		preset, ok := u.activeSavedRegion()
		if !ok {
			u.status = "활성화된 저장 좌표가 없습니다."
			u.discardCapture()
			u.restoreFromTray(w)
			u.schedulePostCaptureMemoryCleanup()
			return
		}
		screenRect := preset.Region.Rect()
		if _, ok := savedRegionImageRect(screenRect, u.controller.VirtualScreen, result.snapshot.Displays); !ok {
			u.status = "저장된 캡처 좌표가 현재 화면 범위를 벗어났습니다."
			u.discardCapture()
			u.restoreFromTray(w)
			u.showToast(u.status)
			u.schedulePostCaptureMemoryCleanup()
			return
		}
		if err := u.controller.CommitScreenSelection(screenRect); err != nil {
			u.status = "저장 좌표 캡처 실패: " + err.Error()
			u.discardCapture()
			u.restoreFromTray(w)
			u.schedulePostCaptureMemoryCleanup()
			return
		}
		u.completeCapturedImage(w, fmt.Sprintf("%s %dx%d 캡처", preset.Name, u.controller.OutputSize().X, u.controller.OutputSize().Y))
		u.schedulePostCaptureMemoryCleanup()
		return
	}

	mode := result.mode
	switch mode {
	case "Fullscreen":
		monitor := currentMonitorRect(u.controller.VirtualScreen, result.snapshot.Displays)
		if err := u.controller.CommitScreenSelection(monitor); err != nil {
			u.status = "전체화면 캡처 실패: " + err.Error()
			u.discardCapture()
			u.restoreFromTray(w)
			u.schedulePostCaptureMemoryCleanup()
			return
		}
		size := u.controller.OutputSize()
		u.completeCapturedImage(w, fmt.Sprintf("%dx%d 모니터 캡처", size.X, size.Y))
		u.schedulePostCaptureMemoryCleanup()
		return
	case "Freeform":
		u.status = "자유형 모드: 대상 영역 둘레를 드래그하세요."
	case "Window":
		u.status = "창 모드: 창 위에 마우스를 올리고 클릭하세요."
		if len(result.windowTargets) == 0 {
			u.status = "창 모드: 선택할 수 있는 창이 없습니다."
			u.discardCapture()
			u.restoreFromTray(w)
			u.schedulePostCaptureMemoryCleanup()
			return
		}
	case "Scroll":
		u.status = "스크롤 모드: 자동으로 이어서 캡처할 영역을 창 안에서 드래그하세요."
		if len(result.windowTargets) == 0 {
			u.status = "스크롤 모드: 선택할 수 있는 창이 없습니다."
			u.discardCapture()
			u.restoreFromTray(w)
			u.schedulePostCaptureMemoryCleanup()
			return
		}
	default:
		u.status = fmt.Sprintf("오버레이에서 영역을 드래그하세요. 가상 화면: %v", u.controller.VirtualScreen)
	}

	u.overlayActive = true

	img := u.controller.FullScreenImage
	virtualScreen := u.controller.VirtualScreen
	dimAlpha := selectionDimAlpha(mode)
	var windowRects []image.Rectangle
	var windowRegions []overlay.WindowRegion
	if mode == "Window" || mode == "Scroll" {
		windowTargets := result.windowTargets
		u.windowTargets = windowTargets
		windowRects = make([]image.Rectangle, 0, len(windowTargets))
		windowRegions = make([]overlay.WindowRegion, 0, len(windowTargets))
		for _, target := range windowTargets {
			windowRects = append(windowRects, target.Rect)
			visibleRects := target.VisibleRects
			if len(visibleRects) == 0 {
				visibleRects = []image.Rectangle{target.Rect}
			}
			windowRegions = append(windowRegions, overlay.WindowRegion{Handle: target.Handle, Rect: target.Rect, VisibleRects: visibleRects})
		}
	} else {
		u.windowTargets = nil
	}
	go func() {
		selectionColor := color.NRGBA{R: 255, G: 64, B: 64, A: 255}
		hint := ""
		if result.rememberRegion {
			selectionColor = color.NRGBA{R: 48, G: 209, B: 88, A: 255}
			hint = "좌표로 기억할 영역을 드래그하세요. Esc 또는 우클릭으로 취소합니다."
		}
		selection, ok, err := nativeoverlay.SelectDetailed(u.ctx, img, overlay.Options{
			VirtualScreen:  virtualScreen,
			Displays:       append([]image.Rectangle(nil), result.snapshot.Displays...),
			TopMostHint:    true,
			DimAlpha:       dimAlpha,
			CaptureMode:    mode,
			WindowRects:    windowRects,
			WindowRegions:  windowRegions,
			LiveBackground: mode == "Scroll",
			SelectionColor: selectionColor,
			Hint:           hint,
		})
		u.overlayResults <- overlayResult{mode: mode, rememberRegion: result.rememberRegion, selection: selection, ok: ok, err: err}
		if w != nil {
			w.Invalidate()
		}
	}()

	if w != nil {
		w.Invalidate()
	}
}

func selectionDimAlpha(mode string) uint8 {
	if mode == "Window" || mode == "Scroll" {
		return 130
	}
	return 80
}

func savedRegionImageRect(screenRect, virtualScreen image.Rectangle, displays []image.Rectangle) (image.Rectangle, bool) {
	screenRect = screenRect.Canon()
	if screenRect.Empty() || !screenRect.Intersect(virtualScreen).Eq(screenRect) || !rectangleCoveredByDisplays(screenRect, displays) {
		return image.Rectangle{}, false
	}
	return screenRect.Sub(virtualScreen.Min), true
}

func rectangleCoveredByDisplays(rect image.Rectangle, displays []image.Rectangle) bool {
	remaining := []image.Rectangle{rect}
	for _, display := range displays {
		next := make([]image.Rectangle, 0, len(remaining)*4)
		for _, candidate := range remaining {
			intersection := candidate.Intersect(display)
			if intersection.Empty() {
				next = append(next, candidate)
				continue
			}
			for _, fragment := range []image.Rectangle{
				image.Rect(candidate.Min.X, candidate.Min.Y, candidate.Max.X, intersection.Min.Y),
				image.Rect(candidate.Min.X, intersection.Max.Y, candidate.Max.X, candidate.Max.Y),
				image.Rect(candidate.Min.X, intersection.Min.Y, intersection.Min.X, intersection.Max.Y),
				image.Rect(intersection.Max.X, intersection.Min.Y, candidate.Max.X, intersection.Max.Y),
			} {
				if !fragment.Empty() {
					next = append(next, fragment)
				}
			}
		}
		remaining = next
		if len(remaining) == 0 {
			return true
		}
	}
	return false
}

func (u *windowUI) handleOverlayResult(result overlayResult, w *app.Window) {
	defer u.schedulePostCaptureMemoryCleanup()
	u.overlayActive = false
	u.leftScreenAt = time.Now()
	u.dragging = false
	if result.err != nil {
		u.status = "오버레이 오류: " + result.err.Error()
		u.discardCapture()
		u.restoreFromTray(w)
		return
	}
	if !result.ok && result.selection.OpenEditor && !result.rememberRegion {
		u.discardCapture()
		u.status = "편집창을 열었습니다."
		if u.filmstrip != nil && u.controller.Mode == workflow.ModeIdle {
			// Nothing to edit, so show earlier captures to pick from.
			u.filmstrip.expanded = true
			u.requestFilmstripRefresh()
		}
		u.restoreFromTray(w)
		return
	}
	if !result.ok {
		u.status = "선택을 취소했습니다. 언제든 다시 캡처할 수 있습니다."
		u.cancelCapture(w)
		return
	}
	if result.rememberRegion {
		screenRect := result.selection.Rect.Add(u.controller.VirtualScreen.Min)
		if screenRect.Empty() {
			u.status = "기억할 좌표가 비어 있습니다."
			u.discardCapture()
			u.restoreFromTray(w)
			return
		}
		preset := config.SavedRegionPreset{
			ID:     fmt.Sprintf("region-%d", time.Now().UnixNano()),
			Name:   nextSavedRegionName(u.appConfig.SavedRegions),
			Region: config.ScreenRegionFromRect(screenRect),
		}
		u.appConfig.SavedRegions = append(u.appConfig.SavedRegions, preset)
		u.appConfig.ActiveSavedRegionID = preset.ID
		u.appConfig.SavedRegionEnabled = true
		u.discardCapture()
		u.restoreFromTray(w)
		u.ensureSavedRegionButtons()
		u.saveConfigStatus("캡처 좌표를 추가했습니다: " + preset.Name + " · " + savedRegionLabel(preset.Region))
		u.showSettings = true
		u.startRegionRename(preset)
		return
	}
	var err error
	if result.mode == "Window" {
		err = u.commitWindowSelection(result.selection.Rect)
	} else if result.mode == "Scroll" {
		// Stay in the selection state until the scroll result arrives; its
		// coordinates are relative to this capture's virtual screen.
		u.controller.ReleaseFullScreenImage()
		u.capturedScreen = capturedScreen{}
		u.startScrollCapture(result.selection, w)
		return
	} else if len(result.selection.Polygon) >= 3 {
		err = u.controller.CommitFreeformSelection(result.selection.Rect, result.selection.Polygon)
	} else {
		err = u.controller.CommitImageSelection(result.selection.Rect)
	}
	if err != nil {
		u.status = "선택 실패: " + err.Error()
		u.discardCapture()
		u.restoreFromTray(w)
		return
	}
	size := u.controller.OutputSize()
	u.completeCapturedImage(w, fmt.Sprintf("%dx%d 캡처", size.X, size.Y))
}

func nextSavedRegionName(regions []config.SavedRegionPreset) string {
	used := make(map[string]bool, len(regions))
	for _, preset := range regions {
		used[preset.Name] = true
	}
	for number := 1; ; number++ {
		name := fmt.Sprintf("영역 %d", number)
		if !used[name] {
			return name
		}
	}
}

func (u *windowUI) discardCapture() {
	u.capturedScreen = capturedScreen{}
	u.controller.DiscardSelectionCapture()
}

// cancelCapture ends a capture the user backed out of. A capture started while
// the window was in the tray leaves it there.
func (u *windowUI) cancelCapture(w *app.Window) {
	u.discardCapture()
	if u.captureFromTray {
		u.trayHidden = true
		return
	}
	u.restoreFromTray(w)
}

func (u *windowUI) completeCapturedImage(w *app.Window, label string) {
	screen := u.capturedScreen
	u.capturedScreen = capturedScreen{}
	u.suspendEditView()
	u.resetCanvasView()
	u.clearEditHistory()
	u.autoCopyPending = false
	u.forgetImageSource()
	switch {
	case u.appConfig.QuickCopy:
		u.finishHiddenCapture(w, label, false)
	case u.appConfig.AfterCapture == config.AfterCaptureHidden:
		u.finishHiddenCapture(w, label, u.appConfig.AutoSave)
	case u.appConfig.AfterCapture == config.AfterCaptureInplace && u.beginInplace(screen, label):
		u.invalidate(w)
	default:
		u.keepCapture()
		u.restoreFromTray(w)
		u.finishCaptureReadyWithInitialCopy(label + "를 편집 중입니다.")
		u.autoSaveCurrentImage()
	}
}

func (u *windowUI) finishHiddenCapture(w *app.Window, label string, save bool) {
	copyErr := u.copyImageToClipboard()
	var savePath string
	var saveErr error
	if save {
		savePath, saveErr = u.controller.SaveOriginalPNG(u.configuredSaveDir())
		if saveErr == nil {
			u.requestFilmstripRefresh()
		}
	}
	title := "캡처 완료"
	message := label + "를 클립보드에 복사했습니다."
	if u.appConfig.QuickCopy {
		message = label + "를 복사만 했습니다. 파일로 저장하지 않았습니다."
	}
	if savePath != "" {
		message = label + "를 복사하고 " + filepath.Base(savePath) + "로 저장했습니다."
	}
	if copyErr != nil || saveErr != nil {
		title = "캡처 후 처리 실패"
		parts := make([]string, 0, 2)
		if copyErr != nil {
			parts = append(parts, "클립보드: "+copyErr.Error())
		}
		if saveErr != nil {
			parts = append(parts, "자동 저장: "+saveErr.Error())
		}
		message = strings.Join(parts, " · ")
	}
	u.status = title + ": " + message
	if copyErr != nil && savePath == "" {
		if u.notify != nil {
			_ = u.notify(title, message)
		}
		u.status += " (결과를 보존하기 위해 편집 화면을 열었습니다.)"
		u.keepCapture()
		u.restoreFromTray(w)
		u.showToast(u.status)
		return
	}
	if u.notify == nil {
		u.status += " (트레이 알림을 사용할 수 없어 편집 화면을 열었습니다.)"
		u.keepCapture()
		u.restoreFromTray(w)
		u.showToast(u.status)
		return
	}
	if err := u.notify(title, message); err != nil {
		u.status += " (알림 실패로 편집 화면을 열었습니다: " + err.Error() + ")"
		u.keepCapture()
		u.restoreFromTray(w)
		u.showToast(u.status)
		return
	}
	u.endCapture()
	u.trayHidden = true
}

func (u *windowUI) commitWindowSelection(imageRect image.Rectangle) error {
	screenRect := imageRect.Add(u.controller.VirtualScreen.Min)
	target, ok := u.findWindowTarget(screenRect)
	if ok {
		if img, err := platformwindows.CaptureWindowTarget(target); err == nil {
			return u.controller.CommitExternalImage(target.Rect, img)
		}
	}
	return u.controller.CommitScreenCapture(screenRect)
}

func (u *windowUI) startScrollCapture(selection nativeoverlay.Selection, w *app.Window) {
	screenRect := selection.Rect.Add(u.controller.VirtualScreen.Min)
	target, ok := u.findWindowTarget(screenRect)
	if !ok {
		u.status = "스크롤 대상을 찾지 못했습니다."
		u.showToastDetail("스크롤 캡처 실패", u.status)
		u.discardCapture()
		u.restoreFromTray(w)
		return
	}
	u.captureActive = true
	u.status = "스크롤 캡처 진행 중... Esc를 누르면 취소합니다."
	if u.notify != nil {
		// The main window is hidden, so the tray is the only place to say this.
		_ = u.notify("스크롤 캡처 중", "Esc를 누르면 취소하고 원래 위치로 돌아갑니다.")
	}
	rangeRequest, hasRange := scrollCaptureRangeFromSelection(selection, u.controller.VirtualScreen.Min)
	if !hasRange && !selection.Rect.Empty() {
		selectedScreen := selection.Rect.Add(u.controller.VirtualScreen.Min).Intersect(target.Rect)
		if !selectedScreen.Empty() {
			local := selectedScreen.Sub(target.Rect.Min)
			rangeRequest = platformwindows.ScrollCaptureRange{
				Crop:               local,
				View:               local,
				InitialScrollPoint: local.Min.Add(local.Size().Div(2)),
			}
			hasRange = true
		}
	}
	go func() {
		var img image.Image
		var err error
		resultRect := image.Rectangle{}
		if hasRange {
			img, err = platformwindows.CaptureScrollRange(target, rangeRequest)
			resultRect = image.Rectangle{Min: target.Rect.Min.Add(rangeRequest.Crop.Min), Max: target.Rect.Min.Add(rangeRequest.Crop.Max)}
		} else {
			img, err = platformwindows.CaptureScrollTarget(target)
		}
		u.scrollResults <- scrollCaptureResult{target: target, img: img, screenRect: resultRect, err: err}
		w.Invalidate()
	}()
}

func scrollCaptureRangeFromSelection(selection nativeoverlay.Selection, virtualMin image.Point) (platformwindows.ScrollCaptureRange, bool) {
	if selection.ScrollRange == nil || selection.ScrollRange.CropRect.Empty() || selection.ScrollRange.WindowRect.Empty() {
		return platformwindows.ScrollCaptureRange{}, false
	}
	windowRect := selection.ScrollRange.WindowRect.Add(virtualMin)
	cropRect := selection.ScrollRange.CropRect.Add(virtualMin)
	viewRect := selection.ScrollRange.ViewRect.Add(virtualMin)
	crop := image.Rectangle{
		Min: image.Pt(cropRect.Min.X-windowRect.Min.X, cropRect.Min.Y-windowRect.Min.Y),
		Max: image.Pt(cropRect.Max.X-windowRect.Min.X, cropRect.Max.Y-windowRect.Min.Y),
	}.Canon()
	view := image.Rectangle{
		Min: image.Pt(viewRect.Min.X-windowRect.Min.X, viewRect.Min.Y-windowRect.Min.Y),
		Max: image.Pt(viewRect.Max.X-windowRect.Min.X, viewRect.Max.Y-windowRect.Min.Y),
	}.Canon()
	if crop.Empty() {
		return platformwindows.ScrollCaptureRange{}, false
	}
	initialPoint := selection.ScrollRange.InitialScrollPoint.Add(virtualMin).Sub(windowRect.Min)
	return platformwindows.ScrollCaptureRange{
		Crop:                 crop,
		View:                 view,
		ScrollSteps:          selection.ScrollRange.ScrollSteps,
		ScrollPixels:         selection.ScrollRange.ScrollPixels,
		InitialScrollPercent: selection.ScrollRange.InitialScrollPercent,
		InitialScrollPoint:   initialPoint,
		InitialWheelUnits:    selection.ScrollRange.InitialWheelUnits,
	}, true
}

func (u *windowUI) handleScrollCaptureResult(result scrollCaptureResult, w *app.Window) {
	u.captureActive = false
	if errors.Is(result.err, platformwindows.ErrScrollCanceled) {
		u.cancelCapture(w)
		u.status = "스크롤 캡처를 취소했습니다."
		u.showToast(u.status)
		return
	}
	if result.err != nil {
		u.discardCapture()
		u.restoreFromTray(w)
		u.status = "스크롤 캡처 실패: " + result.err.Error()
		u.showToastDetail("스크롤 캡처 실패", result.err.Error())
		return
	}
	if result.img == nil || result.img.Bounds().Empty() {
		u.discardCapture()
		u.restoreFromTray(w)
		u.status = "스크롤 캡처 실패: 빈 이미지입니다."
		u.showToastDetail("스크롤 캡처 실패", "빈 이미지")
		return
	}
	screenRect := result.screenRect
	if screenRect.Empty() {
		screenRect = scrollExternalRect(result.target, result.img)
	} else {
		screenRect.Max = screenRect.Min.Add(result.img.Bounds().Size())
	}
	if err := u.controller.CommitExternalImage(screenRect, result.img); err != nil {
		u.discardCapture()
		u.restoreFromTray(w)
		u.status = "스크롤 캡처 실패: " + err.Error()
		u.showToastDetail("스크롤 캡처 실패", err.Error())
		return
	}
	size := u.controller.OutputSize()
	u.completeCapturedImage(w, fmt.Sprintf("%dx%d 스크롤 캡처", size.X, size.Y))
	u.schedulePostCaptureMemoryCleanup()
}

func scrollExternalRect(target platformwindows.WindowTarget, img image.Image) image.Rectangle {
	bounds := img.Bounds()
	return image.Rectangle{Min: target.Rect.Min, Max: target.Rect.Min.Add(bounds.Size())}
}

func (u *windowUI) findWindowTarget(screenRect image.Rectangle) (platformwindows.WindowTarget, bool) {
	for _, target := range u.windowTargets {
		if target.Rect.Eq(screenRect) {
			return target, true
		}
	}
	best := platformwindows.WindowTarget{}
	bestArea := 0
	for _, target := range u.windowTargets {
		intersection := target.Rect.Intersect(screenRect)
		area := intersection.Dx() * intersection.Dy()
		if area > bestArea {
			best = target
			bestArea = area
		}
	}
	return best, bestArea > 0
}

func currentMonitorRect(fallback image.Rectangle, displays []image.Rectangle) image.Rectangle {
	cursor := platformwindows.CursorPosition()
	for _, display := range displays {
		if cursor.In(display) {
			return display
		}
	}
	if len(displays) > 0 {
		return displays[0]
	}
	return fallback
}
