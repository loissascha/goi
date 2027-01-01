package theme

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/loissascha/goi"
)

func TestDocument(t *testing.T) {
	d, err := Decode([]byte(`base = "light"
[colors]
accent = "#ABC"
sidebar = "#321"
[metrics]
radius = 0
row-height = 27.5
[regions.sidebar.colors]
text = "#FFE"
[regions."files.preview".metrics]
gap = 0
[regions."files.preview".colors]
selection = "#FF008080"`))
	if err != nil {
		t.Fatal(err)
	}
	data, err := d.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	for _, read := range []func() (goi.Theme, error){d.Resolve, func() (goi.Theme, error) { return Parse(data) }} {
		root, err := read()
		if err != nil {
			t.Fatal(err)
		}
		side := root.Region("sidebar")
		nested := side.Region("files.preview")
		if root.Background != goi.Light().Background || root.Radius != 0 || root.RowHeight != 27.5 ||
			goi.Hex(root.Accent) != "#AABBCC" || side.Background != root.Sidebar || side.Panel != root.Sidebar ||
			goi.Hex(side.Text) != "#FFFFEE" || nested.Text != side.Text || nested.Gap != 0 ||
			goi.Hex(nested.Selection) != "#FF008080" || root.Region("missing") != root || root.Gap == 0 {
			t.Fatalf("bad inheritance: %+v %+v %+v", root, side, nested)
		}
	}
	snapshot, _ := d.Resolve()
	d.Regions["sidebar"].Colors["text"] = "#000"
	if goi.Hex(snapshot.Region("sidebar").Text) != "#FFFFEE" {
		t.Fatal("live document mutated snapshot")
	}
}

func TestInvalid(t *testing.T) {
	for _, input := range []string{
		`base = "unknown"`, `font = "anything"`, `colors.text = "pink"`, `colors.unknown = "#abc"`,
		`metrics.height = 0`, `metrics.font-size = nan`, `metrics.radius = inf`, `metrics.gap = -1`,
		`regions.x.metrics.padding = 900`, `regions.x.layout = true`, `regions.x.colors.panel = "#00000000"`,
		`regions." ".colors.accent = "#abc"`, `metrics.fontsize = 5`,
	} {
		if _, err := Parse([]byte(input)); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
	for _, name := range []string{"", ".", "..", "../test", "a/b", `..\test`, "/tmp", "C:bad"} {
		if _, err := Path(name); err == nil {
			t.Errorf("accepted name %q", name)
		}
	}
}

func TestGlobal(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("XDG config directory")
	}
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	if th, err := Global(); th != nil || err != nil {
		t.Fatalf("missing config: %v %v", th, err)
	}
	dir := filepath.Join(root, "goi")
	path := filepath.Join(dir, "themes", "Ocean blue.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(name, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(dir, "appearance.toml")
	write(config, `window_buttons="close:minimize,maximize"`)
	if th, err := Global(); th != nil || err != nil {
		t.Fatal(th, err)
	}
	if left, right, err := WindowButtons(); err != nil || len(left) != 1 || left[0] != goi.CloseButton || len(right) != 2 || right[0] != goi.MinimizeButton || right[1] != goi.MaximizeButton {
		t.Fatal(left, right, err)
	}
	write(config, `window_buttons="close:close"`)
	if _, _, err := WindowButtons(); err == nil {
		t.Fatal("accepted duplicate window buttons")
	}
	write(config, `icons = "lucide"`)
	if th, err := Global(); th != nil || err != nil {
		t.Fatal(th, err)
	}
	if n, err := IconTheme(); n != "lucide" || err != nil {
		t.Fatal(n, err)
	}
	write(config, "theme = \"Ocean blue\"\nicons_dark = \"black\"\nicons_light = \"white\"")
	for dark, want := range map[bool]string{true: "black", false: "white"} {
		if n, err := iconTheme(func() bool { return dark }); n != want || err != nil {
			t.Fatal(n, err)
		}
	}
	write(config, "theme_light=\"Ocean blue\"\nicons_dark=\"lucide\"")
	write(path, `icons="Suggested"`)
	calls := 0
	if n, err := iconTheme(func() bool { calls++; return false }); n != "Suggested" || err != nil || calls != 1 {
		t.Fatal(n, err, calls)
	}
	write(path, "base=\"bad\"\nicons=\"Ignored\"")
	if n, err := iconTheme(func() bool { return false }); n != "" || err == nil {
		t.Fatal(n, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	write(config, `theme = "Ocean blue"`)
	if th, err := Global(); th != nil || err == nil {
		t.Fatal("missing selected theme")
	}
	write(path, `base = "light"`)
	if th, err := Global(); err != nil || th == nil || *th != goi.Light() {
		t.Fatalf("global = %v, %v", th, err)
	}
	write(config, `theme = "../other"`)
	if th, err := Global(); th != nil || err == nil {
		t.Fatal("invalid selector")
	}
	write(filepath.Join(dir, "themes", "Night.toml"), `base = "dark"`)
	light, dark := goi.Light(), goi.Dark()
	for _, tc := range []struct {
		settings    string
		light, dark *goi.Theme
	}{
		{"theme_light = 'Ocean blue'\ntheme_dark = 'Night'", &light, &dark},
		{"theme = 'Ocean blue'\ntheme_dark = 'Night'", &light, &dark},
		{"theme = 'Night'\ntheme_light = 'Ocean blue'", &light, &dark},
		{"theme_light = 'Ocean blue'", &light, nil},
		{"theme_dark = 'Night'", nil, &dark},
	} {
		write(config, tc.settings)
		for mode, want := range map[bool]*goi.Theme{false: tc.light, true: tc.dark} {
			got, err := global(func() bool { return mode })
			if err != nil || (got == nil) != (want == nil) || got != nil && *got != *want {
				t.Errorf("%s (dark=%t): got %v, %v; want %v", tc.settings, mode, got, err, want)
			}
		}
	}
	write(config, `theme = "Night"`)
	if _, err := global(func() bool { t.Fatal("fixed theme queried OS"); return false }); err != nil {
		t.Fatal(err)
	}
	write(config, "theme = 'Night'\ntheme_light = 'Missing'")
	if _, err := global(func() bool { return false }); err == nil {
		t.Fatal("missing selected override should report an error")
	}
}
