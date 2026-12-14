---
title: "Key Bindings"
weight: 30
---

# Key Bindings

## How Keys Work

Every key press is dispatched through the keymap for the **current mode**. Normal, Select, and Insert are the editing modes; terminal panes, image panes, binary panes, prompts, and pickers each have their own bindings. The same physical key can do different things in different contexts, which is why this page is grouped by mode and context rather than by key.

**Key sequences and prefixes.** Many commands are bound to a sequence of keys, such as `g` then `d`, or `Ctrl+w` then `v`. The first key of a sequence is a *prefix*; pressing it opens a popup listing the keys that can follow. The main prefixes are `g` (goto), `m` (match and surround), `z` (view), `[` and `]` (previous/next), `Ctrl+w` (windows), and the leader.

**Leader.** `Ctrl+\` opens the leader menu from any pane. `Space` also opens it in Normal and Select modes and in image and binary panes. See [Leader Menu](#leader-menu).

**Counts.** In Normal and Select mode, typing digits before a command repeats it that many times: `5j` moves down five lines, `10G` goes to line 10. A leading `0` is a command (line start), not a count. The pending count appears in the key popup and clears once the command runs. A count is only accepted before a command that takes one, and `Backspace` removes the last digit or key typed toward a command.

**Placeholders.** Some commands capture the next key(s) directly. In the tables these appear as:

- `<char>`: a literal character to act on, e.g. `f<char>`, `r<char>`, `ms<char>`.
- `<reg>`: a register letter, e.g. `"<reg>` to select a register, `Ctrl+r <reg>` in insert mode.
- `<n>`: a count typed before the key.

**Registers.** Yank (`y`), delete (`d`), change (`c`), and paste (`p`/`P`) use the system clipboard by default. `"<reg>` selects an explicit register instead; it stays selected until changed or cleared. `:clear-register` clears all registers and restores the system clipboard default. The popup lists the registers currently holding a value, with a preview of each. `Alt+d` and `Alt+c` delete or change without copying.

**Insert mode.** Any printable key with no binding is inserted as text; the Insert Mode bindings below are the exceptions that edit or move instead.

The rest of this page covers the three editing modes (Normal, Select, Insert) first, then the global facilities that apply across them: window management, the leader menu, terminal, image, and binary panes, prompts, and picker navigation.

<a href="../../downloads/toe-cheatsheet.pdf" download>Download the printable Toe cheatsheet (PDF)</a>.

## Normal Mode

Normal mode is the default. Keys are commands, not text: you move the cursor, manipulate selections, and launch edits from here.

### Motion

| Key | Action |
|-----|--------|
| `h` / `←` | Move left |
| `j` / `↓` | Move down one visual line |
| `k` / `↑` | Move up one visual line |
| `l` / `→` | Move right |
| `w` | Move to start of next word |
| `b` | Move to start of previous word |
| `e` | Move to end of next word |
| `W` | Move to start of next long word |
| `B` | Move to start of previous long word |
| `E` | Move to end of next long word |
| `f<char>` | Move to next occurrence of char |
| `t<char>` | Move till next occurrence of char |
| `F<char>` | Move to previous occurrence of char |
| `T<char>` | Move till previous occurrence of char |
| `Home` | Goto line start |
| `End` | Goto line end |

### Goto (`g`)

The `g` prefix jumps somewhere; a count changes what `gg` does.

| Key | Action |
|-----|--------|
| `gg` / `<n>gg` | Goto line number `<n>` else file start |
| `G` / `<n>G` | Goto line number `<n>` |
| `gs` | Goto first non-blank in line |
| `ge` | Goto last line |
| `g\|` / `<n>g\|` | Goto column |
| `gt` | Goto window top |
| `gc` | Goto window center |
| `gb` | Goto window bottom |
| `gd` | Goto definition |
| `gD` | Goto declaration |
| `gy` | Goto type definition |
| `gi` | Goto implementation |
| `gr` | Goto references |
| `gf` | Goto files/URLs in selections |
| `gn` | Goto next buffer |
| `gp` | Goto previous buffer |
| `ga` | Goto last accessed file |
| `gm` | Goto last modified file |
| `g.` | Goto last modification |

### Previous / Next (`[` / `]`)

The `[` and `]` prefixes step backward and forward through the same kind of target.

| Key | Action |
|-----|--------|
| `[p` | Goto previous paragraph |
| `]p` | Goto next paragraph |
| `[g` | Goto previous change |
| `]g` | Goto next change |
| `[G` | Goto first change |
| `]G` | Goto last change |
| `[␣` | Add newline above |
| `]␣` | Add newline below |

