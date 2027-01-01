//go:build !linux || android || sdl3 || (goix11 && !goiwayland)

package layer

func (*App) run() error                { return ErrUnsupported }
func (*Surface) show() error           { return ErrUnsupported }
func Probe() (uint32, []Output, error) { return 0, nil, ErrUnsupported }
