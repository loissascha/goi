//go:build !android && !sdl3

package video

import (
	"fmt"
	"math"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	mediaPath   dbus.ObjectPath = "/org/mpris/MediaPlayer2"
	mediaRoot                   = "org.mpris.MediaPlayer2"
	mediaPlayer                 = mediaRoot + ".Player"
)

// Keep one private connection per attached player. Closing it releases both
// the bus name and the exported objects without affecting desktop services.
type mediaSession struct {
	p         *Player
	track     dbus.ObjectPath
	conn      *dbus.Conn
	last      mediaInfo
	seekable  bool
	idle      chan bool
	inhibited bool
}

// X11 and Wayland without idle-inhibit-v1. Keep session-bus round trips
// off the decoder thread and coalesce toggles while a reply is pending.
func (s *mediaSession) inhibitIdle(active bool) {
	if active == s.inhibited {
		return
	}
	s.inhibited = active
	if s.idle == nil {
		s.idle = make(chan bool, 1)
		go s.runIdle()
	}
	select {
	case <-s.idle:
	default:
	}
	s.idle <- active
}

func (s *mediaSession) runIdle() {
	const service = "org.freedesktop.ScreenSaver"
	obj := s.conn.Object(service, "/org/freedesktop/ScreenSaver")
	var cookie uint32
	var held bool
	for {
		select {
		case <-s.conn.Context().Done():
			// Disconnect releases any cookie owned by this private bus name.
			return
		case active := <-s.idle:
			if active && !held {
				held = obj.Call(service+".Inhibit", 0, "Goi", "Video playback").Store(&cookie) == nil
			} else if !active && held {
				obj.Call(service+".UnInhibit", 0, cookie)
				held = false
			}
		}
	}
}

type mediaInfo struct {
	status        string
	speed, volume float32
	duration      time.Duration
	serial        int32
}

func (s *mediaSession) info() (mediaInfo, int64) {
	p := s.p
	p.mu.Lock()
	defer p.mu.Unlock()
	status := "Paused"
	if p.state.Ended || !p.state.Ready {
		status = "Stopped"
	} else if p.play {
		status = "Playing"
	}
	return mediaInfo{status, p.speed, p.volume, p.state.Duration, p.serial}, p.state.Position.Microseconds()
}

func (s *mediaSession) properties(iface string) map[string]dbus.Variant {
	v := dbus.MakeVariant
	switch iface {
	case mediaRoot:
		return map[string]dbus.Variant{"CanQuit": v(false), "CanRaise": v(false), "HasTrackList": v(false),
			"Identity": v("Goi Video"), "SupportedUriSchemes": v([]string{}), "SupportedMimeTypes": v([]string{})}
	case mediaPlayer:
		i, pos := s.info()
		return map[string]dbus.Variant{
			"PlaybackStatus": v(i.status), "Rate": v(float64(i.speed)), "MinimumRate": v(.5), "MaximumRate": v(2.0),
			"Volume": v(float64(i.volume)), "Position": v(pos),
			"Metadata":  v(map[string]dbus.Variant{"mpris:trackid": v(s.track), "mpris:length": v(i.duration.Microseconds()), "xesam:title": v("Video")}),
			"CanGoNext": v(false), "CanGoPrevious": v(false), "CanPlay": v(true), "CanPause": v(true),
			"CanSeek": v(s.seekable), "CanControl": v(true),
		}
	}
	return nil
}

func (s *mediaSession) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	m := s.properties(iface)
	if m == nil {
		return nil, prop.ErrIfaceNotFound
	}
	return m, nil
}
func (s *mediaSession) Get(iface, name string) (dbus.Variant, *dbus.Error) {
	v, ok := s.properties(iface)[name]
	if !ok {
		return v, prop.ErrPropNotFound
	}
	return v, nil
}
func (s *mediaSession) Set(iface, name string, v dbus.Variant) *dbus.Error {
	if iface != mediaPlayer || name != "Volume" && name != "Rate" {
		return prop.ErrReadOnly
	}
	n, ok := v.Value().(float64)
	if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
		return prop.ErrInvalidArg
	}
	if name == "Volume" {
		s.p.SetVolume(float32(n))
	} else if n == 0 {
		s.p.Pause()
	} else {
		s.p.SetSpeed(float32(n))
	}
	return nil
}

