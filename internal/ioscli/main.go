// Command goi-ios builds a Goi main package for the iOS Simulator or a device.
package ioscli

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/loissascha/goi/internal/appicon"
)

//go:embed entry.go.txt
var entry []byte

//go:embed host.m.txt
var host []byte

//go:embed metal.m.txt
var metal []byte

//go:embed documents.m.txt
var documents []byte

//go:embed video.m.txt
var video []byte

//go:embed browser.m.txt
var browser []byte

//go:embed accessibility.m.txt
var accessibility []byte

//go:embed input.m.txt
var input []byte

//go:embed Info.plist
var plist string

func Main() {
	log.SetFlags(0)
	id := flag.String("id", "io.goi.demo", "bundle identifier (choose a unique ID for a device)")
	name := flag.String("name", "Goi", "app name on the Home Screen")
	icon := flag.String("icon", "", "square PNG launcher icon (default Goi)")
	out := flag.String("o", "", "new output .app directory (default Goi.app, temporary with -run)")
	run := flag.Bool("run", false, "install and launch on the booted simulator or selected device")
	var d deployment
	flag.StringVar(&d.device, "device", "", "physical iPhone or iPad UDID, or generic for a build without installation")
	flag.StringVar(&d.team, "team", "", "Apple development team ID for automatic device signing")
	flag.StringVar(&d.version, "version", "1.0", "display version")
	flag.StringVar(&d.buildNumber, "build", "1", "positive build number")
	flag.StringVar(&d.entitlements, "entitlements", "", "entitlements plist for device signing")
	flag.StringVar(&d.privacy, "privacy-manifest", "", "application PrivacyInfo.xcprivacy for device builds")
	flag.StringVar(&d.archive, "archive", "", "new .xcarchive output path")
	flag.StringVar(&d.export, "export", "", "IPA export directory")
	flag.StringVar(&d.exportOptions, "export-options", "", "Xcode export options plist")
	flag.StringVar(&d.profile, "profile", "", "manual distribution profile name")
	flag.BoolVar(&d.unsigned, "unsigned", false, "compile a device bundle without signing (cannot install)")
	mic := flag.String("microphone", "", "microphone permission explanation (omit to disable)")
	camera := flag.String("camera", "", "camera permission explanation (omit to disable)")
	background := flag.Bool("background-playback", false, "allow opted-in sessions to play audio in the background")
	httpHost := flag.String("http-host", "", "allow HTTP media from one development host")
	localNetwork := flag.String("local-network", "", "local network access explanation")
	scheme := flag.String("scheme", "", "optional custom URL scheme for scheme://app/path links")
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		log.Fatal("expected one main package")
	}
	if err := build(flag.Arg(0), *id, *name, *out, *icon, *run, d, permissions{
		scheme:     *scheme,
		microphone: *mic, camera: *camera, background: *background, httpHost: *httpHost, localNetwork: *localNetwork,
	}); err != nil {
		log.Fatal(err)
	}
}

func command(env []string, name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Env = env
	cmd.Stderr = os.Stderr
	return cmd
}

func run(env []string, name string, args ...string) error {
	cmd := command(env, name, args...)
	cmd.Stdout = os.Stdout
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func archive(dir, pkg string, env []string) error {
	root, err := command(env, "go", "list", "-f", `{{if eq .Name "main"}}{{.Dir}}{{end}}`, "--", pkg).Output()
	if err != nil {
		return err
	}
	path := strings.TrimSuffix(string(root), "\n")
	if path == "" || strings.Contains(path, "\n") {
		return fmt.Errorf("expected a single Go main package: %s", pkg)
	}
	src := filepath.Join(dir, "entry.go")
	if err := os.WriteFile(src, entry, 0600); err != nil {
		return err
	}
	virtual := filepath.Join(path, "zz_goi_entry_ios.go")
	if _, err := os.Stat(virtual); !os.IsNotExist(err) {
		return fmt.Errorf("cannot overlay existing file %s", virtual)
	}
	data, err := json.Marshal(map[string]any{"Replace": map[string]string{virtual: src}})
	if err != nil {
		return err
	}
	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, data, 0600); err != nil {
		return err
	}
	return run(env, "go", "build", "-overlay="+overlay, "-buildmode=c-archive", "-trimpath",
		"-o", filepath.Join(dir, "app.a"), "--", pkg)
}

var bundleID = regexp.MustCompile(`^[a-zA-Z0-9-]+(\.[a-zA-Z0-9-]+)+$`)

