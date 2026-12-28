//go:build windows

package windows

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestPrintScreenSnippingSetting(t *testing.T) {
	path := fmt.Sprintf(`Software\InstantCaptureTest-%d`, os.Getpid())
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	key.Close()
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, path) })

	const windows10, windows11 = 19045, 26100
	if printScreenSnipping(path, windows10) || !printScreenSnipping(path, windows11) {
		t.Fatal("a missing value should mean off on Windows 10 and on on Windows 11")
	}
	for _, on := range []bool{false, true} {
		if err := setPrintScreenSnipping(path, on); err != nil {
			t.Fatal(err)
		}
		if printScreenSnipping(path, windows10) != on || printScreenSnipping(path, windows11) != on {
			t.Fatalf("setting was not stored as %v", on)
		}
	}
}
