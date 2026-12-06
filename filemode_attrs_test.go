package explorerleaf

import (
	"reflect"
	"strings"
	"testing"
)

func testAttrMode() *FileMode {
	st := parseGitStatus([]byte(
		" M src/a.go\x00?? src/new.go\x00A  b.go\x00!! build/\x00"),
		"/r", "/r", "/r")
	m := NewFileMode(nil, nil)
	m.git = gitStatuses{st}
	return m
}

func attrItems() []Item {
	mk := func(p string, dir bool) Item {
		t := p[len("/r/"):]
		if dir {
			t += "/"
		}
		return Item{Key: p, Text: t, Data: fileEntry{Path: p, IsDir: dir}}
	}
	return []Item{
		mk("/r/src", true),
		mk("/r/src/a.go", false),
		mk("/r/src/new.go", false),
		mk("/r/src/same.go", false),
		mk("/r/b.go", false),
		mk("/r/build", true),
		mk("/r/build/out.bin", false),
	}
}

func attrShown(l *List) []string {
	var out []string
	for _, ii := range l.view {
		out = append(out, l.items[ii].Text)
	}
	return out
}

func TestFileAttrs(t *testing.T) {
	m := testAttrMode()
	var l List
	l.SetAttrFilter(m)
	l.SetItems(attrItems())

	cases := []struct {
		filter string
		want   []string
	}{
		{"go", []string{"src/a.go", "src/new.go", "src/same.go", "b.go"}},
		{"|modified", []string{"src/a.go"}},
		{"|m", []string{"src/a.go"}},
		{"|m,u", []string{"src/a.go", "src/new.go"}},
		{"|changed", []string{"src/a.go", "src/new.go", "b.go"}},
		{"src |changed", []string{"src/a.go", "src/new.go"}},
		{"|m |u", nil},
		{"|dir", []string{"src/", "build/"}},
		{"|dir |changed", []string{"src/"}},
		{"|ignored", []string{"build/out.bin"}},
		{"|file a", []string{"src/a.go", "src/same.go"}},
		{"|", []string{"src/a.go", "src/new.go", "src/same.go", "b.go", "build/out.bin"}},
		{"|modifed go", []string{"src/a.go", "src/new.go", "src/same.go", "b.go"}},
	}
	for _, c := range cases {
		l.SetFilter(c.filter)
		if got := attrShown(&l); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %v, want %v", c.filter, got, c.want)
		}
	}
	l.SetFilter("|modifed |m,zz")
	if got := l.UnknownAttrs(); !reflect.DeepEqual(got, []string{"modifed", "zz"}) {
		t.Errorf("unknown = %v", got)
	}
}

func TestNoAttrFilter(t *testing.T) {
	// A mode without AttrFilter: "|" terms are unknown and ignored.
	var l List
	l.SetItems([]Item{{Text: "a.go"}, {Text: "b.txt"}})
	l.SetFilter("|m go")
	if got := attrShown(&l); !reflect.DeepEqual(got, []string{"a.go"}) {
		t.Errorf("got %v", got)
	}
}

func TestHostAttr(t *testing.T) {
	RegisterFileAttr("testopen", "test open", func(path string) bool { return path == "/r/src/same.go" }, "to")
	m := testAttrMode()
	var l List
	l.SetAttrFilter(m)
	l.SetItems(attrItems())
	for _, f := range []string{"|testopen", "|to", "|to,m"} {
		l.SetFilter(f)
		want := []string{"src/same.go"}
		if f == "|to,m" {
			want = []string{"src/a.go", "src/same.go"}
		}
		if got := attrShown(&l); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v, want %v", f, got, want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("taking a name of the mode did not panic")
		}
	}()
	RegisterFileAttr("m", "", func(string) bool { return true })
}

func TestGitIndexAttrs(t *testing.T) {
	st := parseGitStatus([]byte(
		"M  staged.go\x00 M work.go\x00MM both.go\x00?? new.go\x00 D gone.go\x00D  removed.go\x00"),
		"/r", "/r", "/r")
	m := NewFileMode(nil, nil)
	m.git = gitStatuses{st}
	mk := func(name string, deleted bool) Item {
		return Item{Text: name, Data: fileEntry{Path: "/r/" + name, Deleted: deleted}}
	}
	var l List
	l.SetAttrFilter(m)
	l.SetItems([]Item{
		mk("staged.go", false), mk("work.go", false), mk("both.go", false),
		mk("new.go", false), mk("clean.go", false),
		mk("gone.go", true), mk("removed.go", true),
	})
	cases := []struct {
		filter string
		want   []string
	}{
		{"|staged", []string{"staged.go", "both.go", "removed.go"}},
		{"|s", []string{"staged.go", "both.go", "removed.go"}},
		{"|unstaged", []string{"work.go", "both.go", "new.go", "gone.go"}},
		{"|deleted", []string{"gone.go", "removed.go"}},
		{"go", []string{"staged.go", "work.go", "both.go", "new.go", "clean.go"}},
		{"|changed", []string{"staged.go", "work.go", "both.go", "new.go", "gone.go", "removed.go"}},
	}
	for _, c := range cases {
		l.SetFilter(c.filter)
		if got := attrShown(&l); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %v, want %v", c.filter, got, c.want)
		}
	}
}

func TestAttrHelp(t *testing.T) {
	m := testAttrMode()
	cases := []struct{ prefix, want string }{
		{"m", "|modified (|m): git: modified"},
		{"modified", "|modified (|m): git: modified"},
		{"st", "|staged (|s): git: a change in the index"},
		{"un", "|untracked: git: untracked  |unstaged: git: a change in the work tree"},
		{"zz", "Unknown attribute: |zz"},
	}
	for _, c := range cases {
		if got := m.AttrHelp(c.prefix); got != c.want {
			t.Errorf("AttrHelp(%q) = %q, want %q", c.prefix, got, c.want)
		}
	}
	if got := m.AttrHelp(""); !strings.HasPrefix(got, "|m modified  |a added  |u untracked") ||
		!strings.HasSuffix(got, "(terms: AND, a,b: OR)") {
		t.Errorf("AttrHelp(\"\") = %q", got)
	}
}

func TestAttrPrefix(t *testing.T) {
	cases := []struct {
		filter string
		prefix string
		ok     bool
	}{
		{"|", "", true},
		{"|Mo", "mo", true},
		{"src |m,", "", true},
		{"src |m,un", "un", true},
		{"|m ", "", false},
		{"src", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		p, ok := attrPrefix(c.filter)
		if p != c.prefix || ok != c.ok {
			t.Errorf("attrPrefix(%q) = %q, %v; want %q, %v", c.filter, p, ok, c.prefix, c.ok)
		}
	}
}
