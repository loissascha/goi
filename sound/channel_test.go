package sound

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestFloatChannel(t *testing.T) {
	pcm := []byte{0, 128, 255, 127, 0, 0, 0, 64}
	out := make([]byte, 8)
	for ch, want := range [2][2]float32{{-1, 0}, {32767.0 / 32768, .5}} {
		floatChannel(out, pcm, 2, ch)
		for i, sample := range want {
			if got := math.Float32frombits(binary.LittleEndian.Uint32(out[i*4:])); got != sample {
				t.Fatal(ch, i, got)
			}
		}
	}
}
