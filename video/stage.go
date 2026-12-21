//go:build !js

package video

import (
	"bufio"
	"errors"
	"io"
	"os"
)

func stage(r io.Reader) (*Player, error) {
	// AVFoundation uses the file extension when choosing a demuxer.
	reader := bufio.NewReader(r)
	pattern := "goi-video-*"
	if header, _ := reader.Peek(12); len(header) == 12 && string(header[4:8]) == "ftyp" {
		pattern += ".mp4"
		if string(header[8:12]) == "qt  " {
			pattern = "goi-video-*.mov"
		}
	}
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return nil, err
	}
	_, err = io.Copy(f, reader)
	err = errors.Join(err, f.Close())
	if err != nil {
		os.Remove(f.Name())
		return nil, err
	}
	path := f.Name()
	return &Player{id: nextID.Add(1), source: path, cleanup: func() error { return os.Remove(path) }}, nil
}
