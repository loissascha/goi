package sound

import (
	"encoding/binary"
	"math"
)

// floatChannel converts one channel of interleaved S16LE to Web Audio's
// planar float32 samples. Wasm and the JS typed array share byte order.
func floatChannel(dst, src []byte, channels, ch int) {
	for i := ch * 2; i < len(src); i += channels * 2 {
		sample := int16(binary.LittleEndian.Uint16(src[i:]))
		binary.LittleEndian.PutUint32(dst, math.Float32bits(float32(sample)/32768))
		dst = dst[4:]
	}
}
