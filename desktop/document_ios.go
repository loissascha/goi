//go:build cgo && !sdl3 && !gogpu

package desktop

/*
int GoiDocuments(unsigned long long id, const void *json, int length);
void GoiCancelDocuments(unsigned long long id);
*/
import "C"

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/loissascha/goi/internal/iosui"
)

type iosRequest struct {
	Path, Title     string
	Share, Multiple bool
	Extensions      []string
}

type iosFile struct{ Path, Name string }

type iosResult struct {
	paths []iosFile
	err   error
}

var nextRequest atomic.Uint64
var requests sync.Map

// UIKit can finish after cancellation. A late reply must not reach a
// subsequent picker, even if the original Go worker has already returned.
//
//export GoiDocumentsDone
func GoiDocumentsDone(id C.ulonglong, data unsafe.Pointer, length C.int) {
	value, ok := requests.LoadAndDelete(uint64(id))
	if !ok {
		return
	}
	var result iosResult
	switch {
	case length == 0:
		result.err = ErrCanceled
	case length < 0 || length > 1<<20 || json.Unmarshal(C.GoBytes(data, length), &result.paths) != nil:
		result.err = ErrUnavailable
	}
	value.(chan iosResult) <- result
}

func (request iosRequest) present(ctx context.Context) ([]iosFile, error) {
	b, err := json.Marshal(request)
	if err != nil || len(b) > 1<<20 {
		return nil, ErrUnavailable
	}
	id := nextRequest.Add(1)
	reply := make(chan iosResult, 1)
	requests.Store(id, reply)
	defer requests.Delete(id)
	err = iosui.Do(ctx, func() error {
		if C.GoiDocuments(C.ulonglong(id), unsafe.Pointer(&b[0]), C.int(len(b))) == 0 {
			return ErrUnavailable
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	select {
	case result := <-reply:
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return result.paths, result.err
	case <-ctx.Done():
		C.GoiCancelDocuments(C.ulonglong(id))
		return nil, ctx.Err()
	}
}

func openDocuments(ctx context.Context, o FileDialog) ([]Document, error) {
	if o.Directory {
		return nil, ErrUnsupported
	}
	request := iosRequest{Multiple: o.Multiple, Title: o.Title}
	for _, filter := range o.Filters {
		request.Extensions = append(request.Extensions, filter.Extensions...)
	}
	paths, err := request.present(ctx)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 || !o.Multiple && len(paths) != 1 {
		return nil, ErrUnavailable
	}
	// asCopy:YES gives us temporary sandbox copies, not security-scoped
	// provider URLs. Reuse local file metadata and bounded lazy reads.
	docs := make([]Document, len(paths))
	for i, file := range paths {
		if !filepath.IsAbs(file.Path) || file.Name == "" {
			return nil, ErrUnavailable
		}
		docs[i] = LocalDocument(file.Path)
		docs[i].Name = file.Name
	}
	return docs, nil
}

func exportIOS(ctx context.Context, name string, data []byte, request iosRequest) error {
	dir, err := os.MkdirTemp("", "goi-export-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	request.Path = filepath.Join(dir, name)
	if err := os.WriteFile(request.Path, data, 0600); err != nil {
		return err
	}
	_, err = request.present(ctx)
	return err
}

func saveDocument(ctx context.Context, o FileDialog, name string, data []byte) error {
	return exportIOS(ctx, name, data, iosRequest{Title: o.Title})
}

func init() {
	shareDocument = func(ctx context.Context, name string, data []byte) error {
		return exportIOS(ctx, name, data, iosRequest{Share: true})
	}
}
