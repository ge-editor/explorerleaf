package explorerleaf

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v3"
)

// Rows under the files of an attribute.
//
// An attribute registered with RegisterFileAttrChildren ("|errors" of ge)
// gives rows under each file it selects: while the filter has the attribute,
// every file row with such rows can be folded and unfolded with Enter, and
// Enter on one of the rows opens the file at its place:
//
//	- src/a.go  (E2 W1)
//	      120: if x := foo(bar; x {        E
//	      388: return nil, err             W
//	+ src/b.go  (E1)
//
// The rows are not matched by the text of the filter: they are shown under
// their file when the file is (see Item.Parent).

// AttrChild is one row under a file (a diagnostic).
type AttrChild struct {
	// Key identifies the row across rebuilds, so the cursor stays on it
	// while the data changes (a diagnostic moves with the text). It must
	// be unique in the file.
	Key string
	// Line and Col are where Enter opens the file (1-based; Col is a byte
	// column, as tree.OpenRequest).
	Line, Col int
	// Text is the text of the line (the code).
	Text string
	// Message is shown in the echo line when the cursor is on the row.
	Message string
	// Badge is a short mark at the right end ("E", "W"), counted in the
	// file row; BadgeColor is its color.
	Badge      string
	BadgeColor tcell.Color
}

// attrChildren is a registration of RegisterFileAttrChildren.
type attrChildren struct {
	all     func() map[string][]AttrChild
	version func() uint64
}

// hostChildren are the attributes with rows under their files, by the name
// of the attribute.
var hostChildren = map[string]attrChildren{}

// RegisterFileAttrChildren gives the files of the attribute name (registered
// with RegisterFileAttr) rows under them. all returns the rows of every file
// that has some, by absolute clean path, in the order to show them; version
// changes whenever what all returns may have changed. Both are called on the
// UI goroutine (or with the UI locked, from Draw): version before every draw
// while the filter has the attribute, so it should be cheap. Call it at init.
func RegisterFileAttrChildren(name string, all func() map[string][]AttrChild, version func() uint64) {
	if hostAttrs[name] == nil {
		panic("explorerleaf: RegisterFileAttrChildren of an attribute that is not registered: " + name)
	}
	hostChildren[name] = attrChildren{all: all, version: version}
}

// childEntry is the Item.Data of a row under a file.
type childEntry struct {
	Path      string
	Line, Col int
	Message   string
}

// childRowIndent puts the rows under the name of the file (after the fold
// mark).
const childRowIndent = "      "

// childAttrsOf returns the attributes with rows of the attribute terms of
// filter, in the order of registration (fileAttrOrder), without duplicates.
func childAttrsOf(filter string) []string {
	if len(hostChildren) == 0 {
		return nil
	}
	used := map[string]bool{}
	for _, f := range strings.Fields(strings.ToLower(filter)) {
		if !strings.HasPrefix(f, "|") {
			continue
		}
		for _, name := range strings.Split(f[1:], ",") {
			if a, ok := fileAttrs[name]; ok {
				if _, ok := hostChildren[a]; ok {
					used[a] = true
				}
			}
		}
	}
	var out []string
	for _, a := range fileAttrOrder {
		if used[a] {
			out = append(out, a)
		}
	}
	return out
}

// childVersion is the sum of the versions of attrs: it changes when one of
// them does.
func childVersion(attrs []string) uint64 {
	var v uint64
	for _, a := range attrs {
		if c, ok := hostChildren[a]; ok && c.version != nil {
			v += c.version()
		}
	}
	return v
}

