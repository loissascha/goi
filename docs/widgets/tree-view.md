# TreeView

[Widgets](README.md) · `TreeView(id string, nodes []goi.TreeNode, selected *string, height float32) bool`

Keep the nodes outside the callback: the tree updates `Expanded` directly. Give every node a unique nonempty ID within the tree. Selection uses that ID, so it survives reordering. An empty string means no selection. A selection no longer visible in the hierarchy clears.

```go
var nodes = []goi.TreeNode{
    {ID: "docs", Label: "Documents", Expanded: true, Children: []goi.TreeNode{
        {ID: "notes", Label: "Notes"},
        {ID: "plan", Label: "Plan"},
    }},
}
var selected string

func frame(ui *goi.UI) {
    ui.TreeView("files", nodes, &selected, 200)
    ui.Label("Selected: " + selected)
}
```

Click a branch or press Enter/Space to toggle it. Up/Down navigate visible nodes; Home/End jump to the ends. Right expands or enters a branch. Left collapses or moves to its parent. The return value reports selection changes, not expansion alone.
