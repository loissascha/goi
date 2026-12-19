// Command workspace is a multi-document notebook. Documents and checkpoints
// live only in memory. The application owns dirty checks and close decisions.
package main

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/loissascha/goi"
)

type content struct{ title, text string }
type note struct {
	content
	checkpoint content
	lines      bool
}
type notebook struct {
	notes                                              map[string]*note
	tabs                                               []goi.DocumentTab
	active, pending                                    string
	serial                                             int
	divider                                            float32
	properties, display, wrap, view, confirm, quitting bool
}

func (a *notebook) add(title, text string) {
	a.serial++
	a.active = fmt.Sprintf("note-%d", a.serial)
	c := content{title, text}
	a.notes[a.active] = &note{content: c, checkpoint: c, lines: a.serial%2 == 1}
	a.tabs = append(a.tabs, goi.DocumentTab{ID: a.active, Label: title})
}

func (a *notebook) remove(id string) {
	j := slices.IndexFunc(a.tabs, func(t goi.DocumentTab) bool { return t.ID == id })
	if j < 0 {
		return
	}
	a.tabs = slices.Delete(a.tabs, j, j+1)
	delete(a.notes, id)
	if a.active == id {
		a.active = ""
		if len(a.tabs) > 0 {
			a.active = a.tabs[min(j, len(a.tabs)-1)].ID
		}
	}
}

func (a *notebook) closeWindow() bool {
	for _, n := range a.notes {
		if n.content != n.checkpoint {
			a.confirm, a.quitting = true, true
			return false
		}
	}
	return true
}

func (a *notebook) frame(u *goi.UI) {
	previous := a.active
	n := a.notes[a.active]
	action := u.Toolbar([]goi.Tool{
		{ID: "new", Label: "+ New", Shortcut: goi.Shortcut{Mods: goi.ModShortcut, Key: 'N'}},
		{ID: "checkpoint", Label: "Checkpoint", Disabled: n == nil, Tooltip: "Remember this version in memory", Shortcut: goi.Shortcut{Mods: goi.ModShortcut, Key: 'S'}},
		{ID: "restore", Label: "Revert", Disabled: n == nil || n.content == n.checkpoint},
		{ID: "view", Label: "View", Active: a.view},
	})
	switch action {
	case "new":
		a.add(fmt.Sprintf("Note %d", a.serial+1), "")
	case "checkpoint":
		n.checkpoint = n.content
		u.Toast("Checkpoint kept in memory", 0)
	case "restore":
		n.content = n.checkpoint
	case "view":
		a.view = true
	}
	u.Popover("view", &a.view, func(p *goi.UI) {
		p.Checkbox("wrap", "Wrap long lines", &a.wrap)
		if p.Button("reset", "Reset inspector width") {
			a.divider = .68
		}
		if p.Button("done", "Done") {
			a.view = false
		}
	}, goi.PopoverOptions{Width: 250, Height: 150})
	for j, t := range a.tabs {
		doc := a.notes[t.ID]
		a.tabs[j].Label = doc.title
		if doc.title == "" {
			a.tabs[j].Label = "Untitled"
		}
		a.tabs[j].Dirty = doc.content != doc.checkpoint
	}
	r := u.DocumentTabs("documents", a.tabs, &a.active, goi.DocumentTabsOptions{Shortcuts: true, MinWidth: 155})
	if id := r.Close; id != "" {
		if doc := a.notes[id]; doc.content != doc.checkpoint {
			a.pending, a.confirm, a.quitting = id, true, false
		} else {
			a.remove(id)
		}
	}
	rows := u.SplitVertical(goi.Flex(1), goi.Fixed(u.Theme.Height))
	n = a.notes[a.active]
	status := "No open documents"
	if n == nil {
		rows[0].Label("Use + New to start a note.")
	} else {
		h := rows[0].AvailableHeight()
		panes := rows[0].Splitter("inspector", &a.divider, h, goi.SplitterOptions{MinLeft: 260, MinRight: 245, ResetFraction: .68, Collapsible: true})
		if a.divider > 0 {
			panes[0].Scope(a.active, func(v *goi.UI) {
				if previous != a.active && !u.State("documents").Focused {
					v.Focus("body")
				}
				v.TextArea("body", "Start writing…", &n.text, h, goi.TextAreaOptions{LineNumbers: n.lines, NoWrap: !a.wrap})
			})
		}
		if a.divider < 1 {
			panes[1].ScrollArea("properties", h, nil, func(v *goi.UI) { a.inspector(v, n) })
		}
		status = fmt.Sprintf("%d words    /    %d characters", len(strings.Fields(n.text)), utf8.RuneCountInString(n.text))
		if n.content != n.checkpoint {
			status += "    /    Modified"
		}
	}
	rows[1].StatusBar(goi.StatusItem{Text: status}, goi.StatusItem{Text: fmt.Sprintf("%d open    /    In memory only", len(a.tabs)), Width: goi.Fixed(238), Align: goi.AlignRight})
	u.Modal("confirm", &a.confirm, goi.ModalOptions{KeepOnEscape: true, Height: 216}, func(m *goi.UI) {
		msg := "All notes and checkpoints will be lost on exit."
		if !a.quitting {
			msg = fmt.Sprintf("Close %q and discard its changes?", a.notes[a.pending].title)
		}
		switch m.Dialog("discard", "Discard changes?", msg, "Discard", "Cancel") {
		case goi.DialogAccepted:
			if a.quitting {
				m.ConfirmClose()
			} else {
				a.remove(a.pending)
			}
			a.confirm = false
		case goi.DialogCanceled:
			if a.quitting {
				m.CancelClose()
			}
			a.confirm = false
		}
	})
}

