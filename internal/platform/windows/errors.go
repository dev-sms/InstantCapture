package windows

import "errors"

// ErrScrollCanceled reports that the user pressed Esc during a scroll capture.
var ErrScrollCanceled = errors.New("scroll capture canceled")
