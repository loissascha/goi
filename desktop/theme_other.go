//go:build (!linux && !windows && !darwin && !js) || ios

package desktop

// PrefersDark uses Goi's dark fallback on unsupported platforms.
func PrefersDark() bool { return true }