func (a *notebook) inspector(u *goi.UI, n *note) {
	u.Label("Inspector", u.HeadingStyle())
	u.PropertyGroup("document", "Document", &a.properties, func(p *goi.UI) {
		p.Scope(a.active, func(v *goi.UI) {
			v.Property("Title", 62, func(field *goi.UI) { field.TextField("title", "Untitled", &n.title) })
			v.Checkbox("lines", "Line numbers", &n.lines)
		})
	})
	u.PropertyGroup("display", "All documents", &a.display, func(p *goi.UI) {
		lines, mixed := n.lines, false
		for _, doc := range a.notes {
			mixed = mixed || doc.lines != lines
		}
		if p.MixedCheckbox("lines", "Line numbers", &lines, mixed) {
			for _, doc := range a.notes {
				doc.lines = lines
			}
		}
		p.Checkbox("wrap", "Wrap long lines", &a.wrap)
	})
	u.Separator()
	u.Label("Drag tabs to reorder. Ctrl+Tab switches notes. A dot marks changes since the last checkpoint.", goi.LabelStyle{Text: u.Theme.Muted, Wrap: true, Height: 23})
}

func main() {
	a := notebook{notes: map[string]*note{}, divider: .68, properties: true, display: true, wrap: true}
	a.add("Field notes", "Saturday walk\n\nThe river path is open again. Check the footbridge before planning the next route.")
	a.add("Reading list", "Designing interfaces\nTypography for small screens\nMaps and wayfinding")
	a.add("Studio", "Order more paper\nCheck lighting\nPrint test sheet")
	a.add("Ideas", "Try a two-colour print series.\nCollect samples of hand-painted lettering.")
	a.add("Brief", "Spring exhibition\n\nPrepare three poster studies for the gallery entrance.\n\n• Sketch the main lettering\n• Compare paper stock\n• Send a proof to the printer")
	if err := goi.Run(goi.Options{Title: "Goi workspace", Width: 960, Height: 610, MinWidth: 540, MinHeight: 350, OnCloseRequest: a.closeWindow}, a.frame); err != nil {
		log.Fatal(err)
	}
}
