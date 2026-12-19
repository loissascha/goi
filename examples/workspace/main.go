// Command workspace is a multi-document notebook. Documents and checkpoints
// live only in memory. The application owns dirty checks and close decisions.
package main

import (
	"flag"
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
	notes                            map[string]*note
	tabs                             []goi.DocumentTab
	active, pending                  string
	serial                           int
	sidebar                          goi.SidebarState
	preset                           int
	queued                           string
	focusBody                        bool
	properties, display, wrap        bool
	view, palette, confirm, quitting bool
}

var toolbars = []struct {
	label string
	order []string
}{
	{"Standard", []string{"new", "checkpoint", "restore"}},
	{"Editing", []string{"checkpoint", "restore", "wrap", "inspector"}},
	{"Minimal", []string{"new"}},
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
			a.view, a.palette, a.queued = false, false, ""
			a.confirm, a.quitting = true, true
			return false
		}
	}
	return true
}

func (a *notebook) requestClose(id string) {
	if doc := a.notes[id]; doc != nil && doc.content != doc.checkpoint {
		a.pending, a.confirm, a.quitting = id, true, false
		a.view, a.palette = false, false
	} else {
		a.remove(id)
	}
}

func shortcut(key rune) goi.Shortcut {
	return goi.Shortcut{Mods: goi.ModShortcut, Key: key}
}

func (a *notebook) actions() []goi.Tool {
	n := a.notes[a.active]
	return []goi.Tool{
		{ID: "new", Label: "+ New", Shortcut: shortcut('N')},
		{ID: "checkpoint", Label: "Checkpoint", Disabled: n == nil, Tooltip: "Save this version in memory", Shortcut: shortcut('S')},
		{ID: "restore", Label: "Revert", Disabled: n == nil || n.content == n.checkpoint, Tooltip: "Restore the last checkpoint", Shortcut: shortcut('R')},
		{ID: "wrap", Label: "Wrap", Active: a.wrap, Tooltip: "Toggle word wrap", Shortcut: shortcut('J')},
		{ID: "inspector", Label: "Inspector", Active: !a.sidebar.Hidden, Tooltip: "Show or hide the inspector", Shortcut: shortcut('I')},
	}
}

func (a *notebook) dispatch(u *goi.UI, action string) {
	n := a.notes[a.active]
	switch action {
	case "new":
		a.add(fmt.Sprintf("Note %d", a.serial+1), "")
	case "checkpoint":
		if n != nil {
			n.checkpoint = n.content
			u.Toast("Checkpoint kept in memory", 0)
		}
	case "restore":
		if n != nil {
			n.content = n.checkpoint
		}
	case "close":
		a.requestClose(a.active)
	case "wrap":
		a.wrap = !a.wrap
	case "inspector":
		a.sidebar.Hidden = !a.sidebar.Hidden
	case "commands":
		a.palette = true
	case "view":
		a.view = true
	default:
		if a.notes[action] != nil {
			a.active = action
		}
	}
}

func (a *notebook) frame(u *goi.UI) {
	previous := a.active
	focusBody := a.focusBody
	a.focusBody = false
	// Palette callbacks run after layout. Apply the selection before building
	// this frame's tools, tabs and editor.
	if a.queued != "" {
		a.dispatch(u, a.queued)
		// The modal restores focus at the end of this frame. Focus a
		// newly selected document once the editor can accept focus again.
		a.focusBody = previous != a.active && a.active != ""
		a.queued = ""
	}
	tools := append(a.actions(),
		goi.Tool{ID: "commands", Label: "Commands", Shortcut: shortcut('K'), Tooltip: "Search commands and notes (" + shortcut('K').String() + ")"},
		goi.Tool{ID: "view", Label: "View", Active: a.view},
	)
	order := append(toolbars[a.preset].order, "commands", "view")
	if action := u.ConfiguredToolbar(tools, order); action != "" && !a.confirm {
		a.dispatch(u, action)
	}
	u.Popover("view", &a.view, func(p *goi.UI) {
		p.Checkbox("wrap", "Wrap long lines", &a.wrap)
		show := !a.sidebar.Hidden
		if p.Checkbox("show", "Show inspector", &show) {
			a.sidebar.Hidden = !show
		}
		if p.Button("reset", "Reset inspector width") {
			a.sidebar = goi.SidebarState{Fraction: .32}
		}
		p.Label("Toolbar")
		for i, preset := range toolbars {
			if p.Radio(preset.label, preset.label, a.preset == i) {
				a.preset = i
			}
		}
		if p.Button("done", "Done") {
			a.view = false
		}
	}, goi.PopoverOptions{Width: 250, Height: 400})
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
		a.requestClose(id)
	}
	rows := u.SplitVertical(goi.Flex(1), goi.Fixed(u.Theme.Height))
	n := a.notes[a.active]
	status := "No open documents"
	if n == nil {
		rows[0].Label("Use Commands or " + shortcut('N').String() + " to start a note.")
	} else {
		h := rows[0].AvailableHeight()
		body, side := rows[0].Sidebar("inspector-pane", &a.sidebar, h, goi.SidebarOptions{MinContent: 250, MinSidebar: 220, DefaultFraction: .32})
		body.Scope(a.active, func(v *goi.UI) {
			if focusBody || previous != a.active && !u.State("documents").Focused {
				v.Focus("body")
			}
			v.TextArea("body", "Start writing…", &n.text, h, goi.TextAreaOptions{LineNumbers: n.lines, NoWrap: !a.wrap})
		})
		if side != nil {
			side.ScrollArea("properties", h, nil, func(v *goi.UI) { a.inspector(v, n) })
		}
		status = fmt.Sprintf("%d words    /    %d characters", len(strings.Fields(n.text)), utf8.RuneCountInString(n.text))
		if n.content != n.checkpoint {
			status += "    /    Modified"
		}
	}
	rows[1].StatusBar(goi.StatusItem{Text: status}, goi.StatusItem{Text: fmt.Sprintf("%d open    /    In memory only", len(a.tabs)), Width: goi.Fixed(238), Align: goi.AlignRight})
	if a.palette && !a.confirm {
		// DocumentTabs handles the close shortcut outside the palette.
		commands := append(a.actions(), goi.Tool{ID: "close", Label: "Close document", Shortcut: shortcut('W'), Disabled: n == nil})
		for _, t := range a.tabs {
			commands = append(commands, goi.Tool{ID: t.ID, Label: "Switch to " + t.Label, Active: t.ID == a.active})
		}
		u.CommandPalette("palette", &a.palette, commands, func(id string) { a.queued = id })
	}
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
	renderer := flag.String("renderer", "", "renderer (software, gles or metal)")
	flag.Parse()
	a := notebook{notes: map[string]*note{}, properties: true, display: true, wrap: true}
	a.add("Field notes", "Saturday walk\n\nThe river path is open again. Check the footbridge before planning the next route.")
	a.add("Reading list", "Designing interfaces\nTypography for small screens\nMaps and wayfinding")
	a.add("Studio", "Order more paper\nCheck lighting\nPrint test sheet")
	a.add("Ideas", "Try a two-colour print series.\nCollect samples of hand-painted lettering.")
	a.add("Brief", "Spring exhibition\n\nPrepare three poster studies for the gallery entrance.\n\n• Sketch the main lettering\n• Compare paper stock\n• Send a proof to the printer")
	if err := goi.Run(goi.Options{Title: "Goi workspace", Renderer: *renderer, Width: 960, Height: 610, MinWidth: 540, MinHeight: 350, OnCloseRequest: a.closeWindow}, a.frame); err != nil {
		log.Fatal(err)
	}
}
