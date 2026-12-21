//go:build cgo && !sdl3 && !gogpu

package desktop

/*
#include <jni.h>
static int copyResult(JNIEnv *env, jbyteArray src, void *dst, int cap) {
    int n = (*env)->GetArrayLength(env,src);
    if (dst && n <= cap) (*env)->GetByteArrayRegion(env,src,0,n,dst);
    return n;
}
*/
import "C"

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func init() { shareDocument = androidShare }

type documentRequest struct {
	Op, URI, Name, Token string
	ID                   int
	Multiple             bool
	Extensions           []string
}

func (r documentRequest) send() ([]byte, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	return documentExchange(b)
}

// Only the picker is serialized. Provider calls (which may involve network
// I/O) run on the caller's worker, never in the Activity result callback.
var picker struct {
	sync.Mutex
	id     int
	result chan []byte
}

//export Java_io_goi_GoiDocuments_complete
func Java_io_goi_GoiDocuments_complete(env *C.JNIEnv, cls C.jclass, id C.jint, data C.jbyteArray) {
	picker.Lock()
	defer picker.Unlock()
	if picker.id != int(id) || picker.result == nil {
		return
	}
	var b []byte
	if data != 0 {
		n := C.copyResult(env, data, nil, 0)
		if n > 0 && n <= 1<<20 {
			b = make([]byte, n)
			C.copyResult(env, data, unsafe.Pointer(&b[0]), n)
		}
	}
	picker.result <- b
	picker.result = nil
}

func pickDocuments(ctx context.Context, o FileDialog, name string) ([]string, error) {
	if o.Directory {
		return nil, ErrUnsupported
	}
	picker.Lock()
	if picker.result != nil {
		picker.Unlock()
		return nil, ErrUnavailable
	}
	picker.id = picker.id%30000 + 1
	ch := make(chan []byte, 1)
	picker.result = ch
	r := documentRequest{Op: "pick", ID: picker.id, Name: name, Multiple: o.Multiple}
	picker.Unlock()
	for _, f := range o.Filters {
		r.Extensions = append(r.Extensions, f.Extensions...)
	}
	_, err := r.send()
	if err == nil {
		select {
		case b := <-ch:
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if len(b) == 0 {
				return nil, ErrUnavailable
			}
			var uris []string
			if json.Unmarshal(b, &uris) != nil || !o.Multiple && len(uris) > 1 {
				return nil, ErrUnavailable
			}
			if len(uris) == 0 {
				return nil, ErrCanceled
			}
			return uris, nil
		case <-ctx.Done():
			err = ctx.Err()
			documentRequest{Op: "cancel", ID: r.ID}.send()
		}
	}
	picker.Lock()
	if picker.result == ch {
		picker.result = nil
	}
	picker.Unlock()
	return nil, err
}

type providerInfo struct {
	Display  string
	Bytes    int64
	Modified int64
}

func (i providerInfo) Name() string      { return i.Display }
func (i providerInfo) Size() int64       { return i.Bytes }
func (i providerInfo) Mode() fs.FileMode { return 0400 }
func (i providerInfo) IsDir() bool       { return false }
func (i providerInfo) Sys() any          { return nil }
func (i providerInfo) ModTime() time.Time {
	if i.Modified <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(i.Modified)
}

func withProviderFile(ctx context.Context, op, uri string, transfer func(*os.File) error) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	b, err := (documentRequest{Op: op, URI: uri}).send()
	if err != nil {
		return err
	}
	var fd int
	if json.Unmarshal(b, &fd) != nil || fd < 0 {
		return ErrUnavailable
	}
	defer func() {
		finish := documentRequest{Op: "close", ID: fd}
		if err != nil && op == "write" {
			finish.Op = "abort"
		}
		if _, closeErr := finish.send(); err == nil {
			err = closeErr
		}
	}()
	if err := ctx.Err(); err != nil {
		return err
	}
	dup, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return err
	}
	// A provider may supply a pipe instead of a seekable file. Allow Go's
	// poller to wake a blocked transfer when the caller cancels it.
	var st unix.Stat_t
	if unix.Fstat(dup, &st) == nil && st.Mode&unix.S_IFMT == unix.S_IFIFO {
		unix.SetNonblock(dup, true)
	}
	f := os.NewFile(uintptr(dup), "Android document")
	return transferFile(ctx, f, transfer)
}

func openDocuments(ctx context.Context, o FileDialog) ([]Document, error) {
	uris, err := pickDocuments(ctx, o, "")
	if err != nil {
		return nil, err
	}
	var docs []Document
	for _, uri := range uris {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		b, err := (documentRequest{Op: "stat", URI: uri}).send()
		if err != nil {
			return nil, err
		}
		var info providerInfo
		if json.Unmarshal(b, &info) != nil {
			return nil, ErrUnavailable
		}
		docs = append(docs, Document{
			Name: info.Display,
			stat: func() (fs.FileInfo, error) { return info, nil },
			read: func(ctx context.Context, limit int64) ([]byte, error) {
				if info.Bytes > limit {
					return nil, errTooLarge
				}
				var buf []byte
				err := withProviderFile(ctx, "read", uri, func(f *os.File) error {
					var err error
					buf, err = io.ReadAll(io.LimitReader(f, limit+1))
					if int64(len(buf)) > limit {
						return errTooLarge
					}
					return err
				})
				if err != nil {
					return nil, err
				}
				return buf, nil
			},
		})
	}
	return docs, nil
}

func saveDocument(ctx context.Context, o FileDialog, name string, data []byte) error {
	uris, err := pickDocuments(ctx, o, name)
	if err != nil {
		return err
	}
	return withProviderFile(ctx, "write", uris[0], func(f *os.File) error { _, err := f.Write(data); return err })
}

func transferFile(ctx context.Context, f *os.File, transfer func(*os.File) error) error {
	stop := context.AfterFunc(ctx, func() { f.Close() })
	defer stop()
	err := transfer(f)
	closeErr := f.Close()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errors.Join(err, closeErr)
}

func androidShare(ctx context.Context, name string, data []byte) error {
	dir := filepath.Join(os.TempDir(), "goi-share")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Recipients can open the stream after the chooser returns. Retain
	// recent exports across restarts, bounded by the system cache policy.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > 24*time.Hour {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	token := rand.Text()
	path := filepath.Join(dir, token)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = transferFile(ctx, f, func(f *os.File) error { _, err := f.Write(data); return err }); err == nil {
		_, err = (documentRequest{Op: "share", Name: name, Token: token}).send()
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
