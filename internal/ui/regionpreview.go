package ui

import (
	"fmt"
	"image"
	"time"

	"instantcapture/internal/config"
	platformwindows "instantcapture/internal/platform/windows"
)

type regionOutline interface{ Close() }

func showRegionOutline(rect image.Rectangle, label string) regionOutline {
	outline, err := platformwindows.ShowRegionOutline(rect, label)
	if err != nil {
		return nil // Only a hint; the list still works without it.
	}
	return outline
}

// previewSavedRegion outlines the saved region with this ID on the real screen,
// replacing the previous outline. An empty ID removes it.
func (u *windowUI) previewSavedRegion(id string) {
	if id == u.previewedRegion || u.showOutline == nil {
		return
	}
	u.previewedRegion = id
	var show func() regionOutline
	for _, preset := range u.appConfig.SavedRegions {
		if preset.ID == id {
			show = u.savedRegionOutline(preset)
		}
	}
	u.leftScreenAt = time.Now()
	// outline belongs to the window worker, which captures wait for.
	u.windowOp(func() error {
		if u.outline != nil {
			u.outline.Close()
			u.outline = nil
		}
		if show != nil {
			u.outline = show()
		}
		return nil
	}, func(error) {})
}

func (u *windowUI) savedRegionOutline(preset config.SavedRegionPreset) func() regionOutline {
	rect := preset.Region.Rect()
	label := fmt.Sprintf("%s · %d×%d", preset.Name, rect.Dx(), rect.Dy())
	if u.controller != nil && u.controller.Capturer != nil {
		displays := u.controller.Capturer.Displays()
		if !rectangleCoveredByDisplays(rect, displays) {
			label += " · 지금 화면 구성에서는 캡처할 수 없음"
			if inplaceWindowRect(rect, displays).Empty() {
				u.showToast(preset.Name + ": 지금 연결된 화면 밖의 좌표입니다")
				return nil
			}
		}
	}
	return func() regionOutline { return u.showOutline(rect, label) }
}
