# Changelog

Notable changes to toe.

## 0.6.1

### Interface

- Added `editor.window-title` to set the terminal window title

### Language tooling

- Python syntax highlighting, text objects, and `pyright` language server support, with `ty` and `ruff` also preconfigured

## 0.6.0

### Interface

- `Ctrl+p` selects a picker, as does clicking a pinned picker's title in its status bar
- The picker list shows each picker's leader key and selects it when pressed
- Document Symbols is in the picker list and follows focus when pinned
- When pinned, Document Symbols moves the pane to each symbol and `Esc` returns to where you were
- Titles and file names in a narrow status bar shorten behind `…` instead of disappearing
- The code action menu and the picker list take the completion popup's keys, adding `Home` and `End`
- Key bindings are simplified to one way to do each thing. Many duplicate keys are gone, so check the Key Bindings page for the current set
- A restored session brings back every picker's opened folders and closed sections
- Changed Files works in a folder of several Git repositories, giving each repository with changes its own heading
- Changed Files loads and refreshes in the background, so a large workspace never stalls typing
- With file watching on, regaining terminal focus checks every open buffer against disk, including buffers not on screen

### Language tooling

- Language servers keep up with changes made outside toe, such as AI agents, commits, and branch switches, so diagnostics and symbols match the files on disk
- A language server that restarts or crashes gets every open buffer again, unsaved edits included
- Language servers start at the earliest-listed root marker found, not the nearest one
- Language servers no longer start in ignored folders, such as nested worktrees

## 0.5.0

### Interface

- `Alt` bindings on letters and shifted symbols work, such as `Alt+d`, `Alt+C`, `Alt+:`, and `Alt+(`, along with `Alt+p` and `Alt+n` in the signature help popup
- An unfocused pinned picker dims all of its rows, like other inactive panes
- Scrollbars look and behave consistently everywhere
- Completion and code action popups work like other editors: `Tab`, `Return`, or a click accepts, and paging stops at the ends

## 0.4.27

### Interface

- Hex dumps have a current row. Move it with `j`, `k`, the arrow keys, or a click. The selected byte survives resizing and session restore
- Click a row in a hex preview to open the file at that byte. A pinned picker can replace a hex pane
- Paste into the filter in both floating and pinned pickers

### Language tooling

- Format C3 on save with `c3fmt` and Odin on save with `ols` when the formatter or language server is installed

## 0.4.26

### Language tooling

- C3 syntax highlighting, text objects, and `c3lsp` language server support
- Odin syntax highlighting, text objects, and `ols` language server support

## 0.4.25

### Interface

- The changed-file picker previews images and shows other binary files as hex dumps. Staged rows show the staged version, and deleted rows show the version from before deletion.

## 0.4.24

### Interface

- In a picker's filter, `Ctrl+Backspace` or `Alt+Backspace` deletes the last word and `Ctrl+u` clears it. In a pinned picker, `Ctrl+w` opens the window menu
- Pickers page with `PageUp` and `PageDown`
- `Shift+←/↓/↑/→` jump to the neighboring pane from every pane, including Insert mode, terminals, and the pinned picker
- Simpler, more focused keymap. See Key Bindings for the full set
- A pinned picker's search results, diagnostics, and symbol locations follow your edits to their files

### Editing

- `Ctrl+Backspace` and `Ctrl+Delete` delete the previous and next word in insert mode

## 0.4.23

### Interface

