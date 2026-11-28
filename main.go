package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"
)

const helpText = `STODO — a keyboard-driven terminal todo list

Usage: stodo [filename.todo]
       stodo --help

  stodo             Start a temporary list. It is discarded on exit.
  stodo errands.todo
                    Open a list. Press q to save and quit. A new file is
                    created on the first save. Ctrl+C quits without saving.

List controls
  k / j             Select the previous / next todo
  K / J             Move the selected todo up / down (Shift+K / Shift+J)
  Page Up/Page Down Scroll through a long selected todo
  a                 Add a todo
  e / S             Edit the selected todo / start with a blank draft
  d / D             Delete (y confirms, n or Esc cancels) / delete immediately
  p or Enter / m    Mark done / reopen
  Space             Toggle completion
  q                 Quit and save if a file is open

Editing
  Ctrl+B / Ctrl+F   Move left / right
  Home / End        Move to the start / end
  Backspace / Delete  Delete the previous / next character
  Ctrl+W            Delete the previous word
  Enter / Esc       Apply the edit / cancel
`

type key int

const (
	keyEscape key = -1 - iota
	keyHome
	keyEnd
	keyDelete
	keyPageUp
	keyPageDown
	keyPasteStart
	keyPasteEnd
)

const (
	ctrlB key = 'B' & 0x1f
	ctrlF key = 'F' & 0x1f
	ctrlW key = 'W' & 0x1f
)

type mode int

const (
	normal mode = iota
	adding
	editing
	confirming
)

type todo struct {
	text string
	done bool
}

type app struct {
	filename  string
	saveError string
	items     []todo
	current   int
	top       int
	page      int
	mode      mode
	draft     []rune
	cursor    int
	invalid   bool
	pasting   bool
}

// On Windows this is replaced during initialization by the console setup.
var prepareOutput = func(fd int) (func() error, error) {
	if runtime.GOOS == "windows" {
		return nil, errors.New("Windows virtual terminal output setup is unavailable")
	}
	return func() error { return nil }, nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "stodo:", err)
		os.Exit(1)
	}
}

func (item todo) marker() string {
	if item.done {
		return "[+] "
	}
	return "[ ] "
}

func loadTodos(filename string) ([]todo, error) {
	info, err := os.Lstat(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular todo file")
	}
	data, err := os.ReadFile(filename)
	if err != nil || len(data) == 0 {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, errors.New("expected UTF-8 text")
	}

	var items []todo
	for i, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		done := strings.HasPrefix(line, "[+] ")
		if !done && !strings.HasPrefix(line, "[ ] ") {
			return nil, fmt.Errorf("line %d must start with [ ] or [+] followed by a space", i+1)
		}
		text := line[4:]
		if strings.TrimSpace(text) == "" || strings.IndexFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
			return nil, fmt.Errorf("line %d must contain printable todo text", i+1)
		}
		items = append(items, todo{text: text, done: done})
	}
	return items, nil
}

func saveTodos(filename string, items []todo) error {
	permissions := os.FileMode(0o600)
	info, err := os.Lstat(filename)
	if err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("expected a regular todo file")
		}
		permissions = info.Mode().Perm()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	// Finish writing beside the destination before replacing it.
	file, err := os.CreateTemp(filepath.Dir(filename), ".stodo-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	writer := bufio.NewWriter(file)
	for _, item := range items {
		if _, err = fmt.Fprintln(writer, item.marker()+item.text); err != nil {
			break
		}
	}
	if err == nil {
		err = writer.Flush()
	}
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(file.Name(), permissions); err != nil {
			return err
		}
	}
	return os.Rename(file.Name(), filename)
}

