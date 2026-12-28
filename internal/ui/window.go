package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"instantcapture/internal/capture"
	"instantcapture/internal/config"
	"instantcapture/internal/editor"
	"instantcapture/internal/hotkey"
	"instantcapture/internal/nativeoverlay"
	platformwindows "instantcapture/internal/platform/windows"
	"instantcapture/internal/tray"
	"instantcapture/internal/workflow"
)

const windowTitle = "InstantCapture"

const (
	minCanvasZoom             = 0.005
	maxCanvasZoom             = 64.0
	canvasFitMargin           = 40
	cropHandleScreenTolerance = 4
	maxHotkeyCaptureKeys      = 3
	maxEditorImageFileBytes   = 256 << 20
	maxEditorImagePixels      = 64_000_000
	toastBriefDuration        = 1800 * time.Millisecond
	toastDetailDuration       = 2400 * time.Millisecond
	toastErrorDuration        = 3500 * time.Millisecond
	textBackgroundTranslucent = 128
	focusLossGrace            = 2 * time.Second
	memoryReleaseDelay        = 250 * time.Millisecond
	// How long a hidden window can still be seen: a frame or two, or the whole
	// fade-out when Windows would not turn the animation off.
	plainHideSettle    = 30 * time.Millisecond
	animatedHideSettle = 260 * time.Millisecond
)

type cropHandle uint8

const (
	cropHandleNone cropHandle = 0
	cropHandleLeft cropHandle = 1 << iota
	cropHandleRight
	cropHandleTop
	cropHandleBottom
)

type textTransformMode uint8

const (
	textTransformNone textTransformMode = iota
	textTransformMove
	textTransformResize
)

type textHandleGeometry struct {
	Visual image.Rectangle
	Hit    image.Rectangle
}

type textEditSnapshot struct {
	Text           string
	Runs           []editor.TextRun
	Style          editor.TextStyle
	Rect           editor.Rect
	SelectionStart int
	SelectionEnd   int
}

type inputTag struct {
	// Pointers to zero-size fields may be equal, which would merge event tags.
	//lint:ignore U1000 gives every tag its own address
	id byte
}

type cropMagnifier struct {
	Source      image.Rectangle
	Destination image.Rectangle
	Target      image.Point
}

type cropMagnifierFrame struct {
	Image        paint.ImageOp
	SourcePoint  image.Point
	SourceBounds image.Rectangle
	PointerView  image.Point
	Visible      bool
}

type uiEditHistoryKind uint8

const (
	uiEditHistoryController uiEditHistoryKind = iota
	uiEditHistoryCanvasView
)

type canvasViewState struct {
	Zoom       float64
	Pan        image.Point
	SourceSize image.Point
}

type uiEditHistoryEntry struct {
	Kind uiEditHistoryKind
	From canvasViewState
	To   canvasViewState
}

type overlayResult struct {
	mode           string
	rememberRegion bool
	selection      nativeoverlay.Selection
	ok             bool
	err            error
}

type captureStartResult struct {
	mode           string
	rememberRegion bool
	useSavedRegion bool
	snapshot       workflow.CaptureSnapshot
	windowTargets  []platformwindows.WindowTarget
	err            error
}

type scrollCaptureResult struct {
	target     platformwindows.WindowTarget
	img        image.Image
	screenRect image.Rectangle
	err        error
}

type imageLoadResult struct {
	generation  uint64
	path        string
	displayName string
	img         image.Image
	err         error
}

type imageDropSetupResult struct {
	target io.Closer
	err    error
}

type saveDirBrowseResult struct {
	dir string
	ok  bool
	err error
}

type mosaicHoverCacheKey struct {
	controller      *workflow.Controller
	point           editor.Point
	width           float64
	blockSize       int
	previewRevision uint64
}

type textPreviewCache struct {
	base       *image.RGBA
	baseOp     paint.ImageOp
	layer      *image.RGBA
	layerOp    paint.ImageOp
	layerKey   editor.RenderCommand
	layerView  textLayerView
	layerValid bool
}

type windowEventItem struct {
	event event.Event
	ack   chan struct{}
}

