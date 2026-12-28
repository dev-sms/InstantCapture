package ui

import (
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

const printScreenHotkey = "PrintScreen"

// printScreenConflict reports that PrintScreen is the shortcut but Windows opens
// its own capture tool with it. Windows can turn that back on at any time.
func (u *windowUI) printScreenConflict() bool {
	return u.appConfig.Hotkey == printScreenHotkey && u.snippingUsesKey != nil && u.snippingUsesKey()
}

// takePrintScreen turns the Windows setting off after the user agreed to it.
func (u *windowUI) takePrintScreen() {
	if err := u.setSnippingUsesKey(false); err != nil {
		u.status = "Windows 설정 변경 실패: " + err.Error()
		u.showToastDetail("Windows 설정 변경 실패", err.Error())
		return
	}
	next := u.appConfig
	next.PrintScreenTaken = true
	if !u.saveConfigCandidate(next, "이제 PrintScreen으로 캡처합니다") {
		_ = u.setSnippingUsesKey(true)
		return
	}
	u.appConfig = next
	if u.reregisterHotkey != nil {
		// A shortcut registered while Windows owned the key may stay silent.
		if err := u.reregisterHotkey(); err != nil {
			u.status = "단축키 등록 실패: " + err.Error()
			u.showToastDetail("단축키 등록 실패", err.Error())
			return
		}
	}
	u.showToastDetail(u.status, "캡처 도구가 계속 열리면 다시 로그인해 주세요")
}

// returnPrintScreen gives the key back to Windows once another shortcut is used.
func (u *windowUI) returnPrintScreen() {
	if u.setSnippingUsesKey == nil {
		return
	}
	if err := u.setSnippingUsesKey(true); err != nil {
		u.status = "Windows 설정 되돌리기 실패: " + err.Error()
		u.showToastDetail("Windows 설정 되돌리기 실패", err.Error())
	}
}

func (u *windowUI) layoutPrintScreenConflict(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(unit.Dp(8))}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				label := material.Body2(u.theme, "Windows 캡처 도구가 PrintScreen 키를 쓰고 있습니다. Windows 설정에서 끄고 InstantCapture로 쓸까요? 다른 단축키로 바꾸면 원래대로 되돌립니다.")
				label.TextSize = unit.Sp(12)
				label.Color = hintWarning
				return label.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return toggleButton(u.theme, &u.takePrintScreenButton, "끄고 InstantCapture로 쓰기", true).Layout(gtx)
			}),
		)
	})
}
