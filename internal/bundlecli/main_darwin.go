// Command goi-bundle builds a signed macOS application from a Go main package.
package bundlecli

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"text/template"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

//go:embed Info.plist.tmpl
var plist string

type options struct {
	Camera                         string
	Microphone                     string
	Name, ID, Version, Build, Icon string
	arch, sign, out                string
}

func Main() {
	dmg := flag.Bool("dmg", false, "create a compressed disk image with an Applications link")
	profile := flag.String("notary-profile", "", "notarytool Keychain profile; submit and staple")
	var o options
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: goi-bundle -name Name -id com.example.Name [flags] [main-package]")
		flag.PrintDefaults()
	}
	flag.StringVar(&o.Name, "name", "", "application name (required)")
	flag.StringVar(&o.ID, "id", "", "reverse-DNS bundle identifier (required)")
	flag.StringVar(&o.Version, "version", "1.0.0", "release version (major.minor.patch)")
	flag.StringVar(&o.Build, "build", "1", "positive integer build number")
	flag.StringVar(&o.Icon, "icon", "", "square PNG or ICNS file")
	flag.StringVar(&o.Microphone, "microphone", "", "microphone usage description (enables audio input)")
	flag.StringVar(&o.Camera, "camera", "", "camera usage description (enables video capture)")
	flag.StringVar(&o.arch, "arch", runtime.GOARCH, "arm64, amd64 or universal")
	flag.StringVar(&o.sign, "sign", "-", "Developer ID Application identity or - for local ad hoc signing")
	flag.StringVar(&o.out, "out", "dist", "parent directory for Name.app")
	flag.Parse()
	if flag.NArg() > 1 || o.Name == "" || o.ID == "" {
		flag.Usage()
		os.Exit(2)
	}
	pkg := flag.Arg(0)
	if pkg == "" {
		pkg = "."
	}
	if *profile != "" && o.sign == "-" {
		fmt.Fprintln(os.Stderr, "notarization requires a Developer ID signing identity")
		os.Exit(2)
	}
	path, err := o.bundle(pkg)
	if err == nil && (*dmg || *profile != "") {
		path, err = distribute(path, o, *dmg, *profile)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "goi-bundle:", err)
		os.Exit(1)
	}
	fmt.Println(path)
}

func distribute(app string, o options, dmg bool, profile string) (string, error) {
	tmp, err := os.MkdirTemp(filepath.Dir(app), ".goi-distribute-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	notarize := func(upload, target string) error {
		if err := run("/usr/bin/xcrun", "notarytool", "submit", upload, "--keychain-profile", profile, "--wait"); err != nil {
			return err
		}
		if err := run("/usr/bin/xcrun", "stapler", "staple", target); err != nil {
			return err
		}
		return run("/usr/bin/xcrun", "stapler", "validate", target)
	}
	if profile != "" {
		zip := filepath.Join(tmp, "upload.zip")
		if err = run("/usr/bin/ditto", "-c", "-k", "--keepParent", app, zip); err != nil {
			return "", err
		}
		if err = notarize(zip, app); err != nil {
			return "", err
		}
	}
	if !dmg {
		return app, nil
	}
	dir := filepath.Join(tmp, "volume")
	if err = os.Mkdir(dir, 0755); err != nil {
		return "", err
	}
	if err = run("/usr/bin/ditto", app, filepath.Join(dir, filepath.Base(app))); err != nil {
		return "", err
	}
	if err = os.Symlink("/Applications", filepath.Join(dir, "Applications")); err != nil {
		return "", err
	}
	image := filepath.Join(tmp, "release.dmg")
	if err = run("/usr/bin/hdiutil", "create", "-volname", o.Name, "-srcfolder", dir, "-format", "UDZO", image); err != nil {
		return "", err
	}
	if o.sign != "-" {
		if err = run("/usr/bin/codesign", "--sign", o.sign, "--timestamp", image); err != nil {
			return "", err
		}
	}
	if profile != "" {
		if err = notarize(image, image); err != nil {
			return "", err
		}
	}
	dest := strings.TrimSuffix(app, ".app") + ".dmg"
	return dest, unix.RenamexNp(image, dest, unix.RENAME_EXCL)
}

