# STODO 1.4.2

STODO is a keyboard-driven todo list for Linux and Windows terminals.

- Run `stodo` to open `~/.todo`, `stodo tasks.todo` for another saved list, or `stodo -a` for the archive. Use `r` and confirm to unlock a read-only list.
- Run `stodo -t` or `stodo --temporary` for an empty session that reads and writes no list or archive files.
- Use `j`/`k` to select, `a` to add below, `e` to edit, and `d` to delete. In the editor, Tab accepts a suggestion and Enter applies the draft.
- Press `c` for category shortcuts, then `n` for Normal, `d` for Done, `a` for Archived, `p` for In progress, `r` for Recurring, or `i` for Important. Esc cancels.
- Press `q` to save and quit. It transfers `[x]` items from ordinary lists to the archive and discards temporary lists. Ctrl+C asks before quitting without saving.
- Archive and active-file saves are separate. An interruption can leave copies in both. The last save to a shared active file wins.

## Build and install

With Go 1.24 or later, run from the project directory. On Linux, GNU Make builds and installs STODO, its launcher, and its icon.

```sh
make install
```

Open **STODO** from your application menu. It runs in a dedicated terminal session that ends when you quit with `q`. For command-line use, add `~/.local/bin` to your `PATH`.

To build directly, run `go build -o stodo ./src` on Linux or `go build -o stodo.exe ./src` on Windows.

```sh
stodo --help
```

## Versions

- **1.4.2** — Open `~/.todo` by default and add `-t` for temporary lists with no file or archive access.
- **1.4.1** — Move Go source to `src` and add `make install` with a Linux desktop launcher and icon.
- **1.4.0** — Add colored categories and `c` shortcuts. Promoting an item to Recurring moves it into the leading recurring group.
- **1.3.1** — Insert new items below the selection and report the installed version with `--version`.
- **1.3** — Add archive-based completion, CLI flags, and archive recovery and sorting. Confirm before unlocking read-only mode.
- **1.2** — Add the global archive, three task states, read-only mode, and word editing. Included in the 1.3 release.
- **1.1** — Move terminal handling to tcell.
- **1.0** — Promote the 0.3 feature set to the stable release.
- **0.3** — Reorder with Shift+J/Shift+K and add `--help`.
- **0.2** — Save todo files, add Vim-style navigation, and expand editing and task-state shortcuts.
- **0.1** — Introduce the temporary terminal todo list.
