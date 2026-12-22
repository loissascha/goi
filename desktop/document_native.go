//go:build !js && ((!android && !ios) || !cgo || sdl3 || gogpu)

package desktop

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
)

func openDocuments(ctx context.Context, o FileDialog) ([]Document, error) {
	paths, err := OpenFiles(ctx, o)
	if err != nil {
		return nil, err
	}
	var docs []Document
	for _, path := range paths {
		if !o.Directory {
			docs = append(docs, LocalDocument(path))
			continue
		}
		err = filepath.WalkDir(path, func(p string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if entry.Type().IsRegular() {
				rel, err := filepath.Rel(filepath.Dir(path), p)
				if err != nil {
					return err
				}
				d := LocalDocument(p)
				d.RelativePath = filepath.ToSlash(rel)
				docs = append(docs, d)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return docs, nil
}

func saveDocument(ctx context.Context, o FileDialog, name string, data []byte) error {
	path, err := SaveFileWithOptions(ctx, o, name)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return os.WriteFile(path, data, 0600)
}
