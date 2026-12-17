package explorerleaf

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/theme"
)

// Git status marks of the file list, as VS Code shows them:
//
//	M modified   A added (staged)   D deleted   R renamed
//	U untracked  ! conflict
//
// A directory shows "*" in the color of the strongest status below it.
//
// The files and directories that git ignores (.gitignore, .git/info/exclude,
// core.excludesFile) are drawn in theme.ColorExplorerGitIgnored, and so is
// everything under an ignored directory.

const gitCommandLimit = 3 * time.Second

var (
	gitColorModified  = tcell.NewRGBColor(224, 168, 56)
	gitColorAdded     = tcell.NewRGBColor(88, 166, 88)
	gitColorUntracked = tcell.NewRGBColor(115, 201, 145)
	gitColorDeleted   = tcell.NewRGBColor(214, 80, 80)
	gitColorRenamed   = tcell.NewRGBColor(80, 170, 190)
	gitColorConflict  = tcell.NewRGBColor(230, 60, 60)
)

// gitPriority orders the statuses for the mark of a directory. Bigger wins.
func gitPriority(c byte) int {
	switch c {
	case '!':
		return 6
	case 'M':
		return 5
	case 'D':
		return 4
	case 'A':
		return 3
	case 'R':
		return 2
	case 'U':
		return 1
	}
	return 0
}

func gitColor(c byte) tcell.Color {
	switch c {
	case 'M':
		return gitColorModified
	case 'A':
		return gitColorAdded
	case 'U':
		return gitColorUntracked
	case 'D':
		return gitColorDeleted
	case 'R':
		return gitColorRenamed
	case '!':
		return gitColorConflict
	}
	return tcell.ColorDefault
}

// gitRootStatus is the status of the files under one listed directory.
// Keys are slash separated paths relative to that directory.
type gitRootStatus struct {
	root  string
	files map[string]byte
	dirs  map[string]byte
	// xy are the two columns of the porcelain format of the files with a
	// status: X the index (staged), Y the work tree (not staged).
	xy map[string][2]byte

	// ignored are the ignored files and directories (directories without
	// the "/" of git); what is under an ignored directory is ignored too.
	// allIgnored: the listed directory itself is in an ignored directory.
	ignored    map[string]bool
	allIgnored bool
}

// isIgnored reports whether rel (slash separated, relative to the listed
// directory; "" for itself) is ignored by git, or is under an ignored
// directory.
func (r *gitRootStatus) isIgnored(rel string) bool {
	if r.allIgnored {
		return true
	}
	if len(r.ignored) == 0 {
		return false
	}
	for p := rel; p != ""; p = parentSlash(p) {
		if r.ignored[p] {
			return true
		}
	}
	return false
}

// gitStatuses is the status of all listed directories. A nil value means no
// marks.
type gitStatuses []*gitRootStatus

// find returns the status of the listed directory that path is in, and
// path relative to it (slash separated; "" for the directory itself).
func (g gitStatuses) find(path string) (*gitRootStatus, string) {
	for _, r := range g {
		rel, err := filepath.Rel(r.root, path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			rel = ""
		}
		return r, rel
	}
	return nil, ""
}

// of returns the status mark of path, or 0.
func (g gitStatuses) of(path string, isDir bool) byte {
	r, rel := g.find(path)
	if r == nil {
		return 0
	}
	if isDir {
		return r.dirs[rel]
	}
	return r.files[rel]
}

// xyOf returns the two columns of the porcelain format of path (a file):
// X the index, Y the work tree. ok is false when it has no status.
func (g gitStatuses) xyOf(path string) (xy [2]byte, ok bool) {
	r, rel := g.find(path)
	if r == nil {
		return xy, false
	}
	xy, ok = r.xy[rel]
	return xy, ok
}

// gitStaged reports whether xy has a change in the index.
func gitStaged(xy [2]byte) bool {
	x := xy[0]
	return x != ' ' && x != '?' && x != '!'
}

// gitUnstaged reports whether xy has a change in the work tree that is not
// in the index; an untracked file is one.
func gitUnstaged(xy [2]byte) bool {
	y := xy[1]
	return y != ' ' && y != '!'
}

// deletedFile is a file that git shows as deleted (D), under a listed
// directory: root is that directory, rel the path relative to it (slash
// separated).
type deletedFile struct {
	root, rel string
}

// deleted lists the files with the status D (deleted in the work tree or
// in the index). Whether they are still on disk is the caller's business.
func (g gitStatuses) deleted() []deletedFile {
	var out []deletedFile
	for _, r := range g {
		for rel, c := range r.files {
			if c == 'D' {
				out = append(out, deletedFile{root: r.root, rel: rel})
			}
		}
	}
	return out
}

// ignored reports whether git ignores path.
func (g gitStatuses) ignored(path string) bool {
	r, rel := g.find(path)
	return r != nil && r.isIgnored(rel)
}

// mark fills the badge of an item, and its color when git ignores it.
func (g gitStatuses) mark(it *Item, path string, isDir bool) {
	if g.ignored(path) {
		it.Color = theme.ColorExplorerGitIgnored
	}
	c := g.of(path, isDir)
	if c == 0 {
		return
	}
	it.Badge = string(c)
	if isDir {
		it.Badge = "*"
	}
	it.BadgeColor = gitColor(c)
}

