package goi

import "testing"

func TestParseShortcut(t *testing.T) {
	for text, want := range map[string]Shortcut{
		"":                      {},
		" Primary + shift + s ": {Mods: ModShortcut | ModShift, Key: 'S'},
		"ctrl++":                {Mods: ModCtrl, Key: '+'},
		"cmd+alt+Space":         {Mods: ModSuper | ModAlt, Key: KeySpace},
		"Escape":                {Key: KeyEscape},
		"é":                     {Key: 'É'},
	} {
		got, err := ParseShortcut(text)
		if err != nil || got != want {
			t.Errorf("%q: %v %v", text, got, err)
		}
		if again, err := ParseShortcut(got.String()); err != nil || again != want {
			t.Errorf("round trip %q: %v %v", text, again, err)
		}
	}
	for _, text := range []string{"Ctrl+", "Ctrl++K", "Shift+Shift+K", "Super+Cmd+J", "Ctrl+Tab", "Meta+A", "F12", "ab", "\xff", "\x00"} {
		if _, err := ParseShortcut(text); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}

func TestBindShortcuts(t *testing.T) {
	tools := []Tool{{ID: "one", Shortcut: Shortcut{Mods: ModShortcut, Key: 'a'}}, {ID: "two", Disabled: true}}
	for _, text := range []string{"Primary+A", "bad"} {
		if out, err := BindShortcuts(tools, map[string]string{"two": text}); err == nil || out != nil {
			t.Fatal(text, out)
		}
	}
	out, err := BindShortcuts(tools, map[string]string{"one": "", "two": "Primary+A", "old": "invalid"})
	if err != nil || out[0].Shortcut.Key != 0 || out[1].Shortcut.Key != 'A' || !out[1].Disabled || tools[0].Shortcut.Key != 'a' || tools[1].Shortcut.Key != 0 {
		t.Fatal(out, err)
	}
	for _, bad := range [][]Tool{{{}}, {{ID: "x"}, {ID: "x"}}} {
		if _, err := BindShortcuts(bad, nil); err == nil {
			t.Fatal("invalid ID")
		}
	}
}
