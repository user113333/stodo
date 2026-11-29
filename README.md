# STODO 1.3.1

STODO is a keyboard-driven todo list for Linux and Windows terminals.

## Build and install

With Go 1.24 or later installed, run these commands from the project directory.

**Linux**

```sh
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/stodo" .
```

Add `$HOME/.local/bin` to your `PATH` if needed, then run `stodo`.

**Windows (PowerShell)**

```powershell
go build -o stodo.exe .
.\stodo.exe
```

To run `stodo` from any directory, place `stodo.exe` in a directory on your `PATH`.

## Use

| Option | Effect |
| --- | --- |
| `-h`, `--help` | Show command-line options |
| `-a`, `--archive` | Open the global archive |
| `-r`, `--read-only` | Start in read-only mode |
| `-n`, `--no-completion` | Disable text completion |
| `--version` | Show the installed version |

Use `stodo` for a temporary list, `stodo errands.todo` for a file-backed list, or `stodo -a` for the archive. Combine compatible flags before or after the filename, as in `stodo -r errands.todo --no-completion`. Use a filename or select the archive with `-a`. To use a name that starts with a dash, put `--` before it.

Todo files use UTF-8, one item per line. `[ ]` is open, `[+]` is completed, and `[x]` is ready for archive and shown with strikethrough. On `q`, a file-backed list keeps open and completed items and archives marked items. A temporary list archives marked items and discards the rest. A missing list file is created on save.

## Archive and completion

The global archive lives at `<user-config-directory>/stodo/archive.todo`, using Go's `os.UserConfigDir()`. A missing archive opens empty and is created on the first archive write. The status bar begins with **ARCHIVE** when you open it by flag or file path. It starts read-only. Press `r` and confirm to edit it.

Transfers become open items and receive a local timestamp in `YYYY-MM-DD HH:MM:SS` format. An archive save preserves every remaining item and its state, sorting newest first and keeping the order of ties. Transfers in the same batch start in reverse active-list order. New items added directly get a timestamp unless you supply a valid one. Editing a description preserves the entry's timestamp. Quitting an unchanged archive leaves the file alone.

STODO recovers malformed archive entries in memory. It defaults missing or malformed markers to open and keeps recognizable date and time parts. Missing timestamps are inferred between neighbors, from a single neighbor, or from the file's modification time. Recovery is written on the next archive save. Ordinary files retain strict validation.

In the editor, type at least three characters of a task description with the cursor at the end. The newest case-insensitive archive match with more text appears dimmed. Press Tab to accept the suffix and keep editing, or Enter to submit just the draft. Suggestions use a startup snapshot of the archive. A missing archive gives no suggestions. If the archive is unreadable, use `-n` to start an ordinary list without loading it.

## Controls

| Key | Action |
| --- | --- |
| `k` / `j` | Select the previous / next item |
| `K` / `J` | Move the selected item up / down |
| Page Up / Page Down | Scroll through a long selected item |
| `a` | Add an item below the selection |
| `e` / `S` | Edit existing text / start with a blank draft |
| `d` / `D` | Delete with confirmation / delete immediately |
| `m` / `p` or Enter / `x` | Mark open / completed / ready for archive |
| Space | Cycle open → completed → ready for archive → open |
| `r` | Toggle read-only. Enabling editing asks first. |
| `q` / Ctrl+C | Save and quit / ask to quit without saving |

Confirm with `y`. Cancel with `n` or Esc. Read-only mode blocks changes and keeps pending changes available to save on `q`. Ctrl+C during a prompt replaces it with the exit prompt. Canceling returns to the list or the current edit.

| Editing key | Action |
| --- | --- |
| Left or Ctrl+B / Right or Ctrl+F | Move one character left / right |
| Ctrl+Left / Ctrl+Right | Move one word left / right |
| Home or Ctrl+A / End or Ctrl+E | Move to the start / end |
| Backspace / Delete or Ctrl+D | Delete the preceding / following character |
| Ctrl+W or Ctrl+Backspace / Ctrl+Delete | Delete the preceding / following word |
| Tab | Accept the suggested suffix |
| Enter / Esc | Apply the edit / cancel |

Modified keys and strikethrough depend on terminal support. Use the alternative bindings if your terminal intercepts a shortcut.

## Save failures and recovery

STODO replaces each file separately and writes the archive first. If the active file save fails afterward, transferred items are already in the archive and are removed from the in-memory list. Press `q` again after fixing the error. A crash or an unsafe exit between writes can leave copies in both files. Check the archive before re-archiving those items.

Archive saves use an `archive.todo.lock` directory to coordinate STODO sessions. A stale archive editor must reopen the archive before it can save. After a crash, remove the lock directory only once you've confirmed no save is running. External editors can bypass this lock. For two sessions editing the same active file, the last save wins.
