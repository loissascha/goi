package desktop

import (
	"encoding/binary"
	"errors"
	"unicode/utf16"
)

// CF_HDROP: DROPFILES followed by a double-NUL-terminated UTF-16 list.
func encodeDropFiles(paths []string) ([]byte, error) {
	if len(paths) == 0 {
		return nil, ErrClipboardFormat
	}
	data := make([]byte, 20)
	data[0], data[16] = 20, 1
	for _, p := range paths {
		if len(p) > 4*32767 {
			return nil, errors.New("file path too long")
		}
		u := utf16.Encode([]rune(p))
		if len(u) > 32767 || len(data)+2*len(u)+4 > clipboardLimit {
			return nil, errors.New("oversized file list")
		}
		for _, v := range u {
			data = binary.LittleEndian.AppendUint16(data, v)
		}
		data = append(data, 0, 0)
	}
	return append(data, 0, 0), nil
}

func decodeDropFiles(data []byte) ([]string, error) {
	if len(data) < 24 || binary.LittleEndian.Uint32(data[16:]) == 0 {
		return nil, ErrClipboardFormat
	}
	offset := binary.LittleEndian.Uint32(data)
	if offset < 20 || offset > uint32(len(data)-4) || offset%2 != 0 {
		return nil, ErrClipboardFormat
	}
	var paths []string
	var units []uint16
	for b := data[offset:]; len(b) >= 2; b = b[2:] {
		v := binary.LittleEndian.Uint16(b)
		if v != 0 {
			if len(units) >= 32767 {
				return nil, ErrClipboardFormat
			}
			units = append(units, v)
		} else if len(units) == 0 {
			if len(paths) == 0 {
				return nil, ErrClipboardFormat
			}
			return paths, nil
		} else {
			if len(paths) >= 65536 {
				return nil, ErrClipboardFormat
			}
			paths = append(paths, string(utf16.Decode(units)))
			units = units[:0]
		}
	}
	return nil, ErrClipboardFormat
}
