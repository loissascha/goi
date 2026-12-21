//go:build !android && !sdl3 && !gogpu

package video

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

var samplePTS = regexp.MustCompile(`\[Parsed_showinfo_[^\n]*\] n:\s*0 pts:\s*(-?\d+) `)

// Bound both the PNG and diagnostic output of the external decoder.
type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buf.Len() {
		return 0, errors.New("video: frame reader output limit")
	}
	return b.buf.Write(p)
}

func decodeFrame(ctx context.Context, source string, at time.Duration, size image.Point) (Frame, error) {
	if !filepath.IsAbs(source) {
		return Frame{}, ErrUnsupported
	}
	// Find the first decoded timestamp, which can differ from container start.
	probe := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file",
		"-select_streams", "v:0", "-read_intervals", "%+#64", "-show_entries", "frame=best_effort_timestamp_time", "-of", "csv=p=0", source)
	out, err := probe.Output()
	if ctx.Err() != nil {
		return Frame{}, ctx.Err()
	}
	if err != nil {
		return Frame{}, fmt.Errorf("video: ffprobe: %w", err)
	}
	field, _, _ := bytes.Cut(out, []byte("\n"))
	field, _, _ = bytes.Cut(field, []byte(","))
	first, err := time.ParseDuration(string(field) + "s")
	if err != nil {
		return Frame{}, errors.New("video: no initial frame timestamp")
	}
	if first > 0 && at > time.Duration(1<<63-1)-first {
		return Frame{}, io.EOF
	}
	target := first + at
	args := []string{"-hide_banner", "-nostdin", "-copyts", "-protocol_whitelist", "file"}
	if target > time.Second {
		args = append(args, "-seek_timestamp", "1", "-ss", fmt.Sprintf("%dus", (target-time.Second).Microseconds()), "-noaccurate_seek")
	}
	filter := fmt.Sprintf(`settb=AVTB,select=gte(pts\,%d),showinfo`, target.Round(time.Microsecond).Microseconds())
	if size != (image.Point{}) {
		filter += fmt.Sprintf(`,scale=min(iw\,%d):min(ih\,%d):force_original_aspect_ratio=decrease`, min(size.X, 1<<30), min(size.Y, 1<<30))
	}
	args = append(args, "-i", source, "-map", "0:v:0", "-vf", filter, "-frames:v", "1", "-fps_mode", "passthrough", "-c:v", "png", "-pix_fmt", "rgba", "-f", "image2pipe", "pipe:1")
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	data, log := &limitedBuffer{limit: 144 << 20}, &limitedBuffer{limit: 1 << 20}
	cmd.Stdout, cmd.Stderr = data, log
	err = cmd.Run()
	if ctx.Err() != nil {
		return Frame{}, ctx.Err()
	}
	if err != nil {
		return Frame{}, fmt.Errorf("video: ffmpeg: %w", err)
	}
	if data.buf.Len() == 0 {
		return Frame{}, io.EOF
	}
	m := samplePTS.FindSubmatch(log.buf.Bytes())
	if m == nil {
		return Frame{}, errors.New("video: missing sample timestamp")
	}
	us, err := strconv.ParseInt(string(m[1]), 10, 64)
	if err != nil {
		return Frame{}, err
	}
	ts := time.Duration(us) * time.Microsecond
	cfg, err := png.DecodeConfig(bytes.NewReader(data.buf.Bytes()))
	if err != nil || int64(cfg.Width)*int64(cfg.Height) > 32<<20 {
		return Frame{}, errors.New("video: invalid or oversized frame")
	}
	img, err := png.Decode(&data.buf)
	if err != nil {
		return Frame{}, err
	}
	pic, ok := img.(*image.NRGBA)
	if !ok {
		pic = image.NewNRGBA(img.Bounds())
		draw.Draw(pic, pic.Rect, img, img.Bounds().Min, draw.Src)
	}
	return Frame{Image: pic, Position: ts - first, Timestamp: ts}, nil
}
