package theme

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/loissascha/goi"
)

// Dir returns the per-user Goi directory without creating it.
func Dir() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "goi"), nil
}

// Path returns the shared TOML path for a theme name, excluding extensions.
func Path(name string) (string, error) {
	if !filepath.IsLocal(name) || name == "." || name == ".." ||
		strings.ContainsAny(name, `/\:`) || strings.TrimSpace(name) != name {
		return "", fmt.Errorf("invalid theme name %q: use a name without a path", name)
	}
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "themes", name+".toml"), nil
}

// Load reads a standalone theme from an application-chosen file.
func Load(path string) (goi.Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return goi.Theme{}, err
	}
	t, err := Parse(data)
	if err != nil {
		return goi.Theme{}, fmt.Errorf("%s: %w", path, err)
	}
	return t, nil
}

// Global reads appearance.toml once. The OS preference selects theme_dark
// or theme_light when present, falling back to theme. A missing selector or
// unconfigured mode returns nil, nil to keep the system and touch defaults.
// Errors also return a nil theme; callers can log and continue.
func Global() (*goi.Theme, error) {
	return global(goi.PrefersDark)
}

func global(prefersDark func() bool) (*goi.Theme, error) {
	c, err := appearance()
	if err != nil {
		return nil, err
	}
	name := selectName(c.Theme, c.Light, c.Dark, prefersDark)
	if name == "" {
		return nil, nil
	}
	file, err := Path(name)
	if err != nil {
		return nil, err
	}
	t, err := Load(file)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

type preferences struct {
	Theme      string `toml:"theme"`
	Light      string `toml:"theme_light"`
	Dark       string `toml:"theme_dark"`
	Icons      string `toml:"icons"`
	IconsLight string `toml:"icons_light"`
	IconsDark  string `toml:"icons_dark"`
}

func selectName(base, light, dark string, prefersDark func() bool) string {
	if light == "" && dark == "" {
		return base
	}
	if prefersDark() {
		return cmp.Or(dark, base)
	}
	return cmp.Or(light, base)
}

// IconTheme reads icon preferences without importing a platform provider.
func IconTheme() (string, error) {
	return iconTheme(goi.PrefersDark)
}

func iconTheme(prefersDark func() bool) (string, error) {
	c, err := appearance()
	if err != nil {
		return "", err
	}
	dark := sync.OnceValue(prefersDark)
	if name := selectName(c.Icons, c.IconsLight, c.IconsDark, dark); name != "" {
		return name, nil
	}
	selected := selectName(c.Theme, c.Light, c.Dark, dark)
	if selected == "" {
		return "", nil
	}
	path, err := Path(selected)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	d, err := Decode(data)
	if err == nil && d.Icons != "" {
		_, err = d.Resolve()
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return d.Icons, nil
}

func appearance() (*preferences, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "appearance.toml")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &preferences{}, nil
	}
	if err != nil {
		return nil, err
	}
	var config preferences
	if err := decode(data, &config); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if config == (preferences{}) {
		return nil, fmt.Errorf("%s: expected a theme or icon preference", path)
	}
	return &config, nil
}
