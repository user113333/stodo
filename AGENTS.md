# STODO agent instructions

## Scope

- Build a keyboard-driven terminal todo list in Go. Keep application logic in `main.go`. Use `console_windows.go` for Windows console mode setup and restoration.
- Support Linux and Windows.
- Prefer the Go standard library. If avoiding a third-party dependency would require substantial boilerplate, explain the tradeoff and ask the user before adding it.
- `golang.org/x/term` is approved for terminal input mode and terminal sizing.
- Keep `README.md` short and user-facing. Document how to build and install `stodo` from source and how to use it.
- Keep `stodo --help` in sync with the controls. Print usage, an example, and save behavior without requiring an interactive terminal.

## Files

- `stodo` opens an empty temporary list. `stodo filename.todo` opens a file-backed list and displays its path in the status bar. More than one argument is a usage error.
- Use UTF-8 with one item per line. Use `[ ] ` or `[+] ` followed by nonblank, printable text. Accept LF or CRLF on read and write LF. Reject malformed files with a useful startup error.
- For a missing file, start with an empty list and create the file on `q`. With a file open, `q` writes the items in order before exiting. Write and close a temporary file in the destination directory before replacing the destination. Keep the list open and show the error if saving fails.
- A temporary list is discarded on `q`. Ctrl+C exits without saving in either mode of operation.

## Display and selection

- Render each item starting with `[ ] ` when open or `[+] ` when done.
- Store each item's text as a single line. Word-wrap it to fit the terminal and align continuation lines with the item text. Break words that are wider than the available space.
- Highlight the selected item. Scroll as needed to keep the selection visible. Page Up and Page Down reveal portions of a selected item that exceeds the screen height.
- After deleting an item, select the next item if there is one, otherwise the previous item. Commands that require a selection do nothing when the list is empty.

## Normal mode

| Key | Action |
| --- | --- |
| `k` / `j` | Select the previous / next item. |
| `K` / `J` (Shift+K / Shift+J) | Move the selected item one position up / down and keep it selected. |
| `e` | Edit the selected item with its current text prefilled. |
| `S` | Edit the selected item from a blank draft. Keep the original until submission. |
| `a` | Start editing a new item. Append and select it when submitted. |
| `d` | Prompt before deleting the selected item. `y` confirms and `n` or `Esc` cancels. |
| `D` | Delete the selected item immediately. |
| `p` or Enter | Mark the selected item done. |
| `m` | Mark the selected item open. |
| Space | Toggle the selected item's completion. |
| `q` | Quit, saving if a file is open. |

## Edit mode

- Accept single-line input. Use Ctrl+B and Ctrl+F to move left and right. Backspace deletes the preceding character. Ctrl+W deletes preceding whitespace and the preceding word up to the next word boundary.
- `Enter` submits and returns to normal mode. Reject empty or whitespace-only text and stay in edit mode.
- `Esc` discards the pending edit and returns to normal mode. Canceling a new item leaves the list unchanged.
- Keep arrow keys unbound in both modes.

## Verify before shipping

- Verify the documented build and terminal behavior on Linux and Windows.
- Run `go test ./...`. Cover navigation and reordering, editing, completion, and file loading, saving, and failure handling.
- In a terminal, check empty-list behavior, wrapping, the keyboard controls, file status, quitting with and without a file, and terminal restoration on exit.
