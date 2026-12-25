package ui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/app"
	appclipboard "golang.design/x/clipboard"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"

	"instantcapture/internal/config"
	"instantcapture/internal/exporter"
	platformwindows "instantcapture/internal/platform/windows"
	"instantcapture/internal/workflow"
)

func (u *windowUI) saveCurrentImage() {
	if u.sourceImagePath == "" || !exporter.SupportsDirectSavePath(u.sourceImagePath) {
		u.saveCurrentImageAs()
		return
	}
	u.saveImageToPath(u.sourceImagePath, func() {})
}

func (u *windowUI) saveCurrentImageAs() {
	picker := u.pickImageSavePath
	if picker == nil {
		picker = platformwindows.PickImageSavePath
	}
	path, ok, err := picker(u.suggestedSavePath())
	if err != nil {
		u.status = "저장 위치 선택 실패: " + err.Error()
		u.showToastDetail("저장 위치 선택 실패", err.Error())
		return
	}
	if !ok {
		u.status = "저장을 취소했습니다."
		return
	}
	session := u.controller.SessionID()
	u.saveImageToPath(path, func() {
		// A newer image must not inherit this path: Ctrl+Shift+S would
		// overwrite the file saved here.
		if u.controller.SessionID() == session {
			u.sourceImagePath = filepath.Clean(path)
		}
	})
}

func (u *windowUI) suggestedSavePath() string {
	if u.sourceImagePath != "" {
		if exporter.SupportsDirectSavePath(u.sourceImagePath) {
			return u.sourceImagePath
		}
		return strings.TrimSuffix(u.sourceImagePath, filepath.Ext(u.sourceImagePath)) + ".png"
	}
	return filepath.Join(u.configuredSaveDir(), "InstantCapture_"+time.Now().Format("20060102_150405")+".png")
}

func (u *windowUI) saveImageToPath(path string, saved func()) {
	u.cancelRotation()
	path = filepath.Clean(path)
	done := func(err error) {
		if err != nil {
			u.status = "저장 실패: " + err.Error()
			u.showToastDetail("저장 실패", err.Error())
			return
		}
		saved()
		u.requestFilmstripRefresh()
		u.showToastDetail("이미지 저장 완료", toastSavePath(path))
		u.status = "저장 완료: " + path
	}
	img, err := u.controller.RenderedImage()
	if err != nil {
		done(err)
		return
	}
	u.status = "저장하는 중입니다: " + path
	u.export(func() error { return exporter.SaveImage(path, img) }, done)
}

func (u *windowUI) autoSaveCurrentImage() {
	if !u.appConfig.AutoSave {
		return
	}
	dir := u.configuredSaveDir()
	var path string
	done := func(err error) {
		if err != nil {
			u.status = "원본 자동 저장 실패: " + err.Error()
			u.showToastDetail("원본 자동 저장 실패", err.Error())
			return
		}
		u.requestFilmstripRefresh()
		u.showToastDetail("원본 PNG 자동 저장 완료", toastSavePath(path))
		u.status = "원본 자동 저장 완료: " + path
	}
	img, err := u.controller.OriginalImage()
	if err != nil {
		done(err)
		return
	}
	u.export(func() (err error) {
		path, err = workflow.SaveCapturePNG(dir, img)
		return err
	}, done)
}

func (u *windowUI) configuredSaveDir() string {
	return resolveSaveDir(u.appConfig, defaultSaveDir())
}

func resolveSaveDir(cfg config.Config, fallback string) string {
	dir := config.NormalizeSaveDir(cfg.SaveDir)
	if dir != "" {
		return dir
	}
	return fallback
}

func (u *windowUI) applySaveDirText() {
	dir := config.NormalizeSaveDir(u.saveDirEditor.Text())
	u.appConfig.SaveDir = dir
	if dir == "" {
		u.saveDirEditor.SetText(defaultSaveDir())
		u.saveConfigStatus("저장 폴더를 기본값으로 되돌렸습니다.")
	} else {
		u.saveDirEditor.SetText(dir)
		u.saveConfigStatus("저장 폴더 변경: " + dir)
	}
	u.requestFilmstripRefresh()
}

