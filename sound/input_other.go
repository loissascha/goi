//go:build (!linux && !windows && !darwin && !js) || ios || (android && !cgo)

package sound

func inputDevices() ([]InputDevice, error)            { return nil, ErrInputUnsupported }
func (*Input) openInput(InputOptions) (func(), error) { return nil, ErrInputUnsupported }
