package ioscli

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed project.pbxproj
var project []byte

type deployment struct {
	privacy                                                                     string
	version, buildNumber, entitlements, archive, export, exportOptions, profile string
	device, team                                                                string
	unsigned                                                                    bool
}

func (d deployment) validate(id string, launch bool) error {
	if d.version != "" && !regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,2}$`).MatchString(d.version) || d.buildNumber != "" && !regexp.MustCompile(`^[1-9][0-9]*$`).MatchString(d.buildNumber) {
		return fmt.Errorf("invalid iOS version or build number")
	}
	if d.export != "" && (d.archive == "" || d.exportOptions == "") {
		return fmt.Errorf("-export requires -archive and -export-options plist")
	}
	if d.archive != "" && (d.device != "generic" || launch || d.unsigned || !strings.HasSuffix(d.archive, ".xcarchive")) {
		return fmt.Errorf("archives require -device generic, -team and a new .xcarchive path")
	}
	if d.profile != "" && (d.archive == "" || !regexp.MustCompile(`^[a-zA-Z0-9 .:_-]+$`).MatchString(d.profile)) {
		return fmt.Errorf("provide a valid distribution profile name with -archive")
	}
	if d.entitlements != "" && d.device == "" {
		return fmt.Errorf("entitlements require a device build")
	}
	if d.privacy != "" && d.device == "" {
		return fmt.Errorf("-privacy-manifest requires a device build")
	}
	switch {
	case d.device == "":
		if d.unsigned || d.team != "" {
			return fmt.Errorf("-unsigned and -team require -device")
		}
	case d.device != "generic" && !regexp.MustCompile(`^([0-9A-Fa-f]{8}-[0-9A-Fa-f]{16}|[0-9A-Fa-f]{40})$`).MatchString(d.device):
		return fmt.Errorf("use the physical device UDID from Xcode or xcrun xctrace list devices")
	case launch && d.device == "generic":
		return fmt.Errorf("-run requires a physical UDID for device builds")
	case d.unsigned:
		if launch || d.team != "" {
			return fmt.Errorf("-unsigned cannot be combined with -run or -team")
		}
	case !regexp.MustCompile(`^[A-Z0-9]{10}$`).MatchString(d.team):
		return fmt.Errorf("device signing requires -team with a 10-character Apple team ID")
	case id == "io.goi.demo":
		return fmt.Errorf("choose a unique -id for device signing")
	}
	return nil
}

// Let Xcode select a development certificate and embed the matching profile.
// No account credentials or private keys are read by Goi.
func (d deployment) packageDevice(dir, id, info string) (string, error) {
	proj := filepath.Join(dir, "Goi.xcodeproj")
	if err := os.Mkdir(proj, 0700); err != nil {
		return "", err
	}
	config := "Debug"
	src := string(project)
	if d.privacy != "" {
		data, err := os.ReadFile(d.privacy)
		if err != nil {
			return "", err
		}
		path := filepath.Join(dir, "PrivacyInfo.xcprivacy")
		if err = os.WriteFile(path, data, 0600); err != nil {
			return "", err
		}
		if err = run(nil, "plutil", "-lint", path); err != nil {
			return "", err
		}
		src = strings.Replace(src, "A00000000000000000000011,);", "A00000000000000000000011,A00000000000000000000013,);", 1)
		src = strings.Replace(src, "objects = {", `objects = {
 A00000000000000000000012 = {isa = PBXFileReference; lastKnownFileType = text.xml; path = PrivacyInfo.xcprivacy; sourceTree = SOURCE_ROOT; };
 A00000000000000000000013 = {isa = PBXBuildFile; fileRef = A00000000000000000000012; };`, 1)
	}
	if d.archive != "" {
		config = "Release"
		src = strings.ReplaceAll(src, "Debug", "Release")
	}
	if err := os.WriteFile(filepath.Join(proj, "project.pbxproj"), []byte(src), 0600); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "Info.plist"), []byte(info), 0600); err != nil {
		return "", err
	}
	dest := "generic/platform=iOS"
	if d.device != "generic" {
		dest = "platform=iOS,id=" + d.device
	}
	derived := filepath.Join(dir, "DerivedData")
	args := []string{"-quiet", "-project", proj, "-scheme", "Goi", "-configuration", config, "-destination", dest, "-derivedDataPath", derived, "PRODUCT_BUNDLE_IDENTIFIER=" + id, "OTHER_LDFLAGS=" + strings.Join(linkFlags, " ")}
	if d.entitlements != "" {
		b, err := os.ReadFile(d.entitlements)
		if err != nil {
			return "", err
		}
		if err = os.WriteFile(filepath.Join(dir, "Goi.entitlements"), b, 0600); err != nil {
			return "", err
		}
		args = append(args, "CODE_SIGN_ENTITLEMENTS=Goi.entitlements")
	}
	if d.profile != "" {
		args = append(args, "CODE_SIGN_STYLE=Manual", "CODE_SIGN_IDENTITY=Apple Distribution", "PROVISIONING_PROFILE_SPECIFIER="+d.profile)
	}
	if d.unsigned {
		args = append(args, "CODE_SIGNING_ALLOWED=NO")
	} else {
		args = append(args, "DEVELOPMENT_TEAM="+d.team, "-allowProvisioningUpdates")
		if d.device != "generic" {
			args = append(args, "-allowProvisioningDeviceRegistration")
		}
	}
	if d.archive != "" {
		if _, err := os.Lstat(d.archive); !os.IsNotExist(err) {
			return "", fmt.Errorf("choose a new archive path")
		}
		if err := run(nil, "xcodebuild", append(args, "-archivePath", d.archive, "archive")...); err != nil {
			return "", err
		}
		fmt.Println(d.archive)
		if d.export != "" {
			if err := run(nil, "xcodebuild", "-exportArchive", "-archivePath", d.archive, "-exportPath", d.export, "-exportOptionsPlist", d.exportOptions, "-allowProvisioningUpdates"); err != nil {
				return "", err
			}
			fmt.Println(d.export)
		}
		return d.archive, nil
	}
	if err := run(nil, "xcodebuild", append(args, "build")...); err != nil {
		return "", err
	}
	app := filepath.Join(derived, "Build", "Products", "Debug-iphoneos", "Goi.app")
	if !d.unsigned {
		if _, err := os.Stat(filepath.Join(app, "embedded.mobileprovision")); err != nil {
			return "", err
		}
		if err := run(nil, "codesign", "--verify", "--strict", app); err != nil {
			return "", err
		}
	}
	return app, nil
}
