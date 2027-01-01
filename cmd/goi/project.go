package main

import (
	"flag"
	"fmt"
	"github.com/pelletier/go-toml/v2"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
)

const starter = `package main
import ("flag";"fmt";"log";"github.com/loissascha/goi")
func main(){
 smoke:=flag.Bool("smoke",false,"close after one frame")
 flag.Parse()
 count:=0
 err:=goi.Run(goi.Options{Title:%q,AppID:%q,Width:460,Height:260,OnDemand:true},func(u *goi.UI){
  u.Label(%q,u.HeadingStyle())
  u.Label(fmt.Sprintf("Count: %%d",count))
  if u.Button("add","Add one",u.PrimaryButton()){count++;u.RequestRedraw()}
  if u.Button("reset","Reset"){count=0;u.RequestRedraw()}
  if *smoke{u.Close()}
 })
 if err!=nil{log.Fatal(err)}
}`

func create(args []string) error {
	f := flag.NewFlagSet("goi new", flag.ContinueOnError)
	id := f.String("id", "", "reverse-DNS application ID")
	name := f.String("name", "", "display name")
	local := f.String("local", "", "use a local Goi checkout instead of a published module")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 1 {
		return fmt.Errorf("usage: goi new [--id org.example.Notes] directory")
	}
	dir := f.Arg(0)
	p := defaults(filepath.Base(dir))
	if *name != "" {
		p.Name = *name
	}
	if *id != "" {
		p.ID = *id
	}
	p.Description = "Keep a running count"
	p.Homepage = "https://github.com/loissascha/goi"
	p.Platform = map[string]platform{"linux": {Formats: []string{"tar"}}}
	p.Icon = "icon.png"
	if err := p.validate(); err != nil {
		return err
	}
	if *local != "" {
		path, err := filepath.Abs(*local)
		if err != nil {
			return err
		}
		if _, err = os.Stat(filepath.Join(path, "go.mod")); err != nil {
			return err
		}
		*local = path
	}
	src, err := format.Source([]byte(fmt.Sprintf(starter, p.Name, p.ID, p.Name)))
	if err != nil {
		return err
	}
	manifest, err := toml.Marshal(p)
	if err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0755); err != nil {
		return err
	}
	for path, b := range map[string][]byte{"main.go": src, "goi.toml": manifest, ".gitignore": []byte("/dist/\n")} {
		if err = os.WriteFile(filepath.Join(dir, path), b, 0644); err != nil {
			return err
		}
	}
	if err = writeIcon(filepath.Join(dir, p.Icon), defaultIcon()); err != nil {
		return err
	}
	goTool := func(a ...string) error { return command(dir, []string{"GOWORK=off"}, "go", a...) }
	if err = goTool("mod", "init", "example.com/"+p.slug()); err != nil {
		return err
	}
	if *local != "" {
		if err = goTool("mod", "edit", "-replace="+module+"="+*local); err != nil {
			return err
		}
	} else {
		v := "latest"
		if info, ok := debug.ReadBuildInfo(); ok && valid(`v[0-9]+\.[0-9]+\.[0-9]+`, info.Main.Version) {
			v = info.Main.Version
		}
		if err = goTool("get", module+"@"+v); err != nil {
			return err
		}
	}
	if err = goTool("mod", "tidy"); err != nil {
		return err
	}
	fmt.Println("Created", dir, "— run goi run from that directory")
	return nil
}
func doctor(p project, target, arch string, check bool) error {
	fmt.Printf("Host %s/%s • CLI %s • target %s\n", runtime.GOOS, runtime.GOARCH, runtime.Version(), target)
	probe := func(name, hint string) bool {
		path, err := exec.LookPath(name)
		if err != nil {
			fmt.Printf("  missing %-18s %s\n", name, hint)
			return false
		}
		fmt.Printf("  found   %-18s %s\n", name, path)
		return true
	}
	if !probe("go", "install the Go toolchain and add it to PATH") {
		return fmt.Errorf("Go is required")
	}
	if err := command("", nil, "go", "version"); err != nil {
		return err
	}
	fmt.Println("Compiled: Linux, Windows, macOS desktop cross-builds; web; Android and Apple packaging adapters.")
	fmt.Println("Optional tools and runtime checks:")
	switch target {
	case "linux":
		fmt.Println("  built in: tar, AppDir, Flatpak manifest and DEB (amd64/arm64)")
		probe("rpmbuild", "install rpm-build for RPM output")
		probe("flatpak", "install Flatpak to build bundles")
		probe("appimagetool", "or install squashfs-tools and use --fetch-runtime or GOI_APPIMAGE_RUNTIME")
		if file := os.Getenv("GOI_APPIMAGE_RUNTIME"); file != "" {
			if err := checkRuntime(file, arch); err != nil {
				fmt.Println("  invalid GOI_APPIMAGE_RUNTIME:", err)
			} else {
				fmt.Println("  AppImage runtime header matches", arch)
			}
		}
		probe("mksquashfs", "install squashfs-tools for the runtime method")
		probe("desktop-file-validate", "install desktop-file-utils to inspect launchers")
		if _, err := os.Stat("/dev/fuse"); err != nil {
			fmt.Println("  FUSE unavailable: use --appimage-extract")
		}
		if libs, err := exec.Command("ldconfig", "-p").Output(); err == nil {
			for _, lib := range []string{"libxkbcommon.so.0", "libwebkit2gtk-4.1.so.0", "libgstapp-1.0.so.0", "libEGL.so.1", "libGLESv2.so.2", "libSDL3.so.0"} {
				fmt.Printf("  %s in host linker cache: %t\n", lib, strings.Contains(string(libs), lib+" "))
			}
		}
		for _, lib := range []string{"webkit2gtk-4.1", "gstreamer-1.0", "libpulse", "sdl3", "egl"} {
			status := "no development metadata"
			if exec.Command("pkg-config", "--exists", lib).Run() == nil {
				status = "development metadata present"
			}
			fmt.Println(" ", lib, status)
		}
	case "windows":
		probe("makensis", "install NSIS for installers; ZIP needs no SDK")
		probe("signtool", "install Windows SDK for optional Authenticode signing")
	case "ios", "macos":
		probe("xcrun", "install Xcode on macOS")
		probe("xcodebuild", "select Xcode with xcode-select")
		probe("codesign", "requires macOS")
	case "web":
		probe("node", "only for browser checks")
	case "android":
		for _, tool := range []string{"java", "javac", "keytool", "jarsigner", "adb"} {
			probe(tool, "install JDK 17 and Android SDK platform-tools")
		}
		sdk := os.Getenv("ANDROID_HOME")
		if sdk == "" {
			sdk = os.Getenv("ANDROID_SDK_ROOT")
		}
		if sdk == "" {
			fmt.Println("  set ANDROID_HOME to the Android SDK")
		} else {
			for _, pattern := range []string{"platforms/android-*/android.jar", "build-tools/*/aapt2", "ndk/*/toolchains/llvm"} {
				matches, _ := filepath.Glob(filepath.Join(sdk, pattern))
				fmt.Printf("  SDK %s: %d found\n", pattern, len(matches))
			}
		}
	}
	fmt.Println("Device permissions, display, portals, codecs, signing identities and drivers must be tested at use time.")
	if !check {
		return nil
	}
	dir, err := os.MkdirTemp("", "goi-doctor-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if target == "android" || target == "ios" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return command("", nil, exe, "package", target, "--format", formats[target][0], "--package", p.Package, "--id", p.ID, "--name", p.Name, "--icon", p.Icon, "--out", dir)
	}
	if arch == "universal" {
		if err = p.compile(target, "amd64", filepath.Join(dir, "amd64")); err != nil {
			return err
		}
		arch = "arm64"
	}
	return p.compile(target, arch, filepath.Join(dir, "probe"))
}
