package desktop

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Document is a user-selected file. Name and RelativePath are untrusted
// display names, never authority to access a path. Reads are lazy.
type Document struct {
	Name, RelativePath string
	read               func(context.Context, int64) ([]byte, error)
	stat               func() (fs.FileInfo, error)
}

// Stat returns file metadata without reading contents. Android providers
// may report an unknown size (-1) or modification time (zero). Browser files report
// the size and modification time of the selection. Call from a worker for
// local documents, since the underlying path may be on a slow filesystem.
func (d Document) Stat() (fs.FileInfo, error) {
	if d.stat == nil {
		return nil, fs.ErrInvalid
	}
	return d.stat()
}

// DisplayName preserves the folder hierarchy for directory picks.
func (d Document) DisplayName() string {
	if d.RelativePath != "" {
		return d.RelativePath
	}
	return d.Name
}

// ReadAll reads at most limit bytes and fails instead of truncating.
// Call from a worker, like OpenDocuments and SaveDocument.
func (d Document) ReadAll(ctx context.Context, limit int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if d.read == nil || limit < 0 || limit >= int64(^uint(0)>>1) {
		return nil, errors.New("invalid document or byte limit")
	}
	return d.read(ctx, limit)
}

var errTooLarge = errors.New("document exceeds byte limit")

// OpenDocuments selects files, or the regular files inside a folder.
// Android supports single and multiple files, but not directory selection.
func OpenDocuments(ctx context.Context, options FileDialog) ([]Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := options.validate(); err != nil {
		return nil, err
	}
	return openDocuments(ctx, options)
}

// SaveDocument writes data to a selected file or requests a browser download.
// A download request cannot confirm that the user kept the file.
func SaveDocument(ctx context.Context, options FileDialog, name string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if options.Multiple || options.Directory || !validDocumentName(name) {
		return errDocumentName
	}
	if err := options.validate(); err != nil {
		return err
	}
	return saveDocument(ctx, options, name, data)
}

var errDocumentName = errors.New("expected a single document filename")

func validDocumentName(name string) bool {
	return name != "" && filepath.Base(name) == name && name != "." && name != ".." &&
		utf8.ValidString(name) && !strings.ContainsAny(name, "/\\\x00")
}

// ShareDocument offers a read-only copy to another app through the Android
// Sharesheet. Success means the chooser opened, not that a recipient kept
// the file. Call from a worker. Other platforms return ErrUnsupported.
func ShareDocument(ctx context.Context, name string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validDocumentName(name) {
		return errDocumentName
	}
	if shareDocument == nil {
		return ErrUnsupported
	}
	return shareDocument(ctx, name, data)
}

var shareDocument func(context.Context, string, []byte) error

// LocalDocument wraps an existing path without opening it (e.g. a desktop drop).
func LocalDocument(path string) Document {
	return Document{
		Name: filepath.Base(path),
		stat: func() (fs.FileInfo, error) { return os.Stat(path) },
		read: func(ctx context.Context, limit int64) ([]byte, error) {
			info, err := os.Stat(path)
			if err != nil {
				return nil, err
			}
			if !info.Mode().IsRegular() {
				return nil, errors.New("expected a regular file")
			}
			if info.Size() > limit {
				return nil, errTooLarge
			}
			f, err := os.Open(path)
			if err != nil {
				return nil, err
			}
			defer f.Close()
			data, err := io.ReadAll(io.LimitReader(f, limit+1))
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if int64(len(data)) > limit {
				return nil, errTooLarge
			}
			return data, err
		},
	}
}
