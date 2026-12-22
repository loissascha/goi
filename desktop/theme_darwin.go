//go:build !ios

package desktop

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// PrefersDark reads the global appearance before a window backend is initialized.
func PrefersDark() bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleInterfaceStyle").Output()
	// macOS removes AppleInterfaceStyle in light mode.
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
		return false
	}
	return err != nil || strings.TrimSpace(string(out)) == "Dark"
}
