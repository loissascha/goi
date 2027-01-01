package playgroundcli

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"strconv"
	"strings"

	"github.com/loissascha/goi"
)

// Parse only on edits. Programs contain calls to known widgets, never user
// functions. Frame-local UI handles are discarded before returning to Goi.
const maxSource = 32 << 10

type variable struct {
	kind  string
	page  int
	flag  bool
	text  string
	value float32
}

type program struct {
	vars   map[string]*variable
	steps  []func()
	panes  []*goi.UI
	tracks []*track
}

type track struct {
	name     string
	vertical bool
	visible  bool
	sizes    []float32
}

func (p *program) draw(u *goi.UI) {
	p.panes[0] = u
	defer clear(p.panes)
	for _, t := range p.tracks {
		t.visible = false
	}
	for _, step := range p.steps {
		step()
	}
}

type group struct {
	parent, start, count int
	ancestor             *group
}

type compiler struct {
	*program
	files  *token.FileSet
	groups map[string]*group
	active map[int]int // parent pane -> first child of its current split
	ids    map[string]bool
}

type diagnostic struct {
	line    int
	message string
}

func (d diagnostic) Error() string { return fmt.Sprintf("Line %d: %s", d.line, d.message) }

// Stop at the first invalid subtree; never install a partially built program.
func (c *compiler) fail(n ast.Node, msg string) {
	panic(diagnostic{c.files.PositionFor(n.Pos(), false).Line - 2, msg})
}

func compile(source string, previous *program) (result *program, err error) {
	if len(source) > maxSource {
		return nil, fmt.Errorf("layout exceeds 32 KiB")
	}
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", "package main\nfunc layout(){\n"+source+"\n}", parser.SkipObjectResolution)
	if err != nil {
		if list, ok := err.(scanner.ErrorList); ok {
			return nil, diagnostic{min(strings.Count(source, "\n")+1, max(1, list[0].Pos.Line-2)), list[0].Msg}
		}
		return nil, err
	}
	if len(file.Decls) != 1 {
		return nil, fmt.Errorf("enter only the layout body")
	}
	defer func() {
		if r := recover(); r != nil {
			if d, ok := r.(diagnostic); ok {
				result, err = nil, d
			} else {
				panic(r)
			}
		}
	}()
	p := &program{vars: make(map[string]*variable), panes: make([]*goi.UI, 1)}
	c := compiler{p, files, make(map[string]*group), make(map[int]int), make(map[string]bool)}
	c.block(file.Decls[0].(*ast.FuncDecl).Body, previous, 0)
	return p, nil
}

func (c *compiler) block(block *ast.BlockStmt, previous *program, depth int) {
	p := c.program
	var locals []string
	for _, stmt := range block.List {
		switch s := stmt.(type) {
		case *ast.DeclStmt:
			if depth > 0 {
				c.fail(s, "declare state outside if blocks")
			}
			decl := s.Decl.(*ast.GenDecl)
			if decl.Tok != token.VAR {
				c.fail(s, "use var name int, bool, string or float32")
			}
			for _, spec := range decl.Specs {
				v := spec.(*ast.ValueSpec)
				kind := ident(v.Type)
				if len(v.Values) != 0 || (kind != "int" && kind != "bool" && kind != "string" && kind != "float32") {
					c.fail(v, "use var name int, bool, string or float32 without an initializer")
				}
				for _, id := range v.Names {
					name := c.newName(id)
					state := &variable{kind: kind}
					if previous != nil && previous.vars[name] != nil && previous.vars[name].kind == kind {
						*state = *previous.vars[name]
					}
					p.vars[name] = state
				}
			}
		case *ast.AssignStmt:
			if len(s.Lhs) != 1 || len(s.Rhs) != 1 || s.Tok != token.DEFINE {
				c.fail(s, "use panes := u.Split(...)")
			}
			name := c.newName(s.Lhs[0])
			c.split(name, s.Rhs[0])
			locals = append(locals, name)
		case *ast.ExprStmt:
			p.steps = append(p.steps, c.widget(s.X))
		case *ast.IfStmt:
			if depth >= 16 {
				c.fail(s, "up to 16 nested conditions")
			}
			if s.Init != nil || s.Else != nil {
				c.fail(s, "use separate if blocks for each page")
			}
			test := c.condition(s.Cond)
			outer := p.steps
			p.steps = nil
			c.block(s.Body, previous, depth+1)
			body := p.steps
			p.steps = outer
			p.steps = append(p.steps, func() {
				if test() {
					for _, draw := range body {
						draw()
					}
				}
			})
		default:
			c.fail(stmt, "expected a layout, widget, variable or if block")
		}
	}
	for _, name := range locals {
		delete(c.groups, name)
	}
}

func ident(e ast.Expr) string {
	if x, ok := e.(*ast.Ident); ok {
		return x.Name
	}
	return ""
}

func (c *compiler) newName(e ast.Expr) string {
	name := ident(e)
	if name == "" || name == "_" || name == "u" || name == "goi" || c.vars[name] != nil || c.groups[name] != nil {
		c.fail(e, "expected a new variable name")
	}
	return name
}

func (c *compiler) number(e ast.Expr) float32 {
	lit, ok := e.(*ast.BasicLit)
	if ok && lit.Kind == token.INT {
		if n := c.integer(e); n <= 16384 {
			return float32(n)
		}
		c.fail(e, "maximum is 16384")
	}
	if ok && lit.Kind == token.FLOAT {
		n, err := strconv.ParseFloat(lit.Value, 32)
		if err == nil && n <= 16384 {
			return float32(n)
		}
	}
	c.fail(e, "expected a number from 0 to 16384")
	return 0
}

