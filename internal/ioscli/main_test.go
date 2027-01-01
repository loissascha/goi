package ioscli

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/loissascha/goi/internal/appicon"
)

func TestRouteScheme(t *testing.T) {
	info, err := bundleInfo("io.goi.routes", "Routes")
	if err != nil || strings.Contains(info, "CFBundleURLTypes") {
		t.Fatal("unexpected default link handler", err)
	}
	p := permissions{scheme: "goiroutes"}
	got, err := p.apply(info)
	if err != nil || !strings.Contains(got, "<key>CFBundleURLSchemes</key><array><string>goiroutes</string>") {
		t.Fatal("missing link handler", err)
	}
	p.scheme = "bad<scheme"
	if _, err := p.apply(info); err == nil {
		t.Fatal("invalid scheme accepted")
	}
}

func TestIconCatalog(t *testing.T) {
	catalog, err := iconCatalog(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	set := filepath.Join(catalog, "AppIcon.appiconset")
	data, err := os.ReadFile(filepath.Join(set, "Contents.json"))
	if err != nil || !json.Valid(data) {
		t.Fatal(err, string(data))
	}
	icon, err := appicon.Load(filepath.Join(set, "Icon.png"))
	if err != nil || icon.Bounds().Dx() != 1024 {
		t.Fatal(err)
	}
}

func TestBundleInfo(t *testing.T) {
	const id, name = "io.goi.test", "Ü & <BUNDLE_ID>"
	info, err := bundleInfo(id, name)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Strings []string `xml:"dict>string"`
	}
	if err := xml.Unmarshal([]byte(info), &doc); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(doc.Strings, name) || !slices.Contains(doc.Strings, id) {
		t.Fatal(doc.Strings)
	}
	if _, err := bundleInfo(id, " "); err == nil {
		t.Fatal("accepted empty display name")
	}
	if _, err := bundleInfo("<invalid>", name); err == nil {
		t.Fatal("accepted invalid bundle identifier")
	}
}

func TestPermissions(t *testing.T) {
	for _, p := range []permissions{{}, {microphone: "Meter & <record>"}, {camera: "Scan"}, {microphone: "Record", camera: "Scan", background: true}, {httpHost: "Server.local", localNetwork: "Find & play"}} {
		got, err := p.apply(plist)
		var doc struct {
			Keys []string `xml:"dict>key"`
		}
		if err != nil || xml.Unmarshal([]byte(got), &doc) != nil ||
			slices.Contains(doc.Keys, "NSCameraUsageDescription") != (p.camera != "") ||
			slices.Contains(doc.Keys, "UIBackgroundModes") != p.background ||
			slices.Contains(doc.Keys, "NSLocalNetworkUsageDescription") != (p.localNetwork != "") ||
			strings.Contains(got, "<key>server.local</key>") != (p.httpHost != "") ||
			strings.Contains(got, "NSAllowsArbitraryLoads") ||
			slices.Contains(doc.Keys, "NSMicrophoneUsageDescription") != (p.microphone != "") ||
			strings.Contains(got, "<record>") {
			t.Fatal(got, err)
		}
	}
}

func TestInvalidHTTPHost(t *testing.T) {
	for _, host := range []string{"*.example.org", "host:8080", "host/", "http://host", "bad..host", "<key>", "-host"} {
		if _, err := (permissions{httpHost: host}).apply(plist); err == nil {
			t.Errorf("accepted %q", host)
		}
	}
}

func TestDistribution(t *testing.T) {
	d := deployment{device: "generic", team: "ABCD123456", archive: "Release.xcarchive", export: "dist", exportOptions: "options.plist", profile: "Demo Release", version: "2.0", buildNumber: "4"}
	if err := d.validate("org.example.Demo", false); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func(*deployment){func(x *deployment) { x.exportOptions = "" }, func(x *deployment) { x.unsigned = true }, func(x *deployment) { x.version = "1<xml>" }, func(x *deployment) { x.buildNumber = "-1" }, func(x *deployment) { x.device = "" }} {
		v := d
		bad(&v)
		if v.validate("org.example.Demo", false) == nil {
			t.Fatal(v)
		}
	}
}

func TestDeployment(t *testing.T) {
	const phone = "00008110-0011223344556677"
	const team = "ABC1234567"
	for _, tt := range []struct {
		d          deployment
		run, valid bool
	}{
		{deployment{}, true, true},
		{deployment{device: phone, team: team}, true, true},
		{deployment{device: "generic", unsigned: true}, false, true},
		{deployment{device: "generic", team: team}, true, false},
		{deployment{device: phone, unsigned: true}, true, false},
		{deployment{device: phone, team: team, unsigned: true}, false, false},
		{deployment{device: phone}, true, false},
		{deployment{device: "booted", team: team}, true, false},
		{deployment{team: team}, false, false},
		{deployment{device: phone, team: "invalid"}, false, false},
	} {
		if err := tt.d.validate("org.example.check", tt.run); (err == nil) != tt.valid {
			t.Errorf("%+v: %v", tt, err)
		}
	}
	if err := (deployment{device: phone, team: team}).validate("io.goi.demo", true); err == nil {
		t.Fatal("accepted default signing ID")
	}
}
