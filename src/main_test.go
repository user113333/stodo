package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
)

func TestSelectionAndDeletion(t *testing.T) {
	a := app{items: []todo{{text: "first"}, {text: "second"}, {text: "third"}}}
	a.handle('K')
	a.handle('j')
	a.handle('K')
	if a.current != 0 || a.items[0].text != "second" {
		t.Fatalf("K should move the selected item up: %+v", a)
	}
	a.handle('J')
	if a.current != 1 || a.items[1].text != "second" {
		t.Fatalf("J should move the selected item down: %+v", a)
	}
	a.handle('k')
	a.handle('d')
	a.handle(keyEscape)
	a.handle('d')
	a.handle('y')
	if a.current != 0 || len(a.items) != 2 || a.items[0].text != "second" {
		t.Fatalf("confirmed deletion should select the next item: %+v", a)
	}
	a.handle('j')
	a.handle('J')
	a.handle('D')
	if a.current != 0 || len(a.items) != 1 || a.items[0].text != "second" {
		t.Fatalf("deleting the last item should select the previous one: %+v", a)
	}
}

func TestAddInsertsBelowSelection(t *testing.T) {
	a := app{items: []todo{{text: "first"}, {text: "selected"}, {text: "last"}}, current: 1}
	a.handle('a')
	typeText(&a, "new item")
	a.handle('\r')
	want := []todo{{text: "first"}, {text: "selected"}, {text: "new item"}, {text: "last"}}
	if a.current != 2 || !slices.Equal(a.items, want) {
		t.Fatalf("want new item selected below the previous selection, got index %d and items %v", a.current, a.items)
	}
}

func TestCategoryCommands(t *testing.T) {
	a := app{items: []todo{{text: "task"}}}
	a.handle('c')
	menu := renderedText(&a)
	for _, hint := range []string{"[n] Normal", "[d] Done", "[a] Archived", "[p] In progress", "[r] Recurring", "[i] Important", "[Esc] Cancel"} {
		if !strings.Contains(menu, hint) {
			t.Errorf("category menu is missing %q: %q", hint, menu)
		}
	}
	a.handle(keyEscape)
	for _, test := range []struct {
		command string
		want    category
	}{
		{"cd", categoryDone}, {"ca", categoryArchived}, {"cp", categoryInProgress},
		{"cr", categoryRecurring}, {"ci", categoryImportant}, {"cn", categoryNormal},
	} {
		typeText(&a, test.command)
		if a.items[0].category != test.want || a.commandPrefix != 0 || a.mode != normal {
			t.Errorf("%s did not change category and finish the sequence: %+v", test.command, a)
		}
	}
	for _, pressed := range []key{'m', 'p', '\r', 'x', ' '} {
		a.handle(pressed)
	}
	if a.items[0].category != categoryNormal {
		t.Fatal("old category shortcuts should be unbound")
	}
	for _, pressed := range []key{keyEscape, 'q', 'e', 'c', 'z'} {
		a.handle('c')
		if a.handle(pressed) || a.commandPrefix != 0 || a.mode != normal || a.items[0].category != categoryNormal {
			t.Fatalf("key %v should cancel the sequence without an action: %+v", pressed, a)
		}
	}
	a.handle('c')
	a.handleEvent(tcell.NewEventKey(tcell.KeyF1, "", tcell.ModNone))
	if a.commandPrefix != 0 {
		t.Fatal("an unbound terminal key should cancel the sequence")
	}
	a.handle('c')
	a.handle(keyInterrupt)
	if a.commandPrefix != 0 || a.pending != confirmExit {
		t.Fatal("Ctrl+C should dismiss the sequence and open the exit prompt")
	}
	a.handle('n')
	a.handle('r')
	typeText(&a, "ci")
	if a.commandPrefix != 0 || a.items[0].category != categoryNormal {
		t.Fatal("read-only lists should block category commands")
	}
}

func TestRecurringPromotion(t *testing.T) {
	a := app{items: []todo{
		{text: "head", category: categoryRecurring},
		{text: "gap"},
		{text: "scattered", category: categoryRecurring},
		{text: "promoted", category: categoryImportant},
		{text: "tail"},
	}, current: 3}
	typeText(&a, "cr")
	want := []todo{
		{text: "head", category: categoryRecurring},
		{text: "promoted", category: categoryRecurring},
		{text: "gap"},
		{text: "scattered", category: categoryRecurring},
		{text: "tail"},
	}
	if a.current != 1 || !slices.Equal(a.items, want) {
		t.Fatalf("promotion should follow the leading recurring group: %+v", a)
	}
	a.handle('J')
	want[1], want[2] = want[2], want[1]
	typeText(&a, "cr")
	if a.current != 2 || !slices.Equal(a.items, want) {
		t.Fatalf("manual moves should work and cr should leave recurring items alone: %+v", a)
	}
	a.handle('K')
	want[1], want[2] = want[2], want[1]
	typeText(&a, "ci")
	want[1].category = categoryImportant
	if a.current != 1 || !slices.Equal(a.items, want) {
		t.Fatalf("another category should keep the item in place: %+v", a)
	}
	b := app{items: []todo{{text: "first"}, {text: "scattered", category: categoryRecurring}, {text: "promoted"}}, current: 2}
	typeText(&b, "cr")
	if b.current != 0 || b.items[0].text != "promoted" || b.items[1].text != "first" || b.items[2].text != "scattered" {
		t.Fatalf("promotion with no leading recurring group should go first: %+v", b)
	}
}

