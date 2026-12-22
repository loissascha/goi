//go:build (!linux && !windows && !darwin && !js) || ((android || ios) && !cgo)

package sound

func inputDevices() ([]InputDevice, error)            { return nil, ErrInputUnsupported }
func (*Input) openInput(InputOptions) (func(), error) { return nil, ErrInputUnsupported }
