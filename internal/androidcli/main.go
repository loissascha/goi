// Command goi-android packages a Goi main package as an Android APK or App Bundle.
package androidcli

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"image"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/loissascha/goi/internal/appicon"
	"golang.org/x/image/draw"
)

//go:embed entry.go.txt
var entry []byte

//go:embed AndroidManifest.xml
var manifest string

//go:embed GoiActivity.java
var activity []byte

//go:embed GoiDocuments.java
var documentsJava []byte

//go:embed GoiAudio.java
var audioJava []byte

//go:embed GoiVideo.java
var videoJava []byte

//go:embed GoiBrowser.java
var browserJava []byte

//go:embed GoiPlayback.java
var playbackJava []byte

//go:embed GoiCamera.java
var cameraJava []byte

const (
	defaultMinSDK = 24
	targetSDK     = 36
)

var abis = map[string][2]string{
	"arm64-v8a":   {"arm64", "aarch64-linux-android"},
	"armeabi-v7a": {"arm", "armv7a-linux-androideabi"},
	"x86_64":      {"amd64", "x86_64-linux-android"},
}

func Main() {
	id := flag.String("id", "io.goi.demo", "Android application ID")
	name := flag.String("name", "Goi", "launcher label")
	icon := flag.String("icon", "", "square PNG launcher icon (default Goi)")
	out := flag.String("o", "", "output path (default dist/android/app.apk or app.aab)")
	var signing signingOptions
	flag.StringVar(&signing.Format, "format", "apk", "apk or aab (aab requires -release)")
	flag.StringVar(&signing.Keystore, "keystore", "", "release keystore file (password from GOI_ANDROID_STORE_PASS)")
	flag.StringVar(&signing.Alias, "key-alias", "", "release signing alias (optional separate GOI_ANDROID_KEY_PASS)")
	flag.StringVar(&signing.Bundletool, "bundletool", os.Getenv("BUNDLETOOL_JAR"), "bundletool-all JAR for AABs (default BUNDLETOOL_JAR)")
	release := flag.Bool("release", false, "disable debugging and sign with -keystore and -key-alias")
	code := flag.Int("version-code", 1, "positive, increasing Android version code")
	version := flag.String("version-name", "1.0", "display version")
	minSDK := flag.Int("min-sdk", defaultMinSDK, fmt.Sprintf("minimum Android API level (%d–%d)", defaultMinSDK, targetSDK))
	abi := flag.String("abi", "", "comma-separated ABIs (default arm64-v8a,x86_64; TV releases also include armeabi-v7a)")
	internet := flag.Bool("internet", false, "request android.permission.INTERNET for network access")
	httpHost := flag.String("http-host", "", "allow cleartext HTTP to one development host (requires -internet)")
	allowCleartext := flag.Bool("allow-cleartext", false, "allow unencrypted HTTP to all hosts (requires -internet, conflicts with -http-host)")
	microphone := flag.Bool("microphone", false, "enable runtime microphone permission requests")
	camera := flag.Bool("camera", false, "enable runtime camera permission requests")
	tv := flag.Bool("tv", false, "also expose the app in the Android TV launcher")
	scheme := flag.String("scheme", "", "optional custom URL scheme for scheme://app/path links")
	banner := flag.String("tv-banner", "", "16:9 PNG launcher banner (requires -tv; default generated from -name)")
	background := flag.Bool("background-playback", false, "allow user-started media playback in a foreground service")
	flag.Parse()
	pkg := "."
	if flag.NArg() == 1 {
		pkg = flag.Arg(0)
	} else if flag.NArg() > 1 {
		log.Fatal("usage: goi-android [options] [main-package]")
	}
	app := manifestOptions{
		Release: *release, VersionCode: *code, VersionName: *version,
		ID: *id, Name: *name, MinSDK: *minSDK, Scheme: *scheme,
		Internet: *internet, HTTPHost: *httpHost, AllowCleartext: *allowCleartext,
		Microphone: *microphone, Camera: *camera, TV: *tv, BackgroundPlayback: *background,
	}
	if *out == "" {
		*out = "dist/android/app." + signing.Format
	}
	if err := signing.prepare(app, *out); err != nil {
		log.Fatal(err)
	}
	targets, err := app.targets(*abi, signing.Format)
	if err != nil {
		log.Fatal(err)
	}
	if err := build(pkg, app, *out, targets, *icon, *banner, signing); err != nil {
		log.Fatal(err)
	}
	mode := "debug"
	if app.Release {
		mode = "release"
	}
	fmt.Printf("Built %s %s: %s\n", mode, strings.ToUpper(signing.Format), *out)
}

