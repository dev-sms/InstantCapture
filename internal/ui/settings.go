package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"instantcapture/internal/config"
	"instantcapture/internal/editor"
)

func (u *windowUI) layoutSettingsModal(gtx layout.Context) {
	if !u.showSettings {
		return
	}
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0, G: 0, B: 0, A: 180}, clip.Rect{Max: size}.Op())
	block := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.settingsBlockTag)
	block.Pop()
	for {
		_, ok := gtx.Event(pointer.Filter{Target: &u.settingsBlockTag, Kinds: pointer.Press | pointer.Release | pointer.Drag | pointer.Move | pointer.Scroll})
		if !ok {
			break
		}
	}
	card := settingsModalCardSize(gtx)
	position := image.Pt((size.X-card.X)/2, (size.Y-card.Y)/2)
	defer op.Offset(position).Push(gtx.Ops).Pop()
	drawPanel(gtx, card, 18)
	gtx.Constraints = layout.Exact(card)
	layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(14))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						label := material.H6(u.theme, "설정")
						label.TextSize = unit.Sp(20)
						label.Color = color.NRGBA{R: 245, G: 245, B: 247, A: 255}
						return label.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return barIconButton(gtx, &u.settingsCloseButton, "닫기", "close", false)
					}),
				)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.layoutSettings(gtx)
			}),
		)
	})
}

func settingsModalCardSize(gtx layout.Context) image.Point {
	margin := gtx.Dp(unit.Dp(24))
	available := image.Pt(max(0, gtx.Constraints.Max.X-margin*2), max(0, gtx.Constraints.Max.Y-margin*2))
	return image.Pt(min(available.X, gtx.Dp(unit.Dp(860))), min(available.Y, gtx.Dp(unit.Dp(640))))
}

func (u *windowUI) layoutSettings(gtx layout.Context) layout.Dimensions {
	sections := []struct {
		title   string
		content layout.Widget
	}{
		{title: "일반", content: u.layoutGeneralSettings},
		{title: "캡처", content: u.layoutCaptureSettings},
		{title: "그리기", content: u.layoutStyleSettings},
		{title: "텍스트", content: u.layoutTextSettings},
		{title: "결과 외곽선", content: u.layoutOutputBorderSettings},
		{title: "저장 위치", content: u.layoutSaveSettings},
		{title: "형광펜", content: u.layoutHighlighterSettings},
		{title: "모자이크", content: u.layoutMosaicSettings},
	}
	return material.List(u.theme, &u.settingsList).Layout(gtx, len(sections), func(gtx layout.Context, index int) layout.Dimensions {
		section := sections[index]
		return layout.Inset{Bottom: unit.Dp(10), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.layoutSettingsSection(gtx, section.title, section.content)
		})
	})
}

var hintWarning = color.NRGBA{R: 250, G: 204, B: 100, A: 255}

var captureDelayOptions = [...]int{0, 3, 5}

func captureDelayLabel(seconds int) string {
	if seconds == 0 {
		return "없음"
	}
	return fmt.Sprintf("%d초", seconds)
}

var afterCaptureOptions = []struct{ value, label string }{
	{config.AfterCaptureInplace, "선택 화면에서 편집"},
	{config.AfterCaptureEditor, "편집창 열기"},
	{config.AfterCaptureHidden, "창 없이 처리"},
}

