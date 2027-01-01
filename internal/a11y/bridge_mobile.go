//go:build (ios || android) && cgo && !sdl3

package a11y

import (
	"bytes"
	"encoding/json"
	"sync"
)

// The native view polls after a synchronous draw, including semantic
// changes without pixel damage. Both mobile backends own one window.
type mobileBridge struct {
	request func(string, string) bool
	current []byte
	dirty   bool
}

var mobileState struct {
	sync.Mutex
	bridge *mobileBridge
}

func Open(request func(string, string) bool) Bridge {
	mobileState.Lock()
	defer mobileState.Unlock()
	if mobileState.bridge != nil {
		return nil
	}
	b := &mobileBridge{request: request}
	mobileState.bridge = b
	return b
}

func (b *mobileBridge) Update(s Snapshot) {
	data, err := json.Marshal(s)
	if err != nil {
		return
	}
	mobileState.Lock()
	defer mobileState.Unlock()
	if !bytes.Equal(b.current, data) {
		b.current = data
		b.dirty = true
	}
}

func (b *mobileBridge) Close() {
	mobileState.Lock()
	defer mobileState.Unlock()
	if mobileState.bridge == b {
		mobileState.bridge = nil
	}
}

func MobileSnapshot(force bool) []byte {
	mobileState.Lock()
	defer mobileState.Unlock()
	b := mobileState.bridge
	if b == nil || (!b.dirty && !force) {
		return nil
	}
	b.dirty = false
	return b.current
}

func MobileAction(id, action string) bool {
	mobileState.Lock()
	b := mobileState.bridge
	mobileState.Unlock()
	return b != nil && b.request(id, action)
}