func TestEditControls(t *testing.T) {
	a := app{items: []todo{{text: "first čaj  ", category: categoryDone}}}
	a.handle('S')
	if len(a.draft) != 0 {
		t.Fatalf("S should start a blank draft: %q", a.draft)
	}
	a.handle('\r')
	if a.mode != editing || !a.invalid {
		t.Fatal("empty edit should remain open")
	}
	a.handle(keyEscape)
	a.handle('e')
	if got := string(a.draft); got != "first čaj  " {
		t.Fatalf("e should prefill the unchanged item, got %q", got)
	}
	a.handle(ctrlW)
	a.handle(ctrlB)
	a.handle('!')
	a.handle(ctrlF)
	a.handle(127)
	a.handle('\r')
	if got := a.items[0]; got != (todo{text: "first!", category: categoryDone}) {
		t.Fatalf("unexpected edited item: %+v", got)
	}
}

func TestUnboundArrowEventsAreIgnored(t *testing.T) {
	a := app{items: []todo{{text: "first"}, {text: "second"}, {text: "third"}}, current: 1}
	for _, key := range []tcell.Key{tcell.KeyUp, tcell.KeyDown, tcell.KeyLeft, tcell.KeyRight} {
		a.handleEvent(tcell.NewEventKey(key, "", tcell.ModNone))
		if a.current != 1 {
			t.Fatalf("arrow %v moved selection", key)
		}
	}
	a.handle('e')
	a.handle(ctrlB)
	for _, key := range []tcell.Key{tcell.KeyUp, tcell.KeyDown} {
		a.handleEvent(tcell.NewEventKey(key, "", tcell.ModNone))
		if a.cursor != 5 {
			t.Fatalf("arrow %v moved the edit cursor", key)
		}
	}
}

func TestPasteEvents(t *testing.T) {
	var a app
	a.handle('a')
	a.handleEvent(tcell.NewEventPaste(true))
	a.handleEvent(tcell.NewEventKey(tcell.KeyRune, "čaj", tcell.ModNone))
	a.handleEvent(tcell.NewEventKey(tcell.KeyCtrlJ, "", tcell.ModCtrl))
	a.handleEvent(tcell.NewEventKey(tcell.KeyRune, "kava", tcell.ModNone))
	a.handleEvent(tcell.NewEventPaste(false))
	a.handleEvent(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	if !slices.Equal(a.items, []todo{{text: "čaj kava"}}) {
		t.Fatalf("paste should produce one todo, got %+v", a.items)
	}
}

func renderedText(a *app) string {
	screen := &textScreen{}
	a.render(screen)
	return screen.text.String()
}

type textScreen struct {
	tcell.Screen
	text             strings.Builder
	width, height    int
	struck           []string
	cursorX, cursorY int
	ghost            string
	ghostX, ghostY   int
	styles           map[string]tcell.Style
}

func (s *textScreen) Size() (int, int) {
	if s.width == 0 {
		return 200, 8
	}
	return s.width, s.height
}
func (s *textScreen) HideCursor() {}
func (s *textScreen) Clear() {
	s.text.Reset()
	s.struck = nil
	s.ghost = ""
	clear(s.styles)
}
func (s *textScreen) ShowCursor(x, y int) { s.cursorX, s.cursorY = x, y }
func (s *textScreen) PutStr(_, _ int, text string) {
	s.text.WriteString(text)
	s.text.WriteByte('\n')
}
func (s *textScreen) PutStrStyled(x, y int, text string, style tcell.Style) {
	if s.styles != nil {
		s.styles[text] = style
	}
	if style.HasDim() {
		s.ghost, s.ghostX, s.ghostY = text, x, y
	}
	if style.HasStrikeThrough() {
		s.struck = append(s.struck, text)
	}
	s.PutStr(x, y, text)
}

func TestTodoFiles(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "list.todo")
	items, err := loadTodos(filename)
	if err != nil || len(items) != 0 {
		t.Fatalf("missing file should start empty: %v, %v", items, err)
	}
	if _, err := os.Stat(filename); !os.IsNotExist(err) {
		t.Fatalf("load should leave the missing file alone: %v", err)
	}
	a := app{filename: filename, items: []todo{{text: "čaj"}, {text: strings.Repeat("a", 70000), category: categoryDone}}}
	if !strings.Contains(renderedText(&a), "list.todo") {
		t.Fatal("file path missing from status bar")
	}
	if !a.handle('q') {
		t.Fatalf("save and quit failed: %s", a.saveError)
	}
	items, err = loadTodos(filename)
	if err != nil || !slices.Equal(items, a.items) {
		t.Fatalf("saved list did not round-trip: %v", err)
	}
	want := []byte("[+] replaced\n")
	if err := saveTodos(filename, []todo{{text: "replaced", category: categoryDone}}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filename); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("existing file was not replaced: %q, %v", got, err)
	}
	if err := os.WriteFile(filename, []byte("[ ] first\r\n[+] second\r\n[x] third"), 0600); err != nil {
		t.Fatal(err)
	}
	items, err = loadTodos(filename)
	if err != nil || !slices.Equal(items, []todo{{text: "first"}, {text: "second", category: categoryDone}, {text: "third", category: categoryArchived}}) {
		t.Fatalf("could not read CRLF and an unterminated final line: %v, %v", items, err)
	}
}

func TestRejectMalformedFiles(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "list.todo")
	for _, contents := range []string{"hello", "[X] wrong marker", "[ ]  ", "[+] \x1b[2J", "[ ] \xff", "[ ] valid\n\n"} {
		if err := os.WriteFile(filename, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadTodos(filename); err == nil {
			t.Fatalf("accepted malformed todo text %q", contents)
		}
	}
}

