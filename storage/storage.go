// Package storage saves application data by key. Call operations on a worker:
// persistent storage can wait for disk I/O or a browser transaction.
package storage

import (
	"context"
	"errors"
	"io/fs"
	"unicode/utf8"
)

// Store is an application namespace. Copies share data. Use a unique, stable
// application ID. IDs and keys must be nonempty UTF-8 of at most 100 bytes each.
type Store struct {
	id      string
	session bool
}

// Persistent uses IndexedDB on the web and the user config directory on desktop.
func Persistent(appID string) Store { return Store{id: appID} }

// Session uses sessionStorage on the web and process memory on desktop.
func Session(appID string) Store { return Store{id: appID, session: true} }

// ErrNotFound indicates a missing key, distinct from a stored empty value.
var ErrNotFound = fs.ErrNotExist

// ErrUnavailable indicates that the platform denied or lacks storage access.
var ErrUnavailable = errors.New("storage unavailable")

type operation int

const (
	get operation = iota
	put
	remove
)

// Get returns an independent copy of the value, or ErrNotFound.
func (s Store) Get(ctx context.Context, key string) ([]byte, error) {
	return s.run(ctx, get, key, nil)
}

// Put replaces a single value. The caller can reuse data after Put returns.
func (s Store) Put(ctx context.Context, key string, data []byte) error {
	_, err := s.run(ctx, put, key, data)
	return err
}

// Delete removes a key. Deleting a missing key succeeds.
func (s Store) Delete(ctx context.Context, key string) error {
	_, err := s.run(ctx, remove, key, nil)
	return err
}

func (s Store) run(ctx context.Context, op operation, key string, data []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, name := range []string{s.id, key} {
		if len(name) == 0 || len(name) > 100 || !utf8.ValidString(name) {
			return nil, fs.ErrInvalid
		}
	}
	return s.apply(ctx, op, key, data)
}
