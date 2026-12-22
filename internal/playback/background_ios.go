//go:build cgo

package playback

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
static int audioMode(void) {
    CFBundleRef app = CFBundleGetMainBundle();
    if (!app) return 0;
    CFArrayRef modes = CFBundleGetValueForInfoDictionaryKey(app, CFSTR("UIBackgroundModes"));
    return modes && CFGetTypeID(modes) == CFArrayGetTypeID() &&
        CFArrayContainsValue(modes,CFRangeMake(0,CFArrayGetCount(modes)),CFSTR("audio"));
}
*/
import "C"

func init() {
	if C.audioMode() != 0 {
		background = "enabled"
	}
}