func run(env []string, tool string, args ...string) error {
	cmd := exec.Command(tool, args...)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", tool, err)
	}
	return nil
}

func latest(dir, tool string) (string, error) {
	candidates, _ := filepath.Glob(filepath.Join(dir, "*", tool))
	if len(candidates) == 0 {
		return "", fmt.Errorf("missing %s under %s", tool, dir)
	}
	slices.Sort(candidates)
	return candidates[len(candidates)-1], nil
}

type manifestOptions struct {
	Release            bool
	VersionCode        int
	VersionName        string
	Scheme             string
	MinSDK             int
	BackgroundPlayback bool
	ID, Name           string
	Internet           bool
	HTTPHost           string
	AllowCleartext     bool
	Microphone         bool
	Camera             bool
	TV                 bool
}

func (app manifestOptions) render() ([]byte, error) {
	if app.VersionCode < 1 || app.VersionCode > 2100000000 {
		return nil, fmt.Errorf("-version-code must be between 1 and 2100000000")
	}
	if strings.TrimSpace(app.VersionName) == "" {
		return nil, fmt.Errorf("-version-name must not be empty")
	}
	if app.Scheme != "" && (!regexp.MustCompile(`^[a-z][a-z0-9+.-]*$`).MatchString(app.Scheme) || app.Scheme == "http" || app.Scheme == "https") {
		return nil, fmt.Errorf("-scheme expects a lowercase custom URL scheme")
	}
	if app.MinSDK < defaultMinSDK || app.MinSDK > targetSDK {
		return nil, fmt.Errorf("-min-sdk must be between %d and %d, got %d", defaultMinSDK, targetSDK, app.MinSDK)
	}
	if app.AllowCleartext && !app.Internet {
		return nil, fmt.Errorf("-allow-cleartext requires -internet")
	}
	if app.AllowCleartext && app.HTTPHost != "" {
		return nil, fmt.Errorf("-allow-cleartext and -http-host cannot be combined")
	}
	if app.HTTPHost != "" && (!app.Internet || !regexp.MustCompile(`^[a-zA-Z0-9-]+(\.[a-zA-Z0-9-]+)*$`).MatchString(app.HTTPHost)) {
		return nil, fmt.Errorf("-http-host requires -internet and one bare hostname or IPv4 address")
	}
	if !regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z][a-zA-Z0-9_]*)+$`).MatchString(app.ID) {
		return nil, fmt.Errorf("invalid application ID: %q", app.ID)
	}
	var xmlFile bytes.Buffer
	xmlFile.Grow(2048)
	app.Name = xmlAttribute(app.Name)
	app.VersionName = xmlAttribute(app.VersionName)
	t := template.Must(template.New("manifest").Parse(manifest))
	if err := t.Execute(&xmlFile, struct {
		manifestOptions
		TargetSDK     int
		NetworkConfig bool
		Debuggable    bool
	}{app, targetSDK, app.AllowCleartext || app.HTTPHost != "", !app.Release}); err != nil {
		return nil, err
	}
	return xmlFile.Bytes(), nil
}

func xmlAttribute(s string) string {
	if !strings.ContainsAny(s, "&<>\"'\t\n\r") {
		return s
	}
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func (app manifestOptions) networkConfig() string {
	if app.AllowCleartext {
		return `<network-security-config><base-config cleartextTrafficPermitted="true"/></network-security-config>`
	}
	if app.HTTPHost != "" {
		return `<network-security-config><domain-config cleartextTrafficPermitted="true"><domain>` + app.HTTPHost + `</domain></domain-config></network-security-config>`
	}
	return ""
}

func launcherIcons(res, icon string) error {
	src, err := appicon.Load(icon)
	if err != nil {
		return err
	}
	for density, size := range map[string]int{"mdpi": 48, "hdpi": 72, "xhdpi": 96, "xxhdpi": 144, "xxxhdpi": 192} {
		if err := appicon.Write(filepath.Join(res, "mipmap-"+density, "goi_icon.png"), src, size, false); err != nil {
			return err
		}
	}
	// Android 8+ masks the middle 72 dp of a 108 dp adaptive layer.
	// Extend edge pixels through the overflow used by launcher animations.
	layer := image.NewRGBA(image.Rect(0, 0, 432, 432))
	art := layer.Bounds().Inset(72)
	draw.CatmullRom.Scale(layer, art, src, src.Bounds(), draw.Src, nil)
	for y := 0; y < 432; y++ {
		for x := 0; x < 432; x++ {
			if !image.Pt(x, y).In(art) {
				layer.SetRGBA(x, y, layer.RGBAAt(max(72, min(359, x)), max(72, min(359, y))))
			}
		}
	}
	if err := appicon.Write(filepath.Join(res, "drawable-xxxhdpi", "goi_foreground.png"), layer, 432, false); err != nil {
		return err
	}
	dir := filepath.Join(res, "mipmap-anydpi-v26")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	const adaptive = `<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@android:color/black"/>
    <foreground android:drawable="@drawable/goi_foreground"/>
