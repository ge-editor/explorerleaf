package explorerleaf

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ge-editor/gecore/pathscope"
)

// maxFlatEntries bounds the whole-workspace file list used while filtering.
const maxFlatEntries = 50000

// fileEntry is the Item.Data of the file mode.
type fileEntry struct {
	Path  string
	IsDir bool
	// Deleted is a file that git shows as deleted and that is not on disk:
	// it is listed for the attribute terms only ("|deleted").
	Deleted bool
}

// FileMode lists the files under the workspace directories.
//
// Without a filter it is a tree: the roots are shown expanded and every
// directory opens or closes with Enter. With a filter it lists every file
// under the roots (relative paths), so a file in a closed directory can be
// found by typing part of its path. Attribute terms ("|modified", "|dir")
// select the rows by their git status and kind (see filemode_attrs.go).
type FileMode struct {
	// roots gives the directories of a PathScope kind (nil: the current
	// directory); scope is the kind of this pane (see Scoped).
	roots  func(pathscope.Kind) []string
	scope  pathscope.Kind
	ignore func(name string, isDir bool) bool

	list     List
	filter   string
	expanded map[string]bool
	seeded   map[string]bool // roots whose initial expansion was applied
	flat     []Item          // cache of the whole-workspace list, nil = not built

	// The rows under the files of an attribute (filemode_children.go).
	// childAttrs are the attributes of the filter that have them,
	// childVer the version their rows were made from, childPaths the files
	// that have rows, collapsedFiles the files folded by the user.
	childAttrs     []string
	childVer       uint64
	childPaths     map[string]bool
	collapsedFiles map[string]bool

	noGit bool        // true: no git status marks
	git   gitStatuses // the marks shown (gitLoader)
	gitLd gitLoader   // reads the marks on another goroutine
}

// FileModeFactory returns a ModeFactory. roots supplies the directories of a
// PathScope kind (see workspace.ScopeRoots); defaultScope is the kind a new
// pane starts with (the setting of the workspace).
func FileModeFactory(roots func(pathscope.Kind) []string, defaultScope func() pathscope.Kind) ModeFactory {
	return func() Mode { return NewFileMode(roots, defaultScope) }
}

// NewFileMode makes a file mode. When roots is nil the current directory is
// listed; defaultScope may be nil (Current).
func NewFileMode(roots func(pathscope.Kind) []string, defaultScope func() pathscope.Kind) *FileMode {
	m := &FileMode{
		roots:    roots,
		scope:    initialScope(defaultScope),
		ignore:   defaultIgnore,
		expanded: map[string]bool{},
		seeded:   map[string]bool{},

		collapsedFiles: map[string]bool{},
	}
	m.list.SetAttrFilter(m) // "|modified" ... (see filemode_attrs.go)
	return m
}

// initialScope is the kind given by defaultScope, or Current.
func initialScope(defaultScope func() pathscope.Kind) pathscope.Kind {
	if defaultScope != nil {
		if k := defaultScope(); k.Valid() {
			return k
		}
	}
	return pathscope.Current
}

var _ Scoped = (*FileMode)(nil)

// Scope is the PathScope of the listed directories (see Scoped).
func (m *FileMode) Scope() pathscope.Kind { return m.scope }

// SetScope changes the PathScope; the next Reload lists its directories.
func (m *FileMode) SetScope(k pathscope.Kind) {
	if k.Valid() {
		m.scope = k
	}
}

// ScopeFeature is the PathScope feature of the file list (see Scoped).
func (m *FileMode) ScopeFeature() pathscope.Feature { return pathscope.FeatureFiles }

// Label is the mode name with its scope, for the mode line.
func (m *FileMode) Label() string { return "Files:" + string(m.scope) }

// defaultIgnore hides version-control and dependency directories, plus backup
// files. (To be replaced by the workspace PathFilter.)
func defaultIgnore(name string, isDir bool) bool {
	if isDir {
		switch name {
		case ".git", ".hg", ".svn", "node_modules":
			return true
		}
	}
	return !isDir && backupFilePattern.MatchString(name)
}

