# STODO 0.1

STODO is a keyboard-driven todo list for Linux and Windows terminals. Run `stodo` to open an empty list. Todos are kept for the current session and discarded when you quit.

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

## Controls

| Key | Action |
| --- | --- |
| Up / Down | Select a todo |
| Page Up / Page Down | Scroll through a selected todo that exceeds the screen height |
| `a` | Add a todo |
| `S` | Edit the selected todo |
| `d` | Delete after confirmation (`y` to confirm, `n` or `Esc` to cancel) |
| `D` | Delete immediately |
| `+` / `-` | Mark done / reopen |
| `q` | Quit |

While editing, use Left and Right to move the cursor and Backspace to delete. Press `Enter` to apply the edit or `Esc` to cancel. Open todos show `[ ]` and completed todos show `[+]`.
