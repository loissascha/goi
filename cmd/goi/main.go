// Command goi creates, develops and packages Goi applications.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/loissascha/goi/internal/androidcli"
	"github.com/loissascha/goi/internal/ioscli"
	"github.com/loissascha/goi/internal/playgroundcli"
	"github.com/loissascha/goi/internal/themeplayground"
	"github.com/loissascha/goi/internal/webcli"
	"github.com/pelletier/go-toml/v2"
)

const module = "github.com/loissascha/goi"
const usage = `goi — create, run and distribute a Goi application

  goi new [--id org.example.Notes] [--local PATH] notes
  goi run [-- app arguments]       goi test [-- go test flags]
  goi build [linux|windows|macos|web|android|ios] [options]
  goi package linux --format tar,deb,rpm,appimage,flatpak
  goi package windows --format zip,installer
  goi package macos --format app,dmg
  goi package android --format apk|aab [-- -release ...]
  goi package ios --format app|archive|ipa [-- -team ...]
  goi package web --format static|pwa
  goi serve web [--format pwa] [-- -routes /demo/]
  goi doctor [target] [--check]    goi playground    goi theme

Run in the project directory. goi.toml is optional. Flags override it.
Use --help after a command for options. Use -- before native builder flags.`

type platform struct {
	Formats []string `toml:"formats"`
	Arch    string   `toml:"arch"`
}
type project struct {
	fetchRuntime bool
	Name         string              `toml:"name"`
	ID           string              `toml:"id"`
	Version      string              `toml:"version"`
	Build        int                 `toml:"build"`
	Description  string              `toml:"description"`
	Icon         string              `toml:"icon"`
	Publisher    string              `toml:"publisher"`
	Homepage     string              `toml:"homepage"`
	License      string              `toml:"license"`
	LicenseFile  string              `toml:"license_file"`
	Package      string              `toml:"package"`
	Output       string              `toml:"output"`
	Targets      []string            `toml:"targets"`
	Platform     map[string]platform `toml:"platform"`
	MIME         []string            `toml:"mime"`
	Extensions   []string            `toml:"extensions"`
	Permissions  []string            `toml:"permissions"`
	Dependencies map[string][]string `toml:"dependencies"`
}

var formats = map[string][]string{
	"linux":   {"tar", "deb", "rpm", "appimage", "flatpak", "appdir", "manifest"},
	"windows": {"zip", "installer"}, "macos": {"app", "dmg"}, "android": {"apk", "aab"}, "ios": {"app", "archive", "ipa"}, "web": {"static", "pwa"},
}

