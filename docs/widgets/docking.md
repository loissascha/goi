# Docking and floating tools

[Widgets](README.md) · [WindowGroup](../multiple-windows.md) · [High country source](../../examples/docking/main.go)

Run `go run ./examples/docking`. Drag on the print to move the sun. Drag the **Sky** tab over **Terrain** to reorder the tabs, or drop it on **Dock right** to share the other edge with **Inks**. Press Escape during a drag to cancel. Drag a divider to resize a stack. With the tab strip focused, Left/Right changes tabs and Shift+Left/Right reorders them.

On native Linux, Win32 and Cocoa, drag **Terrain** onto the center **Float** target or click **Float**. Click **New range** in its window to edit the same print. **Dock left** and **Dock right** return the tool to a chosen edge. Closing the floating window returns it to its previous edge. **Hide** removes the tool from view. In this example the top toolbar recalls hidden or detached tools.

## Set up the workspace

Keep one `Dock` per workspace at a stable address. Supply the complete set of `DockPane` descriptions every frame, including hidden tools. Use unique, nonempty IDs that survive title changes. `Side` supplies a new tool's default edge (right if omitted). Each active tool gets its own ID scope and vertical scroll area.

```go
package main

import (
    "log"
    "github.com/loissascha/goi"
)

func main() {
    var dock goi.Dock
    title := "High country"
    panes := []goi.DockPane{
        {ID: "notes", Title: "Notes", Side: goi.DockLeft, Draw: func(u *goi.UI) {
            u.TextField("title", "Title", &title)
        }},
        {ID: "info", Title: "Info", Side: goi.DockRight, Draw: func(u *goi.UI) {
            u.Label(title)
        }},
    }
    frame := func(u *goi.UI) {
        if u.Button("reset", "Reset layout") {
            dock.Layout = goi.DockLayout{}
        }
        center := u.DockSpace("studio", &dock, panes, u.AvailableHeight())
        center.Label(title, center.HeadingStyle())
    }
    opts := goi.Options{Title: "Studio", Width: 1000, OnCloseRequest: func() bool {
        dock.CloseTools()
        return true
    }}
    if !goi.SupportsMultiWindow {
        if err := goi.Run(opts, frame); err != nil { log.Fatal(err) }
        return
    }
    dock.Group = goi.NewWindowGroup()
    dock.Group.Open("main", opts, frame)
    if err := dock.Group.Run(); err != nil { log.Fatal(err) }
}
```

Populate the center before resuming the parent, as with [Sidebar](workspace.md#sidebar). Each side uses a fraction of the available space at its split: left first, then right from the remainder. Empty edges release their space. Tool callbacks can run in another window. Capture application data and use the `UI` supplied to the callback. Keep renderer resources local to their window.

Assign the host's `WindowGroup` before opening the host to enable floating. `Dock.Renderer` selects the tool renderer (default software). Tool windows start with the host's theme. If using `OnDemand` on the host, wake it with `dock.Group.RequestRedraw("main")` when a floating tool edits shared data. Call `dock.CloseTools()` only when accepting host shutdown, including before `ConfirmClose` after a save prompt. This preserves detached placements. Without a matching group, all tools stay in the host.

## Save and recover a layout

```sh
go run ./examples/docking -layout workspace.json
```

Choose **Save layout**, change the tools, then choose **Restore**. **Reset** returns to the defaults. The example reads the file at startup and writes it only on **Save layout**. Without `-layout`, the snapshot lasts for the session. The print itself stays in memory.

Serialize `dock.Layout` with `encoding/json`. Decode into a fresh `goi.DockLayout` and assign it only after successful decoding. A plain struct copy shares the `Panes` slice. The layout records tab order, active tabs, edges, hidden and floating flags, divider fractions and logical tool sizes. `DockSpace` calls `Layout.Reconcile` automatically: unknown IDs disappear, duplicates keep their first placement, new tools get defaults and invalid selections fall back to a visible tab.

Floating sizes default to 340×460 and are bounded to 240–640 wide and 180–720 high when restored. The desktop chooses positions on the current displays. No monitor ID or absolute coordinates are replayed. To recover a tool after unplugging a display, call `dock.Layout.Move("notes", goi.DockLeft)`. `Show("notes")` reveals a hidden tab. `Reconcile(panes, false)` returns all floating tools to their edges.

This checkpoint supports two edge stacks and one native top-level window per detached tool. Use the docking buttons to return floating tools. Nested dock trees and dragging native title bars into a stack remain open.
