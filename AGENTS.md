# STODO agent instructions

## Scope

- Build a keyboard-driven terminal todo list in Go. Keep application logic in `main.go`. Use `console_windows.go` for Windows console mode setup and restoration.
- Support Linux and Windows.
- Prefer the Go standard library. If avoiding a third-party dependency would require substantial boilerplate, explain the tradeoff and ask the user before adding it.
- `golang.org/x/term` is approved for terminal input mode and terminal sizing.
- Keep `README.md` short and user-facing. Document how to build and install `stodo` from source and how to use it.
- Each invocation of `stodo` opens an empty list. Keep the list in memory for the session. Saving and loading are outside the current scope.

## Display and selection

- Render each item starting with `[ ] ` when open or `[+] ` when done.
- Store each item's text as a single line. Word-wrap it to fit the terminal and align continuation lines with the item text. Break words that are wider than the available space.
- Highlight the selected item. Use Up and Down to move between items and scroll as needed to keep the selection visible.
- After deleting an item, select the next item if there is one, otherwise the previous item. Commands that require a selection do nothing when the list is empty.

## Normal mode

| Key | Action |
| --- | --- |
| `S` | Edit the selected item with its current text prefilled. |
| `a` | Start editing a new item. Append and select it when submitted. |
| `d` | Prompt before deleting the selected item. `y` confirms and `n` or `Esc` cancels. |
| `D` | Delete the selected item immediately. |
| `+` | Mark the selected item done. |
| `-` | Mark the selected item open. |
| `q` | Quit the app. |

## Edit mode

- Accept single-line input with Left, Right, and Backspace for editing.
- `Enter` submits and returns to normal mode. Reject empty or whitespace-only text and stay in edit mode.
- `Esc` discards the pending edit and returns to normal mode. Canceling a new item leaves the list unchanged.

## Verify before shipping

- Verify the documented build and terminal behavior on Linux and Windows.
- In a terminal, check empty-list behavior, navigation, wrapping, adding and editing, both deletion paths, completion changes, and quitting. Confirm that the terminal returns to its normal input and display state on exit.
