// Package lsp is an optional stdio client for trusted language servers.
// It never applies workspace changes or runs server commands automatically.
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}
type TextEdit struct {
	Range   Range  `json:"range"`
	NewText string `json:"newText"`
}
type Location struct {
	URI   string
	Range Range
}
type WorkspaceEdit struct {
	Changes         map[string][]TextEdit
	DocumentChanges []struct {
		TextDocument struct {
			URI     string
			Version *int
		}
		Edits []TextEdit
	}
}

func URI(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// At converts a UTF-8 byte offset to UTF-16, rounding partial runes down.
func At(src string, offset int) Position {
	offset = min(len(src), max(0, offset))
	for offset > 0 && offset < len(src) && !utf8.RuneStart(src[offset]) {
		offset--
	}
	s := src[:offset]
	p := Position{Line: strings.Count(s, "\n")}
	for _, r := range strings.TrimSuffix(s[strings.LastIndexByte(s, '\n')+1:], "\r") {
		p.Character++
		if r > 0xffff {
			p.Character++
		}
	}
	return p
}
func Offset(src string, p Position) (int, bool) {
	if p.Line < 0 || p.Character < 0 {
		return 0, false
	}
	start := 0
	for range p.Line {
		j := strings.IndexByte(src[start:], '\n')
		if j < 0 {
			return 0, false
		}
		start += j + 1
	}
	line, _, _ := strings.Cut(src[start:], "\n")
	line = strings.TrimSuffix(line, "\r")
	n := 0
	for i, r := range line {
		if n == p.Character {
			return start + i, true
		}
		n++
		if r > 0xffff {
			n++
		}
	}
	return start + len(line), n == p.Character
}
func Apply(src string, edits []TextEdit) (string, error) {
	edits = append([]TextEdit(nil), edits...)
	sort.SliceStable(edits, func(i, j int) bool {
		a, b := edits[i].Range.Start, edits[j].Range.Start
		return a.Line < b.Line || a.Line == b.Line && a.Character < b.Character
	})
	var out strings.Builder
	last := 0
	for _, e := range edits {
		a, ok := Offset(src, e.Range.Start)
		z, valid := Offset(src, e.Range.End)
		if !ok || !valid || a < last || a > z {
			return src, errors.New("lsp: invalid or overlapping edit")
		}
		out.WriteString(src[last:a])
		out.WriteString(e.NewText)
		last = z
	}
	out.WriteString(src[last:])
	return out.String(), nil
}

type Message struct {
	ID     json.RawMessage           `json:"id"`
	Method string                    `json:"method"`
	Params json.RawMessage           `json:"params"`
	Result json.RawMessage           `json:"result"`
	Error  *struct{ Message string } `json:"error"`
}
type Client struct {
	cmd         *exec.Cmd
	writer      io.WriteCloser
	writeMu, mu sync.Mutex
	pending     map[string]chan Message
	next        uint64
	done        chan struct{}
	err         error
	notify      func(Message)
}

// Start runs a server in dir. notify executes on the reader goroutine and
// must not block or call back into the client. Call Close when finished.
func Start(ctx context.Context, dir string, notify func(Message), program string, args ...string) (*Client, error) {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = dir
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	c := &Client{cmd: cmd, writer: in, pending: map[string]chan Message{}, done: make(chan struct{}), notify: notify}
	go func() {
		c.err = c.read(bufio.NewReader(out))
		if c.err != io.EOF {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		close(c.done)
	}()
	return c, nil
}
func (c *Client) Close() { _ = c.cmd.Process.Kill(); _ = c.writer.Close(); <-c.done }

type object = map[string]any

func (c *Client) send(m object) error {
	m["jsonrpc"] = "2.0"
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if _, err = fmt.Fprintf(c.writer, "Content-Length: %d\r\n\r\n", len(data)); err != nil {
		return err
	}
	_, err = c.writer.Write(data)
	return err
}
func (c *Client) read(r *bufio.Reader) error {
	for {
		size := -1
		for {
			line, err := r.ReadSlice('\n')
			if err != nil {
				return err
			}
			if len(line) <= 2 {
				break
			}
			name, value, _ := strings.Cut(string(line), ":")
			if strings.EqualFold(name, "Content-Length") {
				size, err = strconv.Atoi(strings.TrimSpace(value))
				if err != nil {
					return err
				}
			}
		}
		if size < 1 || size > 32<<20 {
			return errors.New("lsp: invalid frame length")
		}
		b := make([]byte, size)
		if _, err := io.ReadFull(r, b); err != nil {
			return err
		}
		var msg Message
		if err := json.Unmarshal(b, &msg); err != nil {
			return err
		}
		if msg.Method != "" {
			if len(msg.ID) > 0 {
				reply := object{"id": msg.ID, "error": object{"code": -32601, "message": "Unsupported client request"}}
				if msg.Method == "workspace/configuration" {
					var req struct{ Items []json.RawMessage }
					json.Unmarshal(msg.Params, &req)
					reply = object{"id": msg.ID, "result": make([]any, len(req.Items))}
				}
				if err := c.send(reply); err != nil {
					return err
				}
			} else if c.notify != nil {
				c.notify(msg)
			}
			continue
		}
		c.mu.Lock()
		ch := c.pending[string(msg.ID)]
		delete(c.pending, string(msg.ID))
		c.mu.Unlock()
		if ch != nil {
			ch <- msg
		}
	}
}
func (c *Client) Notify(method string, params any) error {
	return c.send(object{"method": method, "params": params})
}
func (c *Client) Call(ctx context.Context, method string, params, out any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ch := make(chan Message, 1)
	c.mu.Lock()
	c.next++
	id := c.next
	key := strconv.FormatUint(id, 10)
	c.pending[key] = ch
	c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.pending, key); c.mu.Unlock() }()
	if err := c.send(object{"id": id, "method": method, "params": params}); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		_ = c.Notify("$/cancelRequest", object{"id": id})
		return ctx.Err()
	case <-c.done:
		return c.err
	case msg := <-ch:
		if msg.Error != nil {
			return errors.New(msg.Error.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(msg.Result, out)
	}
}
func (c *Client) Initialize(ctx context.Context, dir string) error {
	params := object{"rootUri": URI(dir), "capabilities": object{"workspace": object{"workspaceEdit": object{"documentChanges": true}}, "textDocument": object{"codeAction": object{"codeActionLiteralSupport": object{"codeActionKind": object{"valueSet": []string{"quickfix", "source.organizeImports", "refactor"}}}}}}}
	if err := c.Call(ctx, "initialize", params, nil); err != nil {
		return err
	}
	return c.Notify("initialized", object{})
}

// Snapshot identifies the document revision used to request an operation.
type Snapshot struct {
	URI     string
	Version int
}

func (s Snapshot) Current(now Snapshot) bool { return s == now }
func (c *Client) Sync(s Snapshot, language, text string) error {
	doc := object{"uri": s.URI, "version": s.Version}
	if s.Version == 1 {
		doc["languageId"] = language
		doc["text"] = text
		return c.Notify("textDocument/didOpen", object{"textDocument": doc})
	}
	return c.Notify("textDocument/didChange", object{"textDocument": doc, "contentChanges": []object{{"text": text}}})
}
