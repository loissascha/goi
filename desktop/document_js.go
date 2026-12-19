package desktop

import (
	"context"
	"strings"
	"syscall/js"
)

func blob(data []byte, mime string) js.Value {
	buf := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(buf, data)
	return js.Global().Get("Blob").New([]any{buf}, map[string]any{"type": mime})
}

func readBlob(ctx context.Context, b js.Value, limit int64) (data []byte, err error) {
	defer browserError(&err)
	if b.Get("size").Float() > float64(limit) {
		return nil, errTooLarge
	}
	buf, err := await(ctx, b.Call("arrayBuffer"))
	if err != nil {
		return nil, err
	}
	view := js.Global().Get("Uint8Array").New(buf)
	data = make([]byte, view.Length())
	js.CopyBytesToGo(data, view)
	return data, nil
}

// BrowserDocuments retains files from a DOM FileList without reading them.
func BrowserDocuments(list js.Value) []Document {
	docs := make([]Document, list.Length())
	for i := range docs {
		f := list.Index(i)
		var relative string
		if v := f.Get("webkitRelativePath"); v.Type() == js.TypeString {
			relative = v.String()
		}
		docs[i] = Document{Name: f.Get("name").String(), RelativePath: relative,
			read: func(ctx context.Context, limit int64) ([]byte, error) { return readBlob(ctx, f, limit) }}
	}
	return docs
}

func openDocuments(ctx context.Context, o FileDialog) (docs []Document, err error) {
	defer browserError(&err)
	doc := js.Global().Get("document")
	if !doc.Truthy() {
		return nil, ErrUnsupported
	}
	input := doc.Call("createElement", "input")
	input.Set("type", "file")
	input.Set("hidden", true)
	input.Set("multiple", o.Multiple)
	if o.Directory {
		if input.Get("webkitdirectory").IsUndefined() {
			return nil, ErrUnsupported
		}
		input.Set("webkitdirectory", true)
	}
	var accept []string
	for _, filter := range o.Filters {
		for _, ext := range filter.Extensions {
			accept = append(accept, "."+ext)
		}
	}
	input.Set("accept", strings.Join(accept, ","))
	done := make(chan struct{}, 1)
	finish := js.FuncOf(func(js.Value, []js.Value) any {
		select {
		case done <- struct{}{}:
		default:
		}
		return nil
	})
	defer finish.Release()
	for _, name := range []string{"change", "cancel"} {
		input.Call("addEventListener", name, finish)
		defer input.Call("removeEventListener", name, finish)
	}
	doc.Get("body").Call("appendChild", input)
	defer input.Call("remove")
	if input.Get("showPicker").Truthy() {
		input.Call("showPicker")
	} else {
		input.Call("click")
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-done:
		docs = BrowserDocuments(input.Get("files"))
		if len(docs) == 0 {
			return nil, ErrCanceled
		}
		return docs, nil
	}
}

func saveDocument(ctx context.Context, _ FileDialog, name string, data []byte) (err error) {
	defer browserError(&err)
	g := js.Global()
	doc := g.Get("document")
	if !doc.Truthy() {
		return ErrUnsupported
	}
	a := doc.Call("createElement", "a")
	url := g.Get("URL")
	href := url.Call("createObjectURL", blob(data, "application/octet-stream"))
	// Let the browser consume the URL even if Go exits after clicking.
	defer g.Call("setTimeout", url.Get("revokeObjectURL").Call("bind", url, href), 30000)
	a.Set("download", name)
	a.Set("href", href)
	doc.Get("body").Call("appendChild", a)
	defer a.Call("remove")
	a.Call("click")
	return nil
}
