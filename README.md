# STODO 1.1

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

- Run `stodo --help` for examples and keyboard shortcuts.
- Run `stodo` for a temporary list that is discarded on exit.
- Run `stodo filename.todo` to open a list. Press `q` to save and quit. If the file is missing, STODO creates it when you save. The status bar shows the file path. If saving fails, the list stays open so you can retry.
- Todo files use plain UTF-8 with one item per line, such as `[ ] Make pizza` or `[+] Buy flour`.

## Controls

| Key | Action |
| --- | --- |
| `k` / `j` | Select the previous / next todo |
| `K` / `J` (Shift+K / Shift+J) | Move the selected todo up / down |
| Page Up / Page Down | Scroll through a selected todo that exceeds the screen height |
| `a` | Add a todo |
| `e` / `S` | Edit the selected text / start with a blank draft |
| `d` | Delete after confirmation (`y` to confirm, `n` or `Esc` to cancel) |
| `D` | Delete immediately |
| `p` or Enter / `m` | Mark done / reopen |
| Space | Toggle completion |
| `q` | Quit, saving if a file is open |

While editing, use Ctrl+B and Ctrl+F to move left and right, Backspace to delete a character, and Ctrl+W to delete the previous word. Press Enter to apply the edit or Esc to cancel. Ctrl+C quits without saving.
