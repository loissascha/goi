//go:build !sdl3 && !linux && !darwin && !windows && !js

package platform

import (
	"fmt"
	"runtime"
)

const Backend = "unsupported"
const ClientBars = false

type Graphics struct{}

func (*Graphics) Name() (string, error) { return "", errUnsupported }
func Run(*Window) error                 { return errUnsupported }

var errUnsupported = fmt.Errorf("goi: no native window backend for %s; try -tags sdl3", runtime.GOOS)
