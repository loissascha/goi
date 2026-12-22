// Package playback shares mobile packaging capabilities without linking
// sound into video applications or vice versa.
package playback

// Set by goi-android for the playback service, or from the iOS bundle.
var background string

func BackgroundEnabled() bool { return background == "enabled" }
