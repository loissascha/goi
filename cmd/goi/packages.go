package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Debian binary package format 2.0: three ar members, even byte alignment.
func (p project) deb(work, arch, dest string) error {
	ctrl := filepath.Join(work, "control")
	deps := append([]string{"libc6"}, p.Dependencies["deb"]...)
	publisher := strings.TrimSpace(p.Publisher)
	if publisher == "" {
		publisher = p.Name + " maintainers <maintainer@example.invalid>"
	}
	control := fmt.Sprintf(`Package: %s
Version: %s-%d
Architecture: %s
Maintainer: %s
Section: utils
Priority: optional
Depends: %s
Description: %s
`, p.slug(), p.Version, p.Build, debArch[arch], publisher, strings.Join(deps, ", "), p.Description)
	if err := put(filepath.Join(ctrl, "control"), control, 0644); err != nil {
		return err
	}
	if err := put(filepath.Join(work, "debian-binary"), "2.0\n", 0644); err != nil {
		return err
	}
	if err := archive(filepath.Join(work, "control.tar.gz"), ctrl); err != nil {
		return err
	}
	if err := archive(filepath.Join(work, "data.tar.gz"), filepath.Join(work, "stage")); err != nil {
		return err
	}
	return output(dest, 0644, func(f *os.File) error {
		if _, err := fmt.Fprint(f, "!<arch>\n"); err != nil {
			return err
		}
		for _, name := range []string{"debian-binary", "control.tar.gz", "data.tar.gz"} {
			path := filepath.Join(work, name)
			st, err := os.Stat(path)
			if err != nil {
				return err
			}
			if _, err = fmt.Fprintf(f, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", name, 0, 0, 0, "100644", st.Size()); err != nil {
				return err
			}
			if err = stream(f, path); err != nil {
				return err
			}
			if st.Size()%2 == 1 {
				if _, err = f.WriteString("\n"); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
func (p project) spec(arch string) string {
	deps := ""
	for _, s := range p.Dependencies["rpm"] {
		deps += "Requires: " + s + "\n"
	}
	return fmt.Sprintf(`%%global debug_package %%{nil}
%%global __os_install_post %%{nil}
Name: %s
Version: %s
Release: %d
Summary: %s
License: %s
ExclusiveArch: %s
Source0: payload.tar.gz
%s
%%description
%s

%%install
mkdir -p "%%{buildroot}"
tar -xzf "%%{SOURCE0}" -C "%%{buildroot}"

%%files
/usr/bin/%s
/usr/share/applications/%s.desktop
/usr/share/metainfo/%s.metainfo.xml
/usr/share/icons/hicolor/256x256/apps/%s.png
%%license /usr/share/licenses/%s
`, p.slug(), p.Version, p.Build, strings.ReplaceAll(p.Description, "%", "%%"), p.License, arch, deps, strings.ReplaceAll(p.Description, "%", "%%"), p.slug(), p.ID, p.ID, p.ID, p.slug())
}
func (p project) rpm(work, arch, dest string) error {
	// rpmbuild interpolates _topdir into generated shell scripts. Use a
	// private directory independent of user-supplied output and project names.
	top, err := os.MkdirTemp("", "goi-rpm-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(top)
	if !valid(`[/A-Za-z0-9._-]+`, top) {
		return fmt.Errorf("set TMPDIR to a simple absolute path for rpmbuild")
	}
	if err = archive(filepath.Join(top, "SOURCES/payload.tar.gz"), filepath.Join(work, "stage")); err != nil {
		return err
	}
	arch = linuxArch[arch]
	spec := p.spec(arch)
	path := filepath.Join(top, "package.spec")
	if err = put(path, spec, 0644); err != nil {
		return err
	}
	if err = command(top, nil, "rpmbuild", "--define", "_topdir "+top, "--target", arch, "-bb", path); err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(top, "RPMS", arch, "*.rpm"))
	if err != nil || len(files) != 1 {
		return fmt.Errorf("expected one RPM in %s", top)
	}
	if err = copyFile(dest, files[0], 0644); err != nil {
		return err
	}
	return put(strings.TrimSuffix(dest, ".rpm")+".spec", spec, 0644)
}
