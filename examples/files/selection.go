package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/desktop"
)

// A browser selection is a read-only index. Never pass its names to the OS.
type selection struct {
	dirs   map[string][]goi.CollectionItem
	files  map[string]desktop.Document
	result chan pickResult
}

type pickResult struct {
	docs []desktop.Document
	err  error
}

func (b *browser) stat(id string) (os.FileInfo, error) {
	if b.picked == nil {
		return os.Lstat(id)
	}
	if _, ok := b.picked.dirs[id]; ok {
		return nil, nil
	}
	return b.picked.files[id].Stat()
}

func (b *browser) selectFiles(docs []desktop.Document) {
	s := &selection{dirs: make(map[string][]goi.CollectionItem), files: make(map[string]desktop.Document)}
	for _, doc := range docs {
		name := doc.DisplayName()
		if !fs.ValidPath(name) || name == "." || strings.ContainsRune(name, 0) {
			continue
		}
		dir := "/"
		for {
			part, rest, branch := strings.Cut(name, "/")
			id := path.Join(dir, part)
			if _, exists := s.files[id]; exists {
				break
			}
			if _, exists := s.dirs[id]; !exists {
				item := goi.CollectionItem{ID: id, Label: part, Branch: branch, Icon: file}
				if branch {
					item.Icon = folder
					s.dirs[id] = nil
				} else {
					s.files[id] = doc
				}
				s.dirs[dir] = append(s.dirs[dir], item)
			}
			if !branch {
				break
			}
			dir, name = id, rest
		}
	}
	if len(s.files) == 0 {
		b.status = "No files selected"
		return
	}
	for _, items := range s.dirs {
		sortEntries(items)
	}
	root := "/"
	if items := s.dirs[root]; len(items) == 1 && items[0].Branch {
		root = items[0].ID
	}
	*b = browser{picked: s, root: root, view: b.view, icons: b.icons, tree: []goi.CollectionItem{{ID: root, Label: path.Base(root), Icon: folder, Branch: true, Expanded: true}}}
	b.open(root)
	b.expand(root)
	b.status = fmt.Sprintf("Selected %d file(s)", len(s.files))
}

func (b *browser) picker(u *goi.UI) {
	select {
	case r := <-b.picked.result:
		b.picked.result = nil
		if r.err == nil {
			b.selectFiles(r.docs)
		} else if !errors.Is(r.err, desktop.ErrCanceled) {
			b.status = r.err.Error()
		}
	default:
	}
	bar := u.Split(goi.Fixed(144), goi.Fixed(144), goi.Flex(1))
	files := bar[0].Button("files", "Choose files")
	folder := bar[1].Button("folder", "Choose folder")
	bar[2].Label("Or drop files here. A new selection replaces the current view.")
	if (files || folder) && b.picked.result == nil {
		b.picked.result = make(chan pickResult, 1)
		go func(result chan<- pickResult) {
			docs, err := desktop.OpenDocuments(context.Background(), desktop.FileDialog{Directory: folder, Multiple: !folder})
			result <- pickResult{docs, err}
		}(b.picked.result)
	}
}