type mediaCommands struct{ session *mediaSession }

func (m mediaCommands) Play() *dbus.Error      { m.session.p.Play(); return nil }
func (m mediaCommands) Pause() *dbus.Error     { m.session.p.Pause(); return nil }
func (m mediaCommands) PlayPause() *dbus.Error { m.session.p.transport(mediaToggle, 0); return nil }
func (m mediaCommands) Stop() *dbus.Error {
	m.session.p.Pause()
	if m.session.seekable {
		m.session.p.Seek(0)
	}
	return nil
}
func (m mediaCommands) Skip(offset int64) *dbus.Error {
	if m.session.seekable {
		m.session.p.transport(mediaSkip, int(max(-1<<31, min(1<<31-1, offset/1000))))
	}
	return nil
}
func (m mediaCommands) SetPosition(id dbus.ObjectPath, position int64) *dbus.Error {
	if m.session.seekable && id == m.session.track && position >= 0 && position <= math.MaxInt64/1000 {
		m.session.p.Seek(time.Duration(position) * time.Microsecond)
	}
	return nil
}

func openSession(p *Player, id int32, seekable bool) *mediaSession {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return nil
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil
	}
	s := &mediaSession{p: p, track: dbus.ObjectPath(fmt.Sprintf("/org/goi/Video/%d", id)), conn: conn, seekable: seekable}
	commands := mediaCommands{s}
	names := map[string]string{"Skip": "Seek"}
	node := &introspect.Node{Name: string(mediaPath), Interfaces: []introspect.Interface{prop.IntrospectData}}
	for _, iface := range []string{mediaRoot, mediaPlayer} {
		desc := introspect.Interface{Name: iface}
		if iface == mediaPlayer {
			desc.Methods = introspect.Methods(commands)
			for j, method := range desc.Methods {
				if alias, ok := names[method.Name]; ok {
					desc.Methods[j].Name = alias
				}
			}
			desc.Signals = []introspect.Signal{{Name: "Seeked", Args: []introspect.Arg{{Name: "Position", Type: "x"}}}}
		}
		for name, v := range s.properties(iface) {
			access := "read"
			if name == "Volume" || name == "Rate" {
				access = "readwrite"
			}
			desc.Properties = append(desc.Properties, introspect.Property{Name: name, Type: v.Signature().String(), Access: access})
		}
		node.Interfaces = append(node.Interfaces, desc)
	}
	if conn.Export(s, mediaPath, "org.freedesktop.DBus.Properties") != nil ||
		conn.ExportWithMap(commands, names, mediaPath, mediaPlayer) != nil ||
		conn.Export(introspect.NewIntrospectable(node), mediaPath, "org.freedesktop.DBus.Introspectable") != nil {
		conn.Close()
		return nil
	}
	name := fmt.Sprintf("%s.goi.instance%d_%d", mediaRoot, os.Getpid(), id)
	reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		conn.Close()
		return nil
	}
	s.last, _ = s.info()
	return s
}

func (s *mediaSession) publish() {
	if s == nil {
		return
	}
	i, pos := s.info()
	if i == s.last {
		return
	}
	if i.serial != s.last.serial {
		s.conn.Emit(mediaPath, mediaPlayer+".Seeked", pos)
	}
	changed := s.properties(mediaPlayer)
	for name := range changed {
		switch name {
		case "PlaybackStatus", "Rate", "Volume", "Metadata", "CanSeek":
		default:
			delete(changed, name)
		}
	}
	s.conn.Emit(mediaPath, "org.freedesktop.DBus.Properties.PropertiesChanged", mediaPlayer, changed, []string{})
	s.last = i
}