type windowUI struct {
	controller    *workflow.Controller
	theme         *material.Theme
	ctx           context.Context
	defaultShaper *text.Shaper
	shaperFont    editor.TextFontFamily
	shaperBold    bool

	newCaptureButton          widget.Clickable
	loadImageButton           widget.Clickable
	emptyCaptureButton        widget.Clickable
	emptyLoadImageButton      widget.Clickable
	penButton                 widget.Clickable
	penModeButton             widget.Clickable
	rectButton                widget.Clickable
	arrowButton               widget.Clickable
	mosaicButton              widget.Clickable
	mosaicModeButton          widget.Clickable
	highlightButton           widget.Clickable
	highlightModeButton       widget.Clickable
	textButton                widget.Clickable
	textBoldButton            widget.Clickable
	textAlignButton           widget.Clickable
	textColorButton           widget.Clickable
	textBackgroundButton      widget.Clickable
	textBackgroundColorButton widget.Clickable
	textBackgroundAlphaButton widget.Clickable
	textBorderButton          widget.Clickable
	textBorderColorButton     widget.Clickable
	textFontButton            widget.Clickable
	textFontItems             [5]widget.Clickable
	textSizeEditor            widget.Editor
	outputBorderButton        widget.Clickable
	copyButton                widget.Clickable
	saveButton                widget.Clickable
	settingsButton            widget.Clickable
	settingsCloseButton       widget.Clickable
	captureModeButton         widget.Clickable
	captureModeItems          [5]widget.Clickable
	hotkeyButton              widget.Clickable
	hotkeyActionButton        widget.Clickable
	rememberRegionButton      widget.Clickable
	savedRegionButton         widget.Clickable
	savedRegionSelectButtons  []widget.Clickable
	savedRegionDeleteButtons  []widget.Clickable
	savedRegionRenameButtons  []widget.Clickable
	regionRename              regionRename
	afterCaptureButtons       [3]widget.Clickable
	quickCopyButton           widget.Clickable
	hideMinButton             widget.Clickable
	hideFocusButton           widget.Clickable
	autoSaveButton            widget.Clickable
	saveDirEditor             widget.Editor
	saveDirApplyButton        widget.Clickable
	saveDirBrowseButton       widget.Clickable
	strokePickerButton        widget.Clickable
	borderPickerButton        widget.Clickable
	highlightPickerButton     widget.Clickable
	textColorDefaultButton    widget.Clickable
	picker                    colorPicker
	editBar                   editBar
	textFontDefaultButtons    [5]widget.Clickable
	textSizeSlider            widget.Float
	strokeWidthSlider         widget.Float
	borderWidthSlider         widget.Float
	highlightWidthSlider      widget.Float
	highlightAlphaSlider      widget.Float
	mosaicBlockSizeSlider     widget.Float
	mosaicWidthSlider         widget.Float
	settingsList              widget.List
	strokeSettingsDirty       bool
	borderSettingsDirty       bool
	highlightSettingsDirty    bool
	mosaicSettingsDirty       bool
	textSettingsDirty         bool
	colorPickerOpen           bool
	colorPickerTarget         string
	saveDirInitialized        bool

	canvasTag           inputTag
	keyTag              inputTag
	colorPickerBlockTag inputTag
	settingsBlockTag    inputTag
	textMoveTag         inputTag
	textResizeTag       inputTag
	textCaretTag        inputTag

	status                  string
	toastTitle              string
	toastMessage            string
	toastUntil              time.Time
	autoCopyPending         bool
	appConfig               config.Config
	configPath              string
	showSettings            bool
	showModeDropdown        bool
	hotkeyCaptureMode       bool
	hotkeyCapturePressed    []string
	hotkeyCaptureEventKeys  []string
	hotkeyCaptureNativeKeys []string
	hotkeyCaptureCandidate  hotkey.Binding
	hotkeyCaptureHasValue   bool
	hotkeyCapturePeak       []string
	hotkeyCaptureInvalid    bool
	hotkeyCaptureSuppressed atomic.Bool
	hotkeyEvents            chan struct{}
	registrar               *hotkey.GlobalRegistrar
	captureHotkey           func()
	rebindHotkey            func(hotkey.Binding, func()) error
	reregisterHotkey        func() error
	snippingUsesKey         func() bool
	setSnippingUsesKey      func(bool) error
	takePrintScreenButton   widget.Clickable
	saveConfig              func(config.Config) error
	copyImage               func() error
	exports                 *taskQueue
	windowOps               *taskQueue
	coverScreen             func(image.Rectangle) error
	uncoverScreen           func(bool) error
	setTrayQuickCopy        func(bool)
	inplace                 inplaceState
	capturedScreen          capturedScreen
	suspendedView           *editView
	captureFromTray         bool
	copyFormat              copyFormatState
	trayHidden              bool
	hasFocused              bool
	wasForeground           bool
	wasOpen                 bool
	leftScreenAt            time.Time
	hideSettle              time.Duration
	nextCaptureDelay        int
	captureDelaySkip        chan struct{}
	delayTick               time.Duration
	showOutline             func(image.Rectangle, string) regionOutline
	outline                 regionOutline
	previewedRegion         string
	hoveredRegion           string
	showCountdown           func(int) countdownNotice
	delayedCaptureButton    widget.Clickable
	captureDelayButtons     [len(captureDelayOptions)]widget.Clickable
	trayAvailable           bool
	suppressFocusLossUntil  time.Time
	hideToTrayOnEscape      func()

	overlayActive           bool
	overlayResults          chan overlayResult
	captureActive           bool
	captureResults          chan captureStartResult
	scrollResults           chan scrollCaptureResult
	imageLoadActive         bool
	imageLoadGeneration     uint64
	imageLoadResults        chan imageLoadResult
	pendingCapture          bool
	pendingUseSavedRegion   bool
	pendingImageLoadPath    string
	saveDirBrowseActive     bool
	saveDirBrowseResults    chan saveDirBrowseResult
	dropHover               bool
	readClipboardImage      func() ([]byte, error)
	pickFolderPath          func(string, string) (string, bool, error)
	pickImageSavePath       func(string) (string, bool, error)
	restoreWindow           func(string) error
	hideWindow              func(string) error
	windowVisible           func(string) bool
	flushDesktop            func()
	captureSnapshot         func() (workflow.CaptureSnapshot, error)
	sourceImagePath         string
	fileDropEvents          chan platformwindows.FileDropEvent
	imageDropSetupResults   chan imageDropSetupResult
	imageDropTarget         io.Closer
	imageDropAttempted      bool
	registerImageDropTarget func(*app.Window, uintptr, chan<- platformwindows.FileDropEvent) (io.Closer, error)
	freeOSMemory            func()
	notify                  func(string, string) error
	filmstrip               *filmstripState
	windowTargets           []platformwindows.WindowTarget

	dragging                 bool
	dragStart                editor.Point
	dragNow                  editor.Point
	penPoints                []editor.Point
	activeTool               editor.Tool
	penMode                  editor.PenMode
	mosaicMode               editor.MosaicMode
	highlightStraight        bool
	textEditor               widget.Editor
	textEditing              bool
	textEditingID            string
	textEditingRect          editor.Rect
	textEditingStyle         editor.TextStyle
	textEditingRuns          []editor.TextRun
	textEditUndo             []textEditSnapshot
	textEditRedo             []textEditSnapshot
	textEditCoalescing       bool
	textEditCoalesceStart    int
	textEditCoalesceEnd      int
	textSizeWheel            float32
	textEditorNeedsFocus     bool
	textFontDropdownOpen     bool
	textTransforming         bool
	textTransformMode        textTransformMode
	textTransformStart       f32.Point
	textTransformStartScale  float64
	textTransformStartRect   editor.Rect
	textTransformPreviewRect editor.Rect
	textCaret                textCaretState
	textLayout               textLayoutCache
	canvasPointer            editor.Point
	canvasPointerView        editor.Point
	canvasPointerOver        bool
	canvasPointerIn          bool
	mosaicHoverKey           mosaicHoverCacheKey
	mosaicHoverImage         *image.RGBA
	canvasImage              *image.RGBA
	canvasImageOp            paint.ImageOp
	canvasMip                canvasMipCache
	textPreview              textPreviewCache

	canvasZoom       float64
	canvasPan        image.Point
	canvasSourceSize image.Point
	// Canvas size the current zoom was auto-fitted for; zero once the user zooms or pans.
	canvasFitBounds  image.Point
	canvasPanning    bool
	brushAdjust      brushAdjustState
	canvasPanStart   image.Point
	canvasPanPointer editor.Point
	canvasPanCenter  image.Point
	canvasPanSize    image.Point
	undoStack        []uiEditHistoryEntry
	redoStack        []uiEditHistoryEntry

	cropDragging              bool
	rotation                  rotationGesture
	transformButtons          [6]widget.Clickable
	transformCounterclockwise bool
	cropHoverHandle           cropHandle
	cropDragHandle            cropHandle
	cropStartRect             image.Rectangle
	cropPreviewRect           image.Rectangle
	cropMagnifierFrame        cropMagnifierFrame
}

