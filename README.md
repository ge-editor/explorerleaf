# explorerleaf

`explorerleaf` is a pane for browsing files and other lists in the ge editor. A
single ExplorerLeaf can host multiple modes. Each pane has independent mode
state, including its list, selection, and filter.

## Built-in Files mode

`NewLeafType` registers the Files mode by default. It lists the directories
of a PathScope (feature `files`, default `current`), as the Search mode
does:

- `current` is the directories of the current workspace. A workspace without
  directories (a plain `ge file.go`) stands for the working directory of ge.
- `workspaces` is the directories of every open workspace except the default
  one. When only the default workspace is open there is nothing to list.
- `all` is the directories of every open workspace, the default one included.

The mode line shows `[Files:current]`. `explorer-scope KIND` changes the
scope of the mode shown in this pane, and new panes of the workspace start
from that kind until ge quits (it is not saved). The workspace setting is the
`files` entry of the PathScope settings (`workspace-set-scope files KIND`),
which also drops the kind chosen in this run. A pane starts from the kind of
its own workspace, also when it is made while another workspace is shown (a
layout restored from a workspace file, a RootTree created for another
workspace in the switch menu): the scopes are set when its RootTree is
attached to the workspace (`workspace.OnAttach`).

- Directories are shown before files and can be expanded or collapsed.
- Typing filters the list. While a filter is active, files under the roots are
  searched even inside collapsed directories.
- A term that starts with `|` selects the rows by an attribute instead of by
  the path. Terms are combined with AND; names separated by `,` in one term
  with OR. An unknown name is ignored and shown in the mode line
  (`unknown: |modifed`). While an attribute term is typed, the echo line
  describes the attributes: all of them after `|`, then those that the typed
  name leaves (`AttrHelper`).

  | Term | Rows |
  |---|---|
  | `\|modified` `\|m` | git: modified |
  | `\|added` `\|a` | git: added |
  | `\|untracked` `\|u` | git: untracked |
  | `\|renamed` `\|r` | git: renamed |
  | `\|conflict` `\|c` | git: conflict |
  | `\|changed` `\|g` | any git status |
  | `\|deleted` | git: deleted (not on disk; listed for attribute terms only) |
  | `\|staged` `\|s` | git: a change in the index |
  | `\|unstaged` | git: a change in the work tree (untracked too) |
  | `\|ignored` | ignored by git |
  | `\|file` | files |
  | `\|dir` | directories (listed for this term only) |

  `|m,u` is modified or untracked; `ui |changed` the files with a git status
  whose path has `ui`; `|dir |changed` the directories with a change below.

  The host adds attributes with `RegisterFileAttr`. ge adds `|open` `|o`
  (the files open in a buffer), `|dirty` `|d` (with unsaved changes),
  `|marked` (with a Mark), `|errors` `|e` and `|warnings` `|w` (files with
  a diagnostic of the language server: the open files, and the files the
  server reports without their being open, as gopls does for every file of
  the packages it analyzes).

  An attribute registered with `RegisterFileAttrChildren` also has rows under
  its files. ge gives `|errors` and `|warnings` the diagnostics of each file,
  as a tree that folds:

  ```
  - src/a.go  (E1 W1)
        120: if x := foo(bar; x {          E
        388: return nil, err               W
  + src/b.go  (E2)
  ```

  Enter on a file folds or unfolds its rows; Enter on a row opens the file at
  its place, and the message of the row under the cursor is shown in the echo
  line (`Describer`). The rows are not matched by the text of the filter: they
  follow their file (`Item.Parent`). They are rebuilt before a draw when the
  data changed (`Refresher`, with the version given at registration).
- `.git`, `.hg`, `.svn`, and `node_modules` directories are skipped.
- Activating a file sends a `tree.OpenRequest` with
  `tree.DispatchLeafRequest` to the registered `editorleaf` type. The editor
  leaf type opens the path in the first editor leaf it finds.

## File operations

The host binds these (`ge/explorer_fileops.go`); the leaf provides
`FileMode.Create`, `FileMode.Delete`, `FileMode.InsertDir` and
`ExplorerLeaf.SelectedPath`.

- `Delete` deletes the selected file or directory after asking. It is moved to
  the trash (freedesktop.org Trash on Linux/BSD with a `.trashinfo` file,
  `~/.Trash` on macOS). When that is not possible (Windows, another file
  system), `Delete` returns an error wrapping `ErrNoTrash` and the host asks
  again before deleting it permanently. The root directories are refused.
- `Insert` asks for a name and creates the file in the selected directory, or
  in the directory of the selected file. Missing directories in the name are
  made; a name ending with `/` makes a directory. Existing files are never
  overwritten. The new entry is unfolded and selected.
- `C-w` copies the full path of the selected row to the kill buffer. Modes
  implement `Pather` for it (Files and Search do).

## Git status marks

