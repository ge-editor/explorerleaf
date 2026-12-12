package explorerleaf

import (
	"fmt"
	"regexp"
	"strings"
)

// backupFilePattern matches editor backup names such as file.go.~1~.
var backupFilePattern = regexp.MustCompile(`^.*\.~[^/]+~$`)

type filePatterns struct {
	include    []*filePattern
	exclude    []*filePattern
	hasInclude bool
}

type filePattern struct {
	re      *regexp.Regexp
	dirOnly bool
}

func compileFilePatterns(text string) (filePatterns, error) {
	var out filePatterns
	for _, token := range strings.Fields(text) {
		if len(token) < 2 || (token[0] != '+' && token[0] != '-') {
			return out, fmt.Errorf("file pattern must start with + or -: %s", token)
		}
		p := strings.TrimPrefix(strings.TrimPrefix(token[1:], "./"), "/")
		if p == "" {
			return out, fmt.Errorf("empty file pattern")
		}
		dirOnly := strings.HasSuffix(p, "/")
		p = strings.TrimSuffix(p, "/")
		re, err := globRegexp(p)
		if err != nil {
			return out, fmt.Errorf("file pattern %q: %w", token, err)
		}
		fp := &filePattern{re: re, dirOnly: dirOnly}
		if token[0] == '+' {
			out.include = append(out.include, fp)
			out.hasInclude = true
		} else {
			out.exclude = append(out.exclude, fp)
		}
	}
	return out, nil
}

// globRegexp follows useful gitignore glob rules: * and ? stay within a path
// component, ** crosses components, and a slash-free pattern matches a
// basename anywhere below the search root.
func globRegexp(p string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteByte('^')
	if !strings.Contains(p, "/") {
		b.WriteString("(?:.*/)?")
	}
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '*':
			if i+1 < len(p) && p[i+1] == '*' {
				i++
				if i+1 < len(p) && p[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		default:
			if strings.ContainsRune(`.+()|[]{}^$\\`, rune(p[i])) {
				b.WriteByte('\\')
			}
			b.WriteByte(p[i])
		}
	}
	b.WriteString("(?:/.*)?$")
	return regexp.Compile(b.String())
}

func (p filePatterns) excluded(rel string, isDir bool) bool {
	for _, x := range p.exclude {
		if (!x.dirOnly || isDir || strings.Contains(rel, "/")) && x.re.MatchString(rel) {
			return true
		}
	}
	return false
}

func (p filePatterns) matchesInclude(rel string, isDir bool) bool {
	for _, x := range p.include {
		if (!x.dirOnly || isDir || strings.Contains(rel, "/")) && x.re.MatchString(rel) {
			return true
		}
	}
	return false
}
