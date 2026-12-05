# STODO agent instructions

## Scope

- Build a keyboard-driven terminal todo list in Go. Keep application logic in `src/main.go` and tests in `src/main_test.go`.
- Support Linux and Windows.
- Prefer the Go standard library. If avoiding a third-party dependency would require substantial boilerplate, explain the tradeoff and ask the user before adding it.
- Use `github.com/gdamore/tcell/v3` for terminal setup, restoration, keyboard events, resizing, and drawing.
- Keep `README.md` small and user-facing. Include a brief description and usage, Linux `make install`, direct Go build commands for `./src`, `stodo --help`, and a Versions subsection. Use short bullets and keep detailed reference material in `AGENTS.md`.
- Keep CLI help to usage and option descriptions. Help and `--version` must work before accessing the archive or starting the terminal UI.

## Releases

- Use `MAJOR.MINOR.PATCH` for new releases. Increment the major version for breaking changes, the minor version for backward-compatible features, and the patch version for fixes. Earlier two-part tags imply a patch version of zero.
- For each release, update the `version` constant in `src/main.go` and the README title, and add one short bullet describing what changed to the top of the README Versions subsection. Keep existing version notes and published tags. Use `Release STODO MAJOR.MINOR.PATCH` for the release commit and an annotated `vMAJOR.MINOR.PATCH` tag on that commit.

## Installation

- `make install` builds `./src` as `stodo` and installs to `~/.local` by default. Allow an alternative `PREFIX`, `BINDIR`, `DATADIR`, or packaging `DESTDIR`. Use `XDG_DATA_HOME` for desktop data when set for a per-user install.
- Install `stodo.desktop` to `applications` and `assets/stodo.svg` to `icons/hicolor/scalable/apps` in the data directory. Use `Terminal=true` and run the installed STODO executable directly so the launcher uses the desktop's terminal and the session ends on exit. Keep `DESTDIR` out of the generated launcher path.

## Files and archive

- Parse `-h`/`--help`, `-a`/`--archive`, `-t`/`--temporary`, `-r`/`--read-only`, and `-n`/`--no-completion`. Allow compatible options before or after at most one filename. Reject unknown options and mutually exclusive list selections.
- With no filename or list-selection option, open `.todo` under `os.UserHomeDir()`. A missing default list starts empty and is created on `q`. In temporary mode, start empty, skip archive completion, and discard everything on exit without reading or writing list or archive files.
- Use UTF-8 with one item per line and exactly one typed category per item. Accept all six markers in ordinary files and the archive. Preserve compatibility with `[ ]`, `[+]`, and `[x]` files. Accept LF and CRLF and write LF. Keep ordinary-file validation strict.
- Locate the archive with `os.UserConfigDir()` and `filepath.Join`. Recognize it by flag or file path, including relative paths and aliases of an existing archive. Start it read-only and keep an archive indicator before the filename. Missing archives start empty without creating any files.
- Recover archive markers and recognizable timestamp parts without dropping nonblank task text. Interpolate missing times in file order between neighbors, reuse a lone neighbor, or fall back to the file modification time. Keep recovery in memory until an intentional save. Report archive access errors when opening an archive or loading completion data.
- Transfer only `[x]` items from file-backed ordinary lists on `q`. Set transferred items to Normal and prefix the local time as `YYYY-MM-DD HH:MM:SS`. Save retained ordinary items in list order. Preserve every category when editing the archive itself. Timestamp new archive entries as needed and preserve existing times when editing descriptions. Sort archive saves newest first with stable ties. Quitting an unchanged archive leaves it alone.
- Keep temporary-file replacement and the archive lock. Reload and recover the current archive under the lock. Reject stale direct edits, and remove successfully transferred items from the session before saving the active file so retries skip those items. Preserve the archive and active-file crash and concurrency limitations in the README.

## Display and controls

- Preserve selection highlighting, word wrapping and aligned continuation lines, scrolling, and resizing. Apply the category color or strikethrough to item text, including wrapped lines. Draw markers in the default color.
- Use `k`/`j` for selection, `K`/`J` for moving items, and Page Up/Page Down for paging through long selected items. After deleting, select the next item if present or the previous one. Commands requiring a selection do nothing on an empty list.
- Use `a` to add an item below the selection and select the new item. Use `e` to edit existing text, `S` to start a blank draft, `d` to confirm deletion, and `D` to delete immediately.
- `c` shows the category choices in the status line and waits for a second key. A valid key changes the category and returns to normal input. Esc or an invalid key cancels the sequence and consumes that key. Use the shared command sequence dispatcher for two-key commands. Leave `m`, `p`, Enter, `x`, and Space unbound in normal mode.
- `cr` moves a newly Recurring item immediately below the contiguous Recurring items at the top and keeps it selected. Preserve the other items' order. Repeat `cr` or change to any other category to leave the item in place. `K`/`J` can move Recurring items freely.
- `r` enables read-only mode immediately and asks before enabling editing. A visible indicator marks read-only mode. Allow navigation, scrolling, and quitting while blocking edits, deletion, reordering, and category changes. Preserve earlier changes for `q`.
- Use one confirmation mechanism. `y` confirms and `n` or Esc cancels. Ignore unrelated input. Ctrl+C always opens the unsafe-exit prompt, replacing any existing prompt. Canceling preserves the underlying mode and any edit draft and cursor. Confirmed unsafe exit performs no further writes.

Keep category markers, styles, names, and shortcuts in one definition table.

| Command | Marker | Category | Text style |
| --- | --- | --- | --- |
| `cn` | `[ ]` | Normal | Default |
| `cd` | `[+]` | Done | `#81B29A` |
| `ca` | `[x]` | Archived | Default with strikethrough |
| `cp` | `[/]` | In progress | `#85A9D8` |
| `cr` | `[~]` | Recurring | `#DCC477` |
| `ci` | `[!]` | Important | `#D98282` |

## Single-line editing

- Move by character with Left/Right or Ctrl+B/Ctrl+F. Move by whitespace-delimited word with Ctrl+Left/Ctrl+Right. Home/Ctrl+A and End/Ctrl+E go to the beginning and end.
- Backspace deletes backward and Delete/Ctrl+D deletes forward. Ctrl+W/Ctrl+Backspace delete the preceding word and Ctrl+Delete deletes the following word. Share Unicode-aware boundary logic with word navigation.
- Enter applies the edit if nonblank. Esc discards the draft. Keep Up/Down unbound everywhere and Left/Right unbound in normal mode. Preserve Unicode cursor positioning and horizontal scrolling of the editor.
- Complete from a startup snapshot of archive descriptions ordered newest first with stable ties. At the end of a draft, match a prefix of at least three Unicode characters case-insensitively. Skip exact matches and timestamps. Draw one clipped, dimmed suffix without moving the cursor. Tab inserts the full suffix and keeps editing. With `-n`, skip completion and avoid loading the archive at startup unless it is the open list.

## Verify before shipping

- Run `gofmt`, `go test ./...`, and `go vet ./...`. Build `./src` with an explicit output name, such as `go build -o stodo ./src` on Linux or `go build -o stodo.exe ./src` on Windows. Isolate archive tests from the user's configuration directory.
- Verify Linux and Windows builds and exercise terminal behavior where a native runtime is available. Check the controls, wrapping, save and retry behavior, and terminal restoration on exit.
