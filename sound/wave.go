package sound

import (
	"encoding/binary"
	"errors"
)

type wave struct {
	pcm      []byte
	rate     int
	channels int
	bits     int
}

func parse(b []byte) (wave, error) {
	invalid := errors.New("sound: invalid PCM WAV file")
	le := binary.LittleEndian
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return wave{}, invalid
	}
	size := int64(le.Uint32(b[4:])) + 8
	if size < 12 || size > int64(len(b)) {
		return wave{}, invalid
	}
	var w wave
	for chunks := b[12:size]; len(chunks) > 0; {
		if len(chunks) < 8 {
			return wave{}, invalid
		}
		n := int64(le.Uint32(chunks[4:]))
		end := 8 + n + n%2
		if end > int64(len(chunks)) {
			return wave{}, invalid
		}
		body := chunks[8 : 8+n]
		switch string(chunks[:4]) {
		case "fmt ":
			if len(body) < 16 || w.channels != 0 {
				return wave{}, invalid
			}
			w.channels = int(le.Uint16(body[2:]))
			w.rate = int(le.Uint32(body[4:]))
			w.bits = int(le.Uint16(body[14:]))
			if le.Uint16(body) != 1 || (w.channels != 1 && w.channels != 2) || (w.bits != 8 && w.bits != 16) {
				return wave{}, errors.New("sound: expected mono or stereo 8- or 16-bit PCM WAV")
			}
			align := w.channels * w.bits / 8
			if w.rate <= 0 || w.rate > 384000 || int(le.Uint16(body[12:])) != align || int(le.Uint32(body[8:])) != w.rate*align {
				return wave{}, invalid
			}
		case "data":
			if w.channels == 0 || w.pcm != nil || len(body) == 0 || len(body)%(w.channels*w.bits/8) != 0 {
				return wave{}, invalid
			}
			w.pcm = body
		}
		chunks = chunks[end:]
	}
	if w.pcm == nil {
		return wave{}, invalid
	}
	return w, nil
}

// fill writes signed 16-bit little-endian samples. pos is a byte offset in pcm.
func (s *Sound) fill(dst []byte, pos *int) int {
	s.beginBlock(s.clip.rate)
	if s.stream != nil {
		return s.stream.read(dst)
	}
	var gain float32
	frame := 2 * max(1, s.clip.channels)
	src := s.clip.pcm
	for i := 0; i < len(dst); i += 2 {
		if *pos == len(src) {
			if !s.loop.Load() {
				return i
			}
			*pos = 0
		}
		if i%frame == 0 {
			gain = s.ramp.next()
		}
		var v int16
		if s.clip.bits == 8 {
			v = (int16(src[*pos]) - 128) << 8
			*pos += 1
		} else {
			v = int16(binary.LittleEndian.Uint16(src[*pos:]))
			*pos += 2
		}
		binary.LittleEndian.PutUint16(dst[i:], uint16(int16(float32(v)*gain)))
	}
	return len(dst)
}
