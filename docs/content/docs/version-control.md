---
title: "Version Control"
weight: 55
---

# Version Control

toe has built-in Git support for changed files and per-line diffs.

## Diff Gutters

When a file is tracked by git, toe shows line changes in the gutter:

| Marker | Meaning |
|--------|---------|
| <span class="gutter-mark vcs-added">▍</span> | Added lines |
| <span class="gutter-mark vcs-modified">▍</span> | Modified lines |
| <span class="gutter-mark vcs-removed">▔</span> | Removed lines |

Colors follow the active theme; the swatches above use the default `mocha`.

The same changes are marked on the scrollbar, including the ones scrolled off screen, unless the `scrollbar` option is turned off.

## Change Navigation

| Key | Command | Action |
|-----|---------|--------|
| `]g` | `goto-next-change` | Jump to the next changed hunk |
| `[g` | `goto-prev-change` | Jump to the previous changed hunk |
| `]G` | `goto-last-change` | Jump to the last changed hunk |
| `[G` | `goto-first-change` | Jump to the first changed hunk |

## Changed Files

Use `Space+g` or `:changed-file-picker` to list changed workspace files and preview their diffs.

If the workspace is inside a Git repository, toe lists that repository’s changes. Otherwise it looks for repositories up to two folders below the workspace, skipping hidden folders and stopping at each repository.

When toe finds multiple repositories, each one with changes gets a heading. You can collapse Staged Changes and Changes independently for each repository. Saved sessions remember those choices by repository path.

Each entry carries its change status. With `nerd-fonts` disabled, the short label in the second column is shown instead of the glyph:

| Status | Plain | Meaning |
|--------|-------|---------|
| {{< glyph "diff-added-16" "vcs-added" >}} | `A` | Added file |
| {{< glyph "diff-modified-16" "vcs-modified" >}} | `M` | Modified file |
| {{< glyph "diff-removed-16" "vcs-removed" >}} | `D` | Deleted file |
| {{< glyph "diff-renamed-16" "vcs-renamed" >}} | `R` | Renamed file |
| {{< glyph "question-16" "vcs-untracked" >}} | `?` | Untracked file |
| {{< glyph "alert-16" "vcs-conflict" >}} | `!` | Conflicted file |

The preview marks added and removed lines with `+` and `-` and a tinted background.

Pin Changed Files with `Ctrl+t` to see the selected diff in a popup over the right-hand panes while the picker has focus. Click a removed line to jump to the start of the deletion in the working file.

## Resetting Changes

Use `:reset-diff-change` to reset the changed hunk under each selection back to the git base version.

Aliases:

```text
:reset-diff-change
:diff-reset
```

## Statusline

When configured, the `version-control` statusline element displays the current git head or branch name.
