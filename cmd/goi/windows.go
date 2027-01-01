package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func (p project) resources(src, dst string) error {
	var rs winres.ResourceSet
	img, err := p.icon()
	if err != nil {
		return err
	}
	icon, err := winres.NewIconFromResizedImage(img, nil)
	if err != nil {
		return err
	}
	if err = rs.SetIcon(winres.ID(1), icon); err != nil {
		return err
	}
	rs.SetManifest(winres.AppManifest{DPIAwareness: winres.DPIPerMonitorV2, LongPathAware: true, UseCommonControlsV6: true})
	var info version.Info
	for i, v := range strings.Split(p.Version+"."+strconv.Itoa(p.Build), ".") {
		n, err := strconv.ParseUint(v, 10, 16)
		if err != nil {
			return fmt.Errorf("Windows version and build components must be 0..65535")
		}
		info.FileVersion[i] = uint16(n)
	}
	info.ProductVersion = info.FileVersion
	for k, v := range map[string]string{"FileDescription": p.Description, "ProductName": p.Name, "CompanyName": p.Publisher, "OriginalFilename": p.slug() + ".exe", "ProductVersion": p.Version, "FileVersion": p.Version + "." + strconv.Itoa(p.Build)} {
		if err := info.Set(0x409, k, v); err != nil {
			return err
		}
	}
	rs.SetVersionInfo(info)
	exe, err := os.Open(src)
	if err != nil {
		return err
	}
	defer exe.Close()
	return output(dst, 0755, func(f *os.File) error { return rs.WriteToEXE(f, exe) })
}
func signWindows(path string) error {
	thumb := os.Getenv("GOI_WINDOWS_CERT_SHA1")
	if thumb == "" {
		return nil
	}
	if !valid(`[A-Fa-f0-9]{40}`, thumb) {
		return fmt.Errorf("invalid Windows certificate selector")
	}
	args := []string{"sign", "/sha1", thumb, "/fd", "SHA256"}
	if url := os.Getenv("GOI_WINDOWS_TIMESTAMP"); url != "" {
		if !strings.HasPrefix(url, "https://") {
			return fmt.Errorf("use an HTTPS timestamp URL")
		}
		args = append(args, "/tr", url, "/td", "SHA256")
	}
	if err := command("", nil, "signtool", append(args, path)...); err != nil {
		return err
	}
	return command("", nil, "signtool", "verify", "/pa", path)
}
func (p project) nsis() string {
	var b strings.Builder
	key := `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + p.ID
	exe := p.slug() + ".exe"
	// Only validated identifiers and literal display strings enter this script.
	name := strings.ReplaceAll(p.Name, "$", "$$")
	fmt.Fprintf(&b, `Unicode true
Name "%s"
OutFile "goi-package.exe"
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\%s"
Section "Install"
  SetOutPath "$INSTDIR"
  File "payload\%s"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\%s.lnk" "$INSTDIR\%s"
  WriteRegStr HKCU "%s" "DisplayName" "%s"
  WriteRegStr HKCU "%s" "DisplayVersion" "%s.%d"
  WriteRegStr HKCU "%s" "UninstallString" '$\"$INSTDIR\uninstall.exe$\"'
`, name, p.ID, exe, name, exe, key, name, key, p.Version, p.Build, key)
	for _, ext := range p.Extensions {
		fmt.Fprintf(&b, `  WriteRegStr HKCU "Software\Classes\%s\OpenWithProgids" "%s" ""
`, ext, p.ID)
	}
	if len(p.Extensions) > 0 {
		fmt.Fprintf(&b, `  WriteRegStr HKCU "Software\Classes\%s\shell\open\command" "" '$\"$INSTDIR\%s$\" $\"%%1$\"'
`, p.ID, exe)
	}
	fmt.Fprintf(&b, `SectionEnd
Section "Uninstall"
  Delete "$SMPROGRAMS\%s.lnk"
  Delete "$INSTDIR\%s"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "%s"
`, name, exe, key)
	for _, ext := range p.Extensions {
		fmt.Fprintf(&b, `  DeleteRegValue HKCU "Software\Classes\%s\OpenWithProgids" "%s"
`, ext, p.ID)
	}
	if len(p.Extensions) > 0 {
		fmt.Fprintf(&b, `  DeleteRegKey HKCU "Software\Classes\%s"
`, p.ID)
	}
	return b.String() + "SectionEnd\n"
}
func (p project) windows(out, arch string, list []string) error {
	if slices.Contains(list, "installer") && (strings.Contains(p.Name, "${") || strings.Contains(p.Name, "$%")) {
		return fmt.Errorf("installer name contains an NSIS preprocessor reference")
	}
	dir, err := os.MkdirTemp(out, ".goi-win-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "raw.exe")
	root := filepath.Join(dir, "payload")
	exe := filepath.Join(root, p.slug()+".exe")
	if err = p.compile("windows", arch, src); err != nil {
		return err
	}
	if err = p.resources(src, exe); err != nil {
		return err
	}
	if err = signWindows(exe); err != nil {
		return err
	}
	base := filepath.Join(out, p.base(arch))
	if slices.Contains(list, "zip") {
		if p.LicenseFile != "" {
			if err = copyFile(filepath.Join(root, "LICENSE"), p.LicenseFile, 0644); err != nil {
				return err
			}
		}
		if err = archive(base+".zip", root); err != nil {
			return err
		}
		fmt.Println("Packaged", base+".zip")
	}
	if slices.Contains(list, "installer") {
		if err = put(filepath.Join(dir, "setup.nsi"), p.nsis(), 0644); err != nil {
			return err
		}
		if err = command(dir, nil, "makensis", "-V2", "setup.nsi"); err != nil {
			return err
		}
		setup := filepath.Join(dir, "goi-package.exe")
		if err = signWindows(setup); err != nil {
			return err
		}
		if err = os.Rename(setup, base+"-setup.exe"); err != nil {
			return err
		}
		fmt.Println("Packaged", base+"-setup.exe")
	}
	return nil
}
