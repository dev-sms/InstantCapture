//go:build !windows

package windows

type Countdown struct{}

func ShowCountdown(int) (*Countdown, error) { return &Countdown{}, nil }
func (c *Countdown) Set(int)                {}
func (c *Countdown) Close()                 {}
