package androidcli

import (
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/loissascha/goi/internal/appicon"
)

func TestRouteScheme(t *testing.T) {
	app := manifestOptions{VersionCode: 1, VersionName: "1.0", MinSDK: defaultMinSDK, ID: "io.goi.routes", Name: "Routes"}
	data, err := app.render()
	if err != nil || bytes.Contains(data, []byte("BROWSABLE")) || bytes.Contains(data, []byte("singleTask")) {
		t.Fatal("unexpected default link handler", err)
	}
	app.Scheme = "goiroutes"
	data, err = app.render()
	if err != nil || !bytes.Contains(data, []byte(`android:scheme="goiroutes" android:host="app"`)) || !bytes.Contains(data, []byte("singleTask")) {
		t.Fatal("missing link handler", err)
	}
	app.Scheme = `bad"scheme`
	if _, err := app.render(); err == nil {
		t.Fatal("invalid scheme accepted")
	}
}

func TestLauncherIcons(t *testing.T) {
	dir := t.TempDir()
	if err := launcherIcons(dir, ""); err != nil {
		t.Fatal(err)
	}
	for density, size := range map[string]int{"mdpi": 48, "hdpi": 72, "xhdpi": 96, "xxhdpi": 144, "xxxhdpi": 192} {
		icon, err := appicon.Load(filepath.Join(dir, "mipmap-"+density, "goi_icon.png"))
		if err != nil || icon.Bounds().Dx() != size {
			t.Fatal(density, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "mipmap-anydpi-v26", "goi_icon.xml"))
	if err != nil || !bytes.Contains(data, []byte("@drawable/goi_foreground")) {
		t.Fatal(err, string(data))
	}
	img, err := appicon.Load(filepath.Join(dir, "drawable-xxxhdpi", "goi_foreground.png"))
	if err != nil || img.Bounds().Dx() != 432 || img.At(0, 0) != img.At(72, 72) {
		t.Fatal(err)
	}
	data, err = (manifestOptions{VersionCode: 1, VersionName: "1.0", ID: "io.example.app", MinSDK: 24}).render()
	if err != nil || !bytes.Contains(data, []byte(`android:icon="@mipmap/goi_icon"`)) {
		t.Fatal(err, string(data))
	}
}

func TestMinSDK(t *testing.T) {
	for _, level := range []int{24, 28, 30, 35, 36} {
		data, err := (manifestOptions{VersionCode: 1, VersionName: "1.0", ID: "io.example.app", MinSDK: level}).render()
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			SDK struct {
				Min    int `xml:"minSdkVersion,attr"`
				Target int `xml:"targetSdkVersion,attr"`
			} `xml:"uses-sdk"`
		}
		if err := xml.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		if doc.SDK.Min != level || doc.SDK.Target != 36 {
			t.Errorf("min SDK %d: got %+v", level, doc.SDK)
		}
	}
	for _, level := range []int{-1, 0, 23, 37} {
		if _, err := (manifestOptions{VersionCode: 1, VersionName: "1.0", ID: "io.example.app", MinSDK: level}).render(); err == nil {
			t.Errorf("accepted -min-sdk %d", level)
		}
	}
}

