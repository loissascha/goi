//go:build cgo && !sdl3 && !gogpu

package a11y

import (
	"bytes"
	"encoding/json"
	"sync"
)

// UIKit polls after a synchronous draw. Keep the latest snapshot until
// UIKit consumes it, including semantic changes without pixel damage.
type iosBridge struct {
	request func(string, string) bool
	current []byte
	dirty   bool
}

var ios struct {
	sync.Mutex
	bridge *iosBridge
}

func Open(request func(string, string) bool) Bridge {
	ios.Lock()
	defer ios.Unlock()
	if ios.bridge != nil {
		return nil
	}
	b := &iosBridge{request: request}
	ios.bridge = b
	return b
}

func (b *iosBridge) Update(s Snapshot) {
	data, err := json.Marshal(s)
	if err != nil {
		return
	}
	ios.Lock()
	defer ios.Unlock()
	if !bytes.Equal(b.current, data) {
		b.current = data
		b.dirty = true
	}
}

func (b *iosBridge) Close() {
	ios.Lock()
	defer ios.Unlock()
	if ios.bridge == b {
		ios.bridge = nil
	}
}

func IOSSnapshot(force bool) []byte {
	ios.Lock()
	defer ios.Unlock()
	b := ios.bridge
	if b == nil || (!b.dirty && !force) {
		return nil
	}
	b.dirty = false
	return b.current
}

func IOSAction(id, action string) bool {
	ios.Lock()
	b := ios.bridge
	ios.Unlock()
	return b != nil && b.request(id, action)
}
