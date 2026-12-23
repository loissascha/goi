package main

import (
	"context"
	"errors"
	"testing"
)

func TestWorkload(t *testing.T) {
	want := []int{124, 65659, 1048699, 65536, 10240, 163840, 1230000, 535009131, 537663565, 65536, 491520}
	cases := workload()
	if len(cases) != len(want) {
		t.Fatal("update expected results and browser runner")
	}
	for i, c := range cases {
		got, err := c.run()
		if err != nil || got != want[i] {
			t.Errorf("%s: got %d, %v; want %d", c.name, got, err, want[i])
		}
	}
}

func TestCanceledBeforeSubmission(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := sortNumbers.Run(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
