//go:build (!js && !windows && !darwin && !linux) || ((ios || android) && !cgo) || (linux && !android && !amd64 && !arm64 && !386 && !arm && !riscv64)

package camera

func devices() ([]Device, error)   { return nil, ErrUnsupported }
func open(Options) (source, error) { return nil, ErrUnsupported }
