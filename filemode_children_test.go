package explorerleaf

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestListParentRows(t *testing.T) {
	var l List
	l.SetItems([]Item{
		{Key: "b", Text: "pkg/beta.go"},
		{Key: "b1", Text: "9: alpha", Parent: "b"},
		{Key: "a", Text: "pkg/alpha.go"},
		{Key: "a1", Text: "1: zzz", Parent: "a"},
		{Key: "a2", Text: "2: zzz", Parent: "a"},
	})
	cases := []struct {
		filter string
		want   []string
	}{
		{"", []string{"b", "b1", "a", "a1", "a2"}},
		// The rows follow their parent; their own text is not matched.
		{"beta", []string{"b", "b1"}},
		{"zzz", nil},
		// A better match of the parent comes first, with its rows.
		{"a", []string{"a", "a1", "a2", "b", "b1"}},
	}
	for _, c := range cases {
		l.SetFilter(c.filter)
		var got []string
		for _, ii := range l.view {
			got = append(got, l.items[ii].Key)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %v, want %v", c.filter, got, c.want)
		}
	}
}

// testChildren is the data of the attribute "testerr" of the tests.
var testChildren = struct {
	rows    map[string][]AttrChild
	version uint64
}{}

func init() {
	RegisterFileAttr("testerr", "test errors", func(path string) bool {
		return len(testChildren.rows[path]) > 0
	}, "te")
	RegisterFileAttrChildren("testerr", func() map[string][]AttrChild {
		return testChildren.rows
	}, func() uint64 { return testChildren.version })
}

func childDisplays(l *List) []string {
	var out []string
	for _, ii := range l.view {
		out = append(out, strings.TrimRight(l.items[ii].display(), " "))
	}
	return out
}

func TestFileModeChildRows(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"a.go", "b.go", "c.go"} {
		if err := os.WriteFile(filepath.Join(root, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, b := filepath.Join(root, "a.go"), filepath.Join(root, "b.go")
	testChildren.rows = map[string][]AttrChild{
		a: {
			{Key: "1", Line: 3, Col: 5, Text: "\tx := foo(", Message: "syntax error", Badge: "E"},
			{Key: "2", Line: 9, Col: 1, Text: "return nil", Message: "unused", Badge: "W"},
		},
		b: {{Key: "1", Line: 1, Col: 1, Text: "package b", Message: "bad", Badge: "E"}},
	}
	testChildren.version = 1
	defer func() { testChildren.rows = nil }()

	m := NewFileMode(fixedRoots(root), nil)
	m.noGit = true
	if err := m.Reload(); err != nil {
		t.Fatal(err)
	}
	l := m.List()

	m.SetFilter("|te")
	want := []string{
		"- a.go  (E1 W1)",
		"      3: x := foo(",
		"      9: return nil",
		"- b.go  (E1)",
		"      1: package b",
	}
	if got := childDisplays(l); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows:\n got %q\nwant %q", got, want)
	}

	// Enter on a row opens the file at its place, and the echo line has
	// its message.
	l.Home()
	l.Move(1)
	it, _ := l.Selected()
	act := m.Activate(it)
	if act.Open == nil || *act.Open != (Target{Path: a, Line: 3, Col: 5}) {
		t.Errorf("open = %+v", act.Open)
	}
	if got := m.Describe(it); got != "syntax error" {
		t.Errorf("describe = %q", got)
	}

	// Enter on a file folds and unfolds it.
	l.Home()
	it, _ = l.Selected()
	if act := m.Activate(it); act.Open != nil {
		t.Errorf("a file with rows was opened: %+v", act.Open)
	}
	want = []string{"+ a.go  (E1 W1)", "- b.go  (E1)", "      1: package b"}
	if got := childDisplays(l); !reflect.DeepEqual(got, want) {
		t.Errorf("folded:\n got %q\nwant %q", got, want)
	}
	it, _ = l.Selected()
	m.Activate(it)
	if got := l.Len(); got != 5 {
		t.Errorf("unfolded: %d rows", got)
	}

	// A text term narrows the files; the rows of a file that stays follow.
	m.SetFilter("|te b.go")
	want = []string{"- b.go  (E1)", "      1: package b"}
	if got := childDisplays(l); !reflect.DeepEqual(got, want) {
		t.Errorf("|te b.go:\n got %q\nwant %q", got, want)
	}

	// New data shows on the next Refresh; the cursor stays on its row.
	m.SetFilter("|te")
	l.Home()
	l.Move(4) // b.go line 1
	testChildren.rows[b] = append([]AttrChild{{Key: "0", Line: 1, Col: 1, Text: "x", Badge: "W"}}, testChildren.rows[b]...)
	m.Refresh()
	if got := l.Len(); got != 5 {
		t.Errorf("refreshed without a new version: %d rows", got)
	}
	testChildren.version++
	m.Refresh()
	if got := l.Len(); got != 6 {
		t.Errorf("not refreshed: %d rows", got)
	}
	if it, _ := l.Selected(); it.Key != childKey(b, "1") {
		t.Errorf("cursor on %q", it.Key)
	}

	// Without the attribute the rows go away and a file opens on Enter.
	m.SetFilter("go")
	want = []string{"a.go", "b.go", "c.go"}
	if got := childDisplays(l); !reflect.DeepEqual(got, want) {
		t.Errorf("go:\n got %q\nwant %q", got, want)
	}
	l.Home()
	it, _ = l.Selected()
	if act := m.Activate(it); act.Open == nil || act.Open.Path != a {
		t.Errorf("open = %+v", act.Open)
	}
}

func TestChildAttrsOf(t *testing.T) {
	cases := map[string][]string{
		"":            nil,
		"go":          nil,
		"|m":          nil,
		"|te":         {"testerr"},
		"x |m,te |te": {"testerr"},
		"|TestErr":    {"testerr"},
	}
	for f, want := range cases {
		if got := childAttrsOf(f); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v, want %v", f, got, want)
		}
	}
}