### Jumplist

| Key | Action |
|-----|--------|
| `Shift+Tab` / `Ctrl+o` | Jump backward on jumplist |
| `Tab` / `Ctrl+i` | Jump forward on jumplist |
| `Ctrl+s` | Push current selection onto jumplist |

### Switching Modes

| Key | Action |
|-----|--------|
| `:` | Enter command mode |
| `i` | Insert before selection |
| `I` | Insert at start of line |
| `a` | Append after selection |
| `A` | Insert at end of line |
| `o` | Open new line below selection |
| `O` | Open new line above selection |
| `v` | Enter selection extend mode |

### Editing

| Key | Action |
|-----|--------|
| `d` | Cut selection to clipboard or register |
| `Alt+d` | Delete selection without yanking |
| `c` | Change selection |
| `Alt+c` | Change selection without yanking |
| `r<char>` | Replace with new char |
| `~` | Switch (toggle) case |
| `` ` `` | Switch to lowercase |
| `Alt+`` ` `` | Switch to uppercase |
| `>` | Indent selection |
| `<` | Unindent selection |
| `J` | Join lines inside selection |
| `Alt+J` | Join lines inside selection and select spaces |
| `&` | Align selections in column |
| `_` | Trim whitespace from selections |
| `Ctrl+a` | Increment item under cursor |
| `Ctrl+x` | Decrement item under cursor |
| `=` | Format selection |
| `u` | Undo change |
| `U` | Redo change |
| `Alt+u` | Move backward in history |
| `Alt+U` | Move forward in history |

### Yank and Paste

| Key | Action |
|-----|--------|
| `y` | Yank selection |
| `p` | Paste after selection |
| `P` | Paste before selection |
| `R` | Replace with yanked text |
| `"<reg>` | Select register for yank, delete, change, and paste |

### Search

| Key | Action |
|-----|--------|
| `/` | Search for regex pattern |
| `?` | Reverse search for regex pattern |
| `n` | Select next search match |
| `N` | Select previous search match |
| `*` | Use current selection as search pattern, word bounded |
| `Alt+*` | Use current selection as search pattern |

### Selection

| Key | Action |
|-----|--------|
| `s` | Select all regex matches inside selections |
| `S` | Split selections on regex matches |
| `K` | Keep selections matching regex |
| `Alt+K` | Remove selections matching regex |
| `Alt+s` | Split selection on newlines |
| `;` | Collapse selection into single cursor |
| `Alt+;` | Flip selection cursor and anchor |
| `%` | Select whole document |
| `x` | Select current line, if already selected, extend to next line |
| `X` | Extend selection to line bounds |
| `Alt+x` | Shrink selection to line bounds |
| `Alt+o` | Expand selection to syntax node |
| `Alt+i` | Shrink selection to syntax node |
| `,` | Keep primary selection |
| `Alt+,` | Remove primary selection |
| `(` | Rotate selections backward |
| `)` | Rotate selections forward |
| `Alt+(` | Rotate selections contents backward |
| `Alt+)` | Rotate selection contents forward |
| `Alt+:` | Ensure all selections face forward |
| `C` | Copy selection on next line |
| `Alt+C` | Copy selection on previous line |
| `Alt+-` | Merge selections |
| `Alt+_` | Merge consecutive selections |
| `Alt+.` | Repeat last motion |

### Match and Surround (`m`)

| Key | Action |
|-----|--------|
| `mm` | Goto matching bracket |
| `ms<char>` | Surround add |
| `mr<from><to>` | Surround replace |
| `md<char>` | Surround delete |
| `ma<char>` | Select around object |
| `mi<char>` | Select inside object |

### View and Scroll (`z`)

| Key | Action |
|-----|--------|
| `zz` | Align view center |
| `zt` | Align view top |
| `zb` | Align view bottom |
| `zk` | Scroll view up |
| `zj` | Scroll view down |
| `Ctrl+b` / `PageUp` | Move page up |
| `Ctrl+f` / `PageDown` | Move page down |
| `Ctrl+u` | Move page and cursor half up |
| `Ctrl+d` | Move page and cursor half down |

### Comments and Macros

| Key | Action |
|-----|--------|
| `Ctrl+c` | Comment/uncomment selections |
| `Q` | Record macro |
| `q` | Replay macro |