func RunMainWindow(ctx context.Context) error {
	w := new(app.Window)
	w.Option(
		app.Title(windowTitle),
		app.Size(unit.Dp(1100), unit.Dp(760)),
		app.MinSize(unit.Dp(900), unit.Dp(620)),
	)

	cfg, cfgErr := config.Load()
	cfgPath, _ := config.Path()
	if binding, ok := hotkey.ParseBinding(cfg.Hotkey); !ok {
		cfg.Hotkey = hotkey.DefaultBinding().Name
	} else {
		cfg.Hotkey = binding.Name
	}
	if !validCaptureMode(cfg.CaptureMode) {
		cfg.CaptureMode = "Region"
	}
	initialStatus := fmt.Sprintf("%s 또는 지금 캡처를 눌러 시작하세요.", cfg.Hotkey)
	if cfg.HotkeyOpensWindow {
		initialStatus = fmt.Sprintf("%s로 프로그램 화면을 열거나 지금 캡처를 눌러 시작하세요.", cfg.Hotkey)
	}

	theme := newTheme()
	ui := &windowUI{
		controller:             NewDefaultController(),
		theme:                  theme,
		ctx:                    ctx,
		defaultShaper:          theme.Shaper,
		status:                 initialStatus,
		appConfig:              cfg,
		configPath:             cfgPath,
		saveConfig:             config.Save,
		suppressFocusLossUntil: time.Now().Add(2 * time.Second),
		overlayResults:         make(chan overlayResult, 1),
		captureResults:         make(chan captureStartResult, 1),
		scrollResults:          make(chan scrollCaptureResult, 1),
		imageLoadResults:       make(chan imageLoadResult, 1),
		saveDirBrowseResults:   make(chan saveDirBrowseResult, 1),
		fileDropEvents:         make(chan platformwindows.FileDropEvent, 8),
		imageDropSetupResults:  make(chan imageDropSetupResult, 1),
		freeOSMemory:           debug.FreeOSMemory,
		exports:                newTaskQueue(),
		windowOps:              newTaskQueue(),
		hideSettle:             animatedHideSettle,
		showCountdown:          showCountdownNotice,
		showOutline:            showRegionOutline,
		activeTool:             editor.ToolRectangle,
		highlightStraight:      true,
		shaperFont:             editor.TextFontMalgun,
	}
	cover := platformwindows.NewWindowCover(windowTitle)
	ui.coverScreen = cover.Cover
	ui.uncoverScreen = cover.Uncover
	// The process exits when this function returns; let queued saves finish.
	defer ui.exports.wait()
	ui.textEditor.MaxLen = 4000
	ui.textEditor.WrapPolicy = text.WrapGraphemes
	ui.configureTextSizeEditor()
	ui.filmstrip = newFilmstripState(ctx)
	ui.requestFilmstripRefresh()
	ui.applyStrokeStyle()
	ui.strokeWidthSlider.Value = widthToSlider(ui.appConfig.StrokeWidth)
	ui.borderWidthSlider.Value = outputBorderWidthToSlider(ui.appConfig.OutputBorderWidth)
	ui.highlightWidthSlider.Value = highlighterWidthToSlider(ui.appConfig.HighlighterWidth)
	ui.highlightAlphaSlider.Value = highlighterAlphaToSlider(ui.appConfig.HighlighterAlpha)
	ui.mosaicBlockSizeSlider.Value = mosaicBlockSizeToSlider(ui.appConfig.MosaicBlockSize)
	ui.textSizeSlider.Value = textSizeToSlider(ui.appConfig.TextSize)
	ui.mosaicWidthSlider.Value = mosaicWidthToSlider(ui.appConfig.MosaicWidth)
	ui.settingsList.List.Axis = layout.Vertical
	if cfgErr != nil {
		ui.status = "설정 로드 실패, 기본값을 사용합니다: " + cfgErr.Error()
	}

	hotkeyEvents := make(chan struct{}, 1)
	ui.hotkeyEvents = hotkeyEvents
	focusLossEvents := make(chan struct{}, 1)
	rawTrayEvents := make(chan tray.Event, 4)
	trayEvents := make(chan tray.Event, 4)
	trayIcon, trayErr := tray.Start(rawTrayEvents)
	if trayErr != nil {
		ui.status = "트레이 초기화 실패: " + trayErr.Error()
	} else {
		ui.trayAvailable = true
		ui.notify = trayIcon.Notify
		ui.setTrayQuickCopy = trayIcon.SetQuickCopy
		trayIcon.SetQuickCopy(cfg.QuickCopy)
		ui.hideToTrayOnEscape = func() {
			ui.hideToTray("Esc 키로 트레이에 숨겼습니다.", w)
		}
		defer trayIcon.Stop()
		go func() {
			for event := range rawTrayEvents {
				if event == tray.EventShow {
					externalRestoreWindow()
				}
				select {
				case trayEvents <- event:
				default:
				}
				w.Invalidate()
			}
		}()
	}
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				select {
				case focusLossEvents <- struct{}{}:
				default:
				}
			}
		}
	}()

	registrar := hotkey.NewGlobalRegistrar()
	defer registrar.Close()
	ui.registrar = registrar
	ui.rebindHotkey = registrar.RebindCapture
	sameHotkeyEvents := make(chan struct{}, 1)
	ui.captureHotkey = func() {
		events := hotkeyEvents
		if ui.hotkeyCaptureSuppressed.Load() {
			events = sameHotkeyEvents
		}
		select {
		case events <- struct{}{}:
		default:
		}
		w.Invalidate()
	}
	binding, _ := hotkey.ParseBinding(ui.appConfig.Hotkey)
	if err := registrar.RegisterCaptureBinding(binding, ui.captureHotkey); err != nil {
		ui.status = "전역 단축키 등록 실패: " + err.Error()
	}
	ui.reregisterHotkey = func() error {
		current, _ := hotkey.ParseBinding(ui.appConfig.Hotkey)
		return registrar.Reregister(current, ui.captureHotkey)
	}
	ui.snippingUsesKey = platformwindows.SnippingToolUsesPrintScreen
	ui.setSnippingUsesKey = platformwindows.SetSnippingToolUsesPrintScreen
	if ui.printScreenConflict() {
		ui.showToastDetail("Windows 캡처 도구도 PrintScreen을 씁니다", "설정의 일반에서 바꿀 수 있습니다")
	}
	windowEvents := forwardWindowEvents(ctx, w)
	var ops op.Ops
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-sameHotkeyEvents:
			ui.enterCurrentHotkey(platformwindows.PressedSpecialShortcutKeys())
			w.Invalidate()
		case <-hotkeyEvents:
			if ui.skipCaptureDelay() {
				continue
			}
			if ui.textEditing && !ui.appConfig.HotkeyOpensWindow {
				ui.closeColorPicker()
				ui.pendingCapture = true
				_, ui.pendingUseSavedRegion = ui.activeSavedRegion()
				w.Invalidate()
			} else {
				ui.handleGlobalHotkey(w)
			}
		case result := <-ui.captureResults:
			ui.handleCaptureStartResult(result, w)
		case result := <-ui.scrollResults:
			ui.handleScrollCaptureResult(result, w)
		case result := <-ui.imageLoadResults:
			ui.handleImageLoadResult(result, w)
		case <-ui.exports.ready:
			ui.applyFinishedExports()
			w.Invalidate()
		case <-ui.windowOps.ready:
			for _, done := range ui.windowOps.takeFinished() {
				done()
			}
			w.Invalidate()
		case result := <-ui.saveDirBrowseResults:
			ui.handleSaveDirBrowseResult(result)
			w.Invalidate()
		case dropEvent := <-ui.fileDropEvents:
			ui.handleFileDropEvent(dropEvent)
			w.Invalidate()
		case result := <-ui.imageDropSetupResults:
			if result.err != nil {
				ui.status = "파일 드롭 초기화 실패: " + result.err.Error()
			} else {
				ui.imageDropTarget = result.target
			}
			w.Invalidate()
		case result := <-ui.filmstrip.scanResults:
			ui.filmstrip.applyScanResult(result)
			if result.generation == ui.filmstrip.generation && result.err != nil {
				ui.status = "이전 캡처 목록을 읽지 못했습니다: " + result.err.Error()
			}
			w.Invalidate()
		case result := <-ui.filmstrip.thumbResults:
			ui.filmstrip.applyThumbnailResult(result)
			w.Invalidate()
		case result := <-ui.filmstrip.hoverResults:
			ui.filmstrip.applyHoverPreviewResult(result)
			w.Invalidate()
		case result := <-ui.filmstrip.recycleResults:
			ui.handleFilmstripRecycleResult(result)
			w.Invalidate()
		case result := <-ui.filmstrip.folderResults:
			ui.handleFilmstripFolderResult(result)
			w.Invalidate()
		case <-focusLossEvents:
			if ui.previewedRegion != "" && !platformwindows.CursorInWindow(windowTitle) {
				ui.previewSavedRegion("") // The pointer left without a leave event.
			}
			if ui.inplace.active {
				if ui.inplaceLostFocus(platformwindows.ForegroundIsWindowTitle(windowTitle)) {
					ui.finishInplace(inplaceDone)
				}
			} else if ui.shouldHideForMinimize(platformwindows.WindowStateByTitle(windowTitle)) {
				ui.hideToTray("최소화되어 트레이로 숨겼습니다.", w)
			} else if uShouldHideForFocusLoss(ui) {
				ui.hideToTray("포커스를 잃어 트레이로 숨겼습니다.", w)
			}
		case event := <-trayEvents:
			switch event {
			case tray.EventShow:
				ui.restoreFromTray(w)
			case tray.EventDelayedCapture:
				ui.beginDelayedCapture(w)
			case tray.EventQuickCopy:
				ui.toggleQuickCopyFromTray()
				w.Invalidate()
			case tray.EventQuit:
				return nil
			}
		case result := <-ui.overlayResults:
			ui.handleOverlayResult(result, w)
		case item := <-windowEvents:
			shouldReturn, err := ui.handleWindowEvent(item.event, w, &ops)
			close(item.ack)
			if shouldReturn {
				return err
			}
		}
	}
}

