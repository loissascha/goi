package goi

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ParseShortcut reads a single chord such as "Primary+Shift+S". Primary
// means Command on macOS and Control elsewhere. Empty text unbinds a command.
func ParseShortcut(text string) (Shortcut, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return Shortcut{}, nil
	}
	var mods Modifiers
	for s != "+" {
		part, rest, ok := strings.Cut(s, "+")
		if !ok {
			break
		}
		var m Modifiers
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "primary":
			m = ModShortcut
		case "ctrl":
			m = ModCtrl
		case "cmd", "super":
			m = ModSuper
		case "alt":
			m = ModAlt
		case "shift":
			m = ModShift
		default:
			return Shortcut{}, fmt.Errorf("goi: unknown modifier %q", part)
		}
		if mods&m != 0 {
			return Shortcut{}, fmt.Errorf("goi: repeated modifier %q", part)
		}
		mods |= m
		s = strings.TrimSpace(rest)
	}
	var key rune
	switch strings.ToLower(s) {
	case "space":
		key = KeySpace
	case "esc", "escape":
		key = KeyEscape
	default:
		r, n := utf8.DecodeRuneInString(s)
		if n != len(s) || n == 0 || r == utf8.RuneError && n == 1 || !unicode.IsGraphic(r) || unicode.IsSpace(r) {
			return Shortcut{}, fmt.Errorf("goi: expected one character, Space or Esc in %q", text)
		}
		key = unicode.ToUpper(r)
	}
	return Shortcut{Key: key, Mods: mods}, nil
}

// BindShortcuts returns a copy of tools with overrides keyed by tool ID.
// Unknown preferences are ignored. Invalid chords, duplicate IDs and conflicts
// (including disabled tools) reject the entire update. Call on settings changes.
func BindShortcuts(tools []Tool, overrides map[string]string) ([]Tool, error) {
	out := make([]Tool, len(tools))
	ids := make(map[string]bool, len(tools))
	used := make(map[Shortcut]string, len(tools))
	for j, t := range tools {
		if t.ID == "" || ids[t.ID] {
			return nil, fmt.Errorf("goi: empty or duplicate tool ID %q", t.ID)
		}
		ids[t.ID] = true
		if text, ok := overrides[t.ID]; ok {
			k, err := ParseShortcut(text)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", t.ID, err)
			}
			t.Shortcut = k
		}
		if k := t.Shortcut; k.Key != 0 {
			k.Key = unicode.ToUpper(k.Key)
			if prev, ok := used[k]; ok {
				return nil, fmt.Errorf("goi: %s assigned to both %q and %q", k, prev, t.ID)
			}
			used[k] = t.ID
		}
		out[j] = t
	}
	return out, nil
}