func (m *FileMode) Name() string { return "Files" }
func (m *FileMode) List() *List  { return &m.list }

// Reload rereads the directories.
//
// The git statuses are read on another goroutine (git takes up to
// gitCommandLimit for each command): the list keeps the marks it had until
// the new ones are read, then Refresh shows them.
func (m *FileMode) Reload() error {
	m.flat = nil
	if m.noGit {
		m.git = nil
	} else {
		m.gitLd.start(m.rootDirs())
	}
	if len(m.rootDirs()) == 0 {
		m.list.SetItems(nil)
		return errors.New("explorer: no directory in the scope " + string(m.scope))
	}
	m.refill()
	return nil
}

func (m *FileMode) SetFilter(s string) {
	wasFlat := m.filter != ""
	m.filter = s
	attrs := childAttrsOf(s)
	sameAttrs := strings.Join(attrs, ",") == strings.Join(m.childAttrs, ",")
	m.childAttrs = attrs
	if wasFlat != (s != "") || !sameAttrs {
		m.refill()
	}
	m.list.SetFilter(s)
}

func (m *FileMode) Activate(it Item) Activation {
	if c, ok := it.Data.(childEntry); ok {
		return Activation{Open: &Target{Path: c.Path, Line: c.Line, Col: c.Col}}
	}
	fe, ok := it.Data.(fileEntry)
	if !ok {
		return Activation{}
	}
	if fe.Deleted {
		return Activation{Message: "Deleted (git restore brings it back): " + fe.Path}
	}
	if fe.IsDir {
		m.expanded[fe.Path] = !m.expanded[fe.Path]
		m.refill()
		return Activation{}
	}
	if m.filter != "" && m.childPaths[fe.Path] {
		// A file with rows under it (|errors) folds like a directory.
		m.collapsedFiles[fe.Path] = !m.collapsedFiles[fe.Path]
		m.refill()
		return Activation{}
	}
	return Activation{Open: &Target{Path: fe.Path}}
}

// refill gives the list the item set that matches the current filter state.
func (m *FileMode) refill() {
	if m.filter != "" {
		if m.flat == nil {
			m.flat = m.flatItems()
		}
		if len(m.childAttrs) > 0 {
			m.childVer = childVersion(m.childAttrs)
			m.list.SetItems(m.withChildren(m.flat, m.childAttrs))
			return
		}
		m.childPaths = nil
		m.list.SetItems(m.flat)
		return
	}
	m.list.SetItems(m.treeItems())
}

