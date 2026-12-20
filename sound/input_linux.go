//go:build linux && !android

package sound

import (
	"encoding/binary"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/jfreymuth/pulse/proto"
)

func connectInput() (*proto.Client, net.Conn, error) {
	c, conn, err := proto.Connect("")
	if err != nil {
		return nil, nil, err
	}
	props := proto.PropList{"application.name": proto.PropListString(filepath.Base(os.Args[0]))}
	if err := c.Request(&proto.SetClientName{Props: props}, &proto.SetClientNameReply{}); err != nil {
		conn.Close()
		return nil, nil, err
	}
	return c, conn, nil
}

func inputDevices() ([]InputDevice, error) {
	c, conn, err := connectInput()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	var sources proto.GetSourceInfoListReply
	if err := c.Request(&proto.GetSourceInfoList{}, &sources); err != nil {
		return nil, err
	}
	devices := make([]InputDevice, 0, len(sources))
	for _, s := range sources {
		devices = append(devices, InputDevice{ID: s.SourceName, Name: s.Device, Monitor: s.MonitorSourceIndex != proto.Undefined})
	}
	return devices, nil
}

func (in *Input) openInput(o InputOptions) (func(), error) {
	c, conn, err := connectInput()
	if err != nil {
		return nil, err
	}
	channels := proto.ChannelMap{proto.ChannelMono}
	if o.Channels == 2 {
		channels = proto.ChannelMap{proto.ChannelLeft, proto.ChannelRight}
	}
	req := proto.CreateRecordStream{
		SampleSpec: proto.SampleSpec{Format: proto.FormatInt16LE, Channels: byte(o.Channels), Rate: uint32(o.SampleRate)},
		ChannelMap: channels, ChannelVolumes: proto.ChannelVolumes{65536, 65536}[:o.Channels],
		SourceIndex: proto.Undefined, SourceName: o.DeviceID, NoMove: o.DeviceID != "",
		DirectOnInputIndex: proto.Undefined, BufferMaxLength: proto.Undefined,
		BufferFragSize: uint32(max(1, o.SampleRate/100) * 2 * o.Channels), AdjustLatency: true,
		Properties: proto.PropList{"media.name": proto.PropListString("Audio input")},
	}
	// One stream per connection. The protocol reader reuses packet storage.
	var samples []int16
	active := make(chan struct{}, 1)
	c.Callback = func(msg any) {
		switch m := msg.(type) {
		case *proto.DataPacket:
			if len(m.Data)%(2*o.Channels) != 0 {
				in.finish(errors.New("sound: unaligned PulseAudio input"))
				conn.Close()
				return
			}
			n := len(m.Data) / 2
			if cap(samples) < n {
				samples = make([]int16, n)
			}
			samples = samples[:n]
			for i := range samples {
				samples[i] = int16(binary.LittleEndian.Uint16(m.Data[2*i:]))
			}
			in.push(samples)
			select {
			case active <- struct{}{}:
			default:
			}
		case *proto.ConnectionClosed, *proto.RecordStreamKilled:
			in.finish(errors.New("sound: PulseAudio input disconnected"))
			conn.Close()
		}
	}
	var reply proto.CreateRecordStreamReply
	if err := c.Request(&req, &reply); err != nil {
		conn.Close()
		return nil, err
	}
	if reply.SampleSpec != req.SampleSpec || (o.DeviceID != "" && reply.SourceName != o.DeviceID) {
		conn.Close()
		return nil, errors.New("sound: unexpected PulseAudio input source or format")
	}
	// The protocol client only reports EOF, not all socket errors.
	done := make(chan struct{})
	go func() {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-done:
				return
			case <-active:
				timer.Reset(5 * time.Second)
			case <-timer.C:
				in.finish(errors.New("sound: PulseAudio input stalled"))
				conn.Close()
				return
			}
		}
	}()
	return func() { close(done); conn.Close() }, nil
}
