package video

import (
	"io"
	"syscall/js"
)

func stage(r io.Reader) (*Player, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	g := js.Global()
	buffer := g.Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(buffer, data)
	mime := ""
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		mime = "video/mp4"
		if string(data[8:12]) == "qt  " {
			mime = "video/quicktime"
		}
	}
	blob := g.Get("Blob").New([]any{buffer}, map[string]any{"type": mime})
	url := g.Get("URL").Call("createObjectURL", blob).String()
	return &Player{id: nextID.Add(1), source: url, cleanup: func() error {
		g.Get("URL").Call("revokeObjectURL", url)
		return nil
	}}, nil
}