func (u *windowUI) layoutCaptureSettings(gtx layout.Context) layout.Dimensions {
	u.ensureSavedRegionButtons()
	controls := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return neutralButton(u.theme, &u.rememberRegionButton, "화면 좌표 추가").Layout(gtx)
		}),
	}
	after := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutSettingsControlLabel(gtx, "캡처 후")
		}),
	}
	for i, option := range afterCaptureOptions {
		after = append(after, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			selected := u.appConfig.AfterCapture == option.value && !u.appConfig.QuickCopy
			return toggleButton(u.theme, &u.afterCaptureButtons[i], option.label, selected).Layout(gtx)
		}))
	}
	axis := layout.Horizontal
	if settingsPreviewStacked(gtx) {
		axis = layout.Vertical
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: axis, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx, after...)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutSettingsControlLabel(gtx, "캡처 지연")
			})}
			for i, seconds := range captureDelayOptions {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return toggleButton(u.theme, &u.captureDelayButtons[i], captureDelayLabel(seconds), u.appConfig.CaptureDelay == seconds).Layout(gtx)
				}))
			}
			if !settingsPreviewStacked(gtx) {
				children = append(children, layout.Rigid(u.barLabel("그동안 메뉴를 열 수 있습니다. 단축키를 다시 누르면 바로 찍습니다.", 12, barMuted)))
			}
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx, children...)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutSettingsSwitch(gtx, &u.quickCopyButton, "빠른 복사 모드: 편집과 저장 없이 복사만 하기", u.appConfig.QuickCopy)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return enabledWidget(gtx, len(u.appConfig.SavedRegions) > 0, func(gtx layout.Context) layout.Dimensions {
				return u.layoutSettingsSwitch(gtx, &u.savedRegionButton, "기억한 좌표를 바로 캡처하기", u.appConfig.SavedRegionEnabled)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: axis, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx, controls...)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(u.appConfig.SavedRegions) == 0 {
				label := material.Body2(u.theme, "저장된 좌표 없음")
				label.TextSize = unit.Sp(12)
				label.Color = color.NRGBA{R: 148, G: 163, B: 184, A: 255}
				return label.Layout(gtx)
			}
			rows := make([]layout.FlexChild, 0, len(u.appConfig.SavedRegions))
			for i := range u.appConfig.SavedRegions {
				index := i
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					preset := u.appConfig.SavedRegions[index]
					active := preset.ID == u.appConfig.ActiveSavedRegionID
					renaming := preset.ID == u.regionRename.id
					if !u.colorPickerOpen && (u.savedRegionSelectButtons[index].Hovered() || u.savedRegionRenameButtons[index].Hovered() || u.savedRegionDeleteButtons[index].Hovered()) {
						u.hoveredRegion = preset.ID
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if renaming {
								return u.layoutRegionNameField(gtx)
							}
							return toggleButton(u.theme, &u.savedRegionSelectButtons[index], preset.Name+" · "+savedRegionLabel(preset.Region), active).Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							label := "이름 변경"
							if renaming {
								label = "완료"
							}
							return neutralButton(u.theme, &u.savedRegionRenameButtons[index], label).Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return neutralButton(u.theme, &u.savedRegionDeleteButtons[index], "삭제").Layout(gtx)
						}),
					)
				}))
			}
			rows = append(rows, layout.Rigid(u.barLabel("마우스를 올리면 화면에서 위치를 보여줍니다.", 12, barMuted)))
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(6))}.Layout(gtx, rows...)
		}),
	)
}

func (u *windowUI) ensureSavedRegionButtons() {
	count := len(u.appConfig.SavedRegions)
	if len(u.savedRegionSelectButtons) != count {
		u.savedRegionSelectButtons = make([]widget.Clickable, count)
		u.savedRegionDeleteButtons = make([]widget.Clickable, count)
		u.savedRegionRenameButtons = make([]widget.Clickable, count)
	}
}

func savedRegionLabel(region config.ScreenRegion) string {
	rect := region.Rect()
	if rect.Empty() {
		return "기억된 좌표 없음"
	}
	return fmt.Sprintf("(%d, %d) · %dx%d", rect.Min.X, rect.Min.Y, rect.Dx(), rect.Dy())
}

func (u *windowUI) activeSavedRegion() (config.SavedRegionPreset, bool) {
	if !u.appConfig.SavedRegionEnabled {
		return config.SavedRegionPreset{}, false
	}
	for _, preset := range u.appConfig.SavedRegions {
		if preset.ID == u.appConfig.ActiveSavedRegionID && !preset.Region.Rect().Empty() {
			return preset, true
		}
	}
	return config.SavedRegionPreset{}, false
}

func (u *windowUI) layoutSettingsSection(gtx layout.Context, title string, content layout.Widget) layout.Dimensions {
	recording := op.Record(gtx.Ops)
	dims := layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(10))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				label := material.Body1(u.theme, title)
				label.TextSize = unit.Sp(14)
				label.Font.Weight = font.SemiBold
				label.Color = color.NRGBA{R: 235, G: 235, B: 240, A: 255}
				return label.Layout(gtx)
			}),
			layout.Rigid(content),
		)
	})
	call := recording.Stop()
	paint.FillShape(gtx.Ops, cardBackground, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(unit.Dp(12))).Op(gtx.Ops))
	call.Add(gtx.Ops)
	return dims
}

