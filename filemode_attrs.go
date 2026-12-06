package explorerleaf

import (
	"sort"
	"strings"
)

// The attribute terms of the filter of the Files mode. A term that starts
// with "|" selects rows by what they are instead of by their path; terms
// are combined with AND, and names separated by "," in one term with OR:
//
//	|modified        files that git shows as modified
//	|m,u             modified or untracked
//	ui |changed      files with a git status whose path has "ui"
//	|dir             directories (a filter lists only files otherwise)
//	|deleted         files that git shows as deleted (listed for the
//	                 attribute terms only: they are not on disk)
//	|staged          files with a change in the index
//	|unstaged        files with a change in the work tree (untracked too)
//
// The git names look at the files: a directory has the status of what is
// below it, which "|dir |changed" selects.
//
// The host adds the attributes that it knows (the buffers of the editor:
// "|open", "|dirty") with RegisterFileAttr.

// fileAttrs maps every name of an attribute (and its short name) to the
// attribute.
var fileAttrs = map[string]string{
	"modified":  "modified",
	"m":         "modified",
	"added":     "added",
	"a":         "added",
	"untracked": "untracked",
	"u":         "untracked",
	"renamed":   "renamed",
	"r":         "renamed",
	"conflict":  "conflict",
	"c":         "conflict",
	"changed":   "changed",
	"g":         "changed",
	"deleted":   "deleted",
	"staged":    "staged",
	"s":         "staged",
	"unstaged":  "unstaged",
	"ignored":   "ignored",
	"dir":       "dir",
	"file":      "file",
}

// fileAttrOrder is the order of the attributes in the help (AttrHelp); the
// host's follow in the order they are registered.
var fileAttrOrder = []string{
	"modified", "added", "untracked", "renamed", "deleted", "conflict",
	"changed", "staged", "unstaged", "ignored", "file", "dir",
}

// fileAttrDescs describe the attributes for the help.
var fileAttrDescs = map[string]string{
	"modified":  "git: modified",
	"added":     "git: added",
	"untracked": "git: untracked",
	"renamed":   "git: renamed",
	"deleted":   "git: deleted (not on disk)",
	"conflict":  "git: conflict",
	"changed":   "git: any status",
	"staged":    "git: a change in the index",
	"unstaged":  "git: a change in the work tree",
	"ignored":   "ignored by git",
	"file":      "files",
	"dir":       "directories",
}

// fileAttrLetters are the git status letters of the attributes (see
// gitStatusLetter).
var fileAttrLetters = map[string]byte{
	"modified":  'M',
	"added":     'A',
	"untracked": 'U',
	"renamed":   'R',
	"conflict":  '!',
	"deleted":   'D',
}

// hostAttrs are the attributes registered by the host (RegisterFileAttr).
var hostAttrs = map[string]func(path string) bool{}

// RegisterFileAttr adds an attribute of the Files mode that the host knows,
// such as "open" for the files open in the editor. desc is its text in the
// help (AttrHelp). has is asked for the files of the list (absolute paths;
// never for directories) on the UI goroutine, for every row while the filter
// has the term, so it should be cheap. aliases are other names of it ("o").
// A name of the mode itself cannot be replaced. Call it at init.
func RegisterFileAttr(name, desc string, has func(path string) bool, aliases ...string) {
	for _, n := range append([]string{name}, aliases...) {
		if a, ok := fileAttrs[n]; ok && hostAttrs[a] == nil {
			panic("explorerleaf: the attribute name is taken: " + n)
		}
	}
	if _, ok := hostAttrs[name]; !ok {
		fileAttrOrder = append(fileAttrOrder, name)
	}
	fileAttrDescs[name] = desc
	hostAttrs[name] = has
	fileAttrs[name] = name
	for _, a := range aliases {
		fileAttrs[a] = name
	}
}

var (
	_ AttrFilter = (*FileMode)(nil)
	_ AttrHelper = (*FileMode)(nil)
)

// attrAliases are the short names of attr, in the order of their length.
func attrAliases(attr string) []string {
	var out []string
	for n, a := range fileAttrs {
		if a == attr && n != attr {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) < len(out[j])
		}
		return out[i] < out[j]
	})
	return out
}

