package explorerleaf

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ErrNoTrash is returned by moveToTrash when there is no trash to move the
// path to (an unsupported OS, or the path is on another file system than the
// trash). The caller may delete the path for good instead.
var ErrNoTrash = errors.New("no trash for this file")

// trashHome is the trash directory; a variable so that the tests can set it.
// It returns "" when there is none.
var trashHome = defaultTrashHome

func defaultTrashHome() string {
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		return filepath.Join(home, ".Trash")
	case "windows", "plan9", "js", "wasip1":
		return ""
	}
	// freedesktop.org Trash specification (Linux, BSD ...).
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" || !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "Trash")
}

// moveToTrash moves path (a file or a directory) to the trash of the user.
// The error wraps ErrNoTrash when the trash cannot take it.
func moveToTrash(path string) error {
	trash := trashHome()
	if trash == "" {
		return ErrNoTrash
	}
	if runtime.GOOS == "darwin" {
		return trashMac(trash, path)
	}
	return trashFreedesktop(trash, path)
}

// trashMac moves path into ~/.Trash, adding a number to the name when one is
// there already. (Finder's "Put Back" needs metadata only Finder writes.)
func trashMac(trash, path string) error {
	if err := os.MkdirAll(trash, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrNoTrash, err)
	}
	base := filepath.Base(path)
	for i := 0; i < 1000; i++ {
		dst := filepath.Join(trash, numbered(base, i))
		if _, err := os.Lstat(dst); err == nil {
			continue
		}
		if err := os.Rename(path, dst); err != nil {
			return fmt.Errorf("%w: %v", ErrNoTrash, err)
		}
		return nil
	}
	return fmt.Errorf("%w: too many files named %s in the trash", ErrNoTrash, base)
}

// trashFreedesktop moves path into $XDG_DATA_HOME/Trash/files and writes the
// .trashinfo file, so that file managers can restore it.
func trashFreedesktop(trash, path string) error {
	files := filepath.Join(trash, "files")
	infos := filepath.Join(trash, "info")
	for _, d := range []string{files, infos} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return fmt.Errorf("%w: %v", ErrNoTrash, err)
		}
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info := "[Trash Info]\nPath=" + escapeTrashPath(abs) +
		"\nDeletionDate=" + time.Now().Format("2006-01-02T15:04:05") + "\n"

	base := filepath.Base(abs)
	for i := 0; i < 1000; i++ {
		name := numbered(base, i)
		infoPath := filepath.Join(infos, name+".trashinfo")
		// The info file is created first and exclusively: it reserves the
		// name (the specification's way to avoid races).
		f, err := os.OpenFile(infoPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrNoTrash, err)
		}
		_, werr := f.WriteString(info)
		cerr := f.Close()
		if werr == nil {
			werr = cerr
		}
		if werr != nil {
			os.Remove(infoPath)
			return fmt.Errorf("%w: %v", ErrNoTrash, werr)
		}
		dst := filepath.Join(files, name)
		if _, err := os.Lstat(dst); err == nil {
			os.Remove(infoPath) // a left-over without info: try the next name
			continue
		}
		if err := os.Rename(abs, dst); err != nil {
			os.Remove(infoPath)
			// Mostly EXDEV: the file is on another file system.
			return fmt.Errorf("%w: %v", ErrNoTrash, err)
		}
		return nil
	}
	return fmt.Errorf("%w: too many files named %s in the trash", ErrNoTrash, base)
}

// numbered returns name for i == 0, otherwise "stem.i.ext".
func numbered(name string, i int) string {
	if i == 0 {
		return name
	}
	ext := filepath.Ext(name)
	if ext == name { // ".bashrc"
		ext = ""
	}
	return strings.TrimSuffix(name, ext) + "." + strconv.Itoa(i) + ext
}

// escapeTrashPath percent-encodes path as the Path key of a .trashinfo file
// wants it (RFC 2396, "/" kept).
func escapeTrashPath(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}