// layoutSettingsSwitch is a full-width row whose switch sits at the right edge.
func (u *windowUI) layoutSettingsSwitch(gtx layout.Context, button *widget.Clickable, label string, on bool) layout.Dimensions {
	return button.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Switch.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(on).Add(gtx.Ops)
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: unit.Dp(7), Bottom: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					dims := u.barLabel(label, 13, barText)(gtx)
					dims.Size.X = gtx.Constraints.Max.X
					return dims
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return drawSwitch(gtx, on) }),
			)
		})
		call := macro.Stop()
		call.Add(gtx.Ops)
		return dims
	})
}

func (u *windowUI) layoutGeneralSettings(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(4))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return toggleButton(u.theme, &u.hotkeyButton, u.hotkeyButtonLabel(), u.hotkeyCaptureMode).Layout(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.printScreenConflict() {
				return u.layoutPrintScreenConflict(gtx)
			}
			if !hotkeyClosesMenus(u.appConfig.Hotkey) {
				return layout.Dimensions{}
			}
			label := material.Body2(u.theme, "Alt를 누르면 열려 있던 우클릭 메뉴가 닫힙니다. 메뉴를 찍으려면 PrintScreen처럼 Alt가 없는 단축키나 캡처 지연을 쓰세요.")
			label.TextSize = unit.Sp(12)
			label.Color = hintWarning
			return label.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutSettingsSwitch(gtx, &u.hotkeyActionButton, "단축키를 누르면 캡처 대신 편집창 열기", u.appConfig.HotkeyOpensWindow)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutSettingsSwitch(gtx, &u.hideMinButton, "최소화하면 트레이로 숨기기", u.appConfig.HideOnMinimize)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutSettingsSwitch(gtx, &u.hideFocusButton, "다른 창을 클릭하면 트레이로 숨기기", u.appConfig.HideOnFocusLoss)
		}),
	)
}

func (u *windowUI) layoutSaveSettings(gtx layout.Context) layout.Dimensions {
	if !u.saveDirInitialized {
		u.saveDirEditor.SingleLine = true
		u.saveDirEditor.SetText(u.configuredSaveDir())
		u.saveDirInitialized = true
	}
	if settingsPreviewStacked(gtx) {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.Editor(u.theme, &u.saveDirEditor, "저장 폴더").Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return neutralButton(u.theme, &u.saveDirApplyButton, "적용").Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return neutralButton(u.theme, &u.saveDirBrowseButton, "찾아보기...").Layout(gtx)
					}),
				)
			}),
		)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return material.Editor(u.theme, &u.saveDirEditor, "저장 폴더").Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return neutralButton(u.theme, &u.saveDirApplyButton, "적용").Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return neutralButton(u.theme, &u.saveDirBrowseButton, "찾아보기...").Layout(gtx)
		}),
	)
}

func (u *windowUI) layoutSettingsControlLabel(gtx layout.Context, text string) layout.Dimensions {
	widthDp := float32(72)
	if settingsTextScale(gtx) > 1.3 {
		widthDp = 120
	}
	width := gtx.Dp(unit.Dp(widthDp))
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width
	label := material.Body2(u.theme, text)
	label.TextSize = unit.Sp(12)
	label.MaxLines = 1
	label.Color = color.NRGBA{R: 148, G: 163, B: 184, A: 255}
	return label.Layout(gtx)
}

func (u *windowUI) layoutSettingsValueLabel(gtx layout.Context, text string) layout.Dimensions {
	widthDp := float32(76)
	if settingsTextScale(gtx) > 1.3 {
		widthDp = 100
	}
	width := gtx.Dp(unit.Dp(widthDp))
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width
	label := material.Body2(u.theme, text)
	label.TextSize = unit.Sp(12)
	label.MaxLines = 1
	label.Color = color.NRGBA{R: 226, G: 232, B: 240, A: 255}
	return label.Layout(gtx)
}

func (u *windowUI) layoutStyleSettings(gtx layout.Context) layout.Dimensions {
	return u.layoutSettingsWithPreview(gtx, u.layoutStyleSettingsControls, u.layoutStrokeSettingsPreview)
}

