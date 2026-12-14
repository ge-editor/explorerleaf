package explorerleaf

import (
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/utils"
)

// Item is one row of a List.
//
// The list only knows how to show, select and filter rows. What a row
// means (a file, a symbol, a search hit, a mark ...) lives in Data and is
// interpreted by the Mode that created it. The modes do not have to share a
// node type.
type Item struct {
	// Key identifies the row across SetItems calls (e.g. a file path), so
	// the cursor stays on the same row when a mode rebuilds its items.
	// Optional.
	Key string
	// Text is what the filter matches.
	Text string
	// Display is what is drawn. Text is drawn when Display is empty.
	Display string
	// Data is the mode-specific payload.
	Data any
	// Badge is a short mark drawn at the right end of the row (a git status
	// letter). BadgeColor is its color; the default color when zero.
	Badge      string
	BadgeColor tcell.Color
	// Color is the color of the text (a file ignored by git); the default
	// color when zero.
	Color tcell.Color
	// Parent is the Key of the row this row belongs to (the diagnostics
	// under a file of "|errors"). Such a row is not matched by the filter:
	// it is shown right after its parent, in the order of the items, when
	// the parent is shown. Rows with a Parent must come after the parent in
	// the items. Empty: a row of its own.
	Parent string
}

func (it Item) display() string {
	if it.Display != "" {
		return it.Display
	}
	return it.Text
}

// List is the part of the explorer shared by every mode: items, filter,
// cursor and scrolling. It has no knowledge of the screen or of any data
// source.
type List struct {
	items []Item
	// view holds the indexes into items that pass the filter.
	view   []int
	filter string
	terms  []string
	// attrs are the attribute terms of the filter ("|modified", "|m,u"):
	// every group must match, a group matches when one of its names does.
	// Only names attrFilter knows; unknown are the others, for display.
	attrs      [][]string
	unknown    []string
	attrFilter AttrFilter
	// cursor and top are indexes into view.
	cursor int
	top    int
	// hasChildren is true when an item has a Parent.
	hasChildren bool
}

// SetItems replaces the items. The cursor stays on the row with the same
// Key when there is one, otherwise it keeps its index (clamped).
func (l *List) SetItems(items []Item) {
	key := ""
	if it, ok := l.Selected(); ok {
		key = it.Key
	}
	cursor := l.cursor

	l.items = items
	l.hasChildren = false
	for _, it := range items {
		if it.Parent != "" {
			l.hasChildren = true
			break
		}
	}
	l.rebuild()

	l.cursor = cursor
	if key != "" {
		for vi, ii := range l.view {
			if l.items[ii].Key == key {
				l.cursor = vi
				break
			}
		}
	}
	l.clamp()
}

// AttrFilter is what a mode gives the List for the attribute terms of the
// filter: a term that starts with "|" ("|modified") is an attribute of the
// rows instead of a text, and names separated by "," in one term are
// alternatives ("|modified,untracked").
type AttrFilter interface {
	// KnownAttr reports whether name (lower case, without "|") is an
	// attribute of the mode.
	KnownAttr(name string) bool
	// MatchAttrs reports whether it passes groups: every group, a group
	// when one of its names matches. groups hold known names only and
	// may be empty (no attribute term): then it decides whether the row is
	// shown by the text alone.
	MatchAttrs(it Item, groups [][]string) bool
}

// AttrHelper is implemented by a mode whose AttrFilter can describe its
// attributes: the explorer shows AttrHelp in the echo line while an
// attribute term is typed.
type AttrHelper interface {
	// AttrHelp describes the attributes that start with prefix (the name
	// being typed after "|" or ",", lower case; "" for all) in one line.
	AttrHelp(prefix string) string
}

// SetAttrFilter sets the AttrFilter of the mode (nil: no attributes, every
// "|" term is unknown and ignored).
func (l *List) SetAttrFilter(f AttrFilter) {
	l.attrFilter = f
	l.parseFilter()
	l.rebuild()
	l.clamp()
}

// UnknownAttrs are the attribute names of the filter that the mode does not
// know ("|modifed"): they are ignored, and shown so that the typing error is
// seen.
func (l *List) UnknownAttrs() []string { return l.unknown }

// parseFilter splits the filter into text terms and attribute groups.
func (l *List) parseFilter() {
	l.terms, l.attrs, l.unknown = nil, nil, nil
	for _, f := range strings.Fields(strings.ToLower(l.filter)) {
		if !strings.HasPrefix(f, "|") {
			l.terms = append(l.terms, f)
			continue
		}
		var group []string
		for _, name := range strings.Split(f[1:], ",") {
			switch {
			case name == "":
				// "|" or "|m," while typing
			case l.attrFilter != nil && l.attrFilter.KnownAttr(name):
				group = append(group, name)
			default:
				l.unknown = append(l.unknown, name)
			}
		}
		if len(group) > 0 {
			l.attrs = append(l.attrs, group)
		}
	}
}

// SetFilter sets the filter text. Space separated terms must all match
// Item.Text (case-insensitive; see rank, which also puts the better matches
// first); terms that start with "|" are attributes of the rows (see
// AttrFilter). A non-empty filter moves the cursor to the
// first match; clearing it keeps the selected row when it is still shown.
func (l *List) SetFilter(s string) {
	if s == l.filter {
		return
	}
	key := ""
	if it, ok := l.Selected(); ok {
		key = it.Key
	}

	l.filter = s
	l.parseFilter()
	l.rebuild()

	l.cursor = 0
	if s == "" && key != "" {
		for vi, ii := range l.view {
			if l.items[ii].Key == key {
				l.cursor = vi
				break
			}
		}
	}
	l.top = 0
	l.clamp()
}