// gitRun runs git in dir and returns its standard output.
func gitRun(dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitCommandLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_OPTIONAL_LOCKS=0",  // do not touch the index
		"GIT_TERMINAL_PROMPT=0", // never ask for a password: fail
	)
	detachFromTerminal(cmd) // not in the terminal of ge
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// gitLoader reads the git statuses of a list on another goroutine, so that
// a reload does not hold the UI while git runs. start and take are called on
// the UI goroutine; the result of the last start only is kept, and the screen
// is drawn again when it is ready (the explorer's Draw calls Refresh, which
// takes it).
type gitLoader struct {
	mu   sync.Mutex
	seq  uint64      // the last load started
	pub  uint64      // the load res comes from
	seen uint64      // the load taken last
	res  gitStatuses // the result of load pub
}

// start begins reading the statuses of roots.
func (l *gitLoader) start(roots []string) {
	l.mu.Lock()
	l.seq++
	seq := l.seq
	l.mu.Unlock()
	go func() {
		res := loadGitStatuses(roots)
		l.mu.Lock()
		if seq < l.seq || seq <= l.pub {
			l.mu.Unlock() // a later load was started: it gives the marks
			return
		}
		l.pub, l.res = seq, res
		l.mu.Unlock()
		gitLoaded()
	}()
}

// take returns the statuses read last, once: ok is false when there are no
// new ones since the last take.
func (l *gitLoader) take() (gitStatuses, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pub == l.seen {
		return nil, false
	}
	l.seen = l.pub
	return l.res, true
}

// gitLoaded makes the screen be drawn again with the new marks. A variable
// so that the tests need no screen.
var gitLoaded = func() {
	screen.ForceRedraw()
	// Dropped when the queue is full: the events in it are drawn anyway.
	screen.Get().Post(tcell.NewEventInterrupt(gitLoadedMarker))
}

// gitLoadedMarker is the data of the EventInterrupt that wakes the main loop
// when the git marks of an explorer are read.
const gitLoadedMarker = "ge-explorer-git"

// loadGitStatuses reads the status of every root. A root that is not in a
// repository, or an environment without git, gives no marks for it.
func loadGitStatuses(roots []string) gitStatuses {
	var all gitStatuses
	for _, root := range roots {
		if r := loadGitRootStatus(root); r != nil {
			all = append(all, r)
		}
	}
	return all
}

func loadGitRootStatus(root string) *gitRootStatus {
	top, err := gitRun(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil
	}
	topDir := strings.TrimRight(string(top), "\r\n")
	// --ignored=matching lists an ignored directory, not what is in it
	// (node_modules stays one line). A git older than 2.16 does not know it:
	// the status is then read without the ignored files.
	out, err := gitRun(topDir, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored=matching")
	if err != nil {
		out, err = gitRun(topDir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
		if err != nil {
			return nil
		}
	}

	// Paths of git are relative to the top of the repository, and the real
	// path of it; the listed directory may be reached through a symbolic link.
	realRoot := root
	if p, err := filepath.EvalSymlinks(root); err == nil {
		realRoot = p
	}
	return parseGitStatus(out, topDir, realRoot, root)
}

// parseGitStatus reads the output of `git status --porcelain=v1 -z`.
// topDir is the top of the repository, realRoot the listed directory without
// symbolic links, and root the listed directory as it is shown.
func parseGitStatus(out []byte, topDir, realRoot, root string) *gitRootStatus {
	st := &gitRootStatus{root: root, files: map[string]byte{}, dirs: map[string]byte{}, xy: map[string][2]byte{}, ignored: map[string]bool{}}

	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		x, y, path := f[0], f[1], f[3:]
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			i++ // the next field is the old name
		}
		if x == '!' && y == '!' {
			st.addIgnored(path, topDir, realRoot)
			continue
		}
		c := gitStatusLetter(x, y)
		if c == 0 {
			continue
		}

		rel, err := filepath.Rel(realRoot, filepath.Join(topDir, filepath.FromSlash(path)))
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue // outside the listed directory
		}
		rel = filepath.ToSlash(rel)
		st.files[rel] = c
		st.xy[rel] = [2]byte{x, y}
		for d := parentSlash(rel); ; d = parentSlash(d) {
			if gitPriority(c) > gitPriority(st.dirs[d]) {
				st.dirs[d] = c
			}
			if d == "" {
				break
			}
		}
	}
	return st
}

// addIgnored records an ignored path of git ("dir/" for a directory),
// relative to the top of the repository.
func (st *gitRootStatus) addIgnored(path, topDir, realRoot string) {
	path = strings.TrimSuffix(path, "/")
	abs := filepath.Join(topDir, filepath.FromSlash(path))
	rel, err := filepath.Rel(realRoot, abs)
	if err != nil {
		return
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		// Outside: the listed directory may be under it.
		if in, err := filepath.Rel(abs, realRoot); err == nil &&
			in != ".." && !strings.HasPrefix(in, ".."+string(filepath.Separator)) {
			st.allIgnored = true
		}
		return
	}
	if rel = filepath.ToSlash(rel); rel == "." {
		st.allIgnored = true
		return
	}
	st.ignored[rel] = true
}

// parentSlash returns the directory part of a slash separated path ("" for
// the top).
func parentSlash(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

// gitStatusLetter turns the two columns of the porcelain format into the one
// letter shown (0: nothing to show).
func gitStatusLetter(x, y byte) byte {
	switch {
	case x == '?' && y == '?':
		return 'U'
	case x == '!' && y == '!':
		return 0 // ignored
	case x == 'U' || y == 'U' || (x == 'A' && y == 'A') || (x == 'D' && y == 'D'):
		return '!'
	case x == 'A' || x == 'C':
		return 'A'
	case x == 'R' || y == 'R':
		return 'R'
	case x == 'D' || y == 'D':
		return 'D'
	case x == 'M' || y == 'M' || x == 'T' || y == 'T':
		return 'M'
	}
	return 0
}
