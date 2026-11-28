package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSelectionAndCompletion(t *testing.T) {
	a := app{items: []todo{{text: "first"}, {text: "second"}, {text: "third"}}}
	a.handle(ctrlK)
	a.handle('j')
	a.handle(ctrlK)
	if a.current != 0 || a.items[0].text != "second" {
		t.Fatalf("Ctrl+K should move the selected item up: %+v", a)
	}
	a.handle(ctrlJ)
	if a.current != 1 || a.items[1].text != "second" {
		t.Fatalf("Ctrl+J should move the selected item down: %+v", a)
	}
	a.handle('k')
	for _, step := range []struct {
		pressed key
		done    bool
	}{{'p', true}, {'m', false}, {'\r', true}, {' ', false}, {' ', true}} {
		a.handle(step.pressed)
		if a.current != 0 || a.items[0].done != step.done {
			t.Fatalf("key %v gave unexpected state: %+v", step.pressed, a)
		}
	}
	a.handle('d')
	a.handle(keyEscape)
	a.handle('d')
	a.handle('y')
	if a.current != 0 || len(a.items) != 2 || a.items[0].text != "second" {
		t.Fatalf("confirmed deletion should select the next item: %+v", a)
	}
	a.handle('j')
	a.handle(ctrlJ)
	a.handle('D')
	if a.current != 0 || len(a.items) != 1 || a.items[0].text != "second" {
		t.Fatalf("deleting the last item should select the previous one: %+v", a)
	}
}

func TestEditControls(t *testing.T) {
	a := app{items: []todo{{text: "first čaj  ", done: true}}}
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
	if got := a.items[0]; got != (todo{text: "first!", done: true}) {
		t.Fatalf("unexpected edited item: %+v", got)
	}
}

func TestArrowSequencesAreIgnored(t *testing.T) {
	for _, seq := range []string{"\x1b[A", "\x1b[B", "\x1b[C", "\x1b[D", "\x1bOA"} {
		var decoder keyDecoder
		for _, r := range seq {
			if pressed, ok := decoder.feed(r); ok {
				t.Fatalf("arrow %q produced key %v", seq, pressed)
			}
		}
		if decoder.state != plainInput {
			t.Fatalf("arrow %q left the decoder in a partial state", seq)
		}
	}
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
	a := app{filename: filename, items: []todo{{text: "čaj"}, {text: strings.Repeat("a", 70000), done: true}}}
	if !strings.Contains(a.render(200, 8), "list.todo") {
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
	if err := saveTodos(filename, []todo{{text: "replaced", done: true}}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filename); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("existing file was not replaced: %q, %v", got, err)
	}
	if err := os.WriteFile(filename, []byte("[ ] first\r\n[+] second"), 0600); err != nil {
		t.Fatal(err)
	}
	items, err = loadTodos(filename)
	if err != nil || !slices.Equal(items, []todo{{text: "first"}, {text: "second", done: true}}) {
		t.Fatalf("could not read CRLF and an unterminated final line: %v, %v", items, err)
	}
}

func TestRejectMalformedFiles(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "list.todo")
	for _, contents := range []string{"hello", "[ ]  ", "[+] \x1b[2J", "[ ] \xff", "[ ] valid\n\n"} {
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
	if a.handle('q') || !strings.Contains(a.render(200, 8), "Save failed:") || a.items[0].text != "keep me" {
		t.Fatalf("save failure did not leave the list open: %+v", a)
	}
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	if !a.handle('q') {
		t.Fatalf("save retry failed: %s", a.saveError)
	}
}
