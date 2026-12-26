package ui

import (
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"instantcapture/internal/config"
)

const maxRegionNameLength = 30

// regionRename is the saved region whose name is being edited in Settings.
type regionRename struct {
	id         string
	needsFocus bool
	name       widget.Editor
}

func (u *windowUI) startRegionRename(preset config.SavedRegionPreset) {
	u.finishRegionRename()
	u.regionRename = regionRename{id: preset.ID, needsFocus: true}
	name := &u.regionRename.name
	name.SingleLine = true
	name.Submit = true
	name.MaxLen = maxRegionNameLength
	name.SetText(preset.Name)
	name.SetCaret(name.Len(), 0) // Typing replaces the old name.
}

func (u *windowUI) cancelRegionRename() {
	u.regionRename = regionRename{}
}

// finishRegionRename keeps the typed name. An empty one leaves the old name.
func (u *windowUI) finishRegionRename() {
	id := u.regionRename.id
	if id == "" {
		return
	}
	name := strings.TrimSpace(u.regionRename.name.Text())
	u.cancelRegionRename()
	index := slices.IndexFunc(u.appConfig.SavedRegions, func(preset config.SavedRegionPreset) bool { return preset.ID == id })
	if index < 0 || name == "" || name == u.appConfig.SavedRegions[index].Name {
		return
	}
	next := u.appConfig
	next.SavedRegions = slices.Clone(next.SavedRegions)
	next.SavedRegions[index].Name = name
	if u.saveConfigCandidate(next, "좌표 이름 변경: "+name) {
		u.appConfig = next
		u.previewSavedRegion("") // The outline shows the name.
	}
}

func (u *windowUI) handleRegionRename(gtx layout.Context) {
	if u.regionRename.id != "" {
		for {
			e, ok := u.regionRename.name.Update(gtx)
			if !ok {
				break
			}
			if _, ok := e.(widget.SubmitEvent); ok {
				u.finishRegionRename()
				break
			}
		}
	}
	for i := range min(len(u.savedRegionRenameButtons), len(u.appConfig.SavedRegions)) {
		for u.savedRegionRenameButtons[i].Clicked(gtx) {
			if preset := u.appConfig.SavedRegions[i]; preset.ID == u.regionRename.id {
				u.finishRegionRename()
			} else {
				u.startRegionRename(preset)
			}
		}
	}
}

func (u *windowUI) layoutRegionNameField(gtx layout.Context) layout.Dimensions {
	name := &u.regionRename.name
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(36)))
	radius := gtx.Dp(unit.Dp(9))
	fillRounded(gtx.Ops, size, radius, color.NRGBA{R: 16, G: 17, B: 22, A: 255})
	outline := barOutline
	if gtx.Focused(name) {
		outline = barAccent
	}
	drawRoundedOutline(gtx.Ops, image.Rectangle{Max: size}, radius, outline)
	gtx.Constraints = layout.Exact(size)
	layout.Inset{Left: unit.Dp(11), Right: unit.Dp(11)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			// The editor fills the height it is given, which defeats centering.
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Sp(unit.Sp(20)))
			style := material.Editor(u.theme, name, "좌표 이름")
			style.TextSize = unit.Sp(14)
			style.Color = barText
			style.HintColor = barMuted
			return style.Layout(gtx)
		})
	})
	if u.regionRename.needsFocus {
		gtx.Execute(key.FocusCmd{Tag: name})
		u.regionRename.needsFocus = false
	}
	return layout.Dimensions{Size: size}
}
