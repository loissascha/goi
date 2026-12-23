// Package shader shares the Metal display-list shader between Cocoa and UIKit.
package shader

import _ "embed"

//go:embed goi.metal
var Source string
