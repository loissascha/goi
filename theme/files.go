package theme

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "appearance.toml")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var config struct {
		Theme string `toml:"theme"`
		Light string `toml:"theme_light"`
		Dark  string `toml:"theme_dark"`
	}
	if err := decode(data, &config); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	name := config.Theme
	if config.Light != "" || config.Dark != "" {
		override := config.Light
		if prefersDark() {
			override = config.Dark
		}
		name = cmp.Or(override, name)
		if name == "" {
			return nil, nil
		}
	} else if name == "" {
		return nil, fmt.Errorf("%s: expected theme, theme_light or theme_dark", path)
	}
	file, err := Path(name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	t, err := Load(file)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