func bundleInfo(id, name string) (string, error) {
	if !bundleID.MatchString(id) {
		return "", fmt.Errorf("invalid bundle identifier %q", id)
	}
	if strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("empty app name")
	}
	var escaped strings.Builder
	if err := xml.EscapeText(&escaped, []byte(name)); err != nil {
		return "", err
	}
	return strings.NewReplacer("BUNDLE_ID", id, "APP_NAME", escaped.String()).Replace(plist), nil
}

type permissions struct {
	scheme                 string
	microphone, camera     string
	httpHost, localNetwork string
	background             bool
}

func (p permissions) apply(info string) (string, error) {
	var b strings.Builder
	if p.scheme != "" {
		if !regexp.MustCompile(`^[a-z][a-z0-9+.-]*$`).MatchString(p.scheme) || p.scheme == "http" || p.scheme == "https" {
			return "", fmt.Errorf("-scheme expects a lowercase custom URL scheme")
		}
		fmt.Fprintf(&b, `<key>CFBundleURLTypes</key><array><dict><key>CFBundleURLSchemes</key><array><string>%s</string></array></dict></array>`, p.scheme)
	}
	if p.httpHost != "" {
		host := strings.ToLower(p.httpHost)
		label := regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
		for _, part := range strings.Split(host, ".") {
			if len(host) > 253 || !label.MatchString(part) {
				return "", fmt.Errorf("-http-host expects one hostname or IPv4 address without a port")
			}
		}
		fmt.Fprintf(&b, `<key>NSAppTransportSecurity</key><dict><key>NSExceptionDomains</key><dict><key>%s</key><dict><key>NSExceptionAllowsInsecureHTTPLoads</key><true/></dict></dict></dict>`, host)
	}
	if p.background {
		b.WriteString("<key>UIBackgroundModes</key><array><string>audio</string></array>\n")
	}
	for _, field := range []struct{ key, value string }{
		{"NSMicrophoneUsageDescription", p.microphone}, {"NSCameraUsageDescription", p.camera},
		{"NSLocalNetworkUsageDescription", p.localNetwork},
	} {
		if field.value == "" {
			continue
		}
		if strings.TrimSpace(field.value) == "" {
			return "", fmt.Errorf("empty %s", field.key)
		}
		fmt.Fprintf(&b, "<key>%s</key><string>", field.key)
		if err := xml.EscapeText(&b, []byte(field.value)); err != nil {
			return "", err
		}
		b.WriteString("</string>\n")
	}
	return strings.Replace(info, "<dict>", "<dict>\n"+b.String(), 1), nil
}

func iconCatalog(dir, icon string) (string, error) {
	src, err := appicon.Load(icon)
	if err != nil {
		return "", err
	}
	catalog := filepath.Join(dir, "Assets.xcassets")
	set := filepath.Join(catalog, "AppIcon.appiconset")
	if err := appicon.Write(filepath.Join(set, "Icon.png"), src, 1024, true); err != nil {
		return "", err
	}
	const contents = `{"images":[{"filename":"Icon.png","idiom":"universal","platform":"ios","size":"1024x1024"}],"info":{"author":"goi","version":1}}`
	return catalog, os.WriteFile(filepath.Join(set, "Contents.json"), []byte(contents), 0644)
}

