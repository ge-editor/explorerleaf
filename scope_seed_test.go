package explorerleaf

import (
	"testing"

	"github.com/ge-editor/gecore/pathscope"
)

func TestSetScopesFrom(t *testing.T) {
	e := newExplorerLeaf()
	fm := NewFileMode(nil, nil)
	sm := NewSearchMode(nil, nil)
	e.AddMode(fm)
	e.AddMode(sm)
	e.needReload = false

	e.setScopesFrom(func(f pathscope.Feature) pathscope.Kind {
		switch f {
		case pathscope.FeatureFiles:
			return pathscope.Workspaces
		case pathscope.FeatureSearch:
			return pathscope.All
		}
		return ""
	})
	if fm.Scope() != pathscope.Workspaces || sm.Scope() != pathscope.All {
		t.Fatalf("scopes = %s, %s", fm.Scope(), sm.Scope())
	}
	if !e.needReload {
		t.Error("a changed scope must reload the pane")
	}

	// An invalid kind leaves the scope as it is.
	e.needReload = false
	e.setScopesFrom(func(pathscope.Feature) pathscope.Kind { return "bogus" })
	if fm.Scope() != pathscope.Workspaces || e.needReload {
		t.Error("an invalid kind must change nothing")
	}
}