// AttrHelp implements AttrHelper. prefix is the name being typed after "|"
// (lower case, "" right after the "|" or a ","):
//
//   - "": every attribute by its short name, and how terms combine
//   - a prefix of several: those, with their texts
//   - one attribute (its name or a short name typed, or the only one the
//     prefix leaves): its names and text
//   - none: that the name is unknown
func (m *FileMode) AttrHelp(prefix string) string {
	if a, ok := fileAttrs[prefix]; ok && prefix != "" {
		return attrHelpOne(a)
	}
	var hits []string
	for _, a := range fileAttrOrder {
		if prefix == "" || strings.HasPrefix(a, prefix) || hasAliasPrefix(a, prefix) {
			hits = append(hits, a)
		}
	}
	switch {
	case len(hits) == 0:
		return "Unknown attribute: |" + prefix
	case len(hits) == 1:
		return attrHelpOne(hits[0])
	case prefix == "":
		parts := make([]string, len(hits))
		for i, a := range hits {
			parts[i] = "|" + attrShortest(a) + " " + a
		}
		return strings.Join(parts, "  ") + "   (terms: AND, a,b: OR)"
	}
	parts := make([]string, len(hits))
	for i, a := range hits {
		parts[i] = "|" + a + ": " + fileAttrDescs[a]
	}
	return strings.Join(parts, "  ")
}

// attrHelpOne is the help of one attribute: "|modified (|m): git: modified".
func attrHelpOne(a string) string {
	s := "|" + a
	if al := attrAliases(a); len(al) > 0 {
		s += " (|" + strings.Join(al, ", |") + ")"
	}
	return s + ": " + fileAttrDescs[a]
}

// attrShortest is the shortest name of a.
func attrShortest(a string) string {
	if al := attrAliases(a); len(al) > 0 && len(al[0]) < len(a) {
		return al[0]
	}
	return a
}

// hasAliasPrefix reports whether a short name of a starts with prefix.
func hasAliasPrefix(a, prefix string) bool {
	for _, al := range attrAliases(a) {
		if strings.HasPrefix(al, prefix) {
			return true
		}
	}
	return false
}

// KnownAttr implements AttrFilter.
func (m *FileMode) KnownAttr(name string) bool {
	_, ok := fileAttrs[name]
	return ok
}

// MatchAttrs implements AttrFilter. A directory is shown only when a group
// asks for "dir": the list of a filter is a list of files otherwise.
func (m *FileMode) MatchAttrs(it Item, groups [][]string) bool {
	fe, ok := it.Data.(fileEntry)
	if !ok {
		return true
	}
	if fe.IsDir && !wantsDirs(groups) {
		return false
	}
	if fe.Deleted && len(groups) == 0 {
		return false // a text search looks at the files on disk
	}
	for _, g := range groups {
		if !m.matchAny(fe, g) {
			return false
		}
	}
	return true
}

// wantsDirs reports whether one of groups has "dir".
func wantsDirs(groups [][]string) bool {
	for _, g := range groups {
		for _, name := range g {
			if fileAttrs[name] == "dir" {
				return true
			}
		}
	}
	return false
}

// matchAny reports whether fe has one of the attributes of names.
func (m *FileMode) matchAny(fe fileEntry, names []string) bool {
	for _, name := range names {
		if m.hasAttr(fe, fileAttrs[name]) {
			return true
		}
	}
	return false
}

// hasAttr reports whether fe has the attribute attr.
func (m *FileMode) hasAttr(fe fileEntry, attr string) bool {
	switch attr {
	case "dir":
		return fe.IsDir
	case "file":
		return !fe.IsDir
	case "ignored":
		return m.git.ignored(fe.Path)
	case "changed":
		return m.git.of(fe.Path, fe.IsDir) != 0
	case "staged", "unstaged":
		xy, ok := m.git.xyOf(fe.Path)
		if !ok || fe.IsDir {
			return false
		}
		if attr == "staged" {
			return gitStaged(xy)
		}
		return gitUnstaged(xy)
	}
	if c, ok := fileAttrLetters[attr]; ok {
		return m.git.of(fe.Path, fe.IsDir) == c
	}
	if has := hostAttrs[attr]; has != nil {
		return !fe.IsDir && has(fe.Path)
	}
	return false
}
