package main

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
	device, team string
	unsigned     bool
}

func (d deployment) validate(id string, launch bool) error {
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
	if err := os.WriteFile(filepath.Join(proj, "project.pbxproj"), project, 0600); err != nil {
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
	args := []string{"-quiet", "-project", proj, "-scheme", "Goi", "-configuration", "Debug", "-destination", dest, "-derivedDataPath", derived, "PRODUCT_BUNDLE_IDENTIFIER=" + id, "OTHER_LDFLAGS=" + strings.Join(linkFlags, " ")}
	if d.unsigned {
		args = append(args, "CODE_SIGNING_ALLOWED=NO")
	} else {
		args = append(args, "DEVELOPMENT_TEAM="+d.team, "-allowProvisioningUpdates")
		if d.device != "generic" {
			args = append(args, "-allowProvisioningDeviceRegistration")
		}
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
