//go:build (goiwayland || goix11) && !sdl3

package linuxui

import "encoding/binary"

// CopyBGRA switches red and blue in one premultiplied RGBA scanline.
func CopyBGRA(dst, src []byte) {
	for i := 0; i < len(src); i += 4 {
		v := binary.LittleEndian.Uint32(src[i:])
		binary.LittleEndian.PutUint32(dst[i:], v&0xff00ff00|(v&0xff)<<16|(v>>16)&0xff)
	}
}
