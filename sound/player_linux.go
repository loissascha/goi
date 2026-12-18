//go:build linux && !android

package sound

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/jfreymuth/pulse/proto"
)

// Speak the PulseAudio protocol directly (including PipeWire's Pulse server).
// One connection per playback lets Stop interrupt both writes and drain.
func (s *Sound) open(ctx context.Context) (func() error, error) {
	c, conn, err := proto.Connect("")
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { conn.Close() })
	props := proto.PropList{"application.name": proto.PropListString(filepath.Base(os.Args[0]))}
	if err := c.Request(&proto.SetClientName{Props: props}, &proto.SetClientNameReply{}); err != nil {
		return nil, err
	}

	// Never block the protocol reader: it also delivers command replies.
	var requested atomic.Int64
	wake := make(chan struct{}, 1)
	lost := make(chan struct{}, 1)
	c.Callback = func(msg any) {
		switch m := msg.(type) {
		case *proto.Request:
			requested.Add(int64(m.Length))
			select {
			case wake <- struct{}{}:
			default:
			}
		case *proto.ConnectionClosed, *proto.PlaybackStreamKilled:
			select {
			case lost <- struct{}{}:
			default:
			}
		}
	}
	w := s.clip
	channels := proto.ChannelMap{proto.ChannelMono}
	if w.channels == 2 {
		channels = proto.ChannelMap{proto.ChannelLeft, proto.ChannelRight}
	}
	frame := 2 * w.channels
	target := max(1, w.rate/20) * frame
	req := proto.CreatePlaybackStream{
		SampleSpec: proto.SampleSpec{Format: proto.FormatInt16LE, Channels: byte(w.channels), Rate: uint32(w.rate)},
		ChannelMap: channels, ChannelVolumes: proto.ChannelVolumes{65536, 65536}[:w.channels],
		SinkIndex: proto.Undefined, BufferMaxLength: proto.Undefined, BufferTargetLength: uint32(target),
		BufferMinimumRequest: proto.Undefined, BufferPrebufferLength: uint32(frame),
		AdjustLatency: true, Properties: proto.PropList{"media.name": proto.PropListString("Sound")},
	}
	var reply proto.CreatePlaybackStreamReply
	if err := c.Request(&req, &reply); err != nil {
		return nil, err
	}
	requested.Add(int64(reply.Missing))
	return func() error {
		buf := make([]byte, target)
		stall := time.NewTimer(5 * time.Second)
		defer stall.Stop()
		pos := s.startByte
		for {
			for left := requested.Swap(0); left > 0; {
				if ctx.Err() != nil {
					return nil
				}
				if left%int64(frame) != 0 {
					return errors.New("sound: unaligned PulseAudio request")
				}
				size := int(min(left, int64(len(buf))))
				n := s.fill(buf[:size], &pos)
				if n > 0 {
					if err := c.Send(reply.StreamIndex, buf[:n]); err != nil {
						return err
					}
					s.submittedBlock(n, pos)
				}
				if s.stream == nil && (n < size || (pos == len(w.pcm) && !s.loop.Load())) {
					return c.Request(&proto.DrainPlaybackStream{StreamIndex: reply.StreamIndex}, nil)
				}
				left -= int64(n)
			}
			stall.Reset(5 * time.Second)
			select {
			case <-ctx.Done():
				return nil
			case <-lost:
				return errors.New("sound: PulseAudio disconnected")
			case <-stall.C:
				return errors.New("sound: PulseAudio stalled")
			case <-wake:
			}
		}
	}, nil
}
