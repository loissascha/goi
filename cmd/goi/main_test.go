package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestManifest(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := readProject("goi.toml"); err != nil {
		t.Fatal(err)
	}
	if err := put("goi.toml", `name="Demo"
id="org.example.Demo"
version="2.3.4"
targets=["linux","web"]
[platform.linux]
formats=["deb","rpm"]
arch="arm64"
`, 0644); err != nil {
		t.Fatal(err)
	}
	p, err := readProject("goi.toml")
	if err != nil || p.validate() != nil || p.Build != 1 || p.Package != "." || p.Platform["linux"].Arch != "arm64" {
		t.Fatal(p, err)
	}
	if err = put("goi.toml", `password="private-value"`, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = readProject("goi.toml"); err == nil || strings.Contains(err.Error(), "private-value") {
		t.Fatal("secret logged or accepted")
	}
	for _, change := range []func(*project){
		func(p *project) { p.ID = "a.b/../../bad" }, func(p *project) { p.Name = "a\nExec=b" }, func(p *project) { p.Version = "1.02.3" },
		func(p *project) { p.Output = "../other" }, func(p *project) { p.Package = "-o" }, func(p *project) { p.LicenseFile = "/private/file" },
		func(p *project) { p.Icon = "../file" }, func(p *project) { p.MIME = []string{"a/b;bad"} }, func(p *project) { p.Build = -2 },
		func(p *project) { p.Permissions = []string{"--filesystem=host"} }, func(p *project) { p.Dependencies = map[string][]string{"rpm": {"%post"}} },
		func(p *project) { p.Targets = []string{"unknown"} }, func(p *project) { p.Homepage = "http://bad" },
	} {
		bad := p
		change(&bad)
		if bad.validate() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if validateTarget("windows", "amd64", []string{"rpm"}) == nil || validateTarget("linux", "x86", nil) == nil {
		t.Fatal("invalid combination")
	}
}
func staged(t testing.TB) project {
	t.Helper()
	t.Chdir(t.TempDir())
	p := defaults("Notes")
	p.Name = "Notes & Lists"
	p.Description = "Open <text> & notes"
	p.Publisher = "Example <dev@example.com>"
	p.MIME = []string{"text/plain"}
	p.Dependencies = map[string][]string{"deb": {"libpulse0"}}
	if err := p.stage("stage/usr"); err != nil {
		t.Fatal(err)
	}
	if err := put("stage/usr/bin/notes", "binary", 0755); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestLinuxMetadata(t *testing.T) {
	p := staged(t)
	if err := xml.Unmarshal([]byte(p.metadata()), new(any)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.desktop(), "Exec=notes %F\n") || !strings.Contains(p.desktop(), "MimeType=text/plain;") {
		t.Fatal(p.desktop())
	}
	if err := p.appDir("stage/usr", "Notes.AppDir"); err != nil {
		t.Fatal(err)
	}
	launcher, err := os.ReadFile("Notes.AppDir/AppRun")
	if err != nil || !bytes.Contains(launcher, []byte(`"$here/usr/bin/notes" "$@"`)) {
		t.Fatal(string(launcher), err)
	}
	if err = p.flatpakSource("stage/usr", "sources"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("sources/org.example.Notes.json")
	if err != nil || !json.Valid(b) || bytes.Contains(b, []byte("--share=network")) || bytes.Contains(b, []byte("--filesystem")) || !bytes.Contains(b, []byte("fallback-x11")) {
		t.Fatal(string(b), err)
	}
	if !strings.Contains(p.spec("aarch64"), "ExclusiveArch: aarch64") {
		t.Fatal("wrong RPM architecture")
	}
	if err = p.deb(".", "arm64", "notes.deb"); err != nil {
		t.Fatal(err)
	}
	deb, err := os.ReadFile("notes.deb")
	if err != nil {
		t.Fatal(err)
	}
	if string(deb[:8]) != "!<arch>\n" {
		t.Fatal("bad ar")
	}
	deb = deb[8:]
	for _, name := range []string{"debian-binary", "control.tar.gz", "data.tar.gz"} {
		if strings.TrimSpace(string(deb[:16])) != name {
			t.Fatal(name)
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(deb[48:58])))
		if err != nil {
			t.Fatal(err)
		}
		data := deb[60 : 60+n]
		deb = deb[60+n+n%2:]
		if name == "debian-binary" {
			if string(data) != "2.0\n" {
				t.Fatal("version")
			}
			continue
		}
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		r := tar.NewReader(gz)
		found := false
		for {
			h, err := r.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if h.Uid != 0 || h.Gid != 0 || !filepath.IsLocal(h.Name) {
				t.Fatal(h)
			}
			if name == "control.tar.gz" && h.Name == "control" {
				b, _ := io.ReadAll(r)
				found = bytes.Contains(b, []byte("Architecture: arm64")) && bytes.Contains(b, []byte("libpulse0"))
			}
			if name == "data.tar.gz" && h.Name == "usr/bin/notes" {
				found = h.Mode == 0755
			}
		}
		gz.Close()
		if !found {
			t.Fatal(name)
		}
	}
	if len(deb) != 0 {
		t.Fatal("trailing data")
	}
}
func TestInstaller(t *testing.T) {
	p := defaults("Notes")
	p.Extensions = []string{".txt"}
	p.Name = "Notes $Data"
	s := p.nsis()
	for _, key := range []string{"RequestExecutionLevel user", "Notes $$Data", "OpenWithProgids", `DeleteRegValue HKCU`, `WriteUninstaller`, `Delete "$INSTDIR\notes.exe"`} {
		if !strings.Contains(s, key) {
			t.Error(key)
		}
	}
	if strings.Contains(s, "RMDir /r") {
		t.Fatal("must preserve unrelated files")
	}
}
func BenchmarkStage(b *testing.B) {
	p := staged(b)
	b.ReportAllocs()
	for b.Loop() {
		if err := p.stage("stage/usr"); err != nil {
			b.Fatal(err)
		}
	}
}
func BenchmarkDeb(b *testing.B) {
	p := staged(b)
	if err := copyFile("stage/usr/bin/notes", os.Args[0], 0755); err != nil {
		b.Fatal(err)
	}
	st, _ := os.Stat("stage/usr/bin/notes")
	b.SetBytes(st.Size())
	b.ReportAllocs()
	for b.Loop() {
		if err := p.deb(".", "amd64", "notes.deb"); err != nil {
			b.Fatal(err)
		}
	}
}
