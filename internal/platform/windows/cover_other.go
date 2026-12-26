//go:build !windows

package windows

import "image"

type WindowCover struct{}

func NewWindowCover(string) *WindowCover           { return &WindowCover{} }
func (c *WindowCover) Cover(image.Rectangle) error { return nil }
func (c *WindowCover) Uncover(bool) error          { return nil }
func DisableWindowAnimation(uintptr) error         { return nil }
