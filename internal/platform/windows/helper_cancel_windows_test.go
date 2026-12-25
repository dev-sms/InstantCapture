//go:build windows

package windows

import "testing"

func TestHelperCanceledOnlyForCancelCode(t *testing.T) {
	for stdout, want := range map[string]bool{
		`{"ok":false,"errorCode":"SCROLL_CANCELED","message":"x"}`:       true,
		`{"ok":false,"errorCode":"SCROLL_RESTORE_FAILED","message":"x"}`: false,
		"": false,
	} {
		if got := helperCanceled([]byte(stdout)); got != want {
			t.Errorf("helperCanceled(%q) = %v, want %v", stdout, got, want)
		}
	}
}