func (u *windowUI) layoutStyleSettingsControls(gtx layout.Context) layout.Dimensions {
	oldWidth := u.appConfig.StrokeWidth
	dims := layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsControlLabel(gtx, "색상")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutTargetChip(gtx, &u.strokePickerButton, colorTargetStroke)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsControlLabel(gtx, "굵기")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(140))
					gtx.Constraints.Max.X = gtx.Dp(unit.Dp(140))
					dims := material.Slider(u.theme, &u.strokeWidthSlider).Layout(gtx)
					u.appConfig.StrokeWidth = sliderToWidth(u.strokeWidthSlider.Value)
					if u.appConfig.StrokeWidth != oldWidth {
						u.applyStrokeStyle()
						u.strokeSettingsDirty = true
					}
					return dims
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsValueLabel(gtx, fmt.Sprintf("%dpx", u.appConfig.StrokeWidth))
				}),
			)
		}),
	)
	if u.strokeSettingsDirty && !u.strokeWidthSlider.Dragging() {
		u.persistConfig()
		u.strokeSettingsDirty = false
	}
	return dims
}

func (u *windowUI) layoutOutputBorderSettings(gtx layout.Context) layout.Dimensions {
	oldWidth := u.appConfig.OutputBorderWidth
	dims := layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsControlLabel(gtx, "색상")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutTargetChip(gtx, &u.borderPickerButton, colorTargetBorder)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsControlLabel(gtx, "굵기")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(140))
					gtx.Constraints.Max.X = gtx.Dp(unit.Dp(140))
					dims := material.Slider(u.theme, &u.borderWidthSlider).Layout(gtx)
					u.appConfig.OutputBorderWidth = outputBorderSliderToWidth(u.borderWidthSlider.Value)
					if u.appConfig.OutputBorderWidth != oldWidth {
						u.applyStrokeStyle()
						u.borderSettingsDirty = true
					}
					return dims
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsValueLabel(gtx, fmt.Sprintf("%dpx", u.appConfig.OutputBorderWidth))
				}),
			)
		}),
	)
	if u.borderSettingsDirty && !u.borderWidthSlider.Dragging() {
		u.persistConfig()
		u.borderSettingsDirty = false
	}
	return dims
}

func (u *windowUI) layoutHighlighterSettings(gtx layout.Context) layout.Dimensions {
	return u.layoutSettingsWithPreview(gtx, u.layoutHighlighterSettingsControls, u.layoutHighlighterSettingsPreview)
}

func (u *windowUI) layoutHighlighterSettingsControls(gtx layout.Context) layout.Dimensions {
	oldWidth := u.appConfig.HighlighterWidth
	oldAlpha := u.appConfig.HighlighterAlpha
	dims := layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsControlLabel(gtx, "색상")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutTargetChip(gtx, &u.highlightPickerButton, colorTargetHighlight)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsControlLabel(gtx, "두께")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(180))
					gtx.Constraints.Max.X = gtx.Dp(unit.Dp(180))
					dims := material.Slider(u.theme, &u.highlightWidthSlider).Layout(gtx)
					u.appConfig.HighlighterWidth = highlighterSliderToWidth(u.highlightWidthSlider.Value)
					if u.appConfig.HighlighterWidth != oldWidth {
						u.applyStrokeStyle()
						u.highlightSettingsDirty = true
					}
					return dims
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsValueLabel(gtx, fmt.Sprintf("%dpx", u.appConfig.HighlighterWidth))
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsControlLabel(gtx, "불투명도")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(180))
					gtx.Constraints.Max.X = gtx.Dp(unit.Dp(180))
					dims := material.Slider(u.theme, &u.highlightAlphaSlider).Layout(gtx)
					u.appConfig.HighlighterAlpha = highlighterSliderToAlpha(u.highlightAlphaSlider.Value)
					if u.appConfig.HighlighterAlpha != oldAlpha {
						u.applyStrokeStyle()
						u.highlightSettingsDirty = true
					}
					return dims
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsValueLabel(gtx, fmt.Sprintf("%d%%", u.appConfig.HighlighterAlpha*100/255))
				}),
			)
		}),
	)
	if u.highlightSettingsDirty && !u.highlightWidthSlider.Dragging() && !u.highlightAlphaSlider.Dragging() {
		u.persistConfig()
		u.highlightSettingsDirty = false
	}
	return dims
}

