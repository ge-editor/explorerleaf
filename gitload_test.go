package explorerleaf

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The tests have no screen to wake up (gitLoaded); it is set before any
// test starts a load.
func TestMain(m *testing.M) {
	gitLoaded = func() {}
	os.Exit(m.Run())
}

// Reload does not wait for git: the marks come with a later Refresh (the
// draw), and the screen is told to draw again when they are read.
func TestReloadReadsGitStatusesInBackground(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init: %v %s", err, out)
	}
	writeFile(t, filepath.Join(root, "new.txt")) // untracked: "U"

	m := newTestMode(root)
	if err := m.Reload(); err != nil {
		t.Fatal(err)
	}
	badgeOf := func() string {
		for _, it := range m.List().items {
			if fe, ok := it.Data.(fileEntry); ok && fe.Path == filepath.Join(root, "new.txt") {
				return it.Badge
			}
		}
		return ""
	}
	deadline := time.Now().Add(10 * time.Second)
	for badgeOf() == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		m.Refresh() // what the draw does
	}
	if got := badgeOf(); got != "U" {
		t.Fatalf("badge of new.txt = %q, want U", got)
	}
	// Taken once: the next Refresh does not make the list again.
	if _, ok := m.gitLd.take(); ok {
		t.Fatal("the same marks were taken twice")
	}
}