func run(args []string) (err error) {
	var ui app
	switch len(args) {
	case 0:
	case 1:
		if args[0] == "--help" {
			_, err := io.WriteString(os.Stdout, helpText)
			return err
		}
		if args[0] == "" {
			return errors.New("filename must not be empty")
		}
		ui.filename = args[0]
		ui.items, err = loadTodos(ui.filename)
		if err != nil {
			return fmt.Errorf("open %q: %w", ui.filename, err)
		}
	default:
		return errors.New("usage: stodo [filename.todo]; see stodo --help")
	}
	input, output := int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if !term.IsTerminal(input) || !term.IsTerminal(output) {
		return errors.New("run STODO in an interactive terminal")
	}
	if os.Getenv("TERM") == "dumb" {
		return errors.New("STODO requires a terminal with ANSI escape support")
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	restoreOutput, err := prepareOutput(output)
	if err != nil {
		return fmt.Errorf("prepare terminal output: %w", err)
	}
	defer func() { err = errors.Join(err, restoreOutput()) }()

	state, err := term.MakeRaw(input)
	if err != nil {
		return fmt.Errorf("enable raw input: %w", err)
	}
	defer func() { err = errors.Join(err, term.Restore(input, state)) }()

	defer func() {
		_, restoreErr := io.WriteString(os.Stdout, "\x1b[?2004l\x1b[?1049l\x1b[?25h")
		err = errors.Join(err, restoreErr)
	}()
	if _, err := io.WriteString(os.Stdout, "\x1b[?1049h\x1b[?2004h\x1b[?25l"); err != nil {
		return err
	}

	keys := make(chan rune)
	inputError := make(chan error, 1)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		reader := bufio.NewReader(os.Stdin)
		for {
			value, _, err := reader.ReadRune()
			if err != nil {
				inputError <- err
				return
			}
			select {
			case keys <- value:
			case <-stop:
				return
			}
		}
	}()

	resize := time.NewTicker(100 * time.Millisecond)
	defer resize.Stop()
	escape := time.NewTimer(0)
	defer escape.Stop()
	<-escape.C
	var escapeDeadline <-chan time.Time
	var decoder keyDecoder
	width, height, err := term.GetSize(output)
	if err != nil {
		return fmt.Errorf("read terminal size: %w", err)
	}

	for {
		if _, err := io.WriteString(os.Stdout, ui.render(width, height)); err != nil {
			return err
		}
	redraw:
		for {
			select {
			case <-signals:
				return nil
			case err := <-inputError:
				return fmt.Errorf("read terminal input: %w", err)
			case <-resize.C:
				w, h, err := term.GetSize(output)
				if err == nil && (w != width || h != height) {
					width, height = w, h
					break redraw
				}
			case <-escapeDeadline:
				escapeDeadline = nil
				if decoder.state == escapePrefix && !ui.pasting {
					ui.handle(keyEscape)
				}
				decoder = keyDecoder{}
				break redraw
			case value := <-keys:
				if escapeDeadline != nil && !escape.Stop() {
					<-escape.C
				}
				escapeDeadline = nil
				pressed, ready := decoder.feed(value)
				if decoder.state != plainInput {
					escape.Reset(75 * time.Millisecond)
					escapeDeadline = escape.C
				}
				if ready {
					if ui.handle(pressed) {
						return nil
					}
					break redraw
				}
			}
		}
	}
}

type inputState int

const (
	plainInput inputState = iota
	escapePrefix
	controlSequence
	singleShift
)

type keyDecoder struct {
	state    inputState
	sequence string
}

func (d *keyDecoder) feed(value rune) (key, bool) {
	if value == '\x1b' {
		*d = keyDecoder{state: escapePrefix}
		return 0, false
	}
	switch d.state {
	case plainInput:
		return key(value), true
	case escapePrefix:
		switch value {
		case '[':
			d.state = controlSequence
		case 'O':
			d.state = singleShift
		default:
			*d = keyDecoder{}
		}
	case controlSequence, singleShift:
		if value >= '@' && value <= '~' {
			pressed, ok := sequenceKey(d.sequence, value)
			*d = keyDecoder{}
			return pressed, ok
		}
		if len(d.sequence) < 24 && value >= ' ' && value <= '?' {
			d.sequence += string(value)
		} else {
			d.sequence = "?"
		}
	}
	return 0, false
}

func sequenceKey(parameters string, end rune) (key, bool) {
	switch parameters + string(end) {
	case "H", "1~", "7~":
		return keyHome, true
	case "F", "4~", "8~":
		return keyEnd, true
	case "5~":
		return keyPageUp, true
	case "6~":
		return keyPageDown, true
	case "3~":
		return keyDelete, true
	case "200~":
		return keyPasteStart, true
	case "201~":
		return keyPasteEnd, true
	}
	return 0, false
}