</adaptive-icon>`
	return os.WriteFile(filepath.Join(dir, "goi_icon.xml"), []byte(adaptive), 0644)
}

func build(pkg string, app manifestOptions, out string, targets []string, icon, banner string, signing signingOptions) error {
	if banner != "" && !app.TV {
		return fmt.Errorf("-tv-banner requires -tv")
	}
	xmlFile, err := app.render()
	if err != nil {
		return err
	}
	sdk := os.Getenv("ANDROID_HOME")
	if sdk == "" {
		sdk = os.Getenv("ANDROID_SDK_ROOT")
	}
	if sdk == "" {
		return fmt.Errorf("set ANDROID_HOME to the Android SDK directory")
	}
	aapt, err := latest(filepath.Join(sdk, "build-tools"), "aapt2")
	if err != nil {
		return err
	}
	tools := filepath.Dir(aapt)
	jar, err := platformJar(sdk)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "goi-android-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	path := func(s string) string { return filepath.Join(tmp, s) }
	if err := launcherIcons(path("res"), icon); err != nil {
		return err
	}
	if app.TV {
		if err := tvBanner(path("res/drawable-xhdpi"), app.Name, banner); err != nil {
			return err
		}
	}
	java := activity
	if app.Microphone {
		java = bytes.Replace(activity, []byte("MIC_ENABLED = false"), []byte("MIC_ENABLED = true"), 1)
	}
	if app.Camera {
		java = bytes.ReplaceAll(java, []byte("// CAMERA: "), nil)
	}
	files := map[string][]byte{"AndroidManifest.xml": xmlFile, "GoiActivity.java": java, "entry.go": entry}
	files["GoiAudio.java"] = audioJava
	files["GoiVideo.java"] = videoJava
	files["GoiBrowser.java"] = browserJava
	files["GoiPlayback.java"] = playbackJava
	files["GoiDocuments.java"] = documentsJava
	sources := []string{path("GoiActivity.java"), path("GoiDocuments.java"), path("GoiAudio.java"), path("GoiVideo.java"), path("GoiPlayback.java")}
	sources = append(sources, path("GoiBrowser.java"))
	if app.Camera {
		files["GoiCamera.java"] = cameraJava
		sources = append(sources, path("GoiCamera.java"))
	}
	for file, data := range files {
		if err = os.WriteFile(path(file), data, 0600); err != nil {
			return err
		}
	}
	minAPI := strconv.Itoa(app.MinSDK)
	for _, abi := range targets {
		target := abis[abi]
		rel := filepath.Join("toolchains", "llvm", "prebuilt", runtime.GOOS+"-x86_64", "bin", target[1]+minAPI+"-clang")
		cc := filepath.Join(os.Getenv("ANDROID_NDK_HOME"), rel)
		if os.Getenv("ANDROID_NDK_HOME") == "" {
			cc, err = latest(filepath.Join(sdk, "ndk"), rel)
			if err != nil {
				return err
			}
		}
		if _, err := exec.LookPath(cc); err != nil {
			return fmt.Errorf("NDK compiler for %s API %s: %w", abi, minAPI, err)
		}
		env := append(os.Environ(), "GOOS=android", "GOARCH="+target[0], "CGO_ENABLED=1", "CC="+cc)
		if target[0] == "arm" {
			env = append(env, "GOARM=7")
		}
		list := exec.Command("go", "list", "-f", `{{if eq .Name "main"}}{{.Dir}}{{end}}`, "--", pkg)
		list.Env = env
		list.Stderr = os.Stderr
		dir, err := list.Output()
		if err != nil {
			return err
		}
		root := strings.TrimSpace(string(dir))
		if root == "" || strings.Contains(root, "\n") {
			return fmt.Errorf("expected one main package")
		}
		// Supply the JNI entry point without modifying the application.
		overlay, err := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(root, "zz_goi_entry_android.go"): path("entry.go")}})
		if err != nil {
			return err
		}
		if err = os.WriteFile(path("overlay.json"), overlay, 0600); err != nil {
			return err
		}
		lib := path("lib/" + abi + "/libgoi.so")
		if err = os.MkdirAll(filepath.Dir(lib), 0700); err != nil {
			return err
		}
		fmt.Println("Building", abi)
		ldflags := "-ldflags=-s -w"
		if app.BackgroundPlayback {
			ldflags += " -X github.com/loissascha/goi/internal/playback.background=enabled"
		}
		if err = run(env, "go", "build", "-overlay="+path("overlay.json"), "-buildmode=c-shared", "-trimpath", ldflags, "-o", lib, "--", pkg); err != nil {
			return err
		}
		os.Remove(strings.TrimSuffix(lib, ".so") + ".h")
		if app.Release && target[0] != "arm" {
			if err := checkPageSize(lib); err != nil {
				return fmt.Errorf("%s: %w", abi, err)
			}
		}
	}
	if err = run(nil, "javac", append([]string{"--release", "8", "-cp", jar, "-d", path("classes")}, sources...)...); err != nil {
		return err
	}
	classes, err := filepath.Glob(path("classes/io/goi/*.class"))
	if err != nil {
		return err
	}
	dex := []string{"--lib", jar, "--min-api", minAPI, "--output", tmp}
	if app.Release {
		dex = append(dex, "--release")
	}
	if err = run(nil, filepath.Join(tools, "d8"), append(dex, classes...)...); err != nil {
		return err
	}
	link := []string{"link", "-I", jar, "--manifest", path("AndroidManifest.xml"), "-o", path("base.apk")}
	if signing.Format == "aab" {
		link = append(link, "--proto-format")
	}
	if config := app.networkConfig(); config != "" {
		if err = os.MkdirAll(path("res/xml"), 0700); err != nil {
			return err
		}
		if err = os.WriteFile(path("res/xml/network.xml"), []byte(config), 0600); err != nil {
			return err
		}
	}
	if err = run(nil, aapt, "compile", "--dir", path("res"), "-o", path("res.zip")); err != nil {
		return err
	}
	link = append(link, path("res.zip"))
	if err = run(nil, aapt, link...); err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(out), 0755); err != nil {
		return err
	}
	if app.Release {
		return signing.publish(tmp, tools, out)
	}
	if err = alignAPK(tmp, tools); err != nil {
		return err
	}
	return signDebug(tmp, tools, out)
}

func alignAPK(tmp, tools string) error {
	base := filepath.Join(tmp, "base.apk")
	if err := run(nil, "jar", "uf", base, "-C", tmp, "classes.dex", "-C", tmp, "lib"); err != nil {
		return err
	}
	return run(nil, filepath.Join(tools, "zipalign"), "-f", "-P", "16", "4", base, filepath.Join(tmp, "aligned.apk"))
}

func signDebug(tmp, tools, out string) error {
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	key := filepath.Join(cache, "goi", "android", "debug.keystore")
	if err = os.MkdirAll(filepath.Dir(key), 0700); err != nil {
		return err
	}
	if _, err = os.Stat(key); os.IsNotExist(err) {
		if err = run(nil, "keytool", "-genkeypair", "-keystore", key, "-alias", "goi", "-storepass", "android", "-keypass", "android", "-keyalg", "RSA", "-validity", "10000", "-dname", "CN=Goi Debug"); err != nil {
			return err
		}
	}
	return run(nil, filepath.Join(tools, "apksigner"), "sign", "--ks", key, "--ks-pass", "pass:android", "--out", out, filepath.Join(tmp, "aligned.apk"))
}