func (u *windowUI) chooseSaveDir() {
	if u.saveDirBrowseActive {
		u.status = "폴더 선택 창이 이미 열려 있습니다."
		return
	}
	picker := u.pickFolderPath
	if picker == nil {
		picker = platformwindows.PickFolder
	}
	if u.saveDirBrowseResults == nil {
		u.saveDirBrowseResults = make(chan saveDirBrowseResult, 1)
	}
	u.saveDirBrowseActive = true
	u.status = "저장 폴더를 선택하세요."
	initialDir := u.configuredSaveDir()
	results := u.saveDirBrowseResults
	go func() {
		dir, ok, err := picker(initialDir, windowTitle)
		results <- saveDirBrowseResult{dir: dir, ok: ok, err: err}
	}()
}

func (u *windowUI) handleSaveDirBrowseResult(result saveDirBrowseResult) {
	u.saveDirBrowseActive = false
	if result.err != nil {
		u.status = "폴더 선택 실패: " + result.err.Error()
		u.showToastDetail("폴더 선택 실패", result.err.Error())
		return
	}
	if !result.ok {
		u.status = "폴더 선택을 취소했습니다."
		return
	}
	dir := config.NormalizeSaveDir(result.dir)
	u.appConfig.SaveDir = dir
	u.saveDirEditor.SetText(dir)
	u.saveConfigStatus("저장 폴더 변경: " + dir)
	u.requestFilmstripRefresh()
}

func (u *windowUI) chooseImageFile() {
	if u.imageLoadActive {
		u.status = "이미 사진을 불러오는 중입니다."
		return
	}
	path, ok, err := platformwindows.PickImageFile(u.configuredSaveDir())
	if err != nil {
		u.status = "사진 선택 실패: " + err.Error()
		u.showToastDetail("사진 선택 실패", err.Error())
		return
	}
	if !ok {
		u.status = "사진 불러오기를 취소했습니다."
		return
	}
	u.startImageLoad(path)
}

func (u *windowUI) startImageLoad(path string) {
	u.beginImageLoad(path, filepath.Base(path), func() (image.Image, error) {
		return decodeImageFile(path)
	})
}

func (u *windowUI) startClipboardImageLoad() {
	read := u.readClipboardImage
	if read == nil {
		read = readClipboardPNG
	}
	u.beginImageLoad("", "클립보드 이미지", func() (image.Image, error) {
		data, err := read()
		if err != nil {
			return nil, err
		}
		return decodeImageBytes(data)
	})
}

func (u *windowUI) beginImageLoad(path, displayName string, load func() (image.Image, error)) {
	if !u.commitTextEditing() {
		return
	}
	if u.captureActive || u.overlayActive {
		u.status = "캡처가 끝난 뒤 이미지를 불러올 수 있습니다."
		return
	}
	if u.imageLoadActive {
		u.status = "이미 사진을 불러오는 중입니다."
		return
	}
	u.imageLoadActive = true
	u.imageLoadGeneration++
	generation := u.imageLoadGeneration
	u.status = "사진을 불러오는 중입니다: " + displayName
	ctx := u.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		img, err := load()
		select {
		case u.imageLoadResults <- imageLoadResult{generation: generation, path: path, displayName: displayName, img: img, err: err}:
		case <-ctx.Done():
		}
	}()
}

func (u *windowUI) handleImageLoadResult(result imageLoadResult, w *app.Window) {
	if result.generation != u.imageLoadGeneration {
		return
	}
	if w != nil {
		defer w.Invalidate()
	}
	u.imageLoadActive = false
	if result.err != nil {
		u.status = "사진 불러오기 실패: " + result.err.Error()
		u.showToastDetail("사진 불러오기 실패", result.err.Error())
		return
	}
	if err := u.commitLoadedImage(result.img); err != nil {
		u.status = "사진 불러오기 실패: " + err.Error()
		u.showToastDetail("사진 불러오기 실패", err.Error())
		return
	}
	u.sourceImagePath = result.path
	if u.sourceImagePath != "" {
		u.sourceImagePath = filepath.Clean(u.sourceImagePath)
	}
	if u.filmstrip != nil {
		u.filmstrip.selected = result.path
	}
	size := u.controller.CapturedImage.Bounds().Size()
	u.status = fmt.Sprintf("%dx%d 사진을 편집 중입니다.", size.X, size.Y)
	displayName := result.displayName
	if displayName == "" {
		displayName = filepath.Base(result.path)
	}
	u.showToastDetail("사진 불러오기 완료", displayName)
}

