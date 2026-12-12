package explorerleaf

import (
	"reflect"
	"testing"
)

// The name of the file is what is typed: a match in it comes before a match
// in a directory only, and the characters only scattered in a path do not
// match.
func TestListFilterRank(t *testing.T) {
	var l List
	l.SetItems([]Item{
		{Key: "1", Text: "main/util.go"},
		{Key: "2", Text: "cmd/excommand_codeaction.go"},
		{Key: "3", Text: "ge/mark_format.go"},
		{Key: "4", Text: "ge/main.go"},
	})
	l.SetFilter("main")
	if got := shownKeys(&l); !reflect.DeepEqual(got, []string{"4", "1"}) {
		t.Errorf("main: got %v", got)
	}
	l.SetFilter("mf")
	if got := shownKeys(&l); !reflect.DeepEqual(got, []string{"3"}) {
		t.Errorf("mf: got %v", got)
	}
	l.SetFilter("ge/ma")
	if got := shownKeys(&l); !reflect.DeepEqual(got, []string{"3", "4"}) {
		t.Errorf("ge/ma: got %v", got)
	}
}

func shownKeys(l *List) []string {
	rows, _ := l.Visible(l.Len())
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Key
	}
	return out
}