Line and block comment variants are on the [Leader Menu](#leader-menu) as `Space+Alt+c` and `Space+C`.

### Shell

| Key | Action |
|-----|--------|
| `\|` | Pipe selections through shell command |
| `Alt+\|` | Pipe selections into shell command ignoring output |
| `!` | Insert shell command output before selections |
| `Alt+!` | Append shell command output after selections |
| `$` | Filter selections with shell predicate |

## Select Mode

Select mode extends the current selection: motion keys move the selection's head instead of collapsing it. Enter it with `v`, leave it with `Escape`. Every Normal-mode command (editing, yank, search, and the rest) works the same here.

| Key | Action |
|-----|--------|
| `h/j/k/l` | Extend selection |
| `w/b/e/W/B/E` | Extend by word |
| `f/t/F/T<char>` | Extend to character |
| `Home` / `End` | Extend to line start/end |
| `x` | Select current line, if already selected, extend to next line |
| `gg` / `<n>gg` | Extend to line number `<n>` else file start |
| `ge` | Extend to last line |
| `g\|` | Extend to column |
| `n` / `N` | Add next/previous search match to selection |
| `Escape` | Exit selection mode |

## Insert Mode

Printable keys type text. The bindings below edit or move instead; anything unbound is inserted.

| Key | Action |
|-----|--------|
| `Escape` | Enter normal mode |
| `←` / `→` | Move by character |
| `↑` / `↓` | Move by visual line |
| `Home` | Goto line start |
| `End` | Goto newline at line end |
| `Ctrl+r <reg>` | Insert register |
| `Ctrl+s` | Commit changes to new checkpoint |
| `Ctrl+h` / `BkSp` | Delete previous char |
| `Ctrl+d` / `Delete` | Delete next char |
| `Ctrl+w` / `Ctrl+BkSp` / `Alt+BkSp` | Delete previous word |
| `Alt+d` / `Ctrl+Delete` / `Alt+Delete` | Delete next word |
| `Ctrl+u` | Delete till start of line |
| `Ctrl+k` | Delete till end of line |
| `Ctrl+j` / `Return` | Insert newline char |
| `Tab` | Insert tab in leading whitespace, otherwise move past the enclosing syntax node |
| `Shift+Tab` | Insert tab |
| `Ctrl+x` | Complete current word |
| `PageUp` / `Ctrl+b` | Move page up |
| `PageDown` / `Ctrl+f` | Move page down |

### Completion Popup

While the completion popup is open:

| Key | Action |
|-----|--------|
| `Tab` / `Return` | Accept completion |
| `Escape` | Cancel completion |
| `↑` / `Ctrl+p` | Previous completion |
| `↓` / `Ctrl+n` | Next completion |
| `PageUp` | Previous completion page |
| `PageDown` | Next completion page |
| `Home` | First completion |
| `End` | Last completion |
| Click | Accept the clicked completion |

### Code Action Menu

While the code action menu is open:

| Key | Action |
|-----|--------|
| `Tab` / `Return` | Apply the selected action |
| `↑` / `Ctrl+p` | Previous action |
| `↓` / `Ctrl+n` | Next action |
| `PageUp` / `PageDown` | Previous / next page of actions |
| `Home` / `End` | First / last action |
| `Escape` | Close the menu |
| Click | Apply the clicked action |

Any other key closes the menu and goes to the editor. The picker list opened from a pinned picker's title works the same way.

### Signature Help Popup

While the signature help popup is open:

| Key | Action |
|-----|--------|
| `Alt+p` | Previous overload |
| `Alt+n` | Next overload |
| `Escape` | Close the popup |

## Mouse

In a document pane, with `mouse` enabled:

| Action | Result |
|--------|--------|
| Click | Focus the pane and move the cursor |
| Drag | Select text; dragging past an edge scrolls |
| `Alt` + click | Add a cursor at the click |
| `Ctrl` + click | Goto definition of the symbol under the click |

## Windows and Splits

Window management uses the `Ctrl+w` chord in every mode except Insert. `Shift+←/↓/↑/→` jump to the neighboring pane from every pane, Insert mode included.

| Key | Action |
|-----|--------|
| `Ctrl+w n` | Create a new scratch buffer |
| `Ctrl+w x` | Open a new terminal |
| `Ctrl+w /` | Search the focused terminal's scrollback |
| `Ctrl+w v` | Vertical right split |
| `Ctrl+w s` | Horizontal bottom split |
| `Ctrl+w t` | Transpose splits |
| `Ctrl+w q` | Close window |
| `Ctrl+w o` | Close windows except current |
| `Ctrl+w w` | Goto next window |
| `Ctrl+w z` | Toggle focused pane maximized |
| `Shift+←/↓/↑/→` / `Ctrl+w h/j/k/l` / `Ctrl+w ←/↓/↑/→` | Jump to left/below/above/right split |
| `Ctrl+w H/J/K/L` | Swap with left/below/above/right split |
| `Ctrl+w r` | Enter resize mode |

Splitting a document or image pane opens another view of the same document or image; splitting a terminal starts a new shell. Splits can also be resized by dragging a separator with the mouse.

`Ctrl+w z` temporarily maximizes the focused pane while preserving the split layout. A pinned picker stays visible on the left. The status line shows `MAX` while active. Press the key again to restore the layout.

### Resize Mode

`Ctrl+w r` enters resize mode.

| Key | Action |
|-----|--------|
| `h` / `←` | Push the left border left |
| `l` / `→` | Push the right border right |
| `j` / `↓` | Push the bottom border down |
| `k` / `↑` | Push the top border up |
| `Escape` / `Enter` | Exit resize mode |

## Leader Menu

Press `Ctrl+\` to open the leader menu from any pane. In Normal and Select modes and in image and binary panes, `Space` opens the same menu. The menu shows the commands available in the current pane.

| Key | Action |
|-----|--------|
| `Ctrl+\`, then `:` | Open the command prompt in terminals, pinned pickers, and Insert mode |
| `Space+w` | Open the [Window menu](#windows-and-splits) |
| `Space+z` | Open the [View menu](#view-and-scroll-z) in Normal and Select modes |
| `Space+Y` | Yank main selection to clipboard |
| `Space+h` | Select symbol references |
| `Space+a` | Perform code action |
| `Space+k` | Show docs for item under cursor |
| `Space+r` | Rename symbol |
| `Space+s` | Open symbol picker |
| `Space+S` | Open workspace symbol picker |
| `Space+f` | Open file picker |
| `Space+F` | Open file picker at current working directory |
| `Space+g` | Open changed-file picker |
| `Space+e` | Open file explorer at workspace root |
| `Space+.` | Open file explorer at current pane's directory |
| `Space+b` | Open buffer picker |
| `Space+j` | Open jumplist picker |
| `Space+d` | Open diagnostic picker |
| `Space+D` | Open workspace diagnostic picker |
| `Space+/` | Global search in workspace folder |
| `Space+?` | Open command palette |
| `Space+'` | Reopen the last picker |
| `Space+Alt+c` | Line comment/uncomment selections |
| `Space+C` | Block comment/uncomment selections |

## Terminal Panes

While a terminal pane has focus, keys pass straight to the shell. The exceptions are `Ctrl+w`, which opens the window menu, `Shift+←/↓/↑/→`, which jump to the neighboring pane, and `Ctrl+\`, which opens the leader menu. `Space` goes to the shell.

| Key | Action |
|-----|--------|
| `Ctrl+w` | Open the window menu |
| `Ctrl+w /` | Search the focused terminal's scrollback |
| `Ctrl+w q` | Close the pane and kill its shell |
| `Ctrl+\` | Open the terminal's leader menu |
| `Ctrl+\`, then `:` | Open the command prompt |
| `Ctrl+\ p` | Paste the clipboard into the terminal |
| `Ctrl+\ f` / `Ctrl+\ b` | Open the file / buffer picker |
| Mouse wheel | Scroll into scrollback; any keypress returns to live output |
| Mouse click/drag | Select and copy terminal text when mouse tracking is off |
| Mouse click/drag/wheel | Forwarded to the shell when it enables mouse tracking (e.g. vim, htop) |

## Image Panes

Image panes support the command prompt, window menu, and leader.

| Key | Action |
|-----|--------|
| `:` | Enter command mode |
| `+` / `=` | Zoom image in |
| `-` | Zoom image out |
| `0` | Fit image to pane and recenter |
| `h` `j` `k` `l` / arrows | Pan a zoomed-in image |
| `g a` / `g m` | Goto last accessed / modified file |
| Mouse click | Zoom image in |
| Right click / `Mod` + click | Zoom image out |
| Mouse wheel / two-finger swipe | Pan a zoomed-in image |
| `Mod` + wheel | Zoom image in or out |
| `Ctrl+w` | Window menu |

## Binary Panes

Files that are neither text nor a supported image open as a read-only hexadecimal dump. Binary panes support the command prompt, window menu, and leader.

The highlighted row follows the same file byte when the pane resizes. Scrolling with the mouse wheel or scrollbar keeps the same byte selected. The scrollbar mark shows where it is in the file, even when the row is out of view.

| Key | Action |
|-----|--------|
| `:` | Enter command mode |
| `j` / `↓` and `k` / `↑` | Move to the next or previous row |
| `PgDn` / `PgUp` | Move one page |
| `Home` | Jump to start |
| `G` / `End` | Jump to end |
| `g a` / `g m` | Goto last accessed / modified file |
| Mouse click | Set the current row |
| Mouse wheel | Scroll |
| `Ctrl+w` | Window menu |

## Prompts

Commands (`:`), search (`/`, `?`), and other text prompts open a popup in the center of the frame. Command completions list beside the input as you type, matched on the command name and annotated with what it does. Nothing is selected until you reach for it: the arrow keys step through the completions and put each one in the input as you go, stepping past either end brings back what you typed, and `Return` submits the line as shown. There is no command line: messages appear as notifications in the bottom-right corner, and the selected register and macro-recording indicator sit on the corner statusline.

| Key | Action |
|-----|--------|
| `←` / `→` / `Ctrl+b` / `Ctrl+f` | Move by character |
| `Ctrl+←` / `Ctrl+→` / `Alt+b` / `Alt+f` | Move by word |
| `Home` / `Ctrl+a` | Move to start |
| `End` / `Ctrl+e` | Move to end |
| `BkSp` / `Ctrl+h` | Delete char before caret |
| `Delete` / `Ctrl+d` | Delete char after caret |
| `Ctrl+w` / `Ctrl+BkSp` / `Alt+BkSp` | Delete word before caret |
| `Alt+d` / `Ctrl+Delete` / `Alt+Delete` | Delete word after caret |
| `Ctrl+u` | Delete to start |
| `Ctrl+k` | Delete to end |
| `↑` / `↓` / `Ctrl+p` / `Ctrl+n` | Step through completions |
| `Return` | Submit the line as shown |
| `Escape` | Cancel |

## Picker Navigation

When any picker is open (file picker, buffer picker, global search, etc.):

| Key | Action |
|-----|--------|
| `↑` / `Ctrl+p` / `Shift+Tab` | Move up |
| `↓` / `Ctrl+n` / `Tab` | Move down |
| `PageUp` | Move page up |
| `PageDown` | Move page down |
| `Home` | Jump to first item |
| `End` | Jump to last item |
| `BkSp` / `Ctrl+h` | Delete the last filter character |
| `Ctrl+BkSp` / `Alt+BkSp` | Delete the last filter word |
| `Ctrl+u` | Clear the filter |
| Terminal paste | Append text to the filter |
| `Ctrl+\` | Open the leader menu when pinned. Press `:` next to open the command prompt |
| `Return` | Open selected item |
| `Ctrl+s` | Open in horizontal split |
| `Ctrl+v` | Open in vertical split |
| `Ctrl+t` | Pin the picker on the left or return it to a popup |
| `Escape` / `Ctrl+c` | Close the popup or return focus to the last active editor pane when pinned |

Click the pin above the list to pin the picker, or click the unpin icon at the right end of its status bar to return it to a popup. With Nerd Fonts disabled, the controls are `[+]` and `[-]`. The pinned picker shows `PCK` in its status bar and stays visible as you edit. Opening another picker replaces it in the left pane. Click the picker's title in its status bar, or run `:picker-switch`, to choose another picker to switch to. Use the window keys or click to focus it. The command prompt returns focus to the last active pane. To close the pinned picker, focus it and press `Ctrl+w q`. Saving and restoring a session brings back the pinned picker and its filter.

While the pinned picker has focus, the Preview popup appears over the panes on the right. Drag its border to resize it. Its width and height settings are shared with the floating picker. The pinned File Explorer previews files. Scroll over a preview to read it, or click it to activate the selected row. Clicking text places the cursor where you clicked in the opened file. Clicking a row in a hex preview makes the corresponding byte current in the opened file. The preview closes when focus leaves the picker.

Pickers that group their rows, such as the changed-file and diagnostics pickers, can collapse a group to its heading. A collapsed heading shows how many rows it holds, and the picker remembers which groups are collapsed until the session ends. Typing a filter shows every match, collapsed or not.

| Key | Action |
|-----|--------|
| `←` | Collapse the group of the selected row |
| `→` | Expand the selected heading |
| `Return` / click | Collapse or expand the selected heading |

The changed-file picker adds:

| Key | Action |
|-----|--------|
| `Ctrl+a` | Stage the selected file |
| `Ctrl+r` | Unstage a staged file, or discard the changes of an unstaged one |
| `Ctrl+g` | Add an untracked file to `.gitignore` |

Discarding asks for confirmation first. The confirmation focuses **No**:

| Key | Action |
|-----|--------|
| `y` / `n` | Answer directly |
| `←` / `→` or `h` / `l` | Move between the buttons |
| `Return` | Take the focused answer |
| any other key | Cancel |

An untracked file is deleted rather than reverted.
