package theme

import (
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

// Global reads appearance.toml and the named theme once. A missing selector
// returns nil, nil so Options.Theme keeps its system and touch defaults.
// Errors also return a nil theme; callers can log and continue.
func Global() (*goi.Theme, error) {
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
	}
	if err := decode(data, &config); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	file, err := Path(config.Theme)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	t, err := Load(file)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
