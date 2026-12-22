// Package examples exposes the existing media fixtures to combined examples.
package examples

import "embed"

//go:embed sound/chime.wav video/check.mp4 video/english.vtt video/german.srt
var Media embed.FS
