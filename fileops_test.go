package explorerleaf

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func selectedPath(t *testing.T, m *FileMode) string {
	t.Helper()
	p, _, ok := m.Selected()
	if !ok {
		t.Fatal("nothing selected")
	}
	return p
}

func TestFileModeInsertDir(t *testing.T) {
	root := newTestRoot(t)
	m := newTestMode(root)
	_ = m.Reload()

	l := m.List()
	if got := m.InsertDir(); got != root { // the root row
		t.Fatalf("root row: got %s", got)
	}
	l.Move(1) // pkg
	if got := m.InsertDir(); got != filepath.Join(root, "pkg") {
		t.Fatalf("dir row: got %s", got)
	}
	l.Move(1) // a.go
	if got := m.InsertDir(); got != root {
		t.Fatalf("file row: got %s", got)
	}
}

func TestFileModeCreate(t *testing.T) {
	root := newTestRoot(t)
	m := newTestMode(root)
	_ = m.Reload()

	// In a folded directory: it is unfolded and the new file selected.
	pkg := filepath.Join(root, "pkg")
	p, err := m.Create(pkg, "sub/deeper/new.go")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(pkg, "sub", "deeper", "new.go")
	if p != want {
		t.Fatalf("path: got %s, want %s", p, want)
	}
	if _, err := os.Stat(want); err != nil {
		t.Fatal(err)
	}
	if got := selectedPath(t, m); got != want {
		t.Fatalf("selected: got %s, want %s", got, want)
	}

	// An existing file is not overwritten.
	if err := os.WriteFile(want, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Create(pkg, "sub/deeper/new.go"); err == nil {
		t.Fatal("creating an existing file must fail")
	}
	if b, _ := os.ReadFile(want); string(b) != "keep" {
		t.Fatal("existing file was changed")
	}

	// A name ending with "/" makes a directory.
	d, err := m.Create(root, "newdir/")
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
		t.Fatalf("directory not made: %v", err)
	}

	if _, err := m.Create(root, "  "); err == nil {
		t.Fatal("an empty name must fail")
	}
}

func TestFileModeDeleteToTrash(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		t.Skip("freedesktop trash only")
	}
	root := newTestRoot(t)
	trash := filepath.Join(root, ".git", "Trash") // same file system, hidden from the list
	old := trashHome
	trashHome = func() string { return trash }
	t.Cleanup(func() { trashHome = old })

	m := newTestMode(root)
	_ = m.Reload()
	l := m.List()
	l.Move(2) // a.go
	target := selectedPath(t, m)

	if err := m.Delete(target, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("file still there")
	}
	if _, err := os.Stat(filepath.Join(trash, "files", "a.go")); err != nil {
		t.Fatal(err)
	}
	info, err := os.ReadFile(filepath.Join(trash, "info", "a.go.trashinfo"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(info), "Path="+escapeTrashPath(target)+"\n") {
		t.Fatalf("trashinfo: %s", info)
	}
	// The cursor is on the row that took its place.
	if got := selectedPath(t, m); got != filepath.Join(root, "b.txt") {
		t.Fatalf("selected after delete: %s", got)
	}

	// The same name again gets a number.
	writeFile(t, target)
	if err := m.Delete(target, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(trash, "files", "a.1.go")); err != nil {
		t.Fatal(err)
	}

	// A directory with its contents.
	pkg := filepath.Join(root, "pkg")
	if err := m.Delete(pkg, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(trash, "files", "pkg", "sub", "d.go")); err != nil {
		t.Fatal(err)
	}
}

func TestFileModeDeleteNoTrash(t *testing.T) {
	root := newTestRoot(t)
	old := trashHome
	trashHome = func() string { return "" }
	t.Cleanup(func() { trashHome = old })

	m := newTestMode(root)
	_ = m.Reload()
	target := filepath.Join(root, "b.txt")

	err := m.Delete(target, false)
	if !errors.Is(err, ErrNoTrash) {
		t.Fatalf("want ErrNoTrash, got %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal("file must stay when the trash failed")
	}
	if err := m.Delete(target, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("file still there")
	}

	if err := m.Delete(root, true); err == nil {
		t.Fatal("a root must not be deleted")
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal(err)
	}
}

func TestNumbered(t *testing.T) {
	for _, c := range []struct {
		name string
		i    int
		want string
	}{
		{"a.go", 0, "a.go"},
		{"a.go", 2, "a.2.go"},
		{"Makefile", 1, "Makefile.1"},
		{".bashrc", 1, ".bashrc.1"},
	} {
		if got := numbered(c.name, c.i); got != c.want {
			t.Errorf("numbered(%q, %d) = %q, want %q", c.name, c.i, got, c.want)
		}
	}
}

func TestEscapeTrashPath(t *testing.T) {
	if got := escapeTrashPath("/home/u/a b/日本.txt"); got != "/home/u/a%20b/%E6%97%A5%E6%9C%AC.txt" {
		t.Fatalf("got %s", got)
	}
}
