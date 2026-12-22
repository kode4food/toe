# Thom's Own Editor (toe) <img src="./docs/img/logo.png" align="right" height="100"/>

![Build Status](https://github.com/kode4food/toe/actions/workflows/build.yml/badge.svg) [![Code Coverage](https://qlty.sh/gh/kode4food/projects/toe/coverage.svg)](https://qlty.sh/gh/kode4food/projects/toe) [![Maintainability](https://qlty.sh/gh/kode4food/projects/toe/maintainability.svg)](https://qlty.sh/gh/kode4food/projects/toe) [![GitHub](https://img.shields.io/badge/License-MIT-green.svg)](https://github.com/kode4food/toe/blob/main/LICENSE)

**toe** is a modal terminal editor for systems programming.

toe is my daily driver. It is 0.x software: the editing core is settled, while configuration keys, commands, and defaults can still change between releases.

![toe screenshot](./docs/img/screenshot.png)

## Super Opinionated

toe is opinionated because it is built for one tight workflow: systems programming from a terminal without growing into a general-purpose IDE. It favors modal editing and a small set of deliberate defaults over plugin sprawl or endless knobs.

- Modal editing: normal, insert, and selection modes; multi-cursor editing; undo and redo
- Project navigation: multiple buffers, split views, fuzzy file/buffer pickers, global search, file and diff previews, image panes, binary/hex panes, and an integrated terminal pane
- Language tooling: syntax highlighting, language server completion, hover, signature help, formatting, symbols, code actions, rename, go-to navigation, and diagnostics
- Editor display: soft wrap, rulers, whitespace rendering, indent guides, gutters, configurable cursor shapes, and statusline elements
- Version control: git diff gutters, changed-hunk navigation and reset, and a changed-file picker with unified diff previews
- Project state: workspace trust, user/workspace TOML config, EditorConfig, session persistence, external file change detection, and clean-buffer reloads
- 4 Catppuccin themes: frappe, latte, macchiato, mocha

## Scope

- **First-class languages.** Go, C, C3, Odin, Python, and Zig each ship with a Tree-sitter grammar for highlighting and text objects and a preconfigured language server. Other languages get syntax highlighting, and many get a bundled language server config; any server can be added in `languages.toml`.
- **Version control is Git.** Diff gutters, hunk navigation and reset, and the changed-file picker all run against the git binary.
- **Terminal capability.** Image panes need a terminal that speaks the Kitty graphics protocol; other binary files open as a read-only hex dump. Nerd Font glyphs are on by default and fall back to short ASCII labels.
- **Clipboard.** toe uses `pbcopy`/`pbpaste`, `xclip`, `xsel`, or `wl-copy`/`wl-paste` when present, with an OSC 52 fallback so copies reach the clipboard over SSH.

## Requirements

- Go 1.27 when building from source
- A terminal with ANSI color support
- Language servers on `PATH`, see `docs/content/docs/lsp.md`
- A Kitty graphics capable terminal
- Nerd Font glyphs for enhanced UI

## Install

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

To build the current source:

```sh
make build    # writes to dist/toe
make install  # installs to $GOPATH/bin
```

## Usage

```sh
toe
toe path/to/file.go
toe file1 file2
toe path/to/project
```

When the first argument is a directory, toe uses it as the project root.

## Configuration

```text
$XDG_CONFIG_HOME/toe/config.toml
$XDG_CONFIG_HOME/toe/languages.toml
```

Workspace config goes in `.toe/config.toml` and `.toe/languages.toml` at the project root.

Workspace config is trust-gated. See `docs/content/docs/configuration.md` for details.

```text
:workspace-trust
:workspace-untrust
```

## Changes

See [CHANGELOG.md](./CHANGELOG.md) for what shipped in each release.

## Development

```sh
make pre-commit   # run this before committing
make test
make coverage
```

## Acknowledgements

toe is possible because of excellent terminal UI, parsing, syntax highlighting, and theme projects:

- The [Charm team](https://charm.land/) for [Bubble Tea](https://github.com/charmbracelet/bubbletea), which gives toe its TUI runtime, input handling, and terminal output
- The [Tree-sitter project](https://tree-sitter.github.io/tree-sitter/) for the incremental parsing stack and grammars behind toe's Tree-sitter highlighting
- The [Chroma project](https://github.com/alecthomas/chroma), the pure-Go syntax highlighter toe uses as its highlighting fallback
- The [Catppuccin project](https://catppuccin.com/) for the Latte, Frappe, Macchiato, and Mocha palettes. toe ships only Catppuccin themes because I love them and I don't care if you don't ;-)