func (u *windowUI) layoutMosaicSettings(gtx layout.Context) layout.Dimensions {
	return u.layoutSettingsWithPreview(gtx, u.layoutMosaicSettingsControls, u.layoutMosaicSettingsPreview)
}

func (u *windowUI) layoutMosaicSettingsControls(gtx layout.Context) layout.Dimensions {
	oldBlockSize := u.appConfig.MosaicBlockSize
	oldWidth := u.appConfig.MosaicWidth
	dims := layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsControlLabel(gtx, "블록 크기")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(180))
					gtx.Constraints.Max.X = gtx.Dp(unit.Dp(180))
					dims := material.Slider(u.theme, &u.mosaicBlockSizeSlider).Layout(gtx)
					u.appConfig.MosaicBlockSize = mosaicSliderToBlockSize(u.mosaicBlockSizeSlider.Value)
					if u.appConfig.MosaicBlockSize != oldBlockSize {
						u.applyStrokeStyle()
						u.mosaicSettingsDirty = true
					}
					return dims
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsValueLabel(gtx, fmt.Sprintf("%dpx", u.appConfig.MosaicBlockSize))
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsControlLabel(gtx, "펜 굵기")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(180))
					gtx.Constraints.Max.X = gtx.Dp(unit.Dp(180))
					dims := material.Slider(u.theme, &u.mosaicWidthSlider).Layout(gtx)
					u.appConfig.MosaicWidth = mosaicSliderToWidth(u.mosaicWidthSlider.Value)
					if u.appConfig.MosaicWidth != oldWidth {
						u.applyStrokeStyle()
						u.mosaicSettingsDirty = true
					}
					return dims
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsValueLabel(gtx, fmt.Sprintf("%dpx", u.appConfig.MosaicWidth))
				}),
			)
		}),
	)
	if u.mosaicSettingsDirty && !u.mosaicBlockSizeSlider.Dragging() && !u.mosaicWidthSlider.Dragging() {
		u.persistConfig()
		u.mosaicSettingsDirty = false
	}
	return dims
}

func (u *windowUI) layoutSettingsWithPreview(gtx layout.Context, controls, preview layout.Widget) layout.Dimensions {
	if settingsPreviewStacked(gtx) {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(10))}.Layout(gtx,
			layout.Rigid(controls),
			layout.Rigid(preview),
		)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(12))}.Layout(gtx,
		layout.Rigid(controls),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
		}),
		layout.Rigid(preview),
	)
}

func settingsPreviewStacked(gtx layout.Context) bool {
	return gtx.Constraints.Max.X < gtx.Dp(unit.Dp(720)) || settingsTextScale(gtx) > 1.3
}

func settingsTextScale(gtx layout.Context) float32 {
	pxPerDp := gtx.Metric.PxPerDp
	if pxPerDp <= 0 {
		pxPerDp = 1
	}
	pxPerSp := gtx.Metric.PxPerSp
	if pxPerSp <= 0 {
		pxPerSp = pxPerDp
	}
	return pxPerSp / pxPerDp
}

func (u *windowUI) layoutSettingsPreviewCard(gtx layout.Context, drawPreview func(*op.Ops, image.Rectangle)) layout.Dimensions {
	size := image.Pt(min(gtx.Dp(unit.Dp(160)), gtx.Constraints.Max.X), gtx.Dp(unit.Dp(112)))
	if size.X <= 0 {
		return layout.Dimensions{}
	}
	gtx.Constraints = layout.Exact(size)
	rect := image.Rectangle{Max: size}
	paint.FillShape(gtx.Ops, chromeBackground, clip.RRect{Rect: rect, SE: 14, SW: 14, NW: 14, NE: 14}.Op(gtx.Ops))

	labelOffset := op.Offset(image.Pt(gtx.Dp(unit.Dp(10)), gtx.Dp(unit.Dp(7)))).Push(gtx.Ops)
	label := material.Body2(u.theme, "미리보기")
	label.TextSize = unit.Sp(10)
	label.Color = color.NRGBA{R: 148, G: 163, B: 184, A: 255}
	labelGtx := gtx
	labelGtx.Constraints.Min = image.Point{}
	labelGtx.Constraints.Max = image.Pt(size.X-gtx.Dp(unit.Dp(20)), gtx.Dp(unit.Dp(18)))
	label.Layout(labelGtx)
	labelOffset.Pop()

	preview := image.Rect(
		gtx.Dp(unit.Dp(10)),
		gtx.Dp(unit.Dp(30)),
		size.X-gtx.Dp(unit.Dp(10)),
		size.Y-gtx.Dp(unit.Dp(9)),
	)
	inside := clip.Rect(preview).Push(gtx.Ops)
	drawPreview(gtx.Ops, preview)
	inside.Pop()
	return layout.Dimensions{Size: size}
}

