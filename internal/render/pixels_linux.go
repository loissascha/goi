//go:build (goiwayland || goix11) && !sdl3

package render

import "encoding/binary"

// CopyBGRA switches red and blue in one premultiplied RGBA scanline.
func CopyBGRA(dst, src []byte) {
	// Swap two pixels per word, including unaligned dirty rectangle origins.
	for len(src) >= 8 {
		v := binary.LittleEndian.Uint64(src)
		const red = 0x000000ff000000ff
		swap := (v ^ (v >> 16)) & red
		binary.LittleEndian.PutUint64(dst, v^swap^(swap<<16))
		src, dst = src[8:], dst[8:]
	}
	if len(src) != 0 {
		dst[0], dst[1], dst[2], dst[3] = src[2], src[1], src[0], src[3]
	}
}