func TestDocumentProvider(t *testing.T) {
	data, err := (manifestOptions{VersionCode: 1, VersionName: "1.0", MinSDK: defaultMinSDK, ID: "io.example.paint"}).render()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Provider struct {
			Name        string `xml:"name,attr"`
			Authorities string `xml:"authorities,attr"`
			Exported    string `xml:"exported,attr"`
			Grants      string `xml:"grantUriPermissions,attr"`
		} `xml:"application>provider"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	p := doc.Provider
	if p.Name != "io.goi.GoiDocuments" || p.Authorities != "io.example.paint.goi.share" || p.Exported != "false" || p.Grants != "true" || bytes.Contains(data, []byte("uses-permission")) {
		t.Fatal(string(data))
	}
}

func TestPlaybackOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		data, err := (manifestOptions{VersionCode: 1, VersionName: "1.0", MinSDK: defaultMinSDK, ID: "io.example.music", BackgroundPlayback: enabled}).render()
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{"android.permission.FOREGROUND_SERVICE\"", "FOREGROUND_SERVICE_MEDIA_PLAYBACK", "WAKE_LOCK", "io.goi.GoiPlayback", `android:foregroundServiceType="mediaPlayback"`} {
			if bytes.Contains(data, []byte(marker)) != enabled {
				t.Fatal(marker, string(data))
			}
		}
		if bytes.Contains(data, []byte("RECORD_AUDIO")) {
			t.Fatal("playback enabled microphone")
		}
	}
}

func BenchmarkInternetManifest(b *testing.B) {
	app := manifestOptions{VersionCode: 1, VersionName: "1.0", MinSDK: defaultMinSDK, ID: "io.example.video", Internet: true}
	for b.Loop() {
		if _, err := app.render(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestAllowCleartext(t *testing.T) {
	app := manifestOptions{VersionCode: 1, VersionName: "1.0", MinSDK: defaultMinSDK, ID: "io.example.video", Internet: true}
	data, err := app.render()
	if err != nil || bytes.Contains(data, []byte("networkSecurityConfig")) || app.networkConfig() != "" {
		t.Fatal("unexpected default network policy", string(data), err)
	}
	app.AllowCleartext = true
	data, err = app.render()
	if err != nil || !bytes.Contains(data, []byte(`android:networkSecurityConfig="@xml/network"`)) {
		t.Fatal(string(data), err)
	}
	if got := app.networkConfig(); got != `<network-security-config><base-config cleartextTrafficPermitted="true"/></network-security-config>` {
		t.Fatal(got)
	}
	app.Internet = false
	if _, err := app.render(); err == nil {
		t.Fatal("accepted -allow-cleartext without -internet")
	}
	app.Internet = true
	app.HTTPHost = "example.org"
	if _, err := app.render(); err == nil {
		t.Fatal("accepted -allow-cleartext with -http-host")
	}
}

func TestHTTPHost(t *testing.T) {
	app := manifestOptions{VersionCode: 1, VersionName: "1.0", MinSDK: defaultMinSDK, ID: "io.example.video", HTTPHost: "127.0.0.1"}
	if _, err := app.render(); err == nil {
		t.Fatal("allowed HTTP without -internet")
	}
	app.Internet = true
	data, err := app.render()
	if err != nil || !bytes.Contains(data, []byte(`android:networkSecurityConfig="@xml/network"`)) || bytes.Contains(data, []byte("usesCleartextTraffic")) {
		t.Fatal(string(data), err)
	}
	if got := app.networkConfig(); got != `<network-security-config><domain-config cleartextTrafficPermitted="true"><domain>127.0.0.1</domain></domain-config></network-security-config>` {
		t.Fatal(got)
	}
	for _, host := range []string{"*.example.org", "localhost:8080", "http://host", "host</domain>"} {
		app.HTTPHost = host
		if _, err := app.render(); err == nil {
			t.Fatal("accepted", host)
		}
	}
}

func TestMicrophonePermission(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		data, err := (manifestOptions{VersionCode: 1, VersionName: "1.0", MinSDK: defaultMinSDK, ID: "io.example.meter", Name: "Meter", Microphone: enabled}).render()
		if err != nil || bytes.Contains(data, []byte("android.permission.RECORD_AUDIO")) != enabled || bytes.Contains(data, []byte("android.permission.INTERNET")) {
			t.Fatal(string(data), err)
		}
	}
}

func TestTVBanner(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "custom.png")
	write := func(w, h int) {
		t.Helper()
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(src, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(640, 360)
	for _, path := range []string{"", src} {
		if err := tvBanner(dir, "Tasks", path); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "goi_banner.png"))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds() != image.Rect(0, 0, 320, 180) {
			t.Fatal("invalid banner", err)
		}
		want := color.RGBA{0, 0, 0, 255}
		if path == "" {
			want = color.RGBA{93, 207, 187, 255}
		}
		if got := color.RGBAModel.Convert(img.At(160, 175)); got != want {
			t.Fatalf("banner %q: got %v, want %v", path, got, want)
		}
	}
	write(320, 320)
	if err := tvBanner(dir, "Tasks", src); err == nil {
		t.Fatal("accepted square banner")
	}
	if err := build(".", manifestOptions{}, "", nil, "", src, signingOptions{}); err == nil || err.Error() != "-tv-banner requires -tv" {
		t.Fatal("expected -tv requirement, got", err)
	}
}

func TestTVLauncher(t *testing.T) {
	for _, tv := range []bool{false, true} {
		data, err := (manifestOptions{VersionCode: 1, VersionName: "1.0", MinSDK: defaultMinSDK, ID: "io.example.tasks", Name: "Tasks", TV: tv}).render()
		if err != nil || !bytes.Contains(data, []byte("android.intent.category.LAUNCHER")) {
			t.Fatal(string(data), err)
		}
		for _, marker := range []string{"LEANBACK_LAUNCHER", `android:banner="@drawable/goi_banner"`,
			`android.software.leanback" android:required="false"`, `android.hardware.touchscreen" android:required="false"`} {
			if bytes.Contains(data, []byte(marker)) != tv {
				t.Fatal(marker, string(data))
			}
		}
	}
}

func TestCameraPermission(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		data, err := (manifestOptions{VersionCode: 1, VersionName: "1.0", MinSDK: defaultMinSDK, ID: "io.example.preview", Name: "Preview", Camera: enabled}).render()
		if err != nil || bytes.Contains(data, []byte("android.permission.CAMERA")) != enabled || bytes.Contains(data, []byte("android.permission.RECORD_AUDIO")) {
			t.Fatal(string(data), err)
		}
	}
}

func TestInternetPermission(t *testing.T) {
	for _, internet := range []bool{false, true} {
		app := manifestOptions{VersionCode: 1, VersionName: "1.0", MinSDK: defaultMinSDK, ID: "io.example.notes", Name: `Notes & "Lists"`, Internet: internet}
		data, err := app.render()
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Permissions []struct {
				Name string `xml:"http://schemas.android.com/apk/res/android name,attr"`
			} `xml:"uses-permission"`
			Application struct {
				Label     string `xml:"label,attr"`
				Cleartext string `xml:"usesCleartextTraffic,attr"`
			} `xml:"application"`
		}
		if err := xml.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		if m.Application.Label != app.Name || m.Application.Cleartext == "true" {
			t.Fatal(m.Application)
		}
		if internet {
			if len(m.Permissions) != 1 || m.Permissions[0].Name != "android.permission.INTERNET" {
				t.Fatal(m.Permissions)
			}
		} else if len(m.Permissions) != 0 {
			t.Fatal(m.Permissions)
		}
	}
}
