package bundlecli

import (
	"bytes"
	"debug/macho"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"text/template"
)

func TestMediaPermissions(t *testing.T) {
	for _, camera := range []string{"", "Video & preview"} {
		for _, mic := range []string{"", "Input level"} {
			o := options{Camera: camera, Microphone: mic}
			var b bytes.Buffer
			if err := template.Must(template.New("plist").Parse(plist)).Execute(&b, o); err != nil {
				t.Fatal(err)
			}
			keys := []byte(o.entitlements())
			if bytes.Contains(b.Bytes(), []byte("NSCameraUsageDescription")) != (camera != "") ||
				bytes.Contains(b.Bytes(), []byte("NSMicrophoneUsageDescription")) != (mic != "") ||
				bytes.Contains(keys, []byte("device.camera")) != (camera != "") ||
				bytes.Contains(keys, []byte("device.audio-input")) != (mic != "") ||
				(camera != "" && !bytes.Contains(b.Bytes(), []byte("Video &amp; preview"))) {
				t.Fatal(b.String(), string(keys))
			}
		}
	}
}

// Launch a real bundled executable without opening a window. Verify that
// Foundation recognizes the identity and the project built with Cocoa.
func TestBundle(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	if err := os.WriteFile(src, []byte(`package main
import (
 "fmt"
 "github.com/ebitengine/purego"
 "github.com/ebitengine/purego/objc"
 "github.com/loissascha/goi"
)
func main(){
 if _,err:=purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation",purego.RTLD_NOW);err!=nil{panic(err)}
 bundle:=objc.ID(objc.GetClass("NSBundle")).Send(objc.RegisterName("mainBundle"))
 id:=bundle.Send(objc.RegisterName("bundleIdentifier"))
 fmt.Print(goi.Backend,":",objc.Send[string](id,objc.RegisterName("UTF8String")))
}`), 0644); err != nil {
		t.Fatal(err)
	}
	o := options{Name: "Test & Demo", ID: "org.example.GoiTest", Build: "3", Version: "1.2.3", arch: "universal", out: dir, sign: "-", Icon: filepath.Join(dir, "icon.png")}
	f, err := os.Create(o.Icon)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	app, err := o.bundle(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.bundle(src); err == nil {
		t.Fatal("overwrote an existing application")
	}
	bin := filepath.Join(app, "Contents", "MacOS", o.Name)
	fat, err := macho.OpenFat(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer fat.Close()
	if len(fat.Arches) != 2 || fat.Arches[0].Cpu == fat.Arches[1].Cpu {
		t.Fatal("missing universal architecture")
	}
	got, err := exec.Command(bin).Output()
	if err != nil || string(got) != "goicocoa:"+o.ID {
		t.Fatalf("bundle identity: %q, %v", got, err)
	}
	// A resource change must invalidate the signature.
	if err := os.WriteFile(filepath.Join(app, "Contents", "Resources", "AppIcon.icns"), []byte("altered"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("/usr/bin/codesign", "--verify", "--strict", app).Run(); err == nil {
		t.Fatal("modified icon passed signature check")
	}
}