func decodeImageFile(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open image: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat image: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > maxEditorImageFileBytes {
		return nil, fmt.Errorf("image file is too large")
	}
	return decodeImageReader(file, info.Size())
}

func readClipboardPNG() ([]byte, error) {
	if err := appclipboard.Init(); err != nil {
		return nil, fmt.Errorf("클립보드 초기화 실패: %w", err)
	}
	data := appclipboard.Read(appclipboard.FmtImage)
	if len(data) == 0 {
		return nil, fmt.Errorf("클립보드에 이미지가 없습니다")
	}
	return append([]byte(nil), data...), nil
}

func decodeImageBytes(data []byte) (image.Image, error) {
	return decodeImageReader(bytes.NewReader(data), int64(len(data)))
}

func decodeImageReader(reader io.ReadSeeker, size int64) (image.Image, error) {
	if size <= 0 || size > maxEditorImageFileBytes {
		return nil, fmt.Errorf("image file is too large")
	}
	decodedConfig, _, err := image.DecodeConfig(reader)
	if err != nil {
		return nil, fmt.Errorf("read image size: %w", err)
	}
	if !validImageDimensions(decodedConfig.Width, decodedConfig.Height, maxEditorImagePixels) {
		return nil, fmt.Errorf("image dimensions are too large")
	}
	if _, err := reader.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("rewind image: %w", err)
	}
	img, _, err := image.Decode(reader)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return normalizeDecodedImage(img), nil
}

func validImageDimensions(width, height int, maxPixels int64) bool {
	return width > 0 && height > 0 && int64(width) <= maxPixels/int64(height)
}

func normalizeDecodedImage(src image.Image) *image.RGBA {
	if rgba, ok := src.(*image.RGBA); ok && rgba.Bounds().Min == (image.Point{}) {
		return rgba
	}
	rect := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(dst, dst.Bounds(), src, rect.Min, draw.Src)
	return dst
}

func (u *windowUI) commitLoadedImage(img image.Image) error {
	if err := u.controller.CommitImportedImage(img); err != nil {
		return err
	}
	u.resetCanvasView()
	u.clearEditHistory()
	u.autoCopyPending = false
	u.showModeDropdown = false
	u.showSettings = false
	u.cancelHotkeyCapture("단축키 지정을 취소했습니다.")
	return nil
}

func toastSavePath(path string) string {
	dir := filepath.Dir(path)
	name := filepath.Base(path)
	if dir == "." || dir == "" {
		return name
	}
	return name + "  |  " + dir
}

func defaultSaveDir() string {
	return platformwindows.DefaultScreenshotDir()
}

func (u *windowUI) copyCurrentImage() {
	summary := copyFormatSummary(u.appConfig)
	u.status = summary + " 이미지를 클립보드에 복사하는 중입니다."
	u.copyImageAsync(func(err error) {
		if err != nil {
			u.status = "복사 실패: " + err.Error()
			u.showToastDetail("복사 실패", err.Error())
			return
		}
		u.status = summary + " 이미지를 클립보드에 복사했습니다."
		u.showToastDetail("복사 완료", summary+" 이미지가 클립보드에 들어갔습니다")
	})
}

func (u *windowUI) finishCaptureReadyWithInitialCopy(status string) {
	u.forgetImageSource()
	u.autoCopyPending = true
	u.status = status + " 클립보드에 복사하는 중입니다."
	u.copyImageAsync(func(err error) {
		if err != nil {
			u.status = status + " 최초 복사 실패: " + err.Error()
			u.showToastDetail("최초 복사 실패", err.Error())
			return
		}
		u.status = status + " 첫 캡처를 클립보드에 복사했습니다."
		u.showToastDetail("캡처 복사 완료", "첫 캡처 이미지를 클립보드에 복사했습니다")
	})
}

// forgetImageSource detaches a new capture from the file edited before it, so
// saving cannot overwrite that file.
func (u *windowUI) forgetImageSource() {
	u.sourceImagePath = ""
	if u.filmstrip != nil {
		u.filmstrip.selected = ""
	}
}