func TestSaveFailureKeepsListOpen(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "unavailable")
	a := app{filename: filepath.Join(parent, "list.todo"), items: []todo{{text: "keep me"}}}
	if a.handle('q') || !strings.Contains(renderedText(&a), "Save failed:") || a.items[0].text != "keep me" {
		t.Fatalf("save failure did not leave the list open: %+v", a)
	}
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	if !a.handle('q') {
		t.Fatalf("save retry failed: %s", a.saveError)
	}
}

func isolatedArchive(t *testing.T) string {
	t.Helper()
	config := t.TempDir()
	t.Setenv("HOME", config)
	t.Setenv("USERPROFILE", config)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("APPDATA", config)
	filename, err := archivePath()
	if err != nil || filename != filepath.Join(config, "stodo", "archive.todo") {
		t.Fatalf("unexpected archive path %q: %v", filename, err)
	}
	return filename
}

func openTestApp(t *testing.T, args ...string) app {
	t.Helper()
	opts, err := parseOptions(args)
	if err != nil {
		t.Fatal(err)
	}
	ui, err := openApp(opts)
	if err != nil {
		t.Fatal(err)
	}
	return ui
}

func checkFile(t *testing.T, filename, want string) {
	t.Helper()
	got, err := os.ReadFile(filename)
	if err != nil || string(got) != want {
		t.Fatalf("file %q = %q, %v; want %q", filename, got, err, want)
	}
}

func TestArchiveTransfers(t *testing.T) {
	archive := isolatedArchive(t)
	first := filepath.Join(t.TempDir(), "first.todo")
	second := filepath.Join(t.TempDir(), "second.todo")
	firstTime := time.Date(2026, 11, 29, 13, 8, 1, 0, time.Local)
	secondTime := firstTime.Add(time.Second)

	a := openTestApp(t, first)
	a.items = []todo{
		{text: "open"}, {text: "first", category: categoryArchived},
		{text: "done", category: categoryDone}, {text: "last", category: categoryArchived},
		{text: "working", category: categoryInProgress}, {text: "repeat", category: categoryRecurring},
		{text: "priority", category: categoryImportant},
	}
	if err := a.save(firstTime); err != nil {
		t.Fatal(err)
	}
	checkFile(t, first, "[ ] open\n[+] done\n[/] working\n[~] repeat\n[!] priority\n")
	retained, err := loadTodos(first)
	if err != nil || !slices.Equal(retained, a.items) {
		t.Fatalf("retained categories did not round-trip: %v, %v", retained, err)
	}
	initial := "[ ] 2026-11-29 13:08:01 last\n[ ] 2026-11-29 13:08:01 first\n"
	checkFile(t, archive, initial)

	b := openTestApp(t, second)
	b.items = []todo{{text: "repeated", category: categoryArchived}, {text: "repeated", category: categoryArchived}}
	if err := b.save(secondTime); err != nil {
		t.Fatal(err)
	}
	checkFile(t, second, "")
	previous := strings.Repeat("[ ] 2026-11-29 13:08:02 repeated\n", 2) + initial
	checkFile(t, archive, previous)
}