func forwardWindowEvents(ctx context.Context, w *app.Window) <-chan windowEventItem {
	events := make(chan windowEventItem, 1)
	go func() {
		for {
			e := w.Event()
			item := windowEventItem{event: e, ack: make(chan struct{})}
			select {
			case events <- item:
			case <-ctx.Done():
				return
			}
			select {
			case <-item.ack:
			case <-ctx.Done():
				return
			}
			if _, ok := e.(app.DestroyEvent); ok {
				return
			}
		}
	}()
	return events
}

func (u *windowUI) handleWindowEvent(e event.Event, w *app.Window, ops *op.Ops) (bool, error) {
	if !u.imageDropAttempted {
		if hwnd := platformwindows.NativeWindowHandle(e); hwnd != 0 {
			u.imageDropAttempted = true
			if platformwindows.DisableWindowAnimation(hwnd) == nil {
				u.hideSettle = plainHideSettle
			}
			u.beginImageDropSetup(w, hwnd)
		}
	}
	switch e := e.(type) {
	case app.DestroyEvent:
		return true, e.Err
	case app.ConfigEvent:
		u.handleConfigEvent(e)
	case app.FrameEvent:
		gtx := app.NewContext(ops, e)
		u.layout(gtx, w)
		e.Frame(gtx.Ops)
	}
	return false, nil
}

func (u *windowUI) beginImageDropSetup(w *app.Window, hwnd uintptr) {
	register := u.registerImageDropTarget
	if register == nil {
		register = platformwindows.RegisterImageDropTarget
	}
	go func() {
		target, err := register(w, hwnd, u.fileDropEvents)
		u.imageDropSetupResults <- imageDropSetupResult{target: target, err: err}
	}()
}

func newTheme() *material.Theme {
	theme := material.NewTheme()
	theme.Face = font.Typeface("Malgun Gothic")
	theme.Shaper = koreanTextShaper(editor.TextFontMalgun, false)
	theme.Palette.Bg = color.NRGBA{R: 17, G: 17, B: 20, A: 255}
	theme.Palette.Fg = color.NRGBA{R: 245, G: 245, B: 247, A: 255}
	theme.Palette.ContrastBg = barAccent
	theme.Palette.ContrastFg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	return theme
}

func koreanTextShaper(family editor.TextFontFamily, bold bool) *text.Shaper {
	faces := append([]font.FontFace{}, gofont.Collection()...)
	for _, path := range koreanFontPaths(family, bold) {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		parsed, err := opentype.ParseCollection(data)
		if err != nil {
			continue
		}
		faces = append(faces, parsed...)
	}
	return text.NewShaper(text.WithCollection(faces))
}

