# toe for macOS

A native Mac app that runs toe in windows and tabs, using [Ghostty](https://ghostty.org) as the terminal.

**Status: experimental.** Source builds only, not notarized. Built on Ghostty's internal library, pinned to one version with a small patch.

## Features

- One folder per tab, with windows and tabs restored at launch
- Open With and Open Recent support for files and folders
- Unsaved changes warning on close and quit
- Tabs match toe's theme and show language server activity
- Notifications from programs in terminal panes
- English, German, French, and Italian menus

## Building

Requires macOS 14, the Xcode Command Line Tools, Go 1.27, and Zig 0.17.

```sh
make build  # writes to .build/toe.app
make test   # builds, then runs the unit and integration tests
```

## Command Line

`toe.app/Contents/Resources/toe-app [--wait] [path...]` opens files and folders in the app. `--wait` returns once the window closes, for use as `$EDITOR`.

## Configuration

The editor reads `~/.config/toe`. Terminal settings go in `~/.config/toe/ghostty`, in Ghostty's format.
