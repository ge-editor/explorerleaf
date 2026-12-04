package explorerleaf

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseGitStatus(t *testing.T) {
	// M  staged modify, " M" worktree modify, ?? untracked, A  added,
	// R  renamed (the old name follows), UU conflict, " D" deleted.
	out := []byte(" M a.go\x00" +
		"M  pkg/b.go\x00" +
		"?? pkg/sub/new.txt\x00" +
		"A  added.go\x00" +
		"R  moved.go\x00old.go\x00" +
		"UU conflict.go\x00" +
		" D gone.go\x00" +
		"!! ignored.log\x00")

	st := parseGitStatus(out, "/repo", "/repo", "/repo")
	want := map[string]byte{
		"a.go":            'M',
		"pkg/b.go":        'M',
		"pkg/sub/new.txt": 'U',
		"added.go":        'A',
		"moved.go":        'R',
		"conflict.go":     '!',
		"gone.go":         'D',
	}
	if len(st.files) != len(want) {
		t.Fatalf("files = %v", st.files)
	}
	for p, c := range want {
		if st.files[p] != c {
			t.Errorf("%s = %q, want %q", p, st.files[p], c)
		}
	}

	// A directory takes the strongest status below it.
	if got := st.dirs["pkg"]; got != 'M' {
		t.Errorf("pkg = %q, want M", got)
	}
	if got := st.dirs["pkg/sub"]; got != 'U' {
		t.Errorf("pkg/sub = %q, want U", got)
	}
	if got := st.dirs[""]; got != '!' {
		t.Errorf("root = %q, want !", got)
	}
}

func TestParseGitStatusSubdirectoryRoot(t *testing.T) {
	// The listed directory is a subdirectory of the repository.
	out := []byte(" M cmd/main.go\x00 M README.md\x00")
	st := parseGitStatus(out, "/repo", "/repo/cmd", "/repo/cmd")
	if len(st.files) != 1 || st.files["main.go"] != 'M' {
		t.Fatalf("files = %v", st.files)
	}

	g := gitStatuses{st}
	if c := g.of("/repo/cmd/main.go", false); c != 'M' {
		t.Errorf("of = %q", c)
	}
	if c := g.of("/repo/other/x.go", false); c != 0 {
		t.Errorf("outside = %q", c)
	}
}

func TestGitMarkItem(t *testing.T) {
	st := parseGitStatus([]byte(" M a.go\x00"), "/r", "/r", "/r")
	g := gitStatuses{st}

	var f, d Item
	g.mark(&f, "/r/a.go", false)
	g.mark(&d, "/r", true)
	if f.Badge != "M" || d.Badge != "*" {
		t.Fatalf("badges = %q, %q", f.Badge, d.Badge)
	}

	var none Item
	g.mark(&none, "/r/clean.go", false)
	if none.Badge != "" {
		t.Fatalf("clean file has badge %q", none.Badge)
	}
}

func TestParseGitStatusIgnored(t *testing.T) {
	out := []byte("!! ignored.log\x00" +
		"!! build/\x00" +
		"!! pkg/cache/\x00" +
		" M pkg/a.go\x00")
	st := parseGitStatus(out, "/repo", "/repo", "/repo")
	g := gitStatuses{st}

	for _, p := range []string{"/repo/ignored.log", "/repo/build", "/repo/build/x.o", "/repo/build/sub/y", "/repo/pkg/cache/z"} {
		if !g.ignored(p) {
			t.Errorf("%s is not ignored", p)
		}
	}
	for _, p := range []string{"/repo/pkg", "/repo/pkg/a.go", "/repo/buildx", "/repo/ignored.log2", "/other/build"} {
		if g.ignored(p) {
			t.Errorf("%s is ignored", p)
		}
	}
	if len(st.files) != 1 {
		t.Errorf("an ignored path has a mark: %v", st.files)
	}

	var it Item
	g.mark(&it, "/repo/build/x.o", false)
	if it.Color == 0 || it.Badge != "" {
		t.Errorf("mark of an ignored file: %+v", it)
	}

	// The listed directory is in an ignored directory (or is one).
	st = parseGitStatus([]byte("!! build/\x00"), "/repo", "/repo/build/out", "/repo/build/out")
	if !(gitStatuses{st}).ignored("/repo/build/out/a") {
		t.Error("under an ignored listed directory")
	}
	st = parseGitStatus([]byte("!! build/\x00"), "/repo", "/repo/build", "/repo/build")
	if !(gitStatuses{st}).ignored("/repo/build/a") {
		t.Error("in an ignored listed directory")
	}
	st = parseGitStatus([]byte("!! build/\x00"), "/repo", "/repo/src", "/repo/src")
	if (gitStatuses{st}).ignored("/repo/src/a") {
		t.Error("a sibling of an ignored directory")
	}
}

func TestLoadGitRootStatusIgnored(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	write := func(rel, text string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(text), 0o644)
	}
	write(".gitignore", "*.log\nnode_modules/\n")
	write("a.go", "package a\n")
	write("debug.log", "x\n")
	write("node_modules/m/index.js", "x\n")
	write("src/b.log", "x\n")

	st := loadGitRootStatus(dir)
	if st == nil {
		t.Fatal("no status")
	}
	g := gitStatuses{st}
	for _, rel := range []string{"debug.log", "node_modules", "node_modules/m/index.js", "src/b.log"} {
		if !g.ignored(filepath.Join(dir, filepath.FromSlash(rel))) {
			t.Errorf("%s is not ignored (%v)", rel, st.ignored)
		}
	}
	for _, rel := range []string{"a.go", "src", ".gitignore"} {
		if g.ignored(filepath.Join(dir, filepath.FromSlash(rel))) {
			t.Errorf("%s is ignored", rel)
		}
	}
	if st.files["a.go"] != 'U' {
		t.Errorf("a.go = %q", st.files["a.go"])
	}
}