func koreanFontPaths(family editor.TextFontFamily, bold bool) []string {
	windir := os.Getenv("WINDIR")
	if windir == "" {
		windir = `C:\Windows`
	}
	fonts := filepath.Join(windir, "Fonts")
	paths := []string{filepath.Join(fonts, "malgun.ttf")}
	switch editor.NormalizeTextFontFamily(family) {
	case editor.TextFontGulim, editor.TextFontDotum:
		paths = append(paths, filepath.Join(fonts, "gulim.ttc"))
	case editor.TextFontBatang, editor.TextFontGungsuh:
		paths = append(paths, filepath.Join(fonts, "batang.ttc"))
	case editor.TextFontMalgun:
		if bold {
			paths = append(paths, filepath.Join(fonts, "malgunbd.ttf"))
		}
	}
	return paths
}

func NewDefaultController() *workflow.Controller {
	return workflow.NewController(capture.ScreenshotCapturer{})
}

func (u *windowUI) layout(gtx layout.Context, w *app.Window) layout.Dimensions {
	// Settings rows set hoveredRegion while they are laid out.
	u.hoveredRegion = ""
	defer func() {
		if u.captureActive || u.overlayActive || u.trayHidden {
			u.hoveredRegion = "" // A hidden window keeps its last hover state.
		}
		u.previewSavedRegion(u.hoveredRegion)
	}()
	u.ensureTextShaper()
	paint.Fill(gtx.Ops, canvasBackground)
	u.cropMagnifierFrame = cropMagnifierFrame{}
	if u.colorPickerOpen {
		u.handleColorPickerKeys(gtx)
	} else if u.hotkeyCaptureMode {
		event.Op(gtx.Ops, &u.keyTag)
		gtx.Execute(key.FocusCmd{Tag: &u.keyTag})
		u.handleHotkeyCapture(gtx)
		if u.hotkeyCaptureMode {
			u.syncNativeHotkeyCaptureKeys(platformwindows.PressedSpecialShortcutKeys())
		}
		if u.hotkeyCaptureMode {
			gtx.Execute(op.InvalidateCmd{At: time.Now().Add(16 * time.Millisecond)})
		}
	} else if u.showSettings {
		event.Op(gtx.Ops, &u.keyTag)
		if !gtx.Focused(&u.regionRename.name) && !gtx.Focused(&u.saveDirEditor) {
			gtx.Execute(key.FocusCmd{Tag: &u.keyTag})
		}
		for {
			// No focus tag: Esc must also work while typing in a field.
			e, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if ke, ok := e.(key.Event); ok && ke.State == key.Press {
				if u.regionRename.id != "" {
					u.cancelRegionRename()
					continue
				}
				u.showSettings = false
				u.hideForEscape()
			}
		}
	} else if u.copyFormat.menuOpen || u.copyFormat.detailsOpen {
		u.handleCopyFormatKeys(gtx)
	} else if u.textEditing {
		u.handleTextEditingKeys(gtx)
	} else if !u.showModeDropdown {
		event.Op(gtx.Ops, &u.keyTag)
		gtx.Execute(key.FocusCmd{Tag: &u.keyTag})
		u.handleShortcuts(gtx)
	} else {
		for {
			e, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if ke, ok := e.(key.Event); ok && ke.State == key.Press {
				u.showModeDropdown = false
			}
		}
	}
	u.handlePendingExternalActions(w)
	u.handleButtons(gtx, w)
	if !u.showSettings {
		u.finishRegionRename()
	}
	u.handleCopyFormatButtons(gtx)
	if u.inplace.active {
		return u.layoutInplace(gtx, w)
	}

	headerHeight, barHeight, statusHeight := 0, 0, 0
	measured := func(height *int, content layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := content(gtx)
			*height = dims.Size.Y
			return dims
		})
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		measured(&headerHeight, u.layoutToolbar),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.layoutWorkspace(gtx, w)
		}),
		measured(&barHeight, u.layoutEditorBar),
		measured(&statusHeight, u.layoutStatusBar),
	)
	if !u.editBar.bounds.Empty() {
		u.editBar.bounds = u.editBar.bounds.Add(image.Pt(0, gtx.Constraints.Max.Y-statusHeight-barHeight))
	}
	u.layoutCropMagnifierOverlay(gtx, headerHeight, headerHeight)
	u.layoutModeMenu(gtx, headerHeight)
	u.layoutFilmstripHoverPreview(gtx)
	u.layoutCopyFormatDismissLayer(gtx)
	u.layoutToast(gtx)
	u.layoutSettingsModal(gtx)
	u.layoutCopyFormatDetailsModal(gtx)
	u.layoutColorPickerModal(gtx)
	u.layoutDropOverlay(gtx)
	return dims
}

func (u *windowUI) ensureTextShaper() {
	if u.theme == nil {
		return
	}
	if u.defaultShaper == nil && (u.shaperFont == "" || u.shaperFont == editor.TextFontMalgun) && !u.shaperBold {
		u.defaultShaper = u.theme.Shaper
	}
	family := editor.TextFontMalgun
	bold := false
	if u.activeTool == editor.ToolText {
		family = editor.EffectiveRichTextFontFamily(u.textEditingStyle, u.textEditingRuns)
		bold = editor.TextRunsUseBold(u.textEditingStyle.Bold, u.textEditingRuns)
	}
	if u.showSettings && !u.textEditing {
		// The settings preview shows the default font.
		family, bold = u.defaultTextStyle().FontFamily, false
	}
	if u.shaperFont == "" && family == editor.TextFontMalgun && !bold {
		u.shaperFont = editor.TextFontMalgun
		return
	}
	if u.shaperFont == family && u.shaperBold == bold {
		return
	}
	if family == editor.TextFontMalgun && !bold && u.defaultShaper != nil {
		u.theme.Shaper = u.defaultShaper
		u.shaperFont = family
		u.shaperBold = false
		return
	}
	u.theme.Shaper = koreanTextShaper(family, bold)
	u.shaperFont = family
	u.shaperBold = bold
}

func (u *windowUI) handleFileDropEvent(event platformwindows.FileDropEvent) {
	if u.inplace.active {
		return
	}
	switch event.Kind {
	case platformwindows.FileDropEnter:
		u.dropHover = true
	case platformwindows.FileDropLeave:
		u.dropHover = false
	case platformwindows.FileDropFiles:
		u.dropHover = false
		if len(event.Paths) > 0 {
			if u.textEditing {
				u.closeColorPicker()
				u.pendingImageLoadPath = event.Paths[0]
			} else {
				u.startImageLoad(event.Paths[0])
			}
		}
	}
}

