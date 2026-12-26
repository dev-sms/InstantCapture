//go:build !windows

package windows

import "image"

type RegionOutline struct{}

func ShowRegionOutline(image.Rectangle, string) (*RegionOutline, error) {
	return &RegionOutline{}, nil
}
func (o *RegionOutline) Close()  {}
func CursorInWindow(string) bool { return true }
