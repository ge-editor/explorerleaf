package explorerleaf

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Pather is a Mode whose rows stand for files or directories. The leaf uses
// it to copy the path of the selected row (SelectedPath).
type Pather interface {
	// PathOf returns the path of the row it, and whether it is a directory.
	PathOf(it Item) (path string, isDir bool, ok bool)
}

// SelectedPath returns the full path of the selected row when the current
// mode is a Pather.
func (e *ExplorerLeaf) SelectedPath() (path string, isDir bool, ok bool) {
	m := e.Mode()
	if m == nil {
		return "", false, false
	}
	p, isPather := m.(Pather)
	if !isPather {
		return "", false, false
	}
	it, sel := m.List().Selected()
	if !sel {
		return "", false, false
	}
	return p.PathOf(it)
}

// FileMode returns the current mode when it is the file mode, or nil.
// Creating and deleting files is done only there.
func (e *ExplorerLeaf) FileMode() *FileMode {
	fm, _ := e.Mode().(*FileMode)
	return fm
}

// --------------------
// FileMode
// --------------------

// PathOf implements Pather.
func (m *FileMode) PathOf(it Item) (string, bool, bool) {
	fe, ok := it.Data.(fileEntry)
	if !ok {
		return "", false, false
	}
	return fe.Path, fe.IsDir, true
}

// Selected returns the path of the selected row.
func (m *FileMode) Selected() (path string, isDir bool, ok bool) {
	it, ok := m.list.Selected()
	if !ok {
		return "", false, false
	}
	return m.PathOf(it)
}

// InsertDir is the directory a new file goes to: the selected directory, the
// directory of the selected file, or the first root when nothing is selected.
func (m *FileMode) InsertDir() string {
	if p, isDir, ok := m.Selected(); ok {
		if isDir {
			return p
		}
		return filepath.Dir(p)
	}
	if roots := m.rootDirs(); len(roots) > 0 {
		return roots[0]
	}
	return ""
}

// IsRoot reports whether path is one of the listed directories. Those are
// not deleted from the explorer.
func (m *FileMode) IsRoot(path string) bool {
	path = filepath.Clean(path)
	for _, r := range m.rootDirs() {
		if r == path {
			return true
		}
	}
	return false
}

// Create makes the file name in dir and selects it. name may contain
// directories ("sub/new.go"), which are made as needed; a name that ends
// with "/" makes a directory. An existing file is never overwritten. It
// returns the full path made.
func (m *FileMode) Create(dir, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("explorer: no file name")
	}
	makeDir := strings.HasSuffix(name, "/") || strings.HasSuffix(name, string(filepath.Separator))
	path := name
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, name)
	}
	path = filepath.Clean(path)

	if makeDir {
		if _, err := os.Lstat(path); err == nil {
			return "", fmt.Errorf("explorer: %s already exists", path)
		}
		if err := os.MkdirAll(path, 0o755); err != nil {
			return "", err
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("explorer: %s already exists", path)
		}
		if err != nil {
			return "", err
		}
		if err := f.Close(); err != nil {
			return "", err
		}
	}

	// Unfold the directories down to the new entry so that it is shown.
	m.expandTo(path)
	if err := m.Reload(); err != nil {
		return path, err
	}
	m.list.SelectKey(path)
	return path, nil
}

// expandTo unfolds the directories from the root that contains path down to
// the parent of path.
func (m *FileMode) expandTo(path string) {
	for _, root := range m.rootDirs() {
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			continue
		}
		d := root
		m.expanded[d] = true
		parts := strings.Split(filepath.Dir(rel), string(filepath.Separator))
		for _, p := range parts {
			if p == "." || p == "" {
				continue
			}
			d = filepath.Join(d, p)
			m.expanded[d] = true
		}
		return
	}
}

// Delete removes path. With permanent false it is moved to the trash, and
// an error that wraps ErrNoTrash tells that there is no trash for it (the
// caller may ask and call again with permanent true). The roots cannot be
// deleted. The list is reloaded; the cursor goes to the row that took the
// place of the deleted one.
func (m *FileMode) Delete(path string, permanent bool) error {
	path = filepath.Clean(path)
	if m.IsRoot(path) {
		return fmt.Errorf("explorer: %s is a workspace directory; not deleted", path)
	}
	var err error
	if permanent {
		err = os.RemoveAll(path)
	} else {
		err = moveToTrash(path)
	}
	if err != nil {
		return err
	}

	prefix := path + string(filepath.Separator)
	for k := range m.expanded {
		if k == path || strings.HasPrefix(k, prefix) {
			delete(m.expanded, k)
		}
	}
	return m.Reload()
}

// --------------------
// SearchMode
// --------------------

// PathOf implements Pather: the directory, the file, or the file of a line.
func (m *SearchMode) PathOf(it Item) (string, bool, bool) {
	n, ok := it.Data.(searchNode)
	if !ok {
		return "", false, false
	}
	if n.Kind == nodeDir {
		return n.Dir, true, n.Dir != ""
	}
	return n.Path, false, n.Path != ""
}