func (u *windowUI) handlePendingExternalActions(w *app.Window) {
	if u.pendingCapture {
		u.pendingCapture = false
		useSavedRegion := u.pendingUseSavedRegion
		u.pendingUseSavedRegion = false
		u.beginCaptureRequest(w, u.appConfig.CaptureMode, false, useSavedRegion)
	}
	if u.pendingImageLoadPath != "" {
		path := u.pendingImageLoadPath
		u.pendingImageLoadPath = ""
		u.startImageLoad(path)
	}
}

func (u *windowUI) layoutDropOverlay(gtx layout.Context) {
	if !u.dropHover {
		return
	}
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, color.NRGBA{R: 2, G: 12, B: 24, A: 218}, clip.Rect{Max: size}.Op())
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		cardSize := image.Pt(min(size.X-32, gtx.Dp(unit.Dp(460))), min(size.Y-32, gtx.Dp(unit.Dp(190))))
		gtx.Constraints = layout.Exact(cardSize)
		card := image.Rectangle{Max: cardSize}
		paint.FillShape(gtx.Ops, barBackground, clip.RRect{Rect: card, SE: 22, SW: 22, NW: 22, NE: 22}.Op(gtx.Ops))
		drawRoundedOutline(gtx.Ops, card, 22, barAccent)
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := material.H5(u.theme, "이미지를 여기에 놓으세요")
					label.TextSize = unit.Sp(22)
					label.Color = color.NRGBA{R: 240, G: 249, B: 255, A: 255}
					return label.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label := material.Body2(u.theme, "파일을 놓으면 바로 편집 대상으로 불러옵니다")
					label.TextSize = unit.Sp(13)
					label.Color = color.NRGBA{R: 125, G: 211, B: 252, A: 255}
					return label.Layout(gtx)
				}),
			)
		})
	})
}

func (u *windowUI) handleConfigEvent(e app.ConfigEvent) {
	wasFocused := u.hasFocused
	if e.Config.Focused {
		u.hasFocused = true
		if !wasFocused && u.filmstrip != nil {
			u.requestFilmstripRefresh()
		}
	} else {
		u.hasFocused = false
		if u.hotkeyCaptureMode {
			u.cancelHotkeyCapture("창 포커스가 해제되어 단축키 지정을 취소했습니다.")
		}
	}
}

// shouldHideForMinimize reports that the user minimized the window. Gio sends no
// event for that on Windows, so the state is polled. A window that is still
// minimized while it is being restored does not count.
func (u *windowUI) shouldHideForMinimize(visible, minimized bool) bool {
	wasOpen := u.wasOpen
	u.wasOpen = visible && (!minimized || wasOpen)
	return visible && minimized && wasOpen &&
		u.appConfig.HideOnMinimize &&
		u.trayAvailable &&
		!u.trayHidden &&
		!u.captureActive &&
		!u.overlayActive
}

func uShouldHideForFocusLoss(u *windowUI) bool {
	return u.appConfig.HideOnFocusLoss &&
		u.trayAvailable &&
		!u.trayHidden &&
		!u.captureActive &&
		!u.overlayActive &&
		!u.saveDirBrowseActive &&
		platformwindows.WindowVisibleByTitle(windowTitle) &&
		u.lostForeground(platformwindows.ForegroundIsWindowTitle(windowTitle))
}

// lostForeground reports that the window was in front since it was shown and no
// longer is. Windows may refuse to bring a window forward but still give it a
// focus event, so focus events cannot tell the two apart.
func (u *windowUI) lostForeground(foreground bool) bool {
	if foreground {
		u.wasForeground = true
		return false
	}
	return u.wasForeground && time.Now().After(u.suppressFocusLossUntil)
}

func (u *windowUI) hideToTray(message string, w *app.Window) {
	u.releaseTransientImageCaches()
	u.previewSavedRegion("")
	if err := platformwindows.HideWindowByTitle(windowTitle); err != nil {
		u.status = "트레이로 숨기기 실패: " + err.Error()
		return
	}
	u.trayHidden = true
	u.hasFocused = false
	u.wasForeground = false
	u.leftScreenAt = time.Now()
	u.status = message
	w.Invalidate()
	u.scheduleOSMemoryRelease(100 * time.Millisecond)
}

func (u *windowUI) restoreFromTray(w *app.Window) {
	if u.inplace.active {
		u.openInplaceInEditor(false)
		u.invalidate(w)
		return
	}
	u.suppressFocusLossUntil = time.Now().Add(focusLossGrace)
	restore := u.restoreWindow
	if restore == nil {
		restore = platformwindows.RestoreWindowByTitle
	}
	if err := restore(windowTitle); err != nil {
		u.hasFocused = false
	} else {
		u.trayHidden = false
		u.hasFocused = false
	}
	if w != nil {
		w.Invalidate()
	}
}

func (u *windowUI) handleGlobalHotkey(w *app.Window) {
	if u.hotkeyCaptureMode {
		u.status = "단축키 지정 중에는 기존 단축키 동작을 실행하지 않습니다."
		return
	}
	if !u.appConfig.HotkeyOpensWindow {
		_, useSavedRegion := u.activeSavedRegion()
		u.beginCaptureRequest(w, u.appConfig.CaptureMode, false, useSavedRegion)
		return
	}
	if u.overlayActive || u.captureActive {
		u.status = "캡처가 끝난 뒤 프로그램 화면을 열 수 있습니다."
		return
	}
	if u.inplace.active {
		u.openInplaceInEditor(false)
		u.invalidate(w)
		return
	}
	u.suppressFocusLossUntil = time.Now().Add(focusLossGrace)
	restore := u.restoreWindow
	if restore == nil {
		restore = platformwindows.RestoreWindowByTitle
	}
	if err := restore(windowTitle); err != nil {
		u.status = "프로그램 열기 실패: " + err.Error()
	} else {
		u.trayHidden = false
		u.hasFocused = false
		u.status = "단축키로 프로그램 화면을 열었습니다."
	}
	if w != nil {
		w.Invalidate()
	}
}

func externalRestoreWindow() {
	_ = platformwindows.RestoreWindowByTitle(windowTitle)
}

