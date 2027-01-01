// Package appearance shares the global selector between themes and native
// window decorations without depending on the widget package.
package appearance

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

type Preferences struct {
	Theme         string `toml:"theme"`
	Light         string `toml:"theme_light"`
	Dark          string `toml:"theme_dark"`
	Icons         string `toml:"icons"`
	IconsLight    string `toml:"icons_light"`
	IconsDark     string `toml:"icons_dark"`
	WindowButtons string `toml:"window_buttons"`
}

func Dir() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "goi"), nil
}

func Decode(data []byte, dst any) error {
	err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(dst)
	switch e := err.(type) {
	case *toml.StrictMissingError:
		return fmt.Errorf("%s", e.String())
	case *toml.DecodeError:
		line, col := e.Position()
		return fmt.Errorf("line %d, column %d: %w", line, col, err)
	}
	return err
}

func Read() (Preferences, error) {
	dir, err := Dir()
	if err != nil {
		return Preferences{}, err
	}
	path := filepath.Join(dir, "appearance.toml")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Preferences{}, nil
	}
	if err != nil {
		return Preferences{}, err
	}
	var c Preferences
	if err := Decode(data, &c); err != nil {
		return Preferences{}, fmt.Errorf("%s: %w", path, err)
	}
	if c == (Preferences{}) {
		return Preferences{}, fmt.Errorf("%s: expected a theme, icon or window button preference", path)
	}
	return c, nil
}
