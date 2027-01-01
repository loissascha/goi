//go:build !android

package appearance

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func desktopButtons() Layout {
	root, _ := os.UserConfigDir()
	desktop := os.Getenv("XDG_CURRENT_DESKTOP")
	if desktop == "" {
		desktop = os.Getenv("XDG_SESSION_DESKTOP")
	}
	return detect(root, desktop, query)
}

func query(program string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.WaitDelay = 50 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(string(out)), `'"`)
}

// Read just the relevant group. An explicitly empty KWin side differs
// from an absent key, which inherits the default buttons on that side.
func section(root, file, group string) map[string]string {
	if root == "" {
		return nil
	}
	f, err := os.Open(filepath.Join(root, file))
	if err != nil {
		return nil
	}
	defer f.Close()
	result := make(map[string]string)
	active := false
	scan := bufio.NewScanner(io.LimitReader(f, 1<<20))
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if strings.HasPrefix(line, "[") {
			active = line == group
			continue
		}
		if k, v, ok := strings.Cut(line, "="); active && ok {
			result[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `'"`)
		}
	}
	return result
}

func detect(root, desktop string, read func(string, ...string) string) Layout {
	var schema string
	for name := range strings.SplitSeq(strings.ToLower(desktop), ":") {
		switch name {
		case "kde", "plasma":
			conf := section(root, "kwinrc", "[org.kde.kdecoration2]")
			left, hasLeft := conf["ButtonsOnLeft"]
			right, hasRight := conf["ButtonsOnRight"]
			if hasLeft || hasRight {
				if !hasRight {
					right = "IAX"
				}
				if l := letters(left, right, "IAX"); len(l.Left)+len(l.Right) > 0 {
					return l
				}
			}
			return standard(false)
		case "xfce", "xfce4":
			value := read("xfconf-query", "-c", "xfwm4", "-p", "/general/button_layout")
			if left, right, ok := strings.Cut(value, "|"); ok {
				if l := letters(left, right, "HMC"); len(l.Left)+len(l.Right) > 0 {
					return l
				}
			}
		case "gnome", "unity", "budgie", "pantheon":
			schema = "org.gnome.desktop.wm.preferences"
		case "cinnamon", "x-cinnamon":
			schema = "org.cinnamon.desktop.wm.preferences"
		case "mate":
			schema = "org.mate.Marco.general"
		}
		if schema != "" {
			break
		}
	}
	if schema != "" {
		if l, ok := parse(read("gsettings", "get", schema, "button-layout"), true); ok {
			return l
		}
	}
	// Avoid using an unrelated installed desktop's GSettings defaults.
	for _, file := range []string{"gtk-4.0/settings.ini", "gtk-3.0/settings.ini"} {
		if l, ok := parse(section(root, file, "[Settings]")["gtk-decoration-layout"], true); ok {
			return l
		}
	}
	return Layout{}
}

func letters(left, right, keys string) Layout {
	var l Layout
	var seen [4]bool
	for i, side := range []string{left, right} {
		for _, c := range side {
			index := strings.IndexRune(keys, c)
			if index < 0 || seen[index+1] {
				continue
			}
			b := Button(index + 1)
			seen[b] = true
			if i == 0 {
				l.Left = append(l.Left, b)
			} else {
				l.Right = append(l.Right, b)
			}
		}
	}
	return l
}