func (u *windowUI) handleButtons(gtx layout.Context, w *app.Window) {
	if u.textEditing {
		u.syncTextEditorEvents(gtx)
		u.flushTextSizeEditorEvents(gtx)
		u.applyTextSizeInput()
	}
	if u.colorPickerOpen {
		u.handleColorPickerButtons(gtx)
		return
	}
	u.handleFilmstripButtons(gtx)
	u.handleTransformButtons(gtx)
	u.handleEditBarButtons(gtx)
	for u.newCaptureButton.Clicked(gtx) {
		u.beginCapture(w)
	}
	for u.emptyCaptureButton.Clicked(gtx) {
		u.beginCapture(w)
	}
	for u.loadImageButton.Clicked(gtx) {
		u.chooseImageFile()
	}
	for u.emptyLoadImageButton.Clicked(gtx) {
		u.chooseImageFile()
	}
	for u.penButton.Clicked(gtx) {
		if !u.commitTextEditing() {
			continue
		}
		u.activeTool = editor.ToolPen
		_ = u.controller.Editor.SetActiveTool(editor.ToolPen)
		u.status = "도구: " + u.activeToolLabel()
	}
	for u.penModeButton.Clicked(gtx) {
		u.penMode = nextPenMode(u.penMode)
		u.status = "펜 방식: " + penModeLabel(u.penMode)
	}
	for u.rectButton.Clicked(gtx) {
		u.selectNextShapeTool()
	}
	for u.arrowButton.Clicked(gtx) {
		if !u.commitTextEditing() {
			continue
		}
		u.activeTool = editor.ToolArrow
		_ = u.controller.Editor.SetActiveTool(editor.ToolArrow)
		u.status = "도구: 화살표"
	}
	for u.mosaicButton.Clicked(gtx) {
		if !u.commitTextEditing() {
			continue
		}
		u.activeTool = editor.ToolMosaic
		_ = u.controller.Editor.SetActiveTool(editor.ToolMosaic)
		u.status = "도구: " + u.activeToolLabel()
	}
	for u.mosaicModeButton.Clicked(gtx) {
		u.mosaicMode = nextMosaicMode(u.mosaicMode)
		u.clearMosaicHoverCache()
		u.status = "모자이크 방식: " + mosaicModeLabel(u.mosaicMode)
	}
	for u.highlightButton.Clicked(gtx) {
		if !u.commitTextEditing() {
			continue
		}
		u.activeTool = editor.ToolHighlight
		_ = u.controller.Editor.SetActiveTool(editor.ToolHighlight)
		u.status = "도구: " + u.activeToolLabel()
	}
	for u.highlightModeButton.Clicked(gtx) {
		u.highlightStraight = !u.highlightStraight
		u.status = "형광펜 방식: " + u.activeToolLabel()
	}
	for u.textButton.Clicked(gtx) {
		u.activeTool = editor.ToolText
		_ = u.controller.Editor.SetActiveTool(editor.ToolText)
		u.status = "도구: 텍스트"
	}
	for u.textBoldButton.Clicked(gtx) {
		u.toggleSelectedTextBold()
	}
	for u.textFontButton.Clicked(gtx) {
		u.textFontDropdownOpen = !u.textFontDropdownOpen
	}
	for i, family := range textFontFamilies() {
		for u.textFontItems[i].Clicked(gtx) {
			if u.textEditingStyle.FontFamily != family {
				u.pushTextEditUndo(u.captureTextEditSnapshot())
			}
			u.textEditingStyle.FontFamily = family
			u.textFontDropdownOpen = false
			u.status = "텍스트 글꼴: " + textFontFamilyLabel(family)
			u.textEditorNeedsFocus = true
		}
	}
	for u.textAlignButton.Clicked(gtx) {
		u.pushTextEditUndo(u.captureTextEditSnapshot())
		u.textEditingStyle.Alignment = nextTextAlignment(u.textEditingStyle.Alignment)
		u.status = "텍스트 정렬: " + textAlignmentLabel(u.textEditingStyle.Alignment)
	}
	for u.textColorButton.Clicked(gtx) {
		u.openColorPicker(colorTargetText)
	}
	for u.textBackgroundButton.Clicked(gtx) {
		u.pushTextEditUndo(u.captureTextEditSnapshot())
		u.textEditingStyle.BackgroundEnabled = !u.textEditingStyle.BackgroundEnabled
		if u.textEditingStyle.BackgroundEnabled && u.textEditingStyle.BackgroundRGBA[3] == 0 {
			u.textEditingStyle.BackgroundRGBA = editor.DefaultTextStyle().BackgroundRGBA
		}
		u.status = "텍스트 배경: " + onOff(u.textEditingStyle.BackgroundEnabled)
	}
	for u.textBackgroundColorButton.Clicked(gtx) {
		u.openColorPicker(colorTargetTextBackground)
	}
	for u.textBackgroundAlphaButton.Clicked(gtx) {
		u.toggleTextBackgroundAlpha()
	}
	for u.textBorderButton.Clicked(gtx) {
		u.pushTextEditUndo(u.captureTextEditSnapshot())
		u.textEditingStyle.BorderEnabled = !u.textEditingStyle.BorderEnabled
		if u.textEditingStyle.BorderEnabled {
			defaults := editor.DefaultTextStyle()
			if u.textEditingStyle.BorderRGBA[3] == 0 {
				u.textEditingStyle.BorderRGBA = defaults.BorderRGBA
			}
			if u.textEditingStyle.BorderWidth <= 0 {
				u.textEditingStyle.BorderWidth = defaults.BorderWidth
			}
		}
		u.status = "텍스트 외곽선: " + onOff(u.textEditingStyle.BorderEnabled)
	}
	for u.textBorderColorButton.Clicked(gtx) {
		u.openColorPicker(colorTargetTextBorder)
	}
	for u.outputBorderButton.Clicked(gtx) {
		u.appConfig.OutputBorderEnabled = !u.appConfig.OutputBorderEnabled
		u.applyStrokeStyle()
		u.saveConfigStatus("결과 외곽선: " + onOff(u.appConfig.OutputBorderEnabled))
	}
	for u.copyButton.Clicked(gtx) {
		if u.commitTextEditing() {
			u.copyCurrentImage()
		}
	}
	for u.saveButton.Clicked(gtx) {
		if u.commitTextEditing() {
			u.saveCurrentImageAs()
		}
	}
	for u.settingsButton.Clicked(gtx) {
		u.showSettings = !u.showSettings
		if u.showSettings {
			u.showModeDropdown = false
		} else {
			u.cancelHotkeyCapture("단축키 지정을 취소했습니다.")
		}
	}
	for u.settingsCloseButton.Clicked(gtx) {
		u.showSettings = false
		u.cancelHotkeyCapture("단축키 지정을 취소했습니다.")
	}
	for u.captureModeButton.Clicked(gtx) {
		u.showModeDropdown = !u.showModeDropdown
		if u.showModeDropdown {
			u.showSettings = false
			u.cancelHotkeyCapture("단축키 지정을 취소했습니다.")
		}
	}
	for i, mode := range []string{"Region", "Window", "Scroll", "Freeform", "Fullscreen"} {
		for u.captureModeItems[i].Clicked(gtx) {
			u.appConfig.CaptureMode = mode
			u.showModeDropdown = false
			u.saveConfigStatus("캡처 모드 변경: " + modeLabel(mode))
		}
	}
	for u.hotkeyButton.Clicked(gtx) {
		u.beginHotkeyCapture()
		w.Invalidate()
	}
	for u.takePrintScreenButton.Clicked(gtx) {
		u.takePrintScreen()
	}
	for u.hotkeyActionButton.Clicked(gtx) {
		u.appConfig.HotkeyOpensWindow = !u.appConfig.HotkeyOpensWindow
		u.saveConfigStatus("단축키 동작: " + u.hotkeyActionValueLabel())
	}
	for u.rememberRegionButton.Clicked(gtx) {
		u.showSettings = false
		u.beginCaptureRequest(w, "Region", true, false)
	}
	for u.savedRegionButton.Clicked(gtx) {
		if len(u.appConfig.SavedRegions) == 0 {
			u.status = "먼저 화면 좌표를 기억해 주세요."
			continue
		}
		if u.appConfig.ActiveSavedRegionID == "" {
			u.appConfig.ActiveSavedRegionID = u.appConfig.SavedRegions[0].ID
		}
		u.appConfig.SavedRegionEnabled = !u.appConfig.SavedRegionEnabled
		u.saveConfigStatus("기억 좌표 사용: " + onOff(u.appConfig.SavedRegionEnabled))
	}
	for i := range min(len(u.savedRegionSelectButtons), len(u.appConfig.SavedRegions)) {
		for u.savedRegionSelectButtons[i].Clicked(gtx) {
			u.appConfig.ActiveSavedRegionID = u.appConfig.SavedRegions[i].ID
			u.appConfig.SavedRegionEnabled = true
			u.saveConfigStatus("활성 캡처 좌표: " + u.appConfig.SavedRegions[i].Name)
		}
	}
	for i := range min(len(u.savedRegionDeleteButtons), len(u.appConfig.SavedRegions)) {
		deleted := false
		for u.savedRegionDeleteButtons[i].Clicked(gtx) {
			current := u.appConfig
			next := current
			name := current.SavedRegions[i].Name
			id := current.SavedRegions[i].ID
			next.SavedRegions = append([]config.SavedRegionPreset(nil), current.SavedRegions[:i]...)
			next.SavedRegions = append(next.SavedRegions, current.SavedRegions[i+1:]...)
			if next.ActiveSavedRegionID == id {
				next.ActiveSavedRegionID = ""
				if len(next.SavedRegions) > 0 {
					next.ActiveSavedRegionID = next.SavedRegions[0].ID
				}
			}
			if len(next.SavedRegions) == 0 {
				next.SavedRegionEnabled = false
			}
			if !u.saveConfigCandidate(next, "저장 좌표 삭제: "+name) {
				break
			}
			u.appConfig = next
			u.ensureSavedRegionButtons()
			deleted = true
			break
		}
		if deleted {
			break
		}
	}
	u.handleRegionRename(gtx)
	for i, option := range afterCaptureOptions {
		for u.afterCaptureButtons[i].Clicked(gtx) {
			u.appConfig.AfterCapture = option.value
			u.saveConfigStatus("캡처 후 동작: " + option.label)
		}
	}
	for u.delayedCaptureButton.Clicked(gtx) {
		u.showModeDropdown = false
		u.beginDelayedCapture(w)
	}
	for i, seconds := range captureDelayOptions {
		for u.captureDelayButtons[i].Clicked(gtx) {
			u.appConfig.CaptureDelay = seconds
			u.saveConfigStatus("캡처 지연: " + captureDelayLabel(seconds))
		}
	}
	for u.quickCopyButton.Clicked(gtx) {
		u.setQuickCopy(!u.appConfig.QuickCopy)
	}
	for u.hideMinButton.Clicked(gtx) {
		u.appConfig.HideOnMinimize = !u.appConfig.HideOnMinimize
		u.saveConfigStatus("최소화 시 트레이 설정: " + onOff(u.appConfig.HideOnMinimize))
	}
	for u.hideFocusButton.Clicked(gtx) {
		u.appConfig.HideOnFocusLoss = !u.appConfig.HideOnFocusLoss
		u.saveConfigStatus("자동 숨기기 설정: " + onOff(u.appConfig.HideOnFocusLoss))
	}
	for u.autoSaveButton.Clicked(gtx) {
		u.appConfig.AutoSave = !u.appConfig.AutoSave
		u.saveConfigStatus("자동 저장 설정: " + onOff(u.appConfig.AutoSave))
	}
	for u.saveDirApplyButton.Clicked(gtx) {
		u.applySaveDirText()
	}
	for u.saveDirBrowseButton.Clicked(gtx) {
		u.chooseSaveDir()
	}
	for u.strokePickerButton.Clicked(gtx) {
		u.openColorPicker(colorTargetStroke)
	}
	for u.highlightPickerButton.Clicked(gtx) {
		u.openColorPicker(colorTargetHighlight)
	}
	for u.borderPickerButton.Clicked(gtx) {
		u.openColorPicker(colorTargetBorder)
	}
	for i, family := range textFontFamilies() {
		for u.textFontDefaultButtons[i].Clicked(gtx) {
			u.appConfig.TextFont = string(family)
			u.saveConfigStatus("기본 글꼴: " + textFontFamilyLabel(family))
		}
	}
	for u.textColorDefaultButton.Clicked(gtx) {
		u.openColorPicker(colorTargetTextDefault)
	}
}

func (u *windowUI) releaseTransientImageCaches() {
	u.cancelRotation()
	if u.controller != nil {
		u.controller.ReleasePreviewCache()
	}
	u.clearMosaicHoverCache()
	u.resetTextPreview()
	u.clearCanvasImageOp()
	if u.filmstrip != nil {
		u.filmstrip.releaseHoverPreview()
	}
	if u.theme != nil && u.defaultShaper != nil {
		u.theme.Shaper = u.defaultShaper
		u.shaperFont = editor.TextFontMalgun
		u.shaperBold = false
	}
}

func (u *windowUI) scheduleOSMemoryRelease(delay time.Duration) {
	free := u.freeOSMemory
	if free == nil {
		return
	}
	go func() {
		if delay > 0 {
			time.Sleep(delay)
		}
		free()
	}()
}

func (u *windowUI) schedulePostCaptureMemoryCleanup() {
	u.releaseTransientImageCaches()
	u.scheduleOSMemoryRelease(memoryReleaseDelay)
}