func (u *windowUI) layoutStrokeSettingsPreview(gtx layout.Context) layout.Dimensions {
	return u.layoutSettingsPreviewCard(gtx, func(ops *op.Ops, bounds image.Rectangle) {
		style := u.controller.AnnotationStyle
		stroke := color.NRGBA{R: style.ColorRGBA[0], G: style.ColorRGBA[1], B: style.ColorRGBA[2], A: 255}
		y := float32((bounds.Min.Y + bounds.Max.Y) / 2)
		from := f32.Pt(float32(bounds.Min.X+10), y)
		to := f32.Pt(float32(bounds.Max.X-10), y)
		drawIconLine(ops, from, to, color.NRGBA{R: 255, G: 255, B: 255, A: 70}, float32(style.Width)+2)
		drawIconLine(ops, from, to, stroke, float32(style.Width))
	})
}

func (u *windowUI) layoutHighlighterSettingsPreview(gtx layout.Context) layout.Dimensions {
	return u.layoutSettingsPreviewCard(gtx, func(ops *op.Ops, bounds image.Rectangle) {
		paper := color.NRGBA{R: 241, G: 245, B: 249, A: 255}
		paint.FillShape(ops, paper, clip.RRect{Rect: bounds, SE: 7, SW: 7, NW: 7, NE: 7}.Op(ops))
		style := u.controller.HighlighterStyle
		highlight := color.NRGBA{R: style.ColorRGBA[0], G: style.ColorRGBA[1], B: style.ColorRGBA[2], A: style.ColorRGBA[3]}
		y := float32((bounds.Min.Y + bounds.Max.Y) / 2)
		drawIconLine(ops, f32.Pt(float32(bounds.Min.X+8), y), f32.Pt(float32(bounds.Max.X-8), y), highlight, float32(style.Width))

		textOffset := op.Offset(bounds.Min).Push(ops)
		textGtx := gtx
		textGtx.Constraints = layout.Exact(bounds.Size())
		layout.Center.Layout(textGtx, func(gtx layout.Context) layout.Dimensions {
			label := material.H6(u.theme, "A a  B b  C c")
			label.TextSize = unit.Sp(22)
			label.Color = color.NRGBA{R: 30, G: 41, B: 59, A: 255}
			return label.Layout(gtx)
		})
		textOffset.Pop()
	})
}

