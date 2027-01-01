package androidcli

import (
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Prefer the target platform. A newer stable SDK can also compile the Activity.
func platformJar(sdk string) (string, error) {
	jars, err := filepath.Glob(filepath.Join(sdk, "platforms", "android-*", "android.jar"))
	if err != nil {
		return "", err
	}
	best := ""
	bestAPI := 0
	for _, jar := range jars {
		level := strings.TrimPrefix(filepath.Base(filepath.Dir(jar)), "android-")
		api, err := strconv.Atoi(strings.TrimSuffix(level, ".0"))
		if err == nil && api >= targetSDK && (best == "" || api < bestAPI) {
			best, bestAPI = jar, api
		}
	}
	if best == "" {
		return "", fmt.Errorf("install Android SDK Platform %d or newer under %s", targetSDK, sdk)
	}
	return best, nil
}

type signingOptions struct {
	Format, Keystore, Alias, Bundletool string
	storePass, keyPass                  string
}

func (app manifestOptions) targets(list, format string) ([]string, error) {
	if list == "" {
		list = "arm64-v8a,x86_64"
		if app.TV && app.Release {
			list += ",armeabi-v7a"
		}
	}
	targets := strings.Split(list, ",")
	seen := make(map[string]bool)
	for _, abi := range targets {
		if _, ok := abis[abi]; !ok || seen[abi] {
			return nil, fmt.Errorf("unsupported or duplicate ABI: %q", abi)
		}
		seen[abi] = true
	}
	if format == "aab" {
		if app.TV && !seen["armeabi-v7a"] {
			return nil, fmt.Errorf("TV bundles require 32-bit armeabi-v7a support")
		}
		if seen["armeabi-v7a"] && !seen["arm64-v8a"] {
			return nil, fmt.Errorf("include arm64-v8a alongside armeabi-v7a for Google Play")
		}
	}
	return targets, nil
}

func (s *signingOptions) prepare(app manifestOptions, out string) error {
	// Keep credentials out of compiler, package and bundletool subprocesses.
	s.storePass = os.Getenv("GOI_ANDROID_STORE_PASS")
	s.keyPass = os.Getenv("GOI_ANDROID_KEY_PASS")
	os.Unsetenv("GOI_ANDROID_STORE_PASS")
	os.Unsetenv("GOI_ANDROID_KEY_PASS")
	if s.Format != "apk" && s.Format != "aab" {
		return fmt.Errorf("-format must be apk or aab")
	}
	if s.Format == "apk" && strings.EqualFold(filepath.Ext(out), ".aab") {
		return fmt.Errorf("use -release -format aab for an .aab output")
	}
	if !app.Release {
		if s.Format == "aab" || s.Keystore != "" || s.Alias != "" {
			return fmt.Errorf("-format aab, -keystore and -key-alias require -release")
		}
		return nil
	}
	if app.ID == "io.goi.demo" {
		return fmt.Errorf("-release requires a unique -id")
	}
	if filepath.Ext(out) != "."+s.Format {
		return fmt.Errorf("expected -o path ending in .%s", s.Format)
	}
	if s.Keystore == "" || strings.TrimSpace(s.Alias) == "" || strings.HasPrefix(s.Alias, "-") || s.storePass == "" {
		return fmt.Errorf("-release requires -keystore, -key-alias and GOI_ANDROID_STORE_PASS")
	}
	if s.keyPass == "" {
		s.keyPass = s.storePass
	}
	files := []string{s.Keystore}
	if s.Format == "aab" {
		if s.Bundletool == "" {
			return fmt.Errorf("-format aab requires -bundletool or BUNDLETOOL_JAR")
		}
		files = append(files, s.Bundletool)
	}
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected a regular file: %s", file)
		}
		if dest, err := os.Stat(out); err == nil && os.SameFile(info, dest) {
			return fmt.Errorf("refusing to overwrite %s", file)
		}
	}
	return nil
}

