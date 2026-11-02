//go:build !windows

package exporter

import (
	"bytes"
	"fmt"
	"image/png"

	"golang.design/x/clipboard"
)

func writeClipboard(payload clipboardPayload) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, payload.pixels); err != nil {
		return fmt.Errorf("encode png: %w", err)
	}
	if err := clipboard.Init(); err != nil {
		return fmt.Errorf("initialize clipboard: %w", err)
	}
	clipboard.Write(clipboard.FmtImage, buf.Bytes())
	return nil
}
