package explorerleaf

import (
	"sync"

	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/keychord"
)

type ExplorerKeymapBinder func(root *keychord.RootNode, explorer *ExplorerLeaf)

func NewLeafType(bind ExplorerKeymapBinder) *LeafType {
	attachOnce.Do(func() { workspace.OnAttach(scopePanesOf) })
	return &LeafType{
		name:       "explorerleaf",
		bindKeymap: bind,
		modes: []ModeFactory{
			FileModeFactory(scopeRoots, defaultScopeOf(pathscope.FeatureFiles)),
			SearchModeFactory(scopeRoots, defaultScopeOf(pathscope.FeatureSearch)),
		},
	}
}

var attachOnce sync.Once

// scopePanesOf gives the explorer panes of rt the scopes of w, the workspace
// rt was just attached to (workspace.OnAttach). A pane takes the kind of the
// current workspace when it is made (defaultScopeOf), but the panes of a
// workspace file are made while another workspace is displayed (LoadFile
// restores the layout, attaches it, and only then switches to it), and so are
// those of a RootTree made from the menu for another workspace. Here they get
// the kind of their own workspace.
func scopePanesOf(w *workspace.Workspace, rt *tree.RootTreeStruct) {
	if w == nil || rt == nil || rt.Root == nil {
		return
	}
	rt.Root.ForEachLeaf(func(l tree.Leaf) bool {
		if e, ok := l.(*ExplorerLeaf); ok {
			e.setScopesFrom(w.Scope)
		}
		return true
	})
}

// scopeRoots returns the directories of a PathScope kind for the explorer:
// the one choice of the workspace package (workspace.ScopeRoots), the same
// as the Mark list and recent-open make.
func scopeRoots(k pathscope.Kind) []string {
	return workspace.ScopeRoots(workspace.Current(), k)
}

// ApplyScope changes the scope of m (a mode of a pane) to k, and keeps k as the
// kind of the current workspace for the feature of m until ge quits
// (Workspace.SetSessionScope): the panes made afterwards start from it. An
// invalid kind is ignored.
func ApplyScope(m Scoped, k pathscope.Kind) {
	if !k.Valid() {
		return
	}
	m.SetScope(k)
	if w := workspace.Current(); w != nil {
		w.SetSessionScope(m.ScopeFeature(), k)
	}
}

// defaultScopeOf returns the kind of the current workspace for feature f
// (Workspace.Scope: the one chosen in this run of ge, or the setting), or the
// builtin default of f when there is no workspace.
func defaultScopeOf(f pathscope.Feature) func() pathscope.Kind {
	return func() pathscope.Kind {
		if w := workspace.Current(); w != nil {
			return w.Scope(f)
		}
		var none pathscope.Settings
		return none.For(f)
	}
}

// Implements LeafType interface
type LeafType struct {
	name       string
	bindKeymap ExplorerKeymapBinder
	ctx        tree.LeafContext

	modes []ModeFactory
}

// AddMode adds a mode to the explorers of this type. The first one added is
// the initial mode.
func (v *LeafType) AddMode(f ModeFactory) *LeafType {
	v.modes = append(v.modes, f)
	return v
}

// newExplorer creates an ExplorerLeaf with its modes and keymap.
func (v *LeafType) newExplorer() *ExplorerLeaf {
	explorer := newExplorerLeaf()
	explorer.parentLeafType = v
	explorer.screen = screen.Get()
	for _, f := range v.modes {
		explorer.AddMode(f())
	}

	// Create and bind the keymap when the Explorer is created
	km := keychord.NewRootNode()
	if v.bindKeymap != nil {
		v.bindKeymap(km, explorer)
	}
	explorer.SetKeyDispatcher(km)
	return explorer
}

// Return *explorerleaf.Explorer as tree.Leaf *interface
func (v *LeafType) NewLeaf() tree.Leaf {
	var leaf tree.Leaf = v.newExplorer()
	return leaf
}

// Create a new tree.Leaf (Explorer) from leaf *tree.Leaf information
// direction: "right", "bottom"
func (v *LeafType) NewSiblingLeaf(direction string, leaf tree.Leaf) tree.Leaf {
	newExplorer := v.newExplorer()

	// The new pane starts in the mode the source pane shows.
	// (Each pane has its own mode state, so list positions are not copied.)
	if src, ok := leaf.(*ExplorerLeaf); ok && src.current < len(newExplorer.modes) {
		newExplorer.current = src.current
	}

	var tl tree.Leaf = newExplorer
	return tl
}

func (v *LeafType) RealName() string {
	return "github.com/ge-editor/explorerleaf"
}

func (v *LeafType) Name() string {
	return v.name
}

func (v *LeafType) SetRegisteredName(name string) {
	v.name = name
}

func (l *LeafType) SetCtx(ctx *tree.LeafContext) {
	l.ctx = *ctx

	ctx.CancelManager.Rotate("draw").Done()
}

func (l *LeafType) CancelManager() *gecore.EventCancelManager {
	return l.ctx.CancelManager // .Get("draw")
}

// DispatchLeafRequest currently handles no requests. It is present to satisfy tree.LeafType.
func (l *LeafType) DispatchLeafRequest(destination, behavior string, flag tree.OpenerFlag, data any, f func(bool, error)) {
}
