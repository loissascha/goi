// Package playback shares Android packaging capabilities without linking
// sound into video applications or vice versa.
package playback

// Set by goi-android only when the APK declares the playback service.
var background string

func BackgroundEnabled() bool { return background == "enabled" }
