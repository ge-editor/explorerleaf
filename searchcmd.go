package explorerleaf

import (
	"context"
	"errors"
	"strings"

	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/gecore/tree"
)

// Ex commands of the search mode (ESC x). The search itself is typed in the
// search form of the host (C-s, see ge/explorer_search_form.go).
//
//	explorer-scope KIND             current | workspaces | all: the directories of the
//	                                current mode (Files or Search) of this pane; new
//	                                panes start from it until ge quits (ApplyScope)
//	explorer-search-scope KIND      the same for the Search mode, whatever mode is shown
//	explorer-replace TEXT           replace every match in the result
//	explorer-replace-file TEXT      replace the matches in the file of the selected row
//	explorer-replace-line TEXT      replace the matches of the selected line
//
// "explorer-replace """ replaces with nothing. The editor shows what will
// change and asks before it changes the buffers; nothing is saved.

// argText returns the text after the command name. ESC x passes the whole
// input ("explorer-replace foo") as one argument, other callers may pass the
// name alone; both are accepted.
func argText(args []string, name string) string {
	text := strings.TrimSpace(strings.Join(args, " "))
	first, rest, _ := strings.Cut(text, " ")
	if strings.EqualFold(first, name) {
		return strings.TrimSpace(rest)
	}
	return text
}

// ReplaceInFiles replaces the matches of the result of the Search mode in
// scope ("all", "node", "file" or "line", see Replacer) with text. The editor
// leaf shows what changes and asks before it edits.
func (e *ExplorerLeaf) ReplaceInFiles(with, scope string) error {
	r, ok := e.Mode().(Replacer)
	if !ok {
		return errors.New("explorer: this mode cannot replace")
	}
	req, err := r.BuildReplace(with, scope)
	if err != nil {
		return err
	}
	// The editor echoes its own errors; the dispatcher does not hand them
	// back.
	tree.DispatchLeafRequest("editorleaf", "replace", tree.ActiveOrFirstLeaf, req,
		func(handled bool, err error) {
			if err != nil {
				gecore.Echo.AddText(err.Error())
			}
		})
	return nil
}

func (e *ExplorerLeaf) searchCommands() []excommand.ExCommand {
	replace := func(name, scope, desc string) *command {
		return &command{
			name: name,
			desc: desc,
			run: func(ctx context.Context, args []string) (bool, error) {
				with := argText(args, name)
				switch with {
				case "":
					return true, errors.New("usage: " + name + ` TEXT   (use "" for nothing)`)
				case `""`:
					with = ""
				}
				return true, e.ReplaceInFiles(with, scope)
			},
		}
	}

	return []excommand.ExCommand{
		&command{
			name: "explorer-scope",
			desc: "Set the directories of the explorer mode shown (Files or Search): current, workspaces or all (this pane, and new panes until ge quits).",
			run: func(ctx context.Context, args []string) (bool, error) {
				sm, ok := e.Mode().(Scoped)
				if !ok {
					return true, errors.New("explorer: this mode has no scope")
				}
				return true, e.setScope(sm, argText(args, "explorer-scope"))
			},
			complete: completeScope,
		},
		&command{
			name: "explorer-search-scope",
			desc: "Set which directories are searched: current, workspaces or all (this pane, and new panes until ge quits).",
			run: func(ctx context.Context, args []string) (bool, error) {
				sm := e.SearchMode()
				if sm == nil {
					return true, errors.New("explorer: no Search mode")
				}
				return true, e.setScope(sm, argText(args, "explorer-search-scope"))
			},
			complete: completeScope,
		},
		replace("explorer-replace", "all", "Replace every match of the search result with TEXT."),
		replace("explorer-replace-file", "file", "Replace the matches in the file of the selected row with TEXT."),
		replace("explorer-replace-line", "line", "Replace the matches of the selected line with TEXT."),
	}
}

// setScope sets the scope of a mode of this pane to the kind named text
// (ApplyScope), and lists the directories of the new scope (a file list) or
// says that the next search uses them.
func (e *ExplorerLeaf) setScope(m Scoped, text string) error {
	k, err := pathscope.ParseKind(text)
	if err != nil {
		return err
	}
	ApplyScope(m, k)
	if _, isSearch := m.(*SearchMode); isSearch {
		gecore.Echo.AddText("search scope: " + k.String() + " (search again)")
		return nil
	}
	gecore.Echo.AddText("scope: " + k.String())
	if cur, ok := e.Mode().(Scoped); ok && cur == m {
		e.Reload()
	} else {
		e.needReload = true
	}
	return nil
}

// completeScope completes a scope name.
func completeScope(input string) []string {
	var out []string
	for _, k := range pathscope.Kinds() {
		if strings.HasPrefix(string(k), strings.ToLower(strings.TrimSpace(input))) {
			out = append(out, string(k))
		}
	}
	return out
}