func (u *windowUI) layoutMosaicSettingsPreview(gtx layout.Context) layout.Dimensions {
	return u.layoutSettingsPreviewCard(gtx, func(ops *op.Ops, bounds image.Rectangle) {
		baseColors := []color.NRGBA{
			{R: 30, G: 64, B: 175, A: 255},
			{R: 14, G: 165, B: 233, A: 255},
			{R: 244, G: 63, B: 94, A: 255},
			{R: 250, G: 204, B: 21, A: 255},
		}
		stripe := max(3, gtx.Dp(unit.Dp(6)))
		for x := bounds.Min.X; x < bounds.Max.X; x += stripe {
			shade := baseColors[(x-bounds.Min.X)/stripe%len(baseColors)]
			paint.FillShape(ops, shade, clip.Rect(image.Rect(x, bounds.Min.Y, min(x+stripe, bounds.Max.X), bounds.Max.Y)).Op())
		}

		width := max(1, u.appConfig.MosaicWidth)
		center := image.Pt((bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2)
		mask := clip.Ellipse(cursorEllipse(editor.Point{X: center.X, Y: center.Y}, float32(width)/2)).Push(ops)
		block := max(1, u.appConfig.MosaicBlockSize)
		for y := bounds.Min.Y; y < bounds.Max.Y; y += block {
			for x := bounds.Min.X; x < bounds.Max.X; x += block {
				shade := baseColors[((x-bounds.Min.X)/block+(y-bounds.Min.Y)/block)%len(baseColors)]
				shade.R = uint8((uint16(shade.R) + 90) / 2)
				shade.G = uint8((uint16(shade.G) + 90) / 2)
				shade.B = uint8((uint16(shade.B) + 90) / 2)
				paint.FillShape(ops, shade, clip.Rect(image.Rect(x, y, min(x+block, bounds.Max.X), min(y+block, bounds.Max.Y))).Op())
			}
		}
		mask.Pop()
		outline := clip.Ellipse(cursorEllipse(editor.Point{X: center.X, Y: center.Y}, float32(width)/2)).Path(ops)
		paint.FillShape(ops, color.NRGBA{R: 224, G: 231, B: 255, A: 230}, clip.Stroke{Path: outline, Width: 1.5}.Op())
	})
}

func (u *windowUI) layoutTargetChip(gtx layout.Context, button *widget.Clickable, target string) layout.Dimensions {
	rgba := u.targetColor(target)
	return u.layoutColorChip(gtx, button, rgbName(rgba), rgba)
}

func (u *windowUI) layoutTextSettings(gtx layout.Context) layout.Dimensions {
	return u.layoutSettingsWithPreview(gtx, u.layoutTextSettingsControls, func(gtx layout.Context) layout.Dimensions {
		return u.layoutSettingsPreviewCard(gtx, func(ops *op.Ops, bounds image.Rectangle) {
			paint.FillShape(ops, color.NRGBA{R: 241, G: 245, B: 249, A: 255}, clip.UniformRRect(bounds, 7).Op(ops))
			defer clip.Rect(bounds).Push(ops).Pop()
			defer op.Offset(bounds.Min).Push(ops).Pop()
			style := u.defaultTextStyle()
			gtx.Constraints = layout.Exact(bounds.Size())
			layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max = image.Pt(10000, 10000)
				label := material.Label(u.theme, unit.Sp(float32(style.FontSize)/max(0.1, gtx.Metric.PxPerSp)), "가나 Aa")
				label.Color = color.NRGBA{R: style.ColorRGBA[0], G: style.ColorRGBA[1], B: style.ColorRGBA[2], A: 255}
				label.MaxLines = 1
				label.Font.Typeface = font.Typeface(string(style.FontFamily) + ", Malgun Gothic, sans-serif")
				return label.Layout(gtx)
			})
		})
	})
}

func (u *windowUI) layoutTextSettingsControls(gtx layout.Context) layout.Dimensions {
	size := int(u.defaultTextStyle().FontSize)
	dims := layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutSettingsControlLabel(gtx, "기본 글꼴")
			})}
			current := u.defaultTextStyle().FontFamily
			for i, family := range textFontFamilies() {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					style := toggleButton(u.theme, &u.textFontDefaultButtons[i], textFontFamilyLabel(family), family == current)
					style.TextSize = unit.Sp(12)
					style.Inset = layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(10), Right: unit.Dp(10)}
					return style.Layout(gtx)
				}))
			}
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(5))}.Layout(gtx, children...)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsControlLabel(gtx, "기본 색상")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutTargetChip(gtx, &u.textColorDefaultButton, colorTargetTextDefault)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsControlLabel(gtx, "기본 크기")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(220))
					gtx.Constraints.Max.X = gtx.Dp(unit.Dp(220))
					before := u.textSizeSlider.Value
					dims := material.Slider(u.theme, &u.textSizeSlider).Layout(gtx)
					if u.textSizeSlider.Value != before {
						size = sliderToTextSize(u.textSizeSlider.Value)
						u.appConfig.TextSize = size
						u.textSettingsDirty = true
					}
					return dims
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutSettingsValueLabel(gtx, fmt.Sprintf("%dpx", size))
				}),
			)
		}),
	)
	if u.textSettingsDirty && !u.textSizeSlider.Dragging() {
		u.persistConfig()
		u.textSettingsDirty = false
	}
	return dims
}

const (
	minDefaultTextSize = 8
	maxDefaultTextSize = 120
)