func (o options) validate() error {
	match := func(pattern, s string) bool { return regexp.MustCompile(pattern).MatchString(s) }
	switch {
	case o.Camera != "" && strings.TrimSpace(o.Camera) == "":
		return fmt.Errorf("provide a camera usage description")
	case o.Microphone != "" && strings.TrimSpace(o.Microphone) == "":
		return fmt.Errorf("provide a microphone usage description")
	case strings.TrimSpace(o.Name) == "" || !utf8.ValidString(o.Name) || strings.ContainsAny(o.Name, "/:") || strings.IndexFunc(o.Name, unicode.IsControl) >= 0 || strings.HasPrefix(o.Name, "."):
		return fmt.Errorf("invalid application name %q", o.Name)
	case !match(`^[a-zA-Z0-9-]+(\.[a-zA-Z0-9-]+)+$`, o.ID):
		return fmt.Errorf("invalid bundle ID %q (example: com.example.Tasks)", o.ID)
	case !match(`^[0-9]+\.[0-9]+\.[0-9]+$`, o.Version) || !match(`^[1-9][0-9]*$`, o.Build):
		return fmt.Errorf("use a version like 1.0.0 and a positive integer build number")
	case o.arch != "amd64" && o.arch != "arm64" && o.arch != "universal":
		return fmt.Errorf("unsupported architecture %q", o.arch)
	case o.sign == "":
		return fmt.Errorf("use -sign - for local signing")
	}
	return nil
}

func (o options) bundle(pkg string) (string, error) {
	if err := o.validate(); err != nil {
		return "", err
	}
	out, err := filepath.Abs(o.out)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(out, o.Name+".app")
	if _, err := os.Lstat(dest); err == nil {
		return "", fmt.Errorf("%s already exists; choose a different -out directory", dest)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		return "", err
	}
	// Stage on the destination volume. Never publish an incomplete or
	// unsigned bundle, or replace an existing application.
	stage, err := os.MkdirTemp(out, ".goi-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	app := filepath.Join(stage, o.Name+".app")
	contents := filepath.Join(app, "Contents")
	for _, dir := range []string{"MacOS", "Resources"} {
		if err := os.MkdirAll(filepath.Join(contents, dir), 0755); err != nil {
			return "", err
		}
	}
	if o.Icon != "" {
		if err := makeIcon(o.Icon, stage, filepath.Join(contents, "Resources", "AppIcon.icns")); err != nil {
			return "", err
		}
	}
	info := filepath.Join(contents, "Info.plist")
	f, err := os.Create(info)
	if err != nil {
		return "", err
	}
	err = template.Must(template.New("plist").Parse(plist)).Execute(f, o)
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err := run("/usr/bin/plutil", "-lint", "-s", info); err != nil {
		return "", err
	}
	if err := o.compile(pkg, stage, filepath.Join(contents, "MacOS", o.Name)); err != nil {
		return "", err
	}
	args := []string{"--force", "--sign", o.sign}
	if o.Microphone != "" || o.Camera != "" {
		path := filepath.Join(stage, "entitlements.plist")
		if err := os.WriteFile(path, []byte(o.entitlements()), 0600); err != nil {
			return "", err
		}
		args = append(args, "--entitlements", path)
	}
	if o.sign != "-" {
		args = append(args, "--options", "runtime", "--timestamp")
	}
	if err := run("/usr/bin/codesign", append(args, app)...); err != nil {
		return "", err
	}
	if err := run("/usr/bin/codesign", "--verify", "--strict", "--all-architectures", app); err != nil {
		return "", err
	}
	if err := unix.RenamexNp(app, dest, unix.RENAME_EXCL); err != nil {
		return "", err
	}
	return dest, nil
}

func (o options) entitlements() string {
	keys := ""
	if o.Microphone != "" {
		keys += "<key>com.apple.security.device.audio-input</key><true/>"
	}
	if o.Camera != "" {
		keys += "<key>com.apple.security.device.camera</key><true/>"
	}
	return `<plist version="1.0"><dict>` + keys + `</dict></plist>`
}

func (o options) compile(pkg, stage, dest string) error {
	archs := []string{o.arch}
	if o.arch == "universal" {
		archs = []string{"arm64", "amd64"}
	}
	var binaries []string
	for _, arch := range archs {
		path := dest
		if len(archs) > 1 {
			path = filepath.Join(stage, arch)
		}
		cmd := exec.Command("go", "build", "-trimpath", "-tags", "goicocoa", "-o", path, "--", pkg)
		cmd.Env = append(os.Environ(), "GOOS=darwin", "GOARCH="+arch, "CGO_ENABLED=0")
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("building %s for %s: %w", pkg, arch, err)
		}
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
			return fmt.Errorf("%s must be a single main package", pkg)
		}
		binaries = append(binaries, path)
	}
	if len(binaries) > 1 {
		return run("/usr/bin/lipo", "-create", binaries[0], binaries[1], "-output", dest)
	}
	return nil
}

func run(tool string, args ...string) error {
	cmd := exec.Command(tool, args...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(tool), err)
	}
	return nil
}