// childRows returns the rows of attrs by path. The rows of several
// attributes ("|e,w") are merged: a row with a Key already given by an
// earlier attribute is skipped, and the rows of a file are put in line
// order.
func childRows(attrs []string) map[string][]AttrChild {
	if len(attrs) == 1 {
		return hostChildren[attrs[0]].all()
	}
	out := map[string][]AttrChild{}
	seen := map[string]bool{}
	for _, a := range attrs {
		for p, rows := range hostChildren[a].all() {
			for _, r := range rows {
				k := p + "\x00" + r.Key
				if seen[k] {
					continue
				}
				seen[k] = true
				out[p] = append(out[p], r)
			}
		}
	}
	for _, rows := range out {
		sortChildren(rows)
	}
	return out
}

// sortChildren sorts rows by Line and Col, keeping the order of equal ones.
func sortChildren(rows []AttrChild) {
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0 && childLess(rows[j], rows[j-1]); j-- {
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
}

func childLess(a, b AttrChild) bool {
	if a.Line != b.Line {
		return a.Line < b.Line
	}
	return a.Col < b.Col
}

// childKey is the Item.Key of a row under the file path.
func childKey(path, key string) string { return "c:" + path + "\x00" + key }

// withChildren returns flat with the rows of attrs put after their files.
// A file with rows gets a fold mark ("-" unfolded, "+" folded by Enter) and
// the count of its rows by badge ("(E2 W1)"); the other files are indented
// to the same column.
func (m *FileMode) withChildren(flat []Item, attrs []string) []Item {
	rows := childRows(attrs)
	m.childPaths = map[string]bool{}
	items := make([]Item, 0, len(flat))
	for _, it := range flat {
		fe, ok := it.Data.(fileEntry)
		cs := rows[fe.Path]
		if !ok || fe.IsDir || len(cs) == 0 {
			if ok && !fe.IsDir {
				it.Display = "  " + it.display()
			}
			items = append(items, it)
			continue
		}
		m.childPaths[fe.Path] = true
		mark := "- "
		if m.collapsedFiles[fe.Path] {
			mark = "+ "
		}
		it.Display = mark + it.display() + "  (" + badgeCounts(cs) + ")"
		items = append(items, it)
		if m.collapsedFiles[fe.Path] {
			continue
		}
		for _, c := range cs {
			disp := fmt.Sprintf("%s%d: %s", childRowIndent, c.Line, lineText(c.Text))
			items = append(items, Item{
				Key:        childKey(fe.Path, c.Key),
				Text:       disp,
				Display:    disp,
				Data:       childEntry{Path: fe.Path, Line: c.Line, Col: c.Col, Message: c.Message},
				Badge:      c.Badge,
				BadgeColor: c.BadgeColor,
				Parent:     it.Key,
			})
		}
	}
	return items
}

// badgeCounts counts rows by badge, in the order the badges first appear:
// "E2 W1". Rows without a badge are counted as a number alone.
func badgeCounts(rows []AttrChild) string {
	var order []string
	n := map[string]int{}
	for _, r := range rows {
		if _, ok := n[r.Badge]; !ok {
			order = append(order, r.Badge)
		}
		n[r.Badge]++
	}
	parts := make([]string, len(order))
	for i, b := range order {
		parts[i] = fmt.Sprintf("%s%d", b, n[b])
	}
	return strings.Join(parts, " ")
}

// Refresh implements Refresher: it rebuilds the rows when the data of the
// attributes with rows changed.
func (m *FileMode) Refresh() {
	if g, ok := m.gitLd.take(); ok && !m.noGit {
		// New git marks (Reload): the items are made again with them, the
		// whole list (m.flat) too, which lists the deleted files of git.
		m.git = g
		m.flat = nil
		m.refill()
		return
	}
	if m.filter == "" || len(m.childAttrs) == 0 {
		return
	}
	if childVersion(m.childAttrs) != m.childVer {
		m.refill()
	}
}

// Describe implements Describer: the message of a row under a file.
func (m *FileMode) Describe(it Item) string {
	if c, ok := it.Data.(childEntry); ok {
		return c.Message
	}
	return ""
}

var (
	_ Refresher = (*FileMode)(nil)
	_ Describer = (*FileMode)(nil)
)
