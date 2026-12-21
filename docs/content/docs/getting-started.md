---
title: "Getting Started"
weight: 10
---

# Getting Started

toe is a modal terminal editor built for systems programming.

## Requirements

- Go 1.27 or later when building from source
- A terminal with ANSI color support
- Language servers on `PATH`, see [Language Servers]({{< relref "/docs/lsp" >}})
- A Kitty graphics capable terminal
- Nerd Font glyphs for enhanced UI

## Installing

### Homebrew

Install the latest release with Homebrew (recommended):

```sh
brew install kode4food/tap/toe
```

### Debian

On Debian 13 (amd64 or arm64), install the `toed` package from the kode4food APT repository:

```sh
curl -fsSL https://kode4food.github.io/apt/install.sh | sudo sh -s -- toed
```

The Debian package installs the editor as `toed`, because Debian's `toe` command lists terminfo entries. Updates arrive through `sudo apt upgrade`.

### From Source

To build and install the current source:

```sh
git clone https://github.com/kode4food/toe
cd toe
make install   # installs to $GOPATH/bin
```

To build without installing:

```sh
make build   # writes to dist/toe
```

## Opening Files

```sh
toe                        # open in current directory
toe path/to/file.go        # open a single file
toe file1.go file2.go      # open multiple files
toe path/to/project        # use a directory as the project root
```

Only the first positional argument may be a directory.

## Modes

toe is a modal editor. Every key press means something different depending on the current mode.

| Mode | How to enter | Purpose |
|------|-------------|---------|
| **Normal** | `Escape` (or start here) | Navigation, commands, editing operations |
| **Insert** | `i`, `a`, `o`, `A`, `I`, `O` | Type text |
| **Select** | `v` | Extend and manipulate selections |
| **Image** | Open or focus an image pane | Zoom and window commands |
| **Binary** | Open a non-text, non-image file | Scroll a read-only hex dump |
| **Terminal** | Open or focus a terminal pane | Shell input and window commands |

The mode is shown in the status bar at the bottom of the screen.

## First Steps

After opening a file:

```
h j k l       move left / down / up / right
i             enter Insert mode before cursor
Escape        return to Normal mode
u             undo
U             redo
```

Use `Space` or `Ctrl+\` to open the leader menu. In terminal panes, use `Ctrl+\`.

### Saving and Quitting

```
:w            write current document
:q            quit if all documents are saved
:wq           write all documents and quit
:q!           quit without saving
:wq!          write all documents and quit, discarding scratch buffers
```

### Finding Files

```
Space+f       open file picker
Space+b       open buffer picker
Space+g       open changed-file picker
Space+/       global search
```

Start typing to filter. `Enter` opens the selection.

Image files open in image panes when the terminal supports the Kitty graphics protocol. File picker previews also show PNG, JPEG, and GIF images in the preview pane. Other non-text files open as a read-only hexadecimal dump.

### Groups

```
Ctrl+w s        split down
Ctrl+w v        split right
Ctrl+w q        close current pane
Ctrl+w z        toggle pane maximize
Shift+arrows    navigate between panes (also Ctrl+w arrows)
```

### Command Mode

Press `:` in Normal mode to type a command, or press `Ctrl+\`, then `:` in terminals, pinned pickers, and Insert mode. Use the arrow keys to step through completions. `Space+?` opens the command palette.

→ See [Key Bindings]({{< relref "/docs/key-bindings" >}}) for the complete reference.
