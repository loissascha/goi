package subtitle

import (
	"testing"
	"time"
)

func TestSeekOverlapAndGaps(t *testing.T) {
	track, err := Parse([]byte("\ufeffWEBVTT - test\r\n\r\nNOTE skip me\r\n\r\n" +
		"two\n00:01.500 --> 00:02.500 align:center\n<v Alice>Grüße &amp; 世界</v>\n\n" +
		"00:00.500 --> 00:03.000\n<i>first</i>\nline 2\n\n" +
		"00:04.000 --> 00:05.000\nlast"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		at, next int
		want     string
	}{
		{0, 500, ""},
		{4000, 1000, "last"},
		{1500, 1000, "first\nline 2\nGrüße & 世界"},
		{2500, 500, "first\nline 2"},
		{3000, 1000, ""},
		{5000, 0, ""},
		{500, 1000, "first\nline 2"},
	} {
		got, next := track.At(time.Duration(tt.at) * time.Millisecond)
		if got != tt.want || next != time.Duration(tt.next)*time.Millisecond {
			t.Errorf("%d: got %q, next %s", tt.at, got, next)
		}
	}
}

func TestSubRip(t *testing.T) {
	track, err := Parse([]byte("1\r\n01:02:03,456 --> 01:02:04,457\r\n🙂\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got, next := track.At(time.Hour + 2*time.Minute + 3456*time.Millisecond); got != "🙂" || next != 1001*time.Millisecond {
		t.Fatal(got, next)
	}
	for _, bad := range []string{"\xff", "WEBVTT\n\n", "00:01.000 --> 00:01.000\nbad", "00:61.000 --> 01:02.000\nbad", "1\ntext"} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
