//go:build !js

package storage

import (
	"bytes"
	"errors"
	"testing"
)

func TestStores(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"XDG_CONFIG_HOME", "HOME", "AppData", "APPDATA", "home"} {
		t.Setenv(key, dir)
	}
	ctx := t.Context()
	const key = "../x/É"
	for _, s := range []Store{Persistent("../a"), Session("../a")} {
		data := []byte{0, 255, 42}
		if err := s.Put(ctx, key, data); err != nil {
			t.Fatal(err)
		}
		data[0] = 1
		for range 2 {
			got, err := s.Get(ctx, key)
			if err != nil || !bytes.Equal(got, []byte{0, 255, 42}) {
				t.Fatal(got, err)
			}
			got[0] = 2
		}
		for _, other := range []Store{{id: "../A", session: s.session}, {id: s.id, session: !s.session}} {
			if _, err := other.Get(ctx, key); !errors.Is(err, ErrNotFound) {
				t.Fatal(err)
			}
		}
		if err := s.Put(ctx, key, nil); err != nil {
			t.Fatal(err)
		}
		if data, err := s.Get(ctx, key); err != nil || len(data) != 0 {
			t.Fatal(data, err)
		}
		for range 2 {
			if err := s.Delete(ctx, key); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.Get(ctx, key); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}
}
