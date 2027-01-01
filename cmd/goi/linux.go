package main

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

var debArch = map[string]string{"amd64": "amd64", "arm64": "arm64"}
var linuxArch = map[string]string{"amd64": "x86_64", "arm64": "aarch64"}
var permission = map[string]string{"network": "--share=network", "audio": "--socket=pulseaudio", "graphics": "--device=dri", "ipc": "--share=ipc", "notifications": "--talk-name=org.freedesktop.Notifications"}

const runtimeBranch = "25.08"

func (p project) desktop() string {
	exec := p.slug()
	mime := ""
	if len(p.MIME) > 0 {
		exec += " %F"
		mime = "MimeType=" + strings.Join(p.MIME, ";") + ";\n"
	}
	return fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s\nComment=%s\nExec=%s\nIcon=%s\nTerminal=false\nCategories=Utility;\n%s", strings.ReplaceAll(p.Name, `\`, `\\`), strings.ReplaceAll(p.Description, `\`, `\\`), exec, p.ID, mime)
}
func (p project) metadata() string {
	homepage := ""
	if p.Homepage != "" {
		homepage = `<url type="homepage">` + html.EscapeString(p.Homepage) + `</url>`
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<component type="desktop-application">
  <id>%s</id>
  <name>%s</name>
  <summary>%s</summary>
  <metadata_license>CC0-1.0</metadata_license>
  <project_license>%s</project_license>
  <description><p>%s</p></description>
  <launchable type="desktop-id">%s.desktop</launchable>
  <provides><binary>%s</binary></provides>
  %s
</component>
`, p.ID, html.EscapeString(p.Name), html.EscapeString(p.Description), p.License, html.EscapeString(p.Description), p.ID, p.slug(), homepage)
}
func (p project) stage(root string) error {
	share := filepath.Join(root, "share")
	for path, s := range map[string]string{
		"applications/" + p.ID + ".desktop":  p.desktop(),
		"metainfo/" + p.ID + ".metainfo.xml": p.metadata(),
		"licenses/" + p.slug() + "/NOTICE":   fmt.Sprintf("%s %s (build %d)\n%s\nLicense: %s\n", p.Name, p.Version, p.Build, p.Publisher, p.License),
	} {
		if err := put(filepath.Join(share, path), s, 0644); err != nil {
			return err
		}
	}
	license := p.LicenseFile
	if license == "" {
		if _, err := os.Stat("LICENSE"); err == nil {
			license = "LICENSE"
		}
	}
	if license != "" {
		if err := copyFile(filepath.Join(share, "licenses", p.slug(), "LICENSE"), license, 0644); err != nil {
			return err
		}
	}
	img, err := p.icon()
	if err != nil {
		return err
	}
	return writeIcon(filepath.Join(share, "icons/hicolor/256x256/apps", p.ID+".png"), img)
}
func (p project) linux(out, arch string, list []string) error {
	if linuxArch[arch] == "" {
		return fmt.Errorf("unsupported Linux architecture: %s", arch)
	}
	work, err := os.MkdirTemp(out, ".goi-linux-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	root := filepath.Join(work, "stage", "usr")
	if err = p.stage(root); err != nil {
		return err
	}
	exe := filepath.Join(root, "bin", p.slug())
	if err = p.compile("linux", arch, exe); err != nil {
		return err
	}
	base := filepath.Join(out, p.base(arch))
	for _, kind := range list {
		dest := base + "." + kind
		switch kind {
		case "tar":
			dest += ".gz"
			err = archive(dest, root)
		case "deb":
			err = p.deb(work, arch, dest)
		case "rpm":
			err = p.rpm(work, arch, dest)
		case "appdir", "appimage":
			dest = base + ".AppDir"
			app := filepath.Join(work, "AppDir")
			if _, e := os.Stat(app); os.IsNotExist(e) {
				if err = p.appDir(root, app); err != nil {
					return err
				}
			}
			if kind == "appimage" {
				dest = base + ".AppImage"
				err = appImage(app, dest, arch, p.fetchRuntime)
			} else {
				err = publishTree(app, dest)
			}
		case "manifest", "flatpak":
			if kind == "manifest" {
				dest = base + ".flatpak-src"
				err = p.flatpakSource(root, dest)
			} else {
				err = p.flatpak(work, root, arch, dest)
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", kind, err)
		}
		fmt.Println("Packaged", dest)
	}
	return nil
}
func publishTree(src, dest string) error {
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return fmt.Errorf("refusing to overwrite %s; change build or --out", dest)
	}
	return os.CopyFS(dest, os.DirFS(src))
}
func (p project) appDir(root, dir string) error {
	if err := os.CopyFS(filepath.Join(dir, "usr"), os.DirFS(root)); err != nil {
		return err
	}
	if err := put(filepath.Join(dir, p.ID+".desktop"), p.desktop(), 0644); err != nil {
		return err
	}
	for _, name := range []string{p.ID + ".png", ".DirIcon"} {
		if err := copyFile(filepath.Join(dir, name), filepath.Join(root, "share/icons/hicolor/256x256/apps", p.ID+".png"), 0644); err != nil {
			return err
		}
	}
	return put(filepath.Join(dir, "AppRun"), `#!/bin/sh
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
export XDG_DATA_DIRS="$here/usr/share:${XDG_DATA_DIRS:-/usr/local/share:/usr/share}"
exec "$here/usr/bin/`+p.slug()+`" "$@"
`, 0755)
}
func appImage(app, dest, arch string, fetch bool) error {
	runtimeFile := os.Getenv("GOI_APPIMAGE_RUNTIME")
	if fetch {
		runtimeFile = filepath.Join(filepath.Dir(app), "runtime")
		if err := fetchAppImageRuntime(runtimeFile, arch); err != nil {
			return err
		}
	}
	tmp := filepath.Join(filepath.Dir(app), "output.AppImage")
	if runtimeFile == "" {
		if _, err := exec.LookPath("appimagetool"); err != nil {
			return fmt.Errorf("install squashfs-tools and use --fetch-runtime or set GOI_APPIMAGE_RUNTIME to a trusted %s type-2 runtime; alternatively install appimagetool", linuxArch[arch])
		}
		if err := command("", []string{"ARCH=" + linuxArch[arch], "APPIMAGE_EXTRACT_AND_RUN=1"}, "appimagetool", app, tmp); err != nil {
			return err
		}
	} else {
		if err := checkRuntime(runtimeFile, arch); err != nil {
			return err
		}
		squash := tmp + ".squashfs"
		if err := command("", nil, "mksquashfs", app, squash, "-noappend", "-all-root", "-no-xattrs", "-no-progress", "-comp", "zstd"); err != nil {
			return err
		}
		return output(dest, 0755, func(f *os.File) error {
			if err := stream(f, runtimeFile); err != nil {
				return err
			}
			return stream(f, squash)
		})
	}
	return os.Rename(tmp, dest)
}
func checkRuntime(path, arch string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var h [20]byte
	if _, err = f.ReadAt(h[:], 0); err != nil {
		return err
	}
	if string(h[:4]) != "\x7fELF" || h[4] != 2 || h[5] != 1 || string(h[8:11]) != "AI\x02" || h[18] != map[string]byte{"amd64": 62, "arm64": 183}[arch] || h[19] != 0 {
		return fmt.Errorf("expected a %s type-2 AppImage runtime", linuxArch[arch])
	}
	return nil
}
func (p project) finishArgs() []string {
	args := []string{"--socket=wayland", "--socket=fallback-x11"}
	for _, s := range p.Permissions {
		if !slices.Contains(args, permission[s]) {
			args = append(args, permission[s])
		}
	}
	return args
}
func (p project) flatpakSource(root, dest string) error {
	if err := os.Mkdir(dest, 0755); err != nil {
		return err
	}
	if err := os.CopyFS(filepath.Join(dest, "payload"), os.DirFS(root)); err != nil {
		return err
	}
	manifest := map[string]any{"app-id": p.ID, "runtime": "org.freedesktop.Platform", "runtime-version": runtimeBranch, "sdk": "org.freedesktop.Sdk", "command": p.slug(), "finish-args": p.finishArgs(),
		"modules": []any{map[string]any{"name": p.slug(), "buildsystem": "simple", "build-commands": []string{"cp -a bin share /app/"}, "sources": []any{map[string]string{"type": "dir", "path": "payload"}}}}}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return put(filepath.Join(dest, p.ID+".json"), string(data)+"\n", 0644)
}
func (p project) flatpak(work, root, arch, dest string) error {
	arch = linuxArch[arch]
	stage := filepath.Join(work, "flatpak")
	repo := filepath.Join(work, "repo")
	if err := os.CopyFS(filepath.Join(stage, "files"), os.DirFS(root)); err != nil {
		return err
	}
	metadata := fmt.Sprintf("[Application]\nname=%s\nruntime=org.freedesktop.Platform/%s/%s\nsdk=org.freedesktop.Sdk/%s/%s\n", p.ID, arch, runtimeBranch, arch, runtimeBranch)
	if err := put(filepath.Join(stage, "metadata"), metadata, 0644); err != nil {
		return err
	}
	args := append([]string{"build-finish", "--command=" + p.slug()}, p.finishArgs()...)
	if err := command("", nil, "flatpak", append(args, stage)...); err != nil {
		return err
	}
	if err := command("", nil, "flatpak", "build-export", "--arch="+arch, repo, stage, "stable"); err != nil {
		return err
	}
	path := filepath.Join(work, "app.flatpak")
	if err := command("", nil, "flatpak", "build-bundle", "--arch="+arch, repo, path, p.ID, "stable"); err != nil {
		return err
	}
	return os.Rename(path, dest)
}