// Android's 16 KiB devices require aligned ELF load segments in addition to
// ZIP alignment for libraries mapped directly from an APK.
func checkPageSize(path string) error {
	f, err := elf.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD && (p.Align < 16384 || p.Off%16384 != p.Vaddr%16384) {
			return fmt.Errorf("libgoi.so lacks 16 KB ELF alignment; use NDK r28 or newer")
		}
	}
	return nil
}

// Verify before replacing a previous release. Stage on the output filesystem
// so the final rename works even when the SDK workspace is on another disk.
func (s signingOptions) publish(tmp, tools, out string) error {
	stage, err := os.MkdirTemp(filepath.Dir(out), ".goi-release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	signed := filepath.Join(stage, "signed."+s.Format)
	env := append(os.Environ(), "GOI_ANDROID_STORE_PASS="+s.storePass, "GOI_ANDROID_KEY_PASS="+s.keyPass)
	if s.Format == "aab" {
		if err := s.bundle(tmp, signed, env); err != nil {
			return err
		}
	} else {
		if err := alignAPK(tmp, tools); err != nil {
			return err
		}
		signer := filepath.Join(tools, "apksigner")
		if err := run(env, signer, "sign", "--ks", s.Keystore, "--ks-key-alias", s.Alias,
			"--ks-pass", "env:GOI_ANDROID_STORE_PASS", "--key-pass", "env:GOI_ANDROID_KEY_PASS",
			"--out", signed, filepath.Join(tmp, "aligned.apk")); err != nil {
			return err
		}
		if err := run(nil, signer, "verify", "--print-certs", signed); err != nil {
			return err
		}
		if err := run(nil, filepath.Join(tools, "zipalign"), "-c", "-P", "16", "4", signed); err != nil {
			return err
		}
	}
	return os.Rename(signed, out)
}

func (s signingOptions) bundle(tmp, signed string, env []string) error {
	// AAPT2's proto archive already has resources.pb and res/ in place.
	base := filepath.Join(tmp, "base")
	for _, dir := range []string{"manifest", "dex"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0700); err != nil {
			return err
		}
	}
	extract := exec.Command("jar", "xf", filepath.Join(tmp, "base.apk"))
	extract.Dir = base
	extract.Stderr = os.Stderr
	if err := extract.Run(); err != nil {
		return fmt.Errorf("extract proto resources: %w", err)
	}
	for _, move := range [][2]string{
		{"base/AndroidManifest.xml", "manifest/AndroidManifest.xml"},
		{"classes.dex", "dex/classes.dex"}, {"lib", "lib"},
	} {
		if err := os.Rename(filepath.Join(tmp, move[0]), filepath.Join(base, move[1])); err != nil {
			return err
		}
	}
	module := filepath.Join(tmp, "base.zip")
	if err := run(nil, "jar", "c0Mf", module, "-C", base, "."); err != nil {
		return err
	}
	unsigned := filepath.Join(tmp, "unsigned.aab")
	config := filepath.Join(tmp, "BundleConfig.json")
	const alignment = `{"optimizations":{"uncompressNativeLibraries":{"enabled":true,"alignment":"PAGE_ALIGNMENT_16K"}}}`
	if err := os.WriteFile(config, []byte(alignment), 0600); err != nil {
		return err
	}
	if err := run(nil, "java", "-jar", s.Bundletool, "build-bundle", "--modules="+module, "--config="+config, "--output="+unsigned); err != nil {
		return err
	}
	if err := run(env, "jarsigner", "-keystore", s.Keystore, "-storepass:env", "GOI_ANDROID_STORE_PASS",
		"-keypass:env", "GOI_ANDROID_KEY_PASS", "-signedjar", signed, unsigned, s.Alias); err != nil {
		return err
	}
	if err := run(env, "jarsigner", "-verify", "-strict", "-keystore", s.Keystore,
		"-storepass:env", "GOI_ANDROID_STORE_PASS", signed, s.Alias); err != nil {
		return err
	}
	return run(nil, "java", "-jar", s.Bundletool, "validate", "--bundle="+signed)
}