func (c *compiler) integer(e ast.Expr) int {
	if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.INT {
		if n, err := strconv.ParseUint(lit.Value, 0, 16); err == nil {
			return int(n)
		}
	}
	c.fail(e, "expected a nonnegative integer")
	return 0
}

func (c *compiler) text(e ast.Expr) string {
	if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		s, _ := strconv.Unquote(lit.Value)
		return s
	}
	c.fail(e, "expected a quoted string")
	return ""
}

func (c *compiler) state(e ast.Expr, kind string) *variable {
	ref, ok := e.(*ast.UnaryExpr)
	if ok && ref.Op == token.AND {
		if v := c.vars[ident(ref.X)]; v != nil && v.kind == kind {
			return v
		}
	}
	c.fail(e, "expected &name after declaring var name "+kind)
	return nil
}

func (c *compiler) condition(e ast.Expr) func() bool {
	if v := c.vars[ident(e)]; v != nil && v.kind == "bool" {
		return func() bool { return v.flag }
	}
	if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.EQL {
		if v := c.vars[ident(b.X)]; v != nil && v.kind == "int" {
			n := c.integer(b.Y)
			return func() bool { return v.page == n }
		}
	}
	if b, ok := e.(*ast.BinaryExpr); ok && (b.Op == token.LSS || b.Op == token.GEQ) {
		sel, args := c.call(b.X)
		if ident(sel.X) == "u" && sel.Sel.Name == "AvailableWidth" && len(args) == 0 {
			p, threshold, narrow := c.program, c.number(b.Y), b.Op == token.LSS
			return func() bool { return (p.panes[0].AvailableWidth() < threshold) == narrow }
		}
	}
	c.fail(e, "expected a bool, page == 0 or u.AvailableWidth() < or >= a number")
	return nil
}

func (c *compiler) call(e ast.Expr) (*ast.SelectorExpr, []ast.Expr) {
	if call, ok := e.(*ast.CallExpr); ok && !call.Ellipsis.IsValid() {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			return sel, call.Args
		}
	}
	c.fail(e, "expected a method call")
	return nil, nil
}

// A parent resuming layout closes all its descendants, including nested
// splits. Check this before drawing so a bad edit cannot poison the frame.
func (c *compiler) receiver(e ast.Expr) int {
	slot := 0
	if ident(e) != "u" {
		idx, ok := e.(*ast.IndexExpr)
		if !ok {
			c.fail(e, "use u or panes[index]")
		}
		g := c.groups[ident(idx.X)]
		i := c.integer(idx.Index)
		if g == nil || i >= g.count {
			c.fail(e, "unknown group or index out of range")
		}
		slot = g.start + i
		for ; g != nil; g = g.ancestor {
			if c.active[g.parent] != g.start {
				c.fail(e, "parent already resumed layout")
			}
		}
	}
	delete(c.active, slot)
	return slot
}

func (c *compiler) size(e ast.Expr) goi.ColumnSize {
	sel, args := c.call(e)
	if ident(sel.X) == "goi" {
		if sel.Sel.Name == "Dynamic" && len(args) == 0 {
			return goi.Dynamic()
		}
		if len(args) == 1 {
			n := c.number(args[0])
			if sel.Sel.Name == "Fixed" {
				return goi.Fixed(n)
			}
			if sel.Sel.Name == "Flex" && n > 0 {
				return goi.Flex(n)
			}
		}
	}
	c.fail(e, "use goi.Fixed(width), goi.Dynamic() or goi.Flex(positive weight)")
	return goi.ColumnSize{}
}

func (c *compiler) split(name string, e ast.Expr) {
	sel, args := c.call(e)
	parent := c.receiver(sel.X)
	method := sel.Sel.Name
	n := len(args)
	var sizes []goi.ColumnSize
	var id string
	var fraction *variable
	var height float32
	switch method {
	case "Columns":
		if n != 1 {
			c.fail(e, "Columns takes one count")
		}
		n = c.integer(args[0])
	case "Split", "SplitVertical":
		for _, arg := range args {
			sizes = append(sizes, c.size(arg))
		}
	case "Splitter":
		if n != 3 {
			c.fail(e, `use u.Splitter("id", &fraction, height)`)
		}
		id = c.controlID(args[0])
		fraction = c.state(args[1], "float32")
		height = c.number(args[2])
		n = 2
	default:
		c.fail(e, "use Columns, Split, SplitVertical or Splitter")
	}
	p := c.program
	start := len(p.panes)
	if n < 1 || n > 64 || start+n > 513 {
		c.fail(e, "use 1–64 tracks per group, up to 512 total")
	}
	g := &group{parent: parent, start: start, count: n}
	if idx, ok := sel.X.(*ast.IndexExpr); ok {
		g.ancestor = c.groups[ident(idx.X)]
	}
	c.groups[name] = g
	c.active[parent] = start
	p.panes = append(p.panes, make([]*goi.UI, n)...)
	t := &track{name: name, vertical: method == "SplitVertical", sizes: make([]float32, n)}
	p.tracks = append(p.tracks, t)
	p.steps = append(p.steps, func() {
		t.visible = true
		u := p.panes[parent]
		var children []*goi.UI
		switch method {
		case "Columns":
			children = u.Columns(n)
		case "Split":
			children = u.Split(sizes...)
		case "SplitVertical":
			children = u.SplitVertical(sizes...)
		case "Splitter":
			children = u.Splitter(id, &fraction.value, height)
		}
		copy(p.panes[start:], children)
		for i, child := range children {
			if t.vertical {
				t.sizes[i] = child.AvailableHeight()
			} else {
				t.sizes[i] = child.AvailableWidth()
			}
		}
	})
}