func TestArchiveRetryAfterActiveSaveFailure(t *testing.T) {
	archive := isolatedArchive(t)
	dir := filepath.Join(t.TempDir(), "active")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(dir, "list.todo")
	const original = "[x] duplicate\n[ ] duplicate\n[+] retain\n"
	if err := os.WriteFile(filename, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	a := openTestApp(t, filename)
	a.current = 2
	if err := os.Rename(dir, dir+"-away"); err != nil {
		t.Fatal(err)
	}

	if a.handle('q') || !strings.Contains(a.saveError, "archive saved, but active file failed") || a.current != 1 {
		t.Fatalf("expected a partial save and adjusted selection: %+v", a)
	}
	checkFile(t, filepath.Join(dir+"-away", "list.todo"), original)
	saved, err := loadTodos(archive)
	if err != nil || len(saved) != 1 {
		t.Fatalf("expected one archived item: %v, %v", saved, err)
	}
	a.handle('k')
	typeText(&a, "ca")
	a.handle('j')
	a.handle('e')
	a.handle('!')
	a.handle('\r')
	if err := os.Rename(dir+"-away", dir); err != nil {
		t.Fatal(err)
	}
	first, _ := archiveTimestamp(saved[0].text)
	now := first.Add(time.Second)
	if err := a.save(now); err != nil {
		t.Fatal(err)
	}
	checkFile(t, filename, "[+] retain!\n")
	checkFile(t, archive, "[ ] "+now.Format(archiveTimeLayout)+" duplicate\n"+saved[0].marker()+saved[0].text+"\n")
}

func TestArchiveFailuresPreserveTasks(t *testing.T) {
	for _, kind := range []string{"locked", "write blocked"} {
		t.Run(kind, func(t *testing.T) {
			archive := isolatedArchive(t)
			dir := filepath.Dir(archive)
			if kind == "write blocked" {
				if err := os.WriteFile(dir, []byte("keep this file"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if kind == "locked" {
					if err := os.Mkdir(archive+".lock", 0700); err != nil {
						t.Fatal(err)
					}
				}
			}
			filename := filepath.Join(t.TempDir(), "list.todo")
			if err := os.WriteFile(filename, []byte("[x] keep\n"), 0600); err != nil {
				t.Fatal(err)
			}
			a := openTestApp(t, filename, "-n")
			if a.handle('q') || !strings.Contains(a.saveError, "archive tasks") || len(a.items) != 1 {
				t.Fatalf("expected archival failure without losing the task: %+v", a)
			}
			checkFile(t, filename, "[x] keep\n")
			if kind == "write blocked" {
				checkFile(t, dir, "keep this file")
			}
		})
	}
}

func TestSaveWithoutMarkedItemsLeavesArchiveAlone(t *testing.T) {
	archive := isolatedArchive(t)
	if err := os.Mkdir(filepath.Dir(archive), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, []byte("invalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a := openTestApp(t, filepath.Join(t.TempDir(), "list.todo"))
	a.items = []todo{{text: "keep", category: categoryDone}}
	if !a.handle('q') {
		t.Fatal(a.saveError)
	}
	checkFile(t, a.filename, "[+] keep\n")
	checkFile(t, archive, "invalid\n")
}

func TestArchiveViewAndConcurrentEdit(t *testing.T) {
	archive := isolatedArchive(t)
	a := openTestApp(t, "--archive")
	if !a.readOnly || !a.archiveView || len(a.items) != 0 || !strings.Contains(renderedText(&a), "ARCHIVE | READ ONLY") || !a.handle('q') {
		t.Fatalf("unexpected empty archive: %+v", a)
	}
	if _, err := os.Stat(filepath.Dir(archive)); !os.IsNotExist(err) {
		t.Fatalf("unchanged archive created a directory: %v", err)
	}

	a.handle('r')
	a.handle('y')
	a.handle('a')
	before := time.Now().Truncate(time.Second)
	a.handle('a')
	a.handle('\r')
	typeText(&a, "ca")
	stamp, desc := archiveTimestamp(a.items[0].text)
	if stamp.Before(before) || stamp.After(time.Now()) || desc != "a" {
		t.Fatalf("manually added item needs the current timestamp: %q", a.items[0].text)
	}
	if !a.handle('q') {
		t.Fatal(a.saveError)
	}
	checkFile(t, archive, "[x] "+a.items[0].text+"\n")
	if err := os.WriteFile(archive, []byte("[x] 2026-11-29 13:08:00 a\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a = openTestApp(t, "--archive")
	if !a.handle('q') {
		t.Fatal(a.saveError)
	}
	checkFile(t, archive, "[x] 2026-11-29 13:08:00 a\r\n")

	a.handle('r')
	a.handle('y')
	typeText(&a, "cd")
	other := app{filename: filepath.Join(t.TempDir(), "other.todo"), items: []todo{{text: "other", category: categoryArchived}}}
	now := time.Date(2026, 11, 29, 13, 8, 1, 0, time.Local)
	if err := other.save(now); err != nil {
		t.Fatal(err)
	}
	if a.handle('q') || !strings.Contains(a.saveError, "archive changed on disk") {
		t.Fatalf("stale editor should stay open: %+v", a)
	}
	checkFile(t, archive, "[ ] 2026-11-29 13:08:01 other\n[x] 2026-11-29 13:08:00 a\n")
}

func TestModeAndConfirmation(t *testing.T) {
	isolatedArchive(t)
	filename := filepath.Join(t.TempDir(), "list.todo")
	a := openTestApp(t, filename)
	if a.readOnly || openTestApp(t).readOnly {
		t.Fatal("ordinary lists should start editable")
	}
	a.items = []todo{{text: "first"}, {text: "second"}}
	typeText(&a, "cd")
	a.handle('r')
	if !a.readOnly || a.pending != noConfirmation {
		t.Fatal("enabling read-only should be immediate")
	}
	a.handle('r')
	if !a.readOnly || a.pending != confirmEditing {
		t.Fatal("enabling editing must ask")
	}
	a.handle('q')
	a.handle('n')
	a.handle('r')
	a.handle(keyEscape)
	if !a.readOnly || a.pending != noConfirmation {
		t.Fatal("canceling activation of editing should preserve read-only")
	}
	want := slices.Clone(a.items)
	a.handle('j')
	a.handle(keyPageDown)
	for _, pressed := range []key{'a', 'e', 'S', 'K', 'J', 'D', 'd', 'c', 'i', 'c', 'r', 'n', 'c', 'p', 'c', 'a'} {
		a.handle(pressed)
	}
	if !a.readOnly || a.mode != normal || a.pending != noConfirmation || a.current != 1 || a.page != 1 || !slices.Equal(a.items, want) {
		t.Fatalf("read-only should allow navigation and paging only: %+v", a)
	}
	a.handle(keyInterrupt)
	if a.pending != confirmExit {
		t.Fatal("read-only should still confirm unsafe exit")
	}
	a.handle('n')
	if !a.handle('q') {
		t.Fatal(a.saveError)
	}
	checkFile(t, filename, "[+] first\n[ ] second\n")
	a.handle('r')
	a.handle('y')
	if a.readOnly || a.pending != noConfirmation {
		t.Fatal("confirming should enable editing")
	}
	a.handle('d')
	a.handle('n')
	a.handle('d')
	a.handle(keyInterrupt)
	if a.pending != confirmExit {
		t.Fatal("unsafe exit should replace the deletion prompt")
	}
	a.handle('n')
	if a.pending != noConfirmation || len(a.items) != 2 {
		t.Fatal("canceling unsafe exit should leave the list intact")
	}
}

func TestUnsafeExitPreservesDraftAndSkipsPersistence(t *testing.T) {
	archive := isolatedArchive(t)
	a := openTestApp(t, filepath.Join(t.TempDir(), "new.todo"))
	a.items = []todo{{text: "original", category: categoryArchived}}
	a.handle('e')
	a.handle(ctrlB)
	interrupt := tcell.NewEventKey(tcell.KeyCtrlC, "", tcell.ModCtrl)
	if a.handleEvent(interrupt) || a.pending != confirmExit {
		t.Fatal("Ctrl+C should ask from edit mode")
	}
	a.handle('q')
	a.handle(keyEscape)
	if a.mode != editing || a.cursor != 7 || string(a.draft) != "original" {
		t.Fatalf("cancel should preserve the draft and cursor: %+v", a)
	}
	if a.handleEvent(interrupt) || a.handleEvent(interrupt) || !a.handle('y') {
		t.Fatal("unsafe exit should require confirmation even after repeated Ctrl+C")
	}
	for _, filename := range []string{archive, a.filename} {
		if _, err := os.Stat(filename); !os.IsNotExist(err) {
			t.Fatalf("unsafe exit wrote %q: %v", filename, err)
		}
	}
	b := openTestApp(t, "--temporary")
	if b.handleEvent(interrupt) || b.pending != confirmExit {
		t.Fatal("even an unchanged temporary list should ask")
	}
}

func TestInvalidCLICombinations(t *testing.T) {
	for _, args := range [][]string{{"--archive", "list.todo"}, {"list.todo", "--archive"}, {"--help", "--archive"}, {"--unknown"}, {"-z"}, {"one.todo", "two.todo"}, {"-t", "list.todo"}, {"--archive", "--temporary"}, {"--version", "-t"}} {
		if _, err := parseOptions(args); err == nil || !strings.Contains(err.Error(), usage) {
			t.Fatalf("expected usage error for %v, got %v", args, err)
		}
	}
}

func TestDefaultList(t *testing.T) {
	archive := isolatedArchive(t)
	filename := filepath.Join(filepath.Dir(filepath.Dir(archive)), ".todo")
	a := openTestApp(t)
	if a.filename != filename || len(a.items) != 0 {
		t.Fatalf("expected an empty default list at %q, got %+v", filename, a)
	}
	if _, err := os.Stat(filename); !os.IsNotExist(err) {
		t.Fatalf("opening a missing default list should leave it absent: %v", err)
	}
	typeText(&a, "aKeep this\r")
	if !a.handle('q') {
		t.Fatal(a.saveError)
	}
	checkFile(t, filename, "[ ] Keep this\n")
	if reopened := openTestApp(t, "-r"); !reopened.readOnly || !slices.Equal(reopened.items, a.items) {
		t.Fatalf("default list did not reopen with the saved item: %+v", reopened)
	}
}

func TestTemporaryListsDoNotUseFiles(t *testing.T) {
	const archived = "[ ] 2026-11-29 13:08:01 Existing archive item\n"
	archive := seedArchive(t, archived)
	filename := filepath.Join(filepath.Dir(filepath.Dir(archive)), ".todo")
	const savedList = "[+] Existing default item\n"
	if err := os.WriteFile(filename, []byte(savedList), 0600); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"-t", "--temporary"} {
		a := openTestApp(t, flag)
		if a.filename != "" || len(a.items) != 0 || len(a.completions) != 0 {
			t.Fatalf("%s should open a temporary list without using the default list or archive: %+v", flag, a)
		}
		typeText(&a, "aDiscard this\rca")
		if a.items[0].category != categoryArchived || !a.handle('q') {
			t.Fatalf("quitting %s should discard marked items: %+v", flag, a)
		}
		checkFile(t, filename, savedList)
		checkFile(t, archive, archived)
	}
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("APPDATA", "")
	if a := openTestApp(t, "-t", "-r"); !a.readOnly || !a.handle('q') {
		t.Fatal("temporary read-only mode should work without home or config settings")
	}
}

func TestArchiveStrikethrough(t *testing.T) {
	a := app{items: []todo{{text: "untouched"}, {text: "completed", category: categoryDone}, {text: "one two three", category: categoryArchived}}, current: 2}
	screen := &textScreen{width: 12, height: 8}
	a.render(screen)
	if !slices.Equal(screen.struck, []string{"one two", "three"}) {
		t.Fatalf("only archive text and all its wrapped lines should be struck: %v", screen.struck)
	}
	typeText(&a, "cn")
	a.render(screen)
	if len(screen.struck) != 0 {
		t.Fatalf("reopening the item should remove strikethrough: %v", screen.struck)
	}
}

func TestCategoryColorsOnWrappedRows(t *testing.T) {
	a := app{items: []todo{
		{text: "normal"}, {text: "done", category: categoryDone},
		{text: "working", category: categoryInProgress}, {text: "repeat", category: categoryRecurring},
		{text: "red text wrapped", category: categoryImportant},
	}, current: 4}
	screen := &textScreen{width: 12, height: 10, styles: make(map[string]tcell.Style)}
	a.render(screen)
	for text, color := range map[string]tcell.Color{
		"normal": tcell.ColorDefault, "done": tcell.NewHexColor(0x81B29A),
		"working": tcell.NewHexColor(0x85A9D8), "repeat": tcell.NewHexColor(0xDCC477),
		"red text": tcell.NewHexColor(0xD98282), "wrapped": tcell.NewHexColor(0xD98282),
	} {
		style, ok := screen.styles[text]
		selected := text == "red text" || text == "wrapped"
		if !ok || style.GetForeground() != color || style.HasReverse() != selected || style.HasStrikeThrough() {
			t.Errorf("unexpected style for %q: %+v", text, style)
		}
	}
	if style := screen.styles["[!] "]; style.GetForeground() != tcell.ColorDefault || !style.HasReverse() {
		t.Errorf("marker should retain default color and selection: %+v", style)
	}
}

func TestArchiveLoadsAllCategories(t *testing.T) {
	seedArchive(t, "[ ] 2026-11-29 12:00:00 normal\n[+] 2026-11-29 12:00:00 done\n[x] 2026-11-29 12:00:00 archived\n[/] 2026-11-29 12:00:00 working\n[~] 2026-11-29 12:00:00 repeat\n[!] 2026-11-29 12:00:00 priority\n")
	a := openTestApp(t, "--archive")
	want := []category{categoryNormal, categoryDone, categoryArchived, categoryInProgress, categoryRecurring, categoryImportant}
	if len(a.items) != len(want) {
		t.Fatalf("expected six archive items, got %v", a.items)
	}
	for i, item := range a.items {
		if item.category != want[i] {
			t.Errorf("archive item %q category = %v, want %v", item.text, item.category, want[i])
		}
	}
}

func TestExpandedEditorKeys(t *testing.T) {
	for _, test := range []struct {
		name  string
		start int
		k     tcell.Key
		mod   tcell.ModMask
		pos   int
		text  string
	}{
		{"left", 1, tcell.KeyLeft, 0, 0, "čaj  世界 end"},
		{"right", 0, tcell.KeyRight, 0, 1, "čaj  世界 end"},
		{"prev word", 5, tcell.KeyLeft, tcell.ModCtrl, 0, "čaj  世界 end"},
		{"next word", 2, tcell.KeyRight, tcell.ModCtrl, 5, "čaj  世界 end"},
		{"next word from spaces", 3, tcell.KeyRight, tcell.ModCtrl, 5, "čaj  世界 end"},
		{"home", 5, tcell.KeyHome, 0, 0, "čaj  世界 end"},
		{"ctrl+a", 5, tcell.KeyCtrlA, tcell.ModCtrl, 0, "čaj  世界 end"},
		{"end", 5, tcell.KeyEnd, 0, 11, "čaj  世界 end"},
		{"ctrl+e", 5, tcell.KeyCtrlE, tcell.ModCtrl, 11, "čaj  世界 end"},
		{"backspace", 1, tcell.KeyBackspace, 0, 0, "aj  世界 end"},
		{"delete", 5, tcell.KeyDelete, 0, 5, "čaj  界 end"},
		{"ctrl+d", 5, tcell.KeyCtrlD, tcell.ModCtrl, 5, "čaj  界 end"},
		{"ctrl+backspace", 5, tcell.KeyBackspace, tcell.ModCtrl, 0, "世界 end"},
		{"ctrl+delete", 5, tcell.KeyDelete, tcell.ModCtrl, 5, "čaj  end"},
		{"left at beginning", 0, tcell.KeyLeft, tcell.ModCtrl, 0, "čaj  世界 end"},
		{"right at end", 11, tcell.KeyRight, tcell.ModCtrl, 11, "čaj  世界 end"},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := app{mode: adding, draft: []rune("čaj  世界 end"), cursor: test.start}
			a.handleEvent(tcell.NewEventKey(test.k, "", test.mod))
			if a.cursor != test.pos || string(a.draft) != test.text {
				t.Fatalf("cursor=%d, text=%q; want %d, %q", a.cursor, a.draft, test.pos, test.text)
			}
		})
	}

	a := app{mode: adding}
	for _, pressed := range []key{keyWordLeft, keyWordRight, keyDelete, '\b', ctrlW, keyDeleteWordRight, keyHome, keyEnd} {
		a.handle(pressed)
	}
	if a.cursor != 0 || len(a.draft) != 0 {
		t.Fatalf("empty draft was modified: %+v", a)
	}
	a.draft, a.cursor = []rune("a世界e\u0301"), 5
	screen := &textScreen{width: 9, height: 5}
	a.render(screen)
	if screen.cursorX != 8 || screen.cursorY != 4 || !strings.Contains(screen.text.String(), "界e\u0301") {
		t.Fatalf("wrong Unicode viewport: cursor=%d,%d screen=%q", screen.cursorX, screen.cursorY, screen.text.String())
	}
}

func seedArchive(t *testing.T, contents string) string {
	t.Helper()
	filename := isolatedArchive(t)
	if err := os.Mkdir(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return filename
}

func TestArchiveRecoversAndNormalizesOnSave(t *testing.T) {
	const raw = "at the top\n" +
		"[+] 2026-11-29 16:00:00 Future\n" +
		"Buy coffee\n" +
		"[?] 2026-19-29 14:00:00 Buy bread\n\n" +
		"[x] 2026-11-29 13:00:00 Past\n" +
		"[project] Čaj\n" +
		"2026-11-29 11:20 fix the clock\n" +
		"2026-11-28 midnight task\n" +
		"at the bottom\n"
	filename := seedArchive(t, raw)
	a := openTestApp(t, "-a")
	want := []todo{
		{text: "2026-11-29 16:00:00 at the top"},
		{text: "2026-11-29 16:00:00 Future", category: categoryDone},
		{text: "2026-11-29 15:00:00 Buy coffee"},
		{text: "2026-11-29 14:00:00 Buy bread"},
		{text: "2026-11-29 13:00:00 Past", category: categoryArchived},
		{text: "2026-11-29 12:10:00 [project] Čaj"},
		{text: "2026-11-29 11:20:00 fix the clock"},
		{text: "2026-11-28 00:00:00 midnight task"},
		{text: "2026-11-28 00:00:00 at the bottom"},
	}
	if !slices.Equal(a.items, want) {
		t.Fatalf("recovered = %v; want %v", a.items, want)
	}
	if !a.handle('q') {
		t.Fatal(a.saveError)
	}
	checkFile(t, filename, raw)
	a.handle('r')
	a.handle('y')
	typeText(&a, "cd")
	if !a.handle('q') {
		t.Fatal(a.saveError)
	}
	want[0].category = categoryDone
	wantFile := ""
	for _, item := range want {
		wantFile += item.marker() + item.text + "\n"
	}
	checkFile(t, filename, wantFile)
}

func TestArchiveRecoveryFallsBackToModificationTime(t *testing.T) {
	filename := seedArchive(t, "[A] keep the tag\n[?] Čaj\n[X] repair marker\n")
	modified := time.Date(2026, 11, 27, 10, 15, 12, 0, time.Local)
	if err := os.Chtimes(filename, modified, modified); err != nil {
		t.Fatal(err)
	}
	a := openTestApp(t, "--archive")
	want := []todo{
		{text: "2026-11-27 10:15:12 [A] keep the tag"},
		{text: "2026-11-27 10:15:12 Čaj"},
		{text: "2026-11-27 10:15:12 repair marker"},
	}
	if !slices.Equal(a.items, want) || !slices.Equal(a.completions, []string{"[A] keep the tag", "Čaj", "repair marker"}) {
		t.Fatalf("mtime and equal-time order were not preserved: %+v", a)
	}
}

func TestArchiveSortingUsesTimestampsOnBothSavePaths(t *testing.T) {
	const original = "[x] 2026-11-27 10:00:00 old\n[+] 2026-11-29 10:00:00 newest\n[ ] 2026-11-29 10:00:00 equal\n"
	filename := seedArchive(t, original)
	a := openTestApp(t, "-n", filename)
	if !a.archiveView || !a.readOnly {
		t.Fatalf("direct archive path should open the archive: %+v", a)
	}
	a.handle('r')
	a.handle('y')
	if !strings.Contains(renderedText(&a), "ARCHIVE | EDITABLE") {
		t.Fatal("archive indicator disappeared after unlocking")
	}
	a.handle('a')
	a.handleEvent(tcell.NewEventKey(tcell.KeyRune, "2026-11-26 09:00:00 manual", 0))
	a.handle('\r')
	for range 3 {
		a.handle('k')
	}
	a.handle('e')
	a.handle('!')
	a.handle('\r')
	if !a.handle('q') {
		t.Fatal(a.saveError)
	}
	const sorted = "[+] 2026-11-29 10:00:00 newest\n[ ] 2026-11-29 10:00:00 equal\n[x] 2026-11-27 10:00:00 old!\n[ ] 2026-11-26 09:00:00 manual\n"
	checkFile(t, filename, sorted)

	b := openTestApp(t, "-n")
	b.items = []todo{{text: "transferred", category: categoryArchived}}
	middle := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)
	if err := b.save(middle); err != nil {
		t.Fatal(err)
	}
	checkFile(t, filename, strings.Replace(sorted, "[x] 2026-11-27", "[ ] 2026-11-28 10:00:00 transferred\n[x] 2026-11-27", 1))
}

func TestCLIFlagsAndArchiveAccess(t *testing.T) {
	archive := isolatedArchive(t)
	filename := filepath.Join(t.TempDir(), "list.todo")
	for _, args := range [][]string{{"-r", "-n", filename}, {filename, "--read-only", "--no-completion"}, {"-a", "-r", "-n"}, {"--archive", "--read-only", "--no-completion"}} {
		a := openTestApp(t, args...)
		if !a.readOnly || len(a.completions) != 0 {
			t.Fatalf("incorrect initial state for %v: %+v", args, a)
		}
		a.handle('r')
		if !a.readOnly || a.pending != confirmEditing {
			t.Fatalf("unlock needs confirmation for %v", args)
		}
		a.handle('y')
		if a.readOnly {
			t.Fatalf("could not unlock %v", args)
		}
	}
	for _, args := range [][]string{nil, {"-a"}, {"--archive"}, {"-r"}, {"--read-only", filename}} {
		a := openTestApp(t, args...)
		if len(a.completions) != 0 || len(a.items) != 0 {
			t.Fatalf("fresh startup was not empty: %+v", a)
		}
	}
	if _, err := os.Stat(filepath.Dir(archive)); !os.IsNotExist(err) {
		t.Fatalf("startup unexpectedly touched archive parent: %v", err)
	}
	if err := os.MkdirAll(archive, 0700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"-a", "-n"}, {archive, "--no-completion"}} {
		opts, err := parseOptions(args)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := openApp(opts); err == nil || !strings.Contains(err.Error(), "regular todo file") {
			t.Fatalf("%v should report invalid archive destination, got %v", args, err)
		}
	}
	openTestApp(t, "-n", filename)
	openTestApp(t, "--no-completion")

	for _, flag := range []string{"-h", "--help"} {
		help, err := captureCLIOutput(t, flag)
		if err != nil || help != helpText || strings.Contains(help, "Tab") {
			t.Fatalf("help accessed archive or printed unexpected text: %q, %v", help, err)
		}
	}
	output, err := captureCLIOutput(t, "--version")
	if err != nil || output != "stodo "+version+"\n" {
		t.Fatalf("--version accessed archive or printed unexpected text: %q, %v", output, err)
	}
}

func captureCLIOutput(t *testing.T, flag string) (string, error) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	original := os.Stdout
	defer func() { os.Stdout = original }()
	os.Stdout = writer
	runErr := run([]string{flag})
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(data), runErr
}

func TestArchivePathAlias(t *testing.T) {
	filename := seedArchive(t, "")
	t.Chdir(filepath.Dir(filename))
	for _, path := range []string{filename, "archive.todo"} {
		a := openTestApp(t, path, "-n")
		if !a.archiveView || a.filename != filename {
			t.Fatalf("did not recognize the archive from %q: %+v", path, a)
		}
	}
	if err := os.Symlink(filename, "shortcut.todo"); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink unavailable: %v", err)
		}
		t.Fatal(err)
	}
	if a := openTestApp(t, "shortcut.todo", "-n"); !a.archiveView || a.filename != filename {
		t.Fatalf("did not recognize archive symlink: %+v", a)
	}
}