func defaults(name string) project {
	slug := regexp.MustCompile(`[^a-zA-Z0-9]`).ReplaceAllString(name, "")
	if len(slug) < 2 || slug[0] < 'A' {
		slug = "App" + slug
	}
	return project{Name: name, ID: "org.example." + slug, Version: "1.0.0", Build: 1, Package: ".", Output: "dist", License: "LicenseRef-proprietary"}
}
func readProject(path string) (project, error) {
	dir, err := os.Getwd()
	if err != nil {
		return project{}, err
	}
	p := defaults(filepath.Base(dir))
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && path == "goi.toml" {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	// Never print decoder context: it may contain a misplaced credential.
	if toml.NewDecoder(bytes.NewReader(b)).DisallowUnknownFields().Decode(&p) != nil {
		return p, fmt.Errorf("%s: invalid TOML, unknown field or wrong value type; see docs/cli.md", path)
	}
	return p, nil
}
func valid(re, s string) bool { return regexp.MustCompile("^(" + re + ")$").MatchString(s) }
func (p project) validate() error {
	if len(p.slug()) < 2 || strings.TrimSpace(p.Name) != p.Name || strings.Contains(p.Package, "@") {
		return errors.New("use a two-character or longer ID suffix, trimmed name and local package")
	}
	if p.Homepage != "" {
		u, err := url.Parse(p.Homepage)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return errors.New("homepage must be an HTTPS URL without credentials")
		}
	}
	if !valid(`[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*){2,}`, p.ID) || len(p.ID) > 180 {
		return errors.New("id must be reverse DNS, e.g. org.example.Notes")
	}
	if !valid(`(0|[1-9][0-9]{0,4})(\.(0|[1-9][0-9]{0,4})){2}`, p.Version) || p.Build < 1 || p.Build > 2100000000 {
		return errors.New("use version major.minor.patch and build 1..2100000000")
	}
	if strings.TrimSpace(p.Name) == "" || strings.ContainsAny(p.Name, `/\:*?"<>|`) || strings.HasPrefix(p.Name, ".") || len(p.Name) > 120 {
		return errors.New("invalid display name")
	}
	for _, s := range []string{p.Name, p.Description, p.Publisher, p.Output, p.Icon, p.LicenseFile, p.Package} {
		if strings.IndexFunc(s, unicode.IsControl) >= 0 {
			return errors.New("metadata must be single-line")
		}
	}
	if !valid(`[A-Za-z0-9][A-Za-z0-9.+-]*`, p.License) {
		return errors.New("license must be a single SPDX identifier")
	}
	if !filepath.IsLocal(p.Package) || p.Package != "." && !strings.HasPrefix(p.Package, "./") || strings.Contains(p.Package, "...") {
		return errors.New("package must be . or ./path to a main package")
	}
	for _, s := range []string{p.Output, p.Icon, p.LicenseFile} {
		if s != "" && (!filepath.IsLocal(s) || filepath.Clean(s) == "." || strings.HasPrefix(s, "-")) {
			return errors.New("manifest paths must stay inside the project")
		}
	}
	if p.Output == "" {
		return errors.New("empty output directory")
	}
	for _, s := range p.MIME {
		if !valid(`[a-z0-9.+-]+/[A-Za-z0-9.+_-]+`, s) {
			return errors.New("invalid MIME type")
		}
	}
	for _, s := range p.Extensions {
		if !valid(`\.[A-Za-z0-9]+`, s) {
			return errors.New("invalid file extension")
		}
	}
	for _, s := range p.Permissions {
		if _, ok := permission[s]; !ok {
			return errors.New("unknown Flatpak permission")
		}
	}
	for k, list := range p.Dependencies {
		if k != "deb" && k != "rpm" {
			return errors.New("dependencies must use deb or rpm")
		}
		for _, s := range list {
			if !valid(`[a-zA-Z0-9][a-zA-Z0-9._+-]*`, s) {
				return errors.New("invalid package dependency")
			}
		}
	}
	for i, target := range p.Targets {
		if slices.Contains(p.Targets[:i], target) {
			return fmt.Errorf("duplicate target %q", target)
		}
		if formats[target] == nil {
			return fmt.Errorf("unknown target %q", target)
		}
	}
	for t, o := range p.Platform {
		if err := validateTarget(t, o.Arch, o.Formats); err != nil {
			return err
		}
	}
	return nil
}
func validateTarget(t, arch string, list []string) error {
	for i, f := range list {
		if slices.Contains(list[:i], f) {
			return fmt.Errorf("duplicate format %q", f)
		}
	}
	if formats[t] == nil {
		return fmt.Errorf("unknown target %q", t)
	}
	if arch != "" && (!(t == "linux" || t == "windows" || t == "macos") || arch != "amd64" && arch != "arm64" && !(arch == "universal" && t == "macos")) {
		return fmt.Errorf("unsupported architecture %s/%s", t, arch)
	}
	for _, f := range list {
		if !slices.Contains(formats[t], f) {
			return fmt.Errorf("unsupported %s format %q; choose %s", t, f, strings.Join(formats[t], ", "))
		}
	}
	return nil
}
func (p project) slug() string {
	return strings.ToLower(strings.ReplaceAll(p.ID[strings.LastIndexByte(p.ID, '.')+1:], "_", "-"))
}
func (p project) base(arch string) string {
	return fmt.Sprintf("%s-%s-%d-%s", p.slug(), p.Version, p.Build, arch)
}
func main() {
	if err := dispatch(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "goi:", err)
		os.Exit(1)
	}
}
func command(dir string, env []string, tool string, args ...string) error {
	c := exec.Command(tool, args...)
	c.Dir = dir
	c.Env = append(os.Environ(), env...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin
	if err := c.Run(); err != nil {
		return fmt.Errorf("%s: %w", tool, err)
	}
	return nil
}
func host() string {
	if runtime.GOOS == "darwin" {
		return "macos"
	}
	return runtime.GOOS
}
func dispatch(args []string) error {
	if len(args) == 0 || slices.Contains([]string{"help", "-h", "--help"}, args[0]) {
		fmt.Println(usage)
		return nil
	}
	op, args := args[0], args[1:]
	switch op {
	case "version", "--version":
		if b, ok := debug.ReadBuildInfo(); ok {
			fmt.Println("goi", b.Main.Version, runtime.Version())
		}
		return nil
	case "new":
		return create(args)
	case "playground":
		playgroundcli.Main()
		return nil
	case "theme":
		themeplayground.Run()
		return nil
	case "run", "test", "build", "package", "serve", "doctor":
	default:
		return fmt.Errorf("unknown command %q\n%s", op, usage)
	}
	target := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		target, args = args[0], args[1:]
	}
	if op == "serve" && target != "web" {
		return errors.New("use goi serve web")
	}
	var extra []string
	if at := slices.Index(args, "--"); at >= 0 {
		extra = args[at+1:]
		args = args[:at]
	}
	fs := flag.NewFlagSet("goi "+op, flag.ContinueOnError)
	format := fs.String("format", "", "comma-separated formats or all (Linux)")
	arch := fs.String("arch", "", "amd64 or arm64; macOS also universal")
	out := fs.String("out", "", "output directory (default dist/<target>)")
	check := fs.Bool("check", false, "doctor: compile the project for the target")
	fetch := fs.Bool("fetch-runtime", false, "download and verify the pinned AppImage runtime for mksquashfs")
	var flags project
	fs.StringVar(&flags.Name, "name", "", "display name")
	fs.StringVar(&flags.ID, "id", "", "reverse-DNS application ID")
	fs.StringVar(&flags.Package, "package", "", "main package (default .)")
	fs.StringVar(&flags.Icon, "icon", "", "square PNG")
	fs.StringVar(&flags.Version, "version", "", "major.minor.patch")
	fs.IntVar(&flags.Build, "build", 0, "positive build number")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return errors.New("unexpected argument; use -- for forwarded flags")
	}
	p, err := readProject("goi.toml")
	if err != nil {
		return err
	}
	p.fetchRuntime = *fetch
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "name":
			p.Name = flags.Name
		case "id":
			p.ID = flags.ID
		case "package":
			p.Package = flags.Package
		case "icon":
			p.Icon = flags.Icon
		case "version":
			p.Version = flags.Version
		case "build":
			p.Build = flags.Build
		}
	})
	if err = p.validate(); err != nil {
		return err
	}
	if p.Description == "" {
		p.Description = p.Name + " desktop application"
	}
	if op == "run" || op == "test" {
		if target != "" {
			return errors.New("use -- before forwarded arguments")
		}
		if op == "run" {
			return command("", nil, "go", append([]string{"run", p.Package}, extra...)...)
		}
		return command("", nil, "go", append(append([]string{"test"}, extra...), "./...")...)
	}
	if target == "" {
		if op == "package" && len(p.Targets) > 0 {
			if len(p.Targets) > 1 && (*out != "" || *arch != "" || *format != "" || len(extra) > 0) {
				return errors.New("choose one target before overriding its options")
			}
			for _, t := range p.Targets {
				a := append([]string{op, t}, args...)
				if len(extra) > 0 {
					a = append(append(a, "--"), extra...)
				}
				if err := dispatch(a); err != nil {
					return err
				}
			}
			return nil
		}
		target = host()
	}
	opt := p.Platform[target]
	if *arch == "" {
		*arch = opt.Arch
	}
	list := opt.Formats
	if *format != "" {
		list = strings.Split(*format, ",")
	}
	if target == "linux" && *format == "all" {
		list = formats["linux"][:5]
	}
	if err := validateTarget(target, *arch, list); err != nil {
		return err
	}
	if len(list) == 0 {
		list = formats[target][:1]
	}
	if *arch == "" {
		*arch = runtime.GOARCH
	}
	if (target == "linux" || target == "windows" || target == "macos") && *arch != "universal" && linuxArch[*arch] == "" {
		return fmt.Errorf("choose --arch amd64 or arm64")
	}
	if *out == "" {
		*out = filepath.Join(p.Output, target)
	}
	dir, err := filepath.Abs(*out)
	if err != nil {
		return err
	}
	if op == "doctor" {
		return doctor(p, target, *arch, *check)
	}
	if (target == "linux" || target == "windows") && len(extra) > 0 {
		return errors.New("unexpected forwarded flags")
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if op == "build" && (target == "linux" || target == "windows" || target == "macos" && *arch != "universal") {
		name := p.slug()
		if target == "windows" {
			name += ".exe"
		}
		return p.compile(target, *arch, filepath.Join(dir, name))
	}
	switch target {
	case "linux":
		return p.linux(dir, *arch, list)
	case "windows":
		return p.windows(dir, *arch, list)
	}
	if len(list) != 1 && target != "macos" {
		return errors.New("select one format per build")
	}
	return p.native(target, dir, *arch, list, extra, op == "serve")
}
func (p project) compile(target, arch, dest string) error {
	if target == "macos" {
		target = "darwin"
	}
	if target == "web" {
		target, arch = "js", "wasm"
	}
	env := []string{"GOOS=" + target, "GOARCH=" + arch, "CGO_ENABLED=0"}
	probe := exec.Command("go", "list", "-f", "{{.Name}}", p.Package)
	probe.Env = append(os.Environ(), env...)
	probe.Stderr = os.Stderr
	name, err := probe.Output()
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(name)) != "main" {
		return fmt.Errorf("%s must be a main package", p.Package)
	}
	args := []string{"build", "-trimpath", "-buildvcs=false", "-o", dest}
	if target == "windows" {
		args = append(args, "-ldflags=-H=windowsgui")
	}
	if err := command("", env, "go", append(args, p.Package)...); err != nil {
		return err
	}
	fmt.Println("Built", dest)
	return nil
}
func (p project) native(t, dir, arch string, list, extra []string, serve bool) error {
	args := []string{"-name", p.Name}
	if p.Icon != "" {
		args = append(args, "-icon", p.Icon)
	}
	if t != "web" {
		args = append(args, "-id", p.ID)
	}
	var run func()
	switch t {
	case "web":
		run = webcli.Main
		args = append(args, "-o", dir)
		if list[0] == "pwa" {
			args = append(args, "-pwa")
		}
		if serve {
			args = append(args, "-serve")
		}
	case "android":
		run = androidcli.Main
		args = append(args, "-version-code", strconv.Itoa(p.Build), "-version-name", p.Version, "-format", list[0], "-o", filepath.Join(dir, p.slug()+"."+list[0]))
	case "macos", "ios":
		if runtime.GOOS != "darwin" {
			return errors.New("Apple packaging requires macOS and Xcode; use goi build macos for a cross-built executable")
		}
		args = append(args, "-version", p.Version, "-build", strconv.Itoa(p.Build))
		if t == "ios" {
			run = ioscli.Main
			args = append(args, "-o", filepath.Join(dir, p.Name+".app"))
			if list[0] != "app" {
				args = append(args, "-device", "generic", "-archive", filepath.Join(dir, p.Name+".xcarchive"))
			}
			if list[0] == "ipa" {
				args = append(args, "-export", dir)
			}
		} else {
			run = bundleMain
			args = append(args, "-arch", arch, "-out", dir)
			if slices.Contains(list, "dmg") {
				args = append(args, "-dmg")
			}
		}
	}
	// Each compatibility builder gets a fresh flag set, including when a
	// single manifest selects several targets.
	oldArgs, oldFlags, oldUsage := os.Args, flag.CommandLine, flag.Usage
	defer func() { os.Args, flag.CommandLine, flag.Usage = oldArgs, oldFlags, oldUsage }()
	os.Args = append(append(append([]string{"goi-" + t}, args...), extra...), p.Package)
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	run()
	return nil
}