func (a *app) handle(pressed key) (quit bool) {
	switch pressed {
	case 3: // Ctrl+C in raw mode.
		return true
	case keyPasteStart:
		a.pasting = true
		return false
	case keyPasteEnd:
		a.pasting = false
		return false
	}
	if a.pasting {
		if a.mode == adding || a.mode == editing {
			if pressed == '\r' || pressed == '\n' || pressed == '\t' {
				pressed = ' '
			}
			if pressed >= 0 && unicode.IsPrint(rune(pressed)) {
				a.insert(rune(pressed))
			}
		}
		return false
	}

	switch a.mode {
	case adding, editing:
		a.edit(pressed)
	case confirming:
		switch pressed {
		case 'y':
			a.remove()
			a.mode = normal
		case 'n', keyEscape:
			a.mode = normal
		}
	case normal:
		switch pressed {
		case 'q':
			if a.filename != "" {
				if err := saveTodos(a.filename, a.items); err != nil {
					var pathErr *os.PathError
					var linkErr *os.LinkError
					switch {
					case errors.As(err, &pathErr):
						err = pathErr.Err
					case errors.As(err, &linkErr):
						err = linkErr.Err
					}
					a.saveError = "Save failed: " + err.Error()
					return false
				}
			}
			return true
		case 'a':
			a.mode, a.draft, a.cursor = adding, nil, 0
		default:
			if len(a.items) > 0 {
				a.handleSelected(pressed)
			}
		}
	}
	return false
}

func (a *app) handleSelected(pressed key) {
	switch pressed {
	case 'k':
		a.current = max(0, a.current-1)
	case 'j':
		a.current = min(len(a.items)-1, a.current+1)
	case 'K':
		a.moveSelected(-1)
	case 'J':
		a.moveSelected(1)
	case keyPageUp:
		a.page = -1
	case keyPageDown:
		a.page = 1
	case 'e', 'S':
		a.mode = editing
		a.draft = nil
		if pressed == 'e' {
			a.draft = []rune(a.items[a.current].text)
		}
		a.cursor = len(a.draft)
	case 'd':
		a.mode = confirming
	case 'D':
		a.remove()
	case 'p', '\r':
		a.items[a.current].done = true
	case 'm':
		a.items[a.current].done = false
	case ' ':
		a.items[a.current].done = !a.items[a.current].done
	}
}

func (a *app) moveSelected(direction int) {
	next := a.current + direction
	if next >= 0 && next < len(a.items) {
		a.items[a.current], a.items[next] = a.items[next], a.items[a.current]
		a.current = next
	}
}

func (a *app) remove() {
	a.items = slices.Delete(a.items, a.current, a.current+1)
	a.current = max(0, min(a.current, len(a.items)-1))
}

func (a *app) insert(value rune) {
	a.draft = slices.Insert(a.draft, a.cursor, value)
	a.cursor++
	a.invalid = false
}

func (a *app) edit(pressed key) {
	switch pressed {
	case keyEscape:
		a.mode, a.invalid = normal, false
		a.draft = nil
	case '\r':
		text := strings.TrimSpace(string(a.draft))
		if text == "" {
			a.invalid = true
			return
		}
		if a.mode == adding {
			a.items = append(a.items, todo{text: text})
			a.current = len(a.items) - 1
		} else {
			a.items[a.current].text = text
		}
		a.mode, a.invalid = normal, false
		a.draft = nil
	case ctrlB:
		a.cursor = max(0, a.cursor-1)
	case ctrlF:
		a.cursor = min(len(a.draft), a.cursor+1)
	case keyHome:
		a.cursor = 0
	case keyEnd:
		a.cursor = len(a.draft)
	case '\b', 127:
		if a.cursor > 0 {
			a.draft = slices.Delete(a.draft, a.cursor-1, a.cursor)
			a.cursor--
		}
	case keyDelete:
		if a.cursor < len(a.draft) {
			a.draft = slices.Delete(a.draft, a.cursor, a.cursor+1)
		}
	case ctrlW:
		start := a.cursor
		for start > 0 && unicode.IsSpace(a.draft[start-1]) {
			start--
		}
		for start > 0 && !unicode.IsSpace(a.draft[start-1]) {
			start--
		}
		a.draft = slices.Delete(a.draft, start, a.cursor)
		a.cursor = start
	default:
		if pressed >= 0 && unicode.IsPrint(rune(pressed)) {
			a.insert(rune(pressed))
		}
	}
}

