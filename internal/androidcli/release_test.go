package androidcli

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestReleaseManifest(t *testing.T) {
	app := manifestOptions{ID: "io.example.release", MinSDK: 24, VersionCode: 42, VersionName: `1.2 & "beta"`}
	for _, release := range []bool{false, true} {
		app.Release = release
		data, err := app.render()
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Code int    `xml:"versionCode,attr"`
			Name string `xml:"versionName,attr"`
			App  struct {
				Debug *bool `xml:"debuggable,attr"`
			} `xml:"application"`
		}
		if err := xml.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		if m.Code != app.VersionCode || m.Name != app.VersionName || m.App.Debug == nil || *m.App.Debug == release {
			t.Fatal(string(data))
		}
	}
	for _, code := range []int{0, -1, 2100000001} {
		app.VersionCode = code
		if _, err := app.render(); err == nil {
			t.Fatal("accepted version code", code)
		}
	}
	app.VersionCode, app.VersionName = 1, " "
	if _, err := app.render(); err == nil {
		t.Fatal("accepted empty display version")
	}
}

func TestReleaseOptions(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "upload.jks")
	if err := os.WriteFile(key, nil, 0600); err != nil {
		t.Fatal(err)
	}
	app := manifestOptions{Release: true, ID: "io.example.release"}
	apk := signingOptions{Format: "apk", Keystore: key, Alias: "upload"}
	aab := apk
	aab.Format = "aab"
	for _, tc := range []struct {
		app  manifestOptions
		opts signingOptions
		out  string
	}{
		{manifestOptions{}, apk, "app.apk"},
		{manifestOptions{}, signingOptions{Format: "aab"}, "app.aab"},
		{manifestOptions{}, signingOptions{Format: "apk"}, "app.aab"},
		{manifestOptions{Release: true, ID: "io.goi.demo"}, apk, "app.apk"},
		{app, signingOptions{Format: "apk"}, "app.apk"},
		{app, signingOptions{Format: "apk", Keystore: key}, "app.apk"},
		{app, aab, "app.aab"},
		{app, apk, "wrong.aab"},
	} {
		t.Setenv("GOI_ANDROID_STORE_PASS", "dummy")
		t.Setenv("GOI_ANDROID_KEY_PASS", "")
		if err := tc.opts.prepare(tc.app, tc.out); err == nil {
			t.Errorf("accepted invalid options for %s (%s)", tc.out, tc.opts.Format)
		}
	}
	t.Setenv("GOI_ANDROID_STORE_PASS", "")
	if err := apk.prepare(app, "app.apk"); err == nil {
		t.Fatal("accepted missing store password")
	}
	for _, pass := range []string{"", "separate"} {
		t.Setenv("GOI_ANDROID_STORE_PASS", "dummy")
		t.Setenv("GOI_ANDROID_KEY_PASS", pass)
		aab.Bundletool = key // only the file check runs here
		if err := aab.prepare(app, "app.aab"); err != nil {
			t.Fatal(err)
		}
		if pass == "" {
			pass = "dummy"
		}
		if aab.keyPass != pass || os.Getenv("GOI_ANDROID_STORE_PASS") != "" || os.Getenv("GOI_ANDROID_KEY_PASS") != "" {
			t.Fatal("signing credentials incorrectly scoped")
		}
	}
}

func TestBundleABIs(t *testing.T) {
	tv := manifestOptions{TV: true, Release: true}
	got, err := tv.targets("", "aab")
	if err != nil || !slices.Equal(got, []string{"arm64-v8a", "x86_64", "armeabi-v7a"}) {
		t.Fatal(got, err)
	}
	for _, list := range []string{"arm64-v8a", "armeabi-v7a", "invalid", "arm64-v8a,armeabi-v7a,arm64-v8a"} {
		if _, err := tv.targets(list, "aab"); err == nil {
			t.Error("accepted", list)
		}
	}
	if _, err := tv.targets("armeabi-v7a", "apk"); err != nil {
		t.Fatal(err)
	}
}

func TestPlatformJar(t *testing.T) {
	root := t.TempDir()
	for _, api := range []string{"35", "37.0", "36"} {
		path := filepath.Join(root, "platforms", "android-"+api, "android.jar")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		got, err := platformJar(root)
		if api == "35" {
			if err == nil {
				t.Fatal("accepted obsolete SDK")
			}
		} else if err != nil || got != path {
			t.Fatal(got, err)
		}
	}
}