- Pin a picker on the left with `Ctrl+t` or the pin icon. The picker comes back when you restore your session
- Pinned pickers show a Preview popup over the right-hand panes while focused
- Press `Ctrl+\`, then `:` to open the command prompt from any pane, including terminals and pinned pickers

## 0.4.22

### Interface

- The file explorer loads directory entries as you expand them in place. Press `Ctrl+Enter` to make the selected directory the explorer root

## 0.4.21

### Interface

- Picker groups, such as Staged Changes, collapse and expand with `←` / `→`, `Return`, or a click

## 0.4.20

### Editing

- Saving keeps a file's permissions, so scripts stay executable, and new files get the usual permissions instead of owner-only access
- Saving a file opened through a symlink updates the file it points to instead of replacing the link

## 0.4.19

### Language tooling

- Files without a known extension or shebang open as plain text instead of an unrelated language picked from words in the file

### Interface

- Many files changing on disk at once, such as a branch switch or a build, no longer stalls the editor when many files are open

## 0.4.18

### Interface

- The file explorer shows the directory it's listing, and long paths abbreviate their leading directory names instead of being cut off

### Version control

- Staging a file, or any change on disk, no longer briefly freezes the editor when many files are open

## 0.4.17

### Language tooling

- C syntax highlighting, text objects, and `clangd` language server support
- Markdown headings take their theme's per-level colors
- Added and removed lines in diff files keep one color throughout

### Interface

- Auto-sized panes grow at a pace scaled to the screen width, so they settle as quickly on wide screens

### Version control

- The diff gutter clears after a commit even when toe was started before `git init`

## 0.4.16

### Interface

- Redrawing the screen is several times faster
- Editor panes keep their link highlighting and inlay hints while a terminal pane has focus

## 0.4.15

### Pickers

- Staging the last visible row in the changed-files picker keeps the selection on screen

### Interface

- Bursts of edits, saves, or file changes (a branch switch, a build) send one refresh to language servers and the diff gutter instead of one per event

## 0.4.14

### Pickers

- Diff previews in the changed-files picker soft-wrap like the editor
- Picker previews scroll all the way through wrapped text

## 0.4.13

### Editing

- No longer freezes when a file changes on disk while you're typing in insert mode

### Interface

- Scrolling with the mouse wheel or trackpad is lighter on the CPU, which helps on slower machines

## 0.4.12

### Interface

- Graphical scrollbars redraw at the right size after the terminal is resized

### Version control

- The changed-file picker opens and previews faster, and stays responsive while files change on disk

### Integrations

- Removed the experimental MCP/IDE integration added in 0.4.11

## 0.4.11

### Interface

- Arrowing through prompt completions puts the highlighted one in the input, so `Return` runs what you see
- The messages pane stops scrolling at its last line, so a tailed pane fills with messages instead of trailing blank rows
- A maximized terminal that's restored keeps the cursor row visible, pushing the top lines into scrollback

### Language tooling

- Zig syntax highlighting

### Integrations

- Experimental IDE integration for Claude Code and other AI coding CLIs: proposed edits open as a read-only diff pane in the current pane, and diagnostics from open files go to the CLI. The `mcp` option turns it off

## 0.4.10

### Interface

- Message popups always draw above pickers and other overlays
- A tailed messages pane holds back popups only while nothing covers it
- Picker filters match a file's path as written, so `cmd/main` finds `cmd/toe/main.go`

## 0.4.9

### Interface

- Zooming an image pane is smooth again
- Auto-sized panes keep the width you drag them to instead of snapping back

## 0.4.8

### Interface

- `Ctrl+w` deletes the last word of a picker's filter

### Editing

- Counted vertical moves and selections step by wrapped row, keeping their column
- Paging and view alignment follow the focused pane in a split

## 0.4.7

### Version control

- Unsaved edits appear in the changed-file picker

## 0.4.6

### Interface

- Reopening a picker restores its filter, selection, and scroll position during the current session, with the list kept current as files change
- Scrollbars draw at sub-cell precision on terminals with graphics support, so the thumb and its marks sit where the line falls rather than snapping to the nearest row


### Editing

- External changes are applied in a batch, so a file another tool writes a line at a time no longer causes a burst of reloads

### Version control

- Staging or reverting a row in the changed-file picker moves the selection to the next file in that group, so you can work down the list

## 0.4.5

### Interface

- Draggable scrollbars show your position, search matches, diagnostics, and changes at a glance
- Clearer changed-file previews highlight added and removed lines

### Sessions

- Restoring a session preserves your pane layout even when a file is missing

## 0.4.4

### Interface

- Delete (`d`) and change (`c`) now use the system clipboard by default. An explicitly selected register stays active until changed or cleared

## 0.4.3

### Interface

- Added inline color swatches in documents and picker previews. They are enabled by default; set `editor.color-swatches = false` to hide them
- Auto-sized panes now return to their target width when focused after swapping sides in a split
- Picker previews now render indent guides consistently, honor an open buffer's EditorConfig tab width, and retain indent guides in changed-file diffs

### Language tooling

- Go-to definition now centers a single destination and places the cursor at the target start without selecting its range

### Configuration

- Removed Ale scripting and `init.ale` loading, including custom and conditional key bindings

## 0.4.2

### Interface

- The statusline is now drawn as powerline segments rather than elements joined by a separator character. `statusline.edges` picks the divider shape: `arrow`, `round`, `slant`, or `line`, and terminals without a nerd font always get `line`. The `separator` and `spacer` elements and the `statusline.separator` setting are gone, since the segments do that work now
- Themes can style the alternate segment background with `ui.statusline.section`
- Added a `file-status` statusline element that folds `read-only-indicator` and `file-modified-indicator` into one, showing both marks when a document is read-only and modified. The two separate elements are still there for statuslines that want them apart, and remain the default
- The window title now shows the workspace directory

### Version control

- The changed-file picker now works out a row's diff hunks when the row is previewed, instead of doing it for every row up front
- Git history is now read by running `git`, the same way working-tree status already was, which drops the in-process Git library from the build

### Sessions

- Workspace sessions are now stored as `.toe/session.json.gz`. An existing `.toe/session.json` is still restored, and removed on the next save

## 0.4.1

### Version control

- Added staging, unstaging, and discarding of changed files from the changed-file picker, with `Ctrl-a` to stage, `Ctrl-r` to unstage or discard, and a confirmation prompt before discarding
- Added `Ctrl-g` to add an untracked file to `.gitignore` from the changed-file picker
- Changed-file picker previews now diff a staged row against `HEAD` and an unstaged row against the index, so a file edited in both places previews correctly in each row

## 0.4.0

### Interface

- Pickers no longer redraw their preview on every Git state change, waiting for the debounced refresh instead

### Language tooling

- Fixed language server file watching to match `**` and character-class patterns instead of falling back to prefix and suffix guesses
- Fixed workspace root detection silently failing on a malformed root pattern instead of skipping it

## 0.3.4

### Version control

- Git gutters and changed-file pickers now refresh after commits without requiring toe to lose and regain focus

## 0.3.3

### Interface

- Added `Ctrl-click` to jump to the definition of the symbol under the pointer
- Added bracketed paste in insert mode and terminal panes
- Completions no longer start selected: `Tab` takes the top match or the highlighted one, and `Return` submits the prompt or inserts a newline instead of accepting

### Language tooling

- Fixed Go syntax highlighting stalling on files with long documentation comment blocks
- Stopped requesting diagnostics, links, colors, and inlay hints for documents outside the workspace and configured language server roots

### Sessions

- Opening explicit file arguments no longer overwrites the workspace's saved automatic session on exit

## 0.3.2

### Interface

- Added desktop notifications from terminal panes
- Added `Shift-Tab` as the backward jump, mirroring `Tab` forward
- Jump list now works across documents: jumps follow you between files, pickers record where you jumped from, and the jump list picker walks the history instead of rewriting it
- Every navigation scrolls its destination into view, horizontally as well as vertically

## 0.3.1

### Interface

- Added border dragging to resize pickers and prompt popups, from 30% to 100% of the screen per axis, always centered and remembered per picker and prompt by auto-session

## 0.3.0

### Interface

- Removed the command line. Messages appear as a toast in the bottom-right corner, colored by severity and dismissed by a click or a timer
- Moved commands, search, and the other prompts into a centered popup. Completions list beside the input with the first one selected, so `Tab` or `Enter` accepts it and a second `Enter` runs the line
- Moved pending keys and their hints into a centered popup listing what can follow, with backspace to undo the last key or count digit
- Added a read-only `[messages]` buffer holding every message, reachable from the buffer picker or the `messages` command
- Added colored Nerd Font file and directory icons to pickers and previews

### Commands

- Made yank and paste use the system clipboard by default
- Added argument validation and completion across commands
- Documented every command and option

## 0.2.4

### Pickers

- Showed picker rows name-first, with the location trailing in a dimmed style, across the file, buffer, search, jump list, symbol, diagnostic, and changed-file pickers
- Scored only the newly streamed rows while a picker is still loading, so a large workspace walk no longer rescores everything already loaded on each batch
- Shortened package-qualified type names in diagnostic messages, in the diagnostics pickers and in hover popups
- Brightened the dimmed secondary text in the mocha theme

### Terminal

- Held terminal pane resizes until the layout settles before telling the shell its new size, so dragging a split no longer floods the shell with intermediate sizes

## 0.2.3

### Options

- Marked the current value when completing `:set` and `:theme` arguments, using a check icon with Nerd Fonts enabled and `*` otherwise

### Sessions

- Saved only the options that differ from the startup configuration with `:save-session`, matching what automatic session saving already wrote

## 0.2.2

### Sessions

- Switched workspace session storage from `.toe/session.toml` to `.toe/session.json`; existing TOML sessions are not migrated
- Remembered each document's scroll position per pane and restored it when switching back, including across sessions

## 0.2.1

### Localization

- Added German, French, and Italian translations for command descriptions throughout the command palette and keybinding help
- Colocated translations with their owning modules, with automatic English fallback for untranslated command descriptions
- Improved editor-specific terminology across existing translations
- Standardized user-facing command names on kebab-case and clarified `extend-to-line-end-newline`

## 0.2

First public release.

### Editing

- Modal editing with normal, insert, and selection modes
- Multi-cursor editing, undo and redo, macros, and registers
- Text objects, surround pairs, bracket matching, and comment toggling
- Soft wrap, indent guides, rulers, whitespace rendering, and configurable cursor shapes

### Navigation

- Multiple buffers and split views
- Fuzzy pickers for files, buffers, and the file explorer
- Global search across the workspace, with previews
- A jump list kept per pane
- Image panes, binary/hex panes, and an integrated terminal pane

### Language tooling

- Tree-sitter syntax highlighting, with Chroma as a fallback
- Language server completion, hover, signature help, and diagnostics
- Go-to definition, declaration, type definition, implementation, and references
- Document and workspace symbol pickers, code actions, rename, and formatting
- Go with `gopls` is the target workflow; other servers are configurable in `languages.toml`

### Version control

- Git diff gutters, changed-hunk navigation, and hunk reset
- A changed-file picker with unified diff previews, grouped by staged and unstaged

### Project state

- Workspace trust gating for project-local configuration
- User and workspace TOML config, plus EditorConfig support
- Session persistence, external file change detection, and clean-buffer reloads

### Appearance

- Four Catppuccin themes: latte, frappe, macchiato, mocha
- Nerd Font glyphs by default, with ASCII fallbacks

### Scope

- Version control is Git
- Extend toe through commands, key bindings, and conditional bindings
- Image panes need a terminal supporting the Kitty graphics protocol
- The system clipboard uses detected external tools, with an OSC 52 fallback