// rootDirs returns the absolute, cleaned, de-duplicated roots of the scope.
// It may be empty (Workspaces when only the default workspace is open). A
// workspace without directories gives the working directory itself (see
// workspace.ScopeRoots); without roots at all the current directory is
// listed.
func (m *FileMode) rootDirs() []string {
	var dirs []string
	if m.roots != nil {
		dirs = m.roots(m.scope)
	} else if wd, err := os.Getwd(); err == nil {
		dirs = []string{wd}
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if abs, err := filepath.Abs(d); err == nil {
			d = abs
		}
		d = filepath.Clean(d)
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

// userHomeDir is os.UserHomeDir; a variable so that the tests can set it.
var userHomeDir = os.UserHomeDir

// displayDir shows the home directory as "~". It only changes what is shown:
// the path of the item stays the real one.
func displayDir(dir, home string) string {
	if home != "" && (dir == home || strings.HasPrefix(dir, home+string(filepath.Separator))) {
		return "~" + dir[len(home):]
	}
	return dir
}

func (m *FileMode) treeItems() []Item {
	var items []Item
	home, _ := userHomeDir()
	for _, root := range m.rootDirs() {
		if !m.seeded[root] {
			m.seeded[root] = true
			m.expanded[root] = true
		}
		items = append(items, m.dirItemShown(root, root, displayDir(root, home), 0))
		if m.expanded[root] {
			items = m.appendDir(items, root, 1)
		}
	}
	return items
}

func (m *FileMode) dirItem(path, label string, depth int) Item {
	return m.dirItemShown(path, label, label, depth)
}

// dirItemShown is dirItem with another text to show than the label (which
// the filter looks at).
func (m *FileMode) dirItemShown(path, label, shown string, depth int) Item {
	marker := "+ "
	if m.expanded[path] {
		marker = "- "
	}
	it := Item{
		Key:     path,
		Text:    label,
		Display: strings.Repeat("  ", depth) + marker + shown + "/",
		Data:    fileEntry{Path: path, IsDir: true},
	}
	m.git.mark(&it, path, true)
	return it
}

func (m *FileMode) appendDir(items []Item, dir string, depth int) []Item {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return items // unreadable: shown as an empty directory
	}

	type child struct {
		name  string
		path  string
		isDir bool
	}
	children := make([]child, 0, len(entries))
	for _, e := range entries {
		full := filepath.Join(dir, e.Name())
		isDir := entryIsDir(full, e)
		if m.ignore != nil && m.ignore(e.Name(), isDir) {
			continue
		}
		children = append(children, child{e.Name(), full, isDir})
	}
	// Directories first, then by name.
	sort.SliceStable(children, func(i, j int) bool {
		if children[i].isDir != children[j].isDir {
			return children[i].isDir
		}
		return children[i].name < children[j].name
	})

	for _, c := range children {
		if c.isDir {
			items = append(items, m.dirItem(c.path, c.name, depth))
			if m.expanded[c.path] {
				items = m.appendDir(items, c.path, depth+1)
			}
			continue
		}
		it := Item{
			Key:     c.path,
			Text:    c.name,
			Display: strings.Repeat("  ", depth) + "  " + c.name,
			Data:    fileEntry{Path: c.path},
		}
		m.git.mark(&it, c.path, false)
		items = append(items, it)
	}
	return items
}

func (m *FileMode) flatItems() []Item {
	var items []Item
	roots := m.rootDirs()
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // skip what cannot be read
			}
			if p == root {
				return nil
			}
			isDir := entryIsDir(p, d)
			if m.ignore != nil && m.ignore(d.Name(), isDir) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if len(items) >= maxFlatEntries {
				return fs.SkipAll
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return nil
			}
			text := filepath.ToSlash(rel)
			if len(roots) > 1 {
				text = filepath.Base(root) + "/" + text
			}
			// Directories are listed for "|dir" only (MatchAttrs hides
			// them otherwise); their text ends with "/".
			if isDir {
				text += "/"
			}
			it := Item{
				Key:  p,
				Text: text,
				Data: fileEntry{Path: p, IsDir: isDir},
			}
			m.git.mark(&it, p, isDir)
			items = append(items, it)
			return nil
		})
	}
	return m.appendDeleted(items, roots)
}

// entryIsDir reports whether e is a directory, following symbolic links.
func entryIsDir(full string, e fs.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	if e.Type()&fs.ModeSymlink != 0 {
		if fi, err := os.Stat(full); err == nil {
			return fi.IsDir()
		}
	}
	return false
}

// appendDeleted adds the files that git shows as deleted and that are not on
// disk (fileEntry.Deleted): MatchAttrs shows them for attribute terms only.
func (m *FileMode) appendDeleted(items []Item, roots []string) []Item {
	for _, d := range m.git.deleted() {
		if len(items) >= maxFlatEntries {
			break
		}
		p := filepath.Join(d.root, filepath.FromSlash(d.rel))
		if _, err := os.Lstat(p); err == nil {
			continue // deleted in the index only: still listed as a file
		}
		if m.ignore != nil && m.ignore(filepath.Base(p), false) {
			continue
		}
		text := d.rel
		if len(roots) > 1 {
			text = filepath.Base(d.root) + "/" + text
		}
		it := Item{
			Key:     p,
			Text:    text,
			Display: text + "  (deleted)",
			Data:    fileEntry{Path: p, Deleted: true},
		}
		m.git.mark(&it, p, false)
		items = append(items, it)
	}
	return items
}
