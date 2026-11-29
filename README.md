# STODO 1.3.1

STODO is a keyboard-driven todo list for Linux and Windows terminals.

- Run `stodo` for a temporary list, `stodo tasks.todo` for a saved list, or `stodo -a` for the archive. Use `r` and confirm to unlock a read-only list.
- Use `j`/`k` to select, `a` to add below, `e` to edit, and `d` to delete. In the editor, Tab accepts a suggestion and Enter applies the draft.
- Use `m` for open, `p` for completed, and `x` for archive. Press `q` to save and quit. It transfers marked items to the archive and discards the rest of a temporary list. Ctrl+C asks before quitting without saving.
- Archive and active-file saves are separate. An interruption can leave copies in both. The last save to a shared active file wins.

## Build and install

With Go 1.24 or later, run from the project directory.

```sh
go build .
go install .
```

Add Go's bin directory to your PATH to run the installed command.

```sh
stodo --help
```

## Versions

- **1.3.1** — Insert new items below the selection and report the installed version with `--version`.
- **1.3** — Add archive-based completion, CLI flags, and archive recovery and sorting. Confirm before unlocking read-only mode.
- **1.2** — Add the global archive, three task states, read-only mode, and word editing. Included in the 1.3 release.
- **1.1** — Move terminal handling to tcell.
- **1.0** — Promote the 0.3 feature set to the stable release.
- **0.3** — Reorder with Shift+J/Shift+K and add `--help`.
- **0.2** — Save todo files, add Vim-style navigation, and expand editing and task-state shortcuts.
- **0.1** — Introduce the temporary terminal todo list.