func (a *app) render(width, height int) string {
	var frame strings.Builder
	frame.WriteString("\x1b[?25l\x1b[H\x1b[2J")
	footerRows := 1
	if a.filename != "" {
		footerRows++
	}
	if width < 8 || height <= footerRows {
		if width > 0 && height > 0 {
			frame.WriteString(fitText("Too small", width))
		}
		return frame.String()
	}

	visible := height - footerRows
	var rows []string
	var start, end int
	for i, item := range a.items {
		marker := item.marker()
		if i == a.current {
			start = len(rows)
		}
		for _, line := range wrapText(item.text, width-4) {
			rows = append(rows, marker+line)
			marker = "    "
		}
		if i == a.current {
			end = len(rows)
		}
	}

	// Keep the selected item in view and allow paging through an item
	// that cannot fit on a single screen.
	a.top = min(a.top, max(0, len(rows)-visible))
	if end-start > visible {
		a.top = max(start, min(a.top+a.page*visible, end-visible))
	} else {
		a.top = max(end-visible, min(a.top, start))
	}
	a.page = 0
	for index := a.top; index < min(a.top+visible, len(rows)); index++ {
		fmt.Fprintf(&frame, "\x1b[%d;1H", index-a.top+1)
		if index >= start && index < end {
			frame.WriteString("\x1b[7m")
		}
		frame.WriteString(rows[index])
		frame.WriteString("\x1b[0m")
	}

	if a.filename != "" {
		fmt.Fprintf(&frame, "\x1b[%d;1H%s", visible+1, fitText("File: "+strconv.QuoteToGraphic(a.filename), width))
	}
	fmt.Fprintf(&frame, "\x1b[%d;1H", height)
	switch a.mode {
	case adding, editing:
		prompt := "Add: "
		if a.mode == editing {
			prompt = "Edit: "
		}
		if a.invalid {
			prompt = fitText("Text required", width-3) + ": "
		}
		if len(prompt) >= width-1 {
			prompt = "> "
		}
		room := width - len(prompt)
		left, offset := a.cursor, 0
		for left > 0 && offset+cellWidth(a.draft[left-1]) < room {
			left--
			offset += cellWidth(a.draft[left])
		}
		frame.WriteString(prompt)
		frame.WriteString(fitText(string(a.draft[left:]), room))
		fmt.Fprintf(&frame, "\x1b[%d;%dH\x1b[?25h", height, len(prompt)+offset+1)
	case confirming:
		frame.WriteString(fitText("Delete? y/n", width))
	default:
		if a.saveError != "" {
			frame.WriteString(fitText(a.saveError, width))
		} else if len(a.items) == 0 {
			frame.WriteString(fitText("a Add  q Quit", width))
		} else {
			frame.WriteString(fitText("k/j Select  K/J Move  a Add  e/S Edit  d/D Delete  p/m Done/Open  q Quit", width))
		}
	}
	return frame.String()
}

func wrapText(text string, width int) []string {
	var rows []string
	line := ""
	lineWidth := 0
	for _, word := range strings.Fields(text) {
		wordWidth := textWidth(word)
		if lineWidth > 0 {
			if lineWidth+1+wordWidth <= width {
				line += " " + word
				lineWidth += 1 + wordWidth
				continue
			}
			rows = append(rows, line)
			line, lineWidth = "", 0
		}
		start := 0
		for offset, value := range word {
			cells := cellWidth(value)
			if lineWidth+cells > width {
				rows = append(rows, word[start:offset])
				start, lineWidth = offset, 0
			}
			lineWidth += cells
		}
		line = word[start:]
	}
	return append(rows, line)
}

func fitText(text string, width int) string {
	for offset, value := range text {
		width -= cellWidth(value)
		if width < 0 {
			return text[:offset]
		}
	}
	return text
}

func textWidth(text string) int {
	width := 0
	for _, value := range text {
		width += cellWidth(value)
	}
	return width
}

// Count terminal cells for common combining marks and wide characters.
func cellWidth(value rune) int {
	switch {
	case unicode.Is(unicode.Mn, value), unicode.Is(unicode.Me, value), unicode.Is(unicode.Cf, value):
		return 0
	case value >= 0x1100 && value <= 0x115f,
		value >= 0x2329 && value <= 0x232a,
		value >= 0x2e80 && value <= 0xa4cf && value != 0x303f,
		value >= 0xac00 && value <= 0xd7a3,
		value >= 0xf900 && value <= 0xfaff,
		value >= 0xfe10 && value <= 0xfe19,
		value >= 0xfe30 && value <= 0xfe6f,
		value >= 0xff01 && value <= 0xff60,
		value >= 0xffe0 && value <= 0xffe6,
		value >= 0x1f300 && value <= 0x1faff,
		value >= 0x20000 && value <= 0x3fffd:
		return 2
	default:
		return 1
	}
}