Files mode marks files with the git status, as VS Code does: `M` modified,
`A` added, `D` deleted, `R` renamed, `U` untracked, `!` conflict. A directory
shows `*` in the color of the strongest status below it. The marks are read
with `git status` whenever the list is reloaded (`Ctrl+L`, or when the pane
gets the focus again). A directory outside a repository, or a machine without
git, shows no marks. `FileMode.SetGitStatus(false)` turns them off.

The files and directories that git ignores (`.gitignore`,
`.git/info/exclude`, `core.excludesFile`), and everything under an ignored
directory, are drawn in gray (`theme.ColorExplorerGitIgnored`). They are read
with the marks (`git status --ignored=matching`, which lists an ignored
directory such as `node_modules/` as one entry; with a git older than 2.16
nothing is grayed).

## Search mode (full text search and replace)

`C-s` in the explorer opens the search form in the minibuffer (the form of
the editor's search, `ge/explorer_search_form.go`) and shows the Search mode.
`Tab` onto the Search mode opens the form too. `C-g` closes the form; the
result stays and the keys go to the result tree.

```
Options: □Replace, ▣Match Case, □Whole word, □Use Regex, Scope: current
Search: ...
Replace: ...
```

- The search runs while typing (after 160 ms, in the background), and again
  when a condition is toggled. Only the first line of Search is searched.
- Keys of the form: `Tab` / `Shift+Tab` move the focus (Search, Replace while
  it is on, the row of options), `Enter` / `C-j` type a newline, `C-s` / `C-r`
  next / previous matching line of the tree, `Alt+p` / `Alt+n` history,
  `Alt+Enter` (Replace on) replace the selected row, `Alt+a` replace all,
  `C-g` close the form. On the row of options (Replace, Match Case, Whole
  word, Use Regex, Scope) `Left` / `Right` (`C-b` / `C-f`) choose an option
  and `Space` switches it.
- The result is a tree. `Enter` on a directory or file row folds or unfolds
  it, as in Files mode; `+` and `-` do it too (on a line, or a row that is
  folded already, `-` goes to the parent):

```
- dir (2)
  - file name (2)
      12: the line
```

  `Enter` on a line opens the file at the match.
- The directories searched follow a PathScope (feature `search`, default
  `current`), with the same meaning as in Files mode: `current` is the
  current workspace (the working directory for one without directories),
  `workspaces` every open workspace except the default one, `all` every open
  workspace. The Scope option of the form switches current → workspaces →
  all, and `explorer-scope KIND` (in Search mode) or
  `explorer-search-scope KIND` sets it; the mode line shows
  `[Search:current 12/3]` (lines/files). A scope without directories
  searches nothing. As in Files mode, the kind chosen is kept for the new
  panes of the workspace until ge quits. The workspace setting is the
  `search` entry of the PathScope settings, next to `mark`, `recent` and
  `files`.
- Only valid UTF-8 text files are searched: binary files, files over 2 MB and
  the directories Files mode hides are skipped. The result is cut at 5000
  lines or 5 seconds.
- Replace: `Alt+Enter` replaces the matches of the selected row and the rows
  below it (a directory, a file or a line), `Alt+a` all of them. The same is
  `explorer-replace TEXT` (all), `explorer-replace-file TEXT` and
  `explorer-replace-line TEXT`. With Use Regex the text may use `$1`,
  `${name}`; `""` replaces with nothing. The editor leaf checks every place
  against the text it has now, shows one line per changed row, and asks
  before it edits, so the form is closed first. The files are edited as
  buffers (not saved); `workspace-edit-undo` takes it back.

## Registering the explorer pane

The application registers a `LeafType` with gecore and supplies its keymap:

```go
tree.LeafTypes.Register(func() tree.LeafType {
    return explorerleaf.NewLeafType(bindExplorerKeys)
}, 10, "explorerleaf")
```

`bindExplorerKeys` receives the keymap root and the ExplorerLeaf. Bind the
navigation, activation, filtering, and mode-switching methods there. The
package does not impose a default keymap.

## Adding a mode

Implement `Mode` and register a factory on the `LeafType`. A factory creates a
fresh mode for each pane:

```go
type Mode interface {
    Name() string
    List() *explorerleaf.List
    Reload() error
    SetFilter(string)
    Activate(explorerleaf.Item) explorerleaf.Activation
}

leafType := explorerleaf.NewLeafType(bindExplorerKeys).
    AddMode(func() explorerleaf.Mode { return newSymbolMode() })
```

The Files mode is the initial mode. Modes added with `AddMode` follow it and
can be reached with `NextMode` or `PrevMode`. Each mode owns its items and
activation behavior; ExplorerLeaf provides shared drawing, navigation, and
filter input.

## Planned modes

- Symbol and function lists
- Markdown headings
- Workspace marks and RootTrees
- Git status list (changed files only)

## License

This package is licensed under the MIT License. See [LICENSE](LICENSE).
