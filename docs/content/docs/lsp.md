---
title: "Language Servers"
weight: 50
---

# Language Servers

toe ships preconfigured language servers for its first-class languages. Each server must be installed on your `PATH`.

| Language | Language server | Format on save |
| --- | --- | --- |
| Go | `gopls` | Yes, through `gopls` |
| C | `clangd` | No |
| C3 | `c3lsp` | Yes, with `c3fmt` |
| Odin | `ols` | Yes, through `ols` |
| Python | `pyright` | No |
| Zig | `zls` | Yes, through `zls` |

Bundled configs also cover Bash, Dockerfile, GraphQL, HCL, JavaScript, TypeScript, JSON, Markdown, Protobuf, TOML, and YAML servers. Any other server can be selected and configured in `languages.toml`.

## Configuring a Language Server

Add a `[language-server.<name>]` section and reference it from the language:

```toml
# $XDG_CONFIG_HOME/toe/languages.toml

[language-server.gopls]
command = "gopls"
args = ["-remote=auto"]          # optional
environment = { GOFLAGS = "-mod=mod" }  # optional
timeout = 30                     # optional, seconds

[[language]]
name = "go"
language-servers = ["gopls"]
```

### Python

toe also bundles configs for `ty`, a type checker that can replace Pyright, and `ruff`, which adds linting and formatting. To use Ruff alongside Pyright and format on save:

```toml
[[language]]
name = "python"
language-servers = ["pyright", "ruff"]
auto-format = true
```

## Project Roots

A language's `roots` lists the files that mark a project root, in order of preference. Go uses `roots = ["go.work", "go.mod"]`. toe starts a server in the nearest folder that holds the earliest-listed marker found above the file, so a `go.work` above a module wins over the module's own `go.mod`, and every module of that workspace shares one server.

## Workspace Config

In trusted workspaces, toe merges `.toe/languages.toml` over your user settings.

## Available Language Server Features

| Feature | Key | Command |
|---------|-----|---------|
| Go to definition | `gd` | `goto-definition` |
| Go to declaration | `gD` | `goto-declaration` |
| Go to type definition | `gy` | `goto-type-definition` |
| Go to implementation | `gi` | `goto-implementation` |
| Go to references | `gr` | `goto-reference` |
| Select all references | `Space+h` | `select-references-to-symbol-under-cursor` |
| Hover docs | `Space+k` | `hover` |
| Rename symbol | `Space+r` | `rename-symbol` |
| Code actions | `Space+a` | `code-action` |
| Format selection | `=` | `format-selections` |
| Format document | `:format` | `format` |
| Signature help | (auto in Insert) | `signature-help` |
| Completion | `Ctrl+x` (or auto) | `completion` |
| Document symbols | `Space+s` | `symbol-picker` |
| Workspace symbols | `Space+S` | `workspace-symbol-picker` |
| Workspace commands | `Space+c` | `lsp-workspace-command` |

## Completion

In Insert mode, press `Ctrl+x` to request completions. toe also requests them when you pause typing or type a trigger character supplied by the language server, such as `.`.

You can [configure the delay and minimum trigger length]({{< relref "/docs/configuration" >}}#completion).

### Completion Kinds

The completion popup marks each candidate with its kind, colored by the theme scope in the last column. Terminals without a Nerd Font show the short label instead:

| Icon | Kind | Plain | Theme scope |
|------|------|-------|-------------|
| {{< glyph "symbol-key" "kind-string" >}} | `text` | `Txt` | `string` |
| {{< glyph "symbol-method" "kind-function" >}} | `function` | `Fun` | `function` |
| {{< glyph "symbol-method" "kind-function" >}} | `method` | `Mth` | `function` |
| {{< glyph "symbol-method" "kind-function" >}} | `constructor` | `Ctr` | `function` |
| {{< glyph "symbol-field" "kind-variable-other-member" >}} | `field` | `Fld` | `variable.other.member` |
| {{< glyph "symbol-variable" "kind-variable-parameter" >}} | `variable` | `Var` | `variable.parameter` |
| {{< glyph "symbol-class" "kind-type" >}} | `class` | `Cls` | `type` |
| {{< glyph "symbol-interface" "kind-type" >}} | `interface` | `Ifc` | `type` |
| {{< glyph "symbol-namespace" "kind-namespace" >}} | `module` | `Mod` | `namespace` |
| {{< glyph "symbol-property" "kind-variable-other-member" >}} | `property` | `Prp` | `variable.other.member` |
| {{< glyph "symbol-ruler" "kind-type" >}} | `unit` | `Unt` | `type` |
| {{< glyph "symbol-enum" "kind-constant" >}} | `value` | `Val` | `constant` |
| {{< glyph "symbol-enum" "kind-constant" >}} | `enum` | `Enm` | `constant` |
| {{< glyph "symbol-keyword" "kind-keyword" >}} | `keyword` | `Kwd` | `keyword` |
| {{< glyph "symbol-snippet" "kind-string" >}} | `snippet` | `Snp` | `string` |
| {{< glyph "symbol-color" "kind-string" >}} | `color` | `Clr` | `string` |
| {{< glyph "file" "kind-string" >}} | `file` | `Fil` | `string` |
| {{< glyph "go-to-file" "kind-variable-other-member" >}} | `reference` | `Ref` | `variable.other.member` |
| {{< glyph "folder" "kind-string" >}} | `folder` | `Dir` | `string` |
| {{< glyph "symbol-constant" "kind-constant" >}} | `constant` | `Cst` | `constant` |
| {{< glyph "symbol-structure" "kind-type" >}} | `struct` | `Sct` | `type` |
| {{< glyph "symbol-event" "kind-string" >}} | `event` | `Evt` | `string` |
| {{< glyph "symbol-operator" "kind-operator" >}} | `operator` | `Opr` | `operator` |
| {{< glyph "symbol-parameter" "kind-type" >}} | `type param` | `Tpm` | `type` |
| {{< glyph "symbol-enum-member" "kind-constant" >}} | `enum member` | `Emb` | `constant` |

## Document Symbols

Press `Space+s` to browse symbols in the current document. The picker previews the selected symbol without moving the cursor. Press `Enter` to jump to it.

Pin the picker with `Ctrl+t` to follow the last document you focused. As you move through the list, the document pane scrolls to each symbol. Press `Enter` to stay there and return to the pane. Moving focus to the document also keeps the current position.

Press `Esc` to restore the original cursor, scroll position, and search highlights. Closing, unpinning, or switching pickers also cancels browsing.

## Workspace Symbols

Press `Space+S` to search for symbols across all running language servers.

## Diagnostics

toe underlines errors and warnings in the document, marks them in the gutter, and shows counts in the status bar. Rest the cursor on an underline to read the diagnostic in a popup.

## Restarting Servers

```
:lsp-restart             restart all servers for the current document
:lsp-restart gopls       restart a specific server
:lsp-stop                stop all servers
```

## Formatter

You can also configure a standalone formatter (runs when `auto-format = true` or when you invoke `=`):

```toml
[[language]]
name = "go"
auto-format = true
formatter = { command = "gofmt" }
```

If a language server and formatter are both configured, the formatter is used.