func TestCompletionSnapshotAndMatching(t *testing.T) {
	const raw = "[x] 2026-11-29 12:00:00 Buy dog food\n" +
		"[ ] 2026-11-30 14:00:00 Buy groceries\n" +
		"[+] 2026-11-30 14:00:00 Buy coffee\n" +
		"[+] 2026-12-01 12:00:00 Buy\n" +
		"[x] 2026-11-28 11:00:00 ČA界  za čaj\n" +
		"[ ] 2026-11-28 10:00:00 Kefir with fruit\n"
	filename := seedArchive(t, raw)
	a := openTestApp(t)
	if err := os.WriteFile(filename, []byte("[ ] 2026-12-02 13:00:00 Buy more\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.handle('a')
	for _, test := range []struct{ draft, want string }{
		{"", ""}, {"Bu", ""}, {"ča", ""}, {"BUY", " groceries"}, {"buy", " groceries"},
		{"Buy d", "og food"}, {"Buy coffee", ""}, {"buy grocerie", "s"}, {"Ča界", "  za čaj"},
		{"ča界 ", " za čaj"}, {"kef", "ir with fruit"}, {"Unknown", ""},
	} {
		a.draft = []rune(test.draft)
		a.cursor = len(a.draft)
		if got := a.suggestion(); got != test.want {
			t.Errorf("suggestion for %q = %q, want %q", test.draft, got, test.want)
		}
	}
	for _, flag := range []string{"-n", "--no-completion"} {
		b := openTestApp(t, flag)
		b.handle('a')
		typeText(&b, "Buy")
		if b.suggestion() != "" {
			t.Fatalf("%s did not disable completion", flag)
		}
	}
}

func typeText(a *app, text string) {
	a.handleEvent(tcell.NewEventKey(tcell.KeyRune, text, 0))
}

func TestCompletionEditsAndGhostRendering(t *testing.T) {
	a := app{completions: []string{"茶世界 orders for tomorrow", "Buy dog food", "Buy groceries"}}
	a.handle('a')
	typeText(&a, "茶世界")
	screen := &textScreen{width: 14, height: 5}
	a.render(screen)
	if screen.ghost != " or" || screen.ghostX != screen.cursorX || screen.ghostY != screen.cursorY || string(a.draft) != "茶世界" {
		t.Fatalf("ghost must be dimmed, clipped, and beside the cursor: %+v", screen)
	}
	a.handle(ctrlB)
	a.render(screen)
	if screen.ghost != "" {
		t.Fatal("cursor away from end should hide completion")
	}
	a.handle(ctrlF)
	a.handleEvent(tcell.NewEventKey(tcell.KeyTab, "", 0))
	if a.mode != adding || len(a.items) != 0 || string(a.draft) != "茶世界 orders for tomorrow" || a.cursor != len(a.draft) {
		t.Fatalf("Tab should append the full suffix and keep editing: %+v", a)
	}
	a.handle('\r')
	a.handle('S')
	typeText(&a, "buy g")
	if a.suggestion() != "roceries" {
		t.Fatal("blank-draft edit did not offer the matching completion")
	}
	a.handle('\b')
	if a.suggestion() != "dog food" {
		t.Fatal("backspace should update the completion")
	}
	a.handle(ctrlW)
	if a.suggestion() != "" {
		t.Fatal("word deletion should update the completion")
	}
	a.handle(keyEscape)
	a.handle('a')
	typeText(&a, "Buy")
	a.handle('\r')
	if a.items[1].text != "Buy" {
		t.Fatal("Enter should submit the actual draft only")
	}
	a.handle('e')
	if a.suggestion() != " dog food" {
		t.Fatal("existing item should offer completion")
	}
	a.handle('\t')
	if string(a.draft) != "Buy dog food" || a.suggestion() != "" {
		t.Fatalf("Tab should recalculate, got %q and %q", a.draft, a.suggestion())
	}
	a.handle('\t')
	a.handle(keyEscape)
	if a.items[1].text != "Buy" {
		t.Fatal("Esc should discard an accepted but unsubmitted suggestion")
	}
}

func TestCompletionInArchiveEditor(t *testing.T) {
	filename := seedArchive(t, "[x] 2026-11-29 14:14:00 Buy\n[+] 2026-11-29 14:00:00 Buy groceries\n")
	a := openTestApp(t, "-a")
	a.handle('r')
	a.handle('y')
	a.handle('e')
	if a.suggestion() != " groceries" {
		t.Fatalf("expected to match the description, got %q", a.suggestion())
	}
	a.handle(keyHome)
	if a.suggestion() != "" {
		t.Fatal("timestamp editing should not show a suggestion")
	}
	a.handle(keyEnd)
	a.handle('\t')
	a.handle('\r')
	if a.items[0].text != "2026-11-29 14:14:00 Buy groceries" || a.items[0].category != categoryArchived {
		t.Fatalf("Tab changed timestamp or state: %+v", a.items[0])
	}
	a.handle('S')
	typeText(&a, "Bu")
	if a.suggestion() != "" {
		t.Fatal("short description should not offer a suggestion")
	}
	typeText(&a, "y")
	a.handle('\t')
	a.handle('\r')
	if !a.handle('q') {
		t.Fatal(a.saveError)
	}
	checkFile(t, filename, "[x] 2026-11-29 14:14:00 Buy groceries\n[+] 2026-11-29 14:00:00 Buy groceries\n")
}