func (l *List) Filter() string { return l.filter }

// Len is the number of rows that pass the filter.
func (l *List) Len() int { return len(l.view) }

// Total is the number of items before filtering.
func (l *List) Total() int { return len(l.items) }

// Selected returns the item under the cursor.
func (l *List) Selected() (Item, bool) {
	if len(l.view) == 0 || l.cursor < 0 || l.cursor >= len(l.view) {
		return Item{}, false
	}
	return l.items[l.view[l.cursor]], true
}

// SelectKey puts the cursor on the row with the given Key. It reports
// whether the row is shown.
func (l *List) SelectKey(key string) bool {
	for vi, ii := range l.view {
		if l.items[ii].Key == key {
			l.cursor = vi
			l.clamp()
			return true
		}
	}
	return false
}

// Move moves the cursor by delta rows and stops at both ends.
func (l *List) Move(delta int) {
	l.cursor += delta
	l.clamp()
}

func (l *List) Home() { l.cursor = 0; l.clamp() }

func (l *List) End() { l.cursor = len(l.view) - 1; l.clamp() }

// Page moves the cursor by one page of the given height. dir is +1 or -1.
func (l *List) Page(dir, height int) {
	step := height - 1
	if step < 1 {
		step = 1
	}
	l.Move(dir * step)
}

// Visible returns the rows to draw in an area of the given height, scrolling
// as needed to keep the cursor in view. selected is the index of the cursor
// row within the returned slice, or -1.
func (l *List) Visible(height int) (rows []Item, selected int) {
	if height <= 0 || len(l.view) == 0 {
		return nil, -1
	}
	if l.cursor < l.top {
		l.top = l.cursor
	}
	if l.cursor >= l.top+height {
		l.top = l.cursor - height + 1
	}
	// Do not leave blank rows at the bottom when there are rows above.
	if limit := len(l.view) - height; l.top > limit {
		l.top = limit
	}
	if l.top < 0 {
		l.top = 0
	}

	end := l.top + height
	if end > len(l.view) {
		end = len(l.view)
	}
	rows = make([]Item, 0, end-l.top)
	for _, ii := range l.view[l.top:end] {
		rows = append(rows, l.items[ii])
	}
	return rows, l.cursor - l.top
}

// rebuild makes the view: the items that pass the filter, the better matches
// of the text terms first (see rank), in the order of the items among the
// same rank. The rows with a Parent follow their parent.
func (l *List) rebuild() {
	top := utils.RankIndexes(len(l.items), 0, func(i int) int {
		if l.items[i].Parent != "" {
			return -1
		}
		return l.rank(l.items[i])
	})
	if !l.hasChildren {
		l.view = top
		return
	}
	children := map[string][]int{}
	for i, it := range l.items {
		if it.Parent != "" {
			children[it.Parent] = append(children[it.Parent], i)
		}
	}
	view := make([]int, 0, len(top))
	for _, i := range top {
		view = append(view, i)
		if k := l.items[i].Key; k != "" {
			view = append(view, children[k]...)
		}
	}
	l.view = view
}

// rank tells how well it matches the filter; a smaller rank is a better
// match, and -1 is no match (or an attribute term that it does not pass).
//
// Every text term must match Item.Text (case-insensitively). Item.Text is a
// path for the files ("pkg/sub/d.go"), and what is typed is mostly the name
// of the file, so a term is matched with the last part of the text first
// ("d.go"), as Alt+p does: whole, at its start, at the start of a word,
// anywhere, or by the initials of its words ("mf" for mark_format.go; see
// utils.MatchTermRank). A term that matches only elsewhere in the text (a
// directory: "pkg", or a term with "/": "sub/d") still matches, after those.
func (l *List) rank(it Item) int {
	if l.attrFilter != nil && l.filter != "" && !l.attrFilter.MatchAttrs(it, l.attrs) {
		return -1
	}
	total := 0
	for _, term := range l.terms {
		r := -1
		if !strings.Contains(term, "/") {
			r = utils.MatchTermRank(lastPart(it.Text), term)
		}
		if r < 0 {
			r = utils.MatchTermRank(it.Text, term)
			if r < 0 {
				return -1
			}
			r += utils.MatchScattered + 1 // after every match of the last part
		}
		total += r
	}
	return total
}

// lastPart is the text after the last "/" of text (a trailing "/", the mark
// of a directory, is not counted): "pkg/sub/d.go" -> "d.go", "pkg/sub/" ->
// "sub".
func lastPart(text string) string {
	text = strings.TrimSuffix(text, "/")
	if i := strings.LastIndex(text, "/"); i >= 0 {
		return text[i+1:]
	}
	return text
}

func (l *List) clamp() {
	if len(l.view) == 0 {
		l.cursor, l.top = 0, 0
		return
	}
	if l.cursor < 0 {
		l.cursor = 0
	}
	if l.cursor > len(l.view)-1 {
		l.cursor = len(l.view) - 1
	}
}
