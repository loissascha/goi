package worker

import (
	"reflect"
	"testing"
)

func roundTrip[T any](t *testing.T, input T) {
	t.Helper()
	data, err := encode(input)
	if err != nil {
		t.Fatal(err)
	}
	var result T
	if err := decode(unpack(pack(data)), &result); err != nil || !reflect.DeepEqual(result, input) {
		t.Fatalf("got %#v, %v; want %#v", result, err, input)
	}
}

func TestWireTypes(t *testing.T) {
	roundTrip(t, []byte(nil))
	roundTrip(t, []byte{})
	roundTrip(t, []byte{0, 255, 1})
	roundTrip(t, "a\x00\xff世界")
	roundTrip(t, struct{ Data []byte }{[]byte{0, 255}})
	if _, err := encode(make(chan int)); err == nil {
		t.Fatal("channel accepted")
	}
}