func textSizeToSlider(size int) float32 {
	size = max(minDefaultTextSize, min(size, maxDefaultTextSize))
	return float32(size-minDefaultTextSize) / (maxDefaultTextSize - minDefaultTextSize)
}

func sliderToTextSize(value float32) int {
	return minDefaultTextSize + int(math.Round(float64(value)*(maxDefaultTextSize-minDefaultTextSize)))
}

// Brush widths use a squared scale: small widths get most of the slider, where a
// pixel matters, and large ones stay reachable.
func brushToSlider(value, low, high int) float32 {
	value = max(low, min(value, high))
	return float32(math.Sqrt(float64(value-low) / float64(high-low)))
}

func sliderToBrush(value float32, low, high int) int {
	t := float64(clampUnit(value))
	return low + int(math.Round(t*t*float64(high-low)))
}

func widthToSlider(width int) float32 { return brushToSlider(width, 1, config.MaxStrokeWidth) }

func sliderToWidth(value float32) int { return sliderToBrush(value, 1, config.MaxStrokeWidth) }

func outputBorderWidthToSlider(width int) float32 {
	if width < 1 {
		width = 1
	}
	if width > 32 {
		width = 32
	}
	return float32(width-1) / 31
}

func outputBorderSliderToWidth(value float32) int {
	if value < 0 {
		value = 0
	}
	if value > 1 {
		value = 1
	}
	return 1 + int(math.Round(float64(value*31)))
}

func highlighterWidthToSlider(width int) float32 {
	return brushToSlider(width, 4, config.MaxHighlighterWidth)
}

func highlighterSliderToWidth(value float32) int {
	return sliderToBrush(value, 4, config.MaxHighlighterWidth)
}

func highlighterAlphaToSlider(alpha int) float32 {
	if alpha < 40 {
		alpha = 40
	}
	if alpha > 255 {
		alpha = 255
	}
	return float32(alpha-40) / 215
}

func highlighterSliderToAlpha(value float32) int {
	if value < 0 {
		value = 0
	}
	if value > 1 {
		value = 1
	}
	return 40 + int(math.Round(float64(value*215)))
}

func mosaicBlockSizeToSlider(size int) float32 {
	if size < 4 {
		size = 4
	}
	if size > 40 {
		size = 40
	}
	return float32(size-4) / 36
}

func mosaicSliderToBlockSize(value float32) int {
	if value < 0 {
		value = 0
	}
	if value > 1 {
		value = 1
	}
	return 4 + int(math.Round(float64(value*36)))
}

func mosaicWidthToSlider(width int) float32 {
	return brushToSlider(width, config.MinMosaicWidth, config.MaxMosaicWidth)
}

func mosaicSliderToWidth(value float32) int {
	return sliderToBrush(value, config.MinMosaicWidth, config.MaxMosaicWidth)
}

func validCaptureMode(mode string) bool {
	switch mode {
	case "Region", "Window", "Scroll", "Freeform", "Fullscreen":
		return true
	default:
		return false
	}
}

func nextCaptureMode(current string) string {
	modes := []string{"Region", "Window", "Scroll", "Freeform", "Fullscreen"}
	for i, mode := range modes {
		if mode == current {
			return modes[(i+1)%len(modes)]
		}
	}
	return modes[0]
}

func (u *windowUI) saveConfigStatus(success string) {
	save := u.saveConfig
	if save == nil {
		save = config.Save
	}
	if err := save(u.appConfig); err != nil {
		u.status = success + " (설정 저장 실패: " + err.Error() + ")"
		u.showToastDetail("설정 저장 실패", err.Error())
		return
	}
	u.status = success
	u.showToast(success)
}

func (u *windowUI) saveConfigCandidate(next config.Config, success string) bool {
	save := u.saveConfig
	if save == nil {
		save = config.Save
	}
	if err := save(next); err != nil {
		u.status = success + " 실패: " + err.Error()
		u.showToastDetail("설정 저장 실패", err.Error())
		return false
	}
	u.status = success
	u.showToast(success)
	return true
}

func (u *windowUI) persistConfig() {
	save := u.saveConfig
	if save == nil {
		save = config.Save
	}
	if err := save(u.appConfig); err != nil {
		u.status = "설정 저장 실패: " + err.Error()
	}
}
