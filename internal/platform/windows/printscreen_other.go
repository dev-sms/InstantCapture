//go:build !windows

package windows

func SnippingToolUsesPrintScreen() bool         { return false }
func SetSnippingToolUsesPrintScreen(bool) error { return nil }
