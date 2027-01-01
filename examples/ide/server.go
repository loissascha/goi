package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/loissascha/goi"
	"github.com/loissascha/goi/lsp"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type request struct {
	serial             int
	method, text, name string
	cursor, version    int
}
type response struct {
	serial      int
	uri         string
	names       []string
	version     int
	message     string
	edits       []lsp.TextEdit
	locations   []lsp.Location
	choices     []goi.Completion
	diagnostics []goi.Diagnostic
}
type obj = map[string]any
type server struct {
	client *lsp.Client
	doc    lsp.Snapshot
}

func (s *server) query(ctx context.Context, q request) (response, error) {
	r := response{version: q.version, serial: q.serial, uri: s.doc.URI}
	if s.doc.Version != q.version {
		doc := lsp.Snapshot{URI: s.doc.URI, Version: q.version}
		if err := s.client.Sync(doc, "go", q.text); err != nil {
			return r, err
		}
		s.doc = doc
	}
	if q.method == "" {
		return r, nil
	}
	pos := lsp.At(q.text, q.cursor)
	params := obj{"textDocument": obj{"uri": s.doc.URI}, "position": pos}
	method := "textDocument/" + q.method
	switch q.method {
	case "references":
		params["context"] = obj{"includeDeclaration": true}
	case "rename":
		params["newName"] = q.name
	case "formatting":
		params["options"] = obj{"tabSize": 4, "insertSpaces": true}
	case "codeAction":
		params["range"] = lsp.Range{Start: pos, End: pos}
		params["context"] = obj{"diagnostics": []any{}}
	case "symbol":
		method = "workspace/symbol"
		params = obj{"query": q.name}
	}
	var raw json.RawMessage
	if err := s.client.Call(ctx, method, params, &raw); err != nil {
		return r, err
	}
	r.message = q.method + ": no results"
	workspace := func(w lsp.WorkspaceEdit) error {
		for uri, edits := range w.Changes {
			if uri != s.doc.URI {
				return errors.New("multi-file edit declined")
			}
			r.edits = append(r.edits, edits...)
		}
		for _, change := range w.DocumentChanges {
			d := change.TextDocument
			if d.URI != s.doc.URI || d.Version != nil && *d.Version != q.version {
				return errors.New("foreign or stale edit declined")
			}
			r.edits = append(r.edits, change.Edits...)
		}
		return nil
	}
	var err error
	switch q.method {
	case "formatting":
		err = json.Unmarshal(raw, &r.edits)
	case "rename":
		var w lsp.WorkspaceEdit
		if err = json.Unmarshal(raw, &w); err == nil {
			err = workspace(w)
		}
	case "codeAction":
		var actions []struct {
			Title string
			Edit  *lsp.WorkspaceEdit
		}
		err = json.Unmarshal(raw, &actions)
		var titles []string
		for _, a := range actions {
			titles = append(titles, a.Title)
			if a.Edit != nil && len(r.edits) == 0 {
				if err = workspace(*a.Edit); err != nil {
					return r, err
				}
			}
		}
		if len(titles) > 0 {
			r.message = strings.Join(titles, "\n")
		}
	case "symbol":
		var list []struct {
			Name     string
			Location lsp.Location
		}
		err = json.Unmarshal(raw, &list)
		for _, item := range list {
			r.names = append(r.names, item.Name)
			r.locations = append(r.locations, item.Location)
		}
	case "definition", "references":
		if err = json.Unmarshal(raw, &r.locations); err != nil {
			var loc lsp.Location
			err = json.Unmarshal(raw, &loc)
			r.locations = []lsp.Location{loc}
		}
	case "hover":
		var result struct{ Contents json.RawMessage }
		err = json.Unmarshal(raw, &result)
		var markup struct{ Value string }
		if json.Unmarshal(result.Contents, &markup) == nil {
			r.message = markup.Value
		} else if len(result.Contents) > 0 {
			_ = json.Unmarshal(result.Contents, &r.message)
		}
	case "completion":
		var result struct {
			Items []struct {
				Label, InsertText string
				TextEdit          *lsp.TextEdit
			}
		}
		err = json.Unmarshal(raw, &result)
		for _, item := range result.Items {
			text := item.InsertText
			var replace *goi.CodeRange
			if item.TextEdit != nil {
				a, ok := lsp.Offset(q.text, item.TextEdit.Range.Start)
				z, valid := lsp.Offset(q.text, item.TextEdit.Range.End)
				if !ok || !valid || a > z {
					continue
				}
				replace = &goi.CodeRange{Start: a, End: z}
				text = item.TextEdit.NewText
			}
			if text == "" {
				text = item.Label
			}
			r.choices = append(r.choices, goi.Completion{Label: item.Label, Insert: text, Replace: replace})
			if len(r.choices) >= 12 {
				break
			}
		}
	}
	return r, err
}
func launch(ctx context.Context, program string, source string, notify func(lsp.Message)) (*server, func(), error) {
	dir, err := os.MkdirTemp("", "goi-ide-*")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	path := filepath.Join(dir, "main.go")
	if err = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/notebook\n\ngo 1.23\n"), 0600); err == nil {
		err = os.WriteFile(path, []byte(source), 0600)
	}
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	client, err := lsp.Start(ctx, dir, notify, program, "serve")
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	closeServer := func() { client.Close(); cleanup() }
	init, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err = client.Initialize(init, dir); err != nil {
		closeServer()
		return nil, nil, err
	}
	s := &server{client: client, doc: lsp.Snapshot{URI: lsp.URI(path)}}
	if _, err = s.query(init, request{version: 1, text: source}); err != nil {
		closeServer()
		return nil, nil, err
	}
	return s, closeServer, nil
}
func (a *app) serve(ctx context.Context, program string) {
	defer close(a.done)
	messages := make(chan lsp.Message, 8)
	s, closeServer, err := launch(ctx, program, initial, func(m lsp.Message) {
		if m.Method == "textDocument/publishDiagnostics" {
			select {
			case messages <- m:
			default:
			}
		}
	})
	send := func(r response) {
		select {
		case a.results <- r:
		case <-ctx.Done():
		}
	}
	if err != nil {
		send(response{message: err.Error()})
		return
	}
	defer closeServer()
	send(response{message: "gopls ready"})
	current := initial
	var cancel context.CancelFunc
	for {
		select {
		case <-ctx.Done():
			if cancel != nil {
				cancel()
			}
			return
		case m := <-messages:
			var d struct {
				URI         string
				Version     int
				Diagnostics []struct {
					Range   lsp.Range
					Message string
				}
			}
			if json.Unmarshal(m.Params, &d) != nil || d.URI != s.doc.URI || d.Version != s.doc.Version {
				continue
			}
			r := response{version: d.Version, diagnostics: []goi.Diagnostic{}}
			for _, v := range d.Diagnostics {
				a, ok := lsp.Offset(current, v.Range.Start)
				b, valid := lsp.Offset(current, v.Range.End)
				if ok && valid {
					r.diagnostics = append(r.diagnostics, goi.Diagnostic{CodeRange: goi.CodeRange{Start: a, End: b}, Message: v.Message})
				}
			}
			send(r)
		case q := <-a.jobs:
			if cancel != nil {
				cancel()
			}
			if _, err := s.query(ctx, request{text: q.text, version: q.version}); err != nil {
				send(response{message: err.Error()})
				continue
			}
			current = q.text
			if q.method == "" {
				continue
			}
			var child context.Context
			child, cancel = context.WithTimeout(ctx, 15*time.Second)
			go func(ctx context.Context, copy server, q request) {
				r, err := copy.query(ctx, q)
				if errors.Is(err, context.Canceled) {
					return
				}
				if err != nil {
					r = response{version: q.version, serial: q.serial, message: fmt.Sprint(err)}
				}
				send(r)
			}(child, *s, q)
		}
	}
}
