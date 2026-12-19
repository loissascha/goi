//go:build !js

package storage

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

var sessions sync.Map

func (s Store) apply(ctx context.Context, op operation, key string, data []byte) ([]byte, error) {
	if s.session {
		k := [2]string{s.id, key}
		switch op {
		case get:
			b, ok := sessions.Load(k)
			if !ok {
				return nil, ErrNotFound
			}
			return bytes.Clone(b.([]byte)), nil
		case put:
			sessions.Store(k, bytes.Clone(data))
		case remove:
			sessions.Delete(k)
		}
		return nil, nil
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return nil, errors.Join(ErrUnavailable, err)
	}
	// Hex avoids traversal, reserved filenames and case-folding collisions.
	dir := filepath.Join(root, "goi", "storage", hex.EncodeToString([]byte(s.id)))
	path := filepath.Join(dir, hex.EncodeToString([]byte(key)))
	switch op {
	case get:
		return os.ReadFile(path)
	case remove:
		err = os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		return nil, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(dir, ".write-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	return nil, os.Rename(tmp.Name(), path)
}