func build(pkg, id, name, out, icon string, launch bool, d deployment, p permissions) error {
	if err := d.validate(id, launch); err != nil {
		return err
	}
	info, err := bundleInfo(id, name)
	if err != nil {
		return err
	}
	if d.version != "" {
		info = strings.Replace(info, "<key>CFBundleShortVersionString</key><string>1.0</string>", "<key>CFBundleShortVersionString</key><string>"+d.version+"</string>", 1)
	}
	if d.buildNumber != "" {
		info = strings.Replace(info, "<key>CFBundleVersion</key><string>1</string>", "<key>CFBundleVersion</key><string>"+d.buildNumber+"</string>", 1)
	}
	info, err = p.apply(info)
	if err != nil {
		return err
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return fmt.Errorf("goi-ios currently requires an Apple silicon Mac with Xcode")
	}
	sdk, target := "iphonesimulator", "arm64-apple-ios15.0-simulator"
	if d.device != "" {
		sdk, target = "iphoneos", "arm64-apple-ios15.0"
		// Xcode expands build settings in the device plist, including user text.
		if strings.Contains(info, "$(") || strings.Contains(info, "${") {
			return fmt.Errorf("device display name and permission text must not contain Xcode build setting references")
		}
	} else {
		info = strings.Replace(info, "<dict>", `<dict>
    <key>CFBundleSupportedPlatforms</key><array><string>iPhoneSimulator</string></array>
    <key>UIDeviceFamily</key><array><integer>1</integer><integer>2</integer></array>`, 1)
	}
	if err := exec.Command("xcrun", "--sdk", sdk, "--show-sdk-path").Run(); err != nil {
		return fmt.Errorf("%s SDK unavailable: select full Xcode with DEVELOPER_DIR", sdk)
	}
	if d.archive != "" {
		out = ""
	} else if out == "" && !launch {
		out = "Goi.app"
	}
	parent := ""
	if out != "" {
		if filepath.Ext(out) != ".app" {
			return fmt.Errorf("output must end in .app")
		}
		if _, err := os.Lstat(out); !os.IsNotExist(err) {
			return fmt.Errorf("choose a new output directory: %s", out)
		}
		parent = filepath.Dir(out)
	}
	tmp, err := os.MkdirTemp(parent, ".goi-ios-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dir, err := filepath.Abs(tmp)
	if err != nil {
		return err
	}
	catalog, err := iconCatalog(dir, icon)
	if err != nil {
		return err
	}
	env := append(os.Environ(), "GOOS=ios", "GOARCH=arm64", "CGO_ENABLED=1",
		"CC=xcrun --sdk "+sdk+" clang -target "+target)
	if err := archive(dir, pkg, env); err != nil {
		return err
	}
	src := filepath.Join(dir, "host.m")
	if err := os.WriteFile(filepath.Join(dir, "input.inc"), input, 0600); err != nil {
		return err
	}
	if err := os.WriteFile(src, bytes.Join([][]byte{host, metal, documents, video, browser, accessibility}, []byte("\n")), 0600); err != nil {
		return err
	}
	app := filepath.Join(dir, "Goi.app")
	if d.device != "" {
		app, err = d.packageDevice(dir, id, info)
		if d.archive != "" {
			return err
		}
	} else {
		err = packageSimulator(dir, app, info, catalog, src, target)
	}
	if err != nil {
		return err
	}
	if out != "" {
		if err := os.Rename(app, out); err != nil {
			return err
		}
		app = out
		fmt.Println(app)
	}
	if launch {
		if d.device != "" {
			if err := run(nil, "xcrun", "devicectl", "device", "install", "app", "--device", d.device, app); err != nil {
				return err
			}
			return run(nil, "xcrun", "devicectl", "device", "process", "launch", "--device", d.device, "--terminate-existing", id)
		}
		if err := run(nil, "xcrun", "simctl", "install", "booted", app); err != nil {
			return err
		}
		return run(nil, "xcrun", "simctl", "launch", "--terminate-running-process", "booted", id)
	}
	return nil
}

var linkFlags = []string{"-framework", "UIKit", "-framework", "QuartzCore", "-framework", "Metal",
	"-framework", "WebKit",
	"-framework", "Foundation", "-framework", "CoreGraphics", "-framework", "CoreFoundation", "-framework", "CoreText",
	"-framework", "AudioToolbox", "-framework", "AVFoundation", "-framework", "CoreMedia", "-framework", "CoreVideo", "-framework", "MediaPlayer",
	"-framework", "Security", "-framework", "UniformTypeIdentifiers", "-framework", "GameController", "-lresolv"}

func packageSimulator(dir, app, info, catalog, src, target string) error {
	if err := os.Mkdir(app, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(app, "Info.plist"), []byte(info), 0644); err != nil {
		return err
	}
	partial := filepath.Join(dir, "icons.plist")
	compiler := command(nil, "xcrun", "actool", "--platform", "iphonesimulator", "--minimum-deployment-target", "15.0",
		"--target-device", "iphone", "--target-device", "ipad", "--app-icon", "AppIcon", "--output-partial-info-plist", partial,
		"--compile", app, catalog)
	if output, err := compiler.Output(); err != nil {
		return fmt.Errorf("compile app icon: %w\n%s", err, output)
	}
	// Use a relative filename in PlistBuddy's command language so user paths
	// with spaces or quotes never need to be interpreted as commands.
	merge := command(nil, "/usr/libexec/PlistBuddy", "-c", "Merge icons.plist", filepath.Join(app, "Info.plist"))
	merge.Dir = dir
	if err := merge.Run(); err != nil {
		return fmt.Errorf("merge app icon metadata: %w", err)
	}
	args := []string{"--sdk", "iphonesimulator", "clang", "-target", target, "-fobjc-arc", src, filepath.Join(dir, "app.a"), "-o", filepath.Join(app, "Goi")}
	if err := run(nil, "xcrun", append(args, linkFlags...)...); err != nil {
		return err
	}
	return run(nil, "codesign", "--force", "--sign", "-", app)
}
