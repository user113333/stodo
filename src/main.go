package main

import (
	"bufio"
	"bytes"
	"cmp"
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

	"github.com/gdamore/tcell/v3"
)

const version = "1.4.2"
const usage = "Usage: stodo [options] [file]"

const helpText = usage + `

Options:
  -h, --help           Show available options
  -a, --archive        Open the global archive
  -t, --temporary      Start an empty list without reading or saving files
  -r, --read-only      Open in read-only mode
  -n, --no-completion  Disable text completion
      --version        Show the installed version
`

const archiveTimeLayout = "2006-01-02 15:04:05"

type key int

const (
	keyEscape key = -1 - iota
	keyHome
	keyEnd
	keyDelete
	keyPageUp
	keyPageDown
	keyWordLeft
	keyWordRight
	keyDeleteWordRight
	keyInterrupt
	keyUnbound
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
)

type confirmation int

const (
	noConfirmation confirmation = iota
	confirmDelete
	confirmEditing
	confirmExit
)

var confirmationMessages = [...]string{
	confirmDelete:  "Delete? (y/n)",
	confirmEditing: "Disable read-only mode and allow editing? (y/n)",
	confirmExit:    "Exit without saving? Unsaved changes will be lost. (y/n)",
}

type category int

const (
	categoryNormal category = iota
	categoryDone
	categoryArchived
	categoryInProgress
	categoryRecurring
	categoryImportant
)

type categoryDefinition struct {
	marker    string
	name      string
	shortcut  key
	textStyle tcell.Style
}

var categories = [...]categoryDefinition{
	categoryNormal:     {"[ ] ", "Normal", 'n', tcell.StyleDefault},
	categoryDone:       {"[+] ", "Done", 'd', tcell.StyleDefault.Foreground(tcell.NewHexColor(0x81B29A))},
	categoryArchived:   {"[x] ", "Archived", 'a', tcell.StyleDefault.StrikeThrough(true)},
	categoryInProgress: {"[/] ", "In progress", 'p', tcell.StyleDefault.Foreground(tcell.NewHexColor(0x85A9D8))},
	categoryRecurring:  {"[~] ", "Recurring", 'r', tcell.StyleDefault.Foreground(tcell.NewHexColor(0xDCC477))},
	categoryImportant:  {"[!] ", "Important", 'i', tcell.StyleDefault.Foreground(tcell.NewHexColor(0xD98282))},
}

type sequenceCommand struct {
	key         key
	description string
	run         func(*app)
}

var commandSequences = map[key][]sequenceCommand{'c': categoryCommands()}

func categoryCommands() []sequenceCommand {
	commands := make([]sequenceCommand, 0, len(categories))
	for index, entry := range categories {
		commands = append(commands, sequenceCommand{entry.shortcut, entry.name, func(a *app) {
			a.changeCategory(category(index))
		}})
	}
	return commands
}

type todo struct {
	text     string
	category category
}

type app struct {
	archiveView     bool
	originalArchive archiveFile
	completions     []string
	readOnly        bool
	pending         confirmation
	commandPrefix   key
	filename        string
	saveError       string
	items           []todo
	current         int
	top             int
	page            int
	mode            mode
	draft           []rune
	cursor          int
	invalid         bool
	pasting         bool
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "stodo:", err)
		os.Exit(1)
	}
}

func (item todo) marker() string {
	return categories[item.category].marker
}

func categoryForMarker(marker string) (category, bool) {
	index := slices.IndexFunc(categories[:], func(entry categoryDefinition) bool { return entry.marker == marker })
	return category(index), index >= 0
}

func readTodoFile(filename string) ([]byte, time.Time, error) {
	info, err := os.Lstat(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil, time.Time{}, nil
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	if !info.Mode().IsRegular() {
		return nil, time.Time{}, errors.New("expected a regular todo file")
	}

	file, err := os.Open(filename)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil {
		return nil, time.Time{}, err
	}
	data, err := io.ReadAll(file)
	return data, info.ModTime(), err
}

func loadTodos(filename string) ([]todo, error) {
	data, _, err := readTodoFile(filename)
	if err != nil || len(data) == 0 {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, errors.New("expected UTF-8 text")
	}

	var items []todo
	for i, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		marker := line[:min(len(line), 4)]
		itemCategory, ok := categoryForMarker(marker)
		if !ok {
			return nil, fmt.Errorf("line %d must start with a valid category marker followed by a space", i+1)
		}
		text := line[4:]
		if strings.TrimSpace(text) == "" || strings.IndexFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
			return nil, fmt.Errorf("line %d must contain printable todo text", i+1)
		}
		items = append(items, todo{text: text, category: itemCategory})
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

func archivePath() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "stodo", "archive.todo"), nil
}

type archiveFile struct {
	items    []todo
	data     []byte
	modified time.Time
}

func loadArchive(filename string) (archiveFile, error) {
	data, modified, err := readTodoFile(filename)
	if err != nil {
		return archiveFile{}, err
	}
	archive := archiveFile{data: data, modified: modified}
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimLeftFunc(strings.TrimSuffix(line, "\r"), unicode.IsSpace)
		if line == "" {
			continue
		}
		// Keep damaged text visible without passing control bytes to the terminal.
		line = strings.Map(func(r rune) rune {
			switch {
			case r == '\t':
				return ' '
			case unicode.IsControl(r):
				return utf8.RuneError
			default:
				return r
			}
		}, line)
		item := todo{text: line}
		if strings.HasPrefix(line, "[") {
			marker, size := utf8.DecodeRuneInString(line[1:])
			end := 1 + size
			if end < len(line) && line[end] == ']' {
				rest := line[end+1:]
				text := strings.TrimLeftFunc(rest, unicode.IsSpace)
				itemCategory, recognized := categoryForMarker(line[:end+1] + " ")
				switch {
				case recognized:
					item.category = itemCategory
					if text != "" {
						item.text = text
					}
				case text != "" && len(text) < len(rest):
					// A one-character symbol or [X] is marker-like. Keep
					// ambiguous letter/number tags unless a timestamp follows.
					stamp, _ := archiveTimestamp(text)
					if marker == 'X' || unicode.IsPunct(marker) || unicode.IsSymbol(marker) || !stamp.IsZero() {
						item.text = text
					}
				}
			}
		}
		archive.items = append(archive.items, item)
	}
	recoverArchive(archive.items, modified)
	return archive, nil
}

func archiveTimestamp(text string) (time.Time, string) {
	size := len(archiveTimeLayout)
	if len(text) < size {
		return time.Time{}, text
	}
	rest := text[size:]
	description := strings.TrimLeftFunc(rest, unicode.IsSpace)
	if rest != "" && len(description) == len(rest) {
		return time.Time{}, text
	}
	stamp, err := time.ParseInLocation(archiveTimeLayout, text[:size], time.Local)
	if err != nil {
		return time.Time{}, text
	}
	return stamp, description
}

// Recover ISO-shaped dates and partial clocks while leaving ordinary text alone.
func recoverTimestamp(text string) (time.Time, string) {
	if stamp, description := archiveTimestamp(text); !stamp.IsZero() {
		return stamp, description
	}
	end := strings.IndexFunc(text, unicode.IsSpace)
	if end < 0 {
		end = len(text)
	}
	if end != len("2006-01-02") {
		return time.Time{}, text
	}
	date, rest := text[:end], strings.TrimLeftFunc(text[end:], unicode.IsSpace)
	stamp, err := time.ParseInLocation("2006-01-02", date, time.Local)
	end = strings.IndexFunc(rest, unicode.IsSpace)
	if end < 0 {
		end = len(rest)
	}
	if end > 0 && rest[0] >= '0' && rest[0] <= '9' {
		parts := strings.Split(rest[:end], ":")
		if len(parts) >= 2 && len(parts) <= 3 && len(parts[0]) <= 2 && len(parts[1]) <= 2 && (len(parts) == 2 || len(parts[2]) <= 2) {
			description := strings.TrimLeftFunc(rest[end:], unicode.IsSpace)
			if err == nil {
				var clock [3]int
				for i, part := range parts {
					value, parseErr := strconv.Atoi(part)
					if parseErr == nil && value >= 0 && value < [3]int{24, 60, 60}[i] {
						clock[i] = value
					}
				}
				return time.Date(stamp.Year(), stamp.Month(), stamp.Day(), clock[0], clock[1], clock[2], 0, time.Local), description
			}
			if date[4] == '-' && date[7] == '-' && strings.IndexFunc(date, func(r rune) bool { return r != '-' && (r < '0' || r > '9') }) < 0 {
				return time.Time{}, description
			}
		}
	}
	if err == nil {
		return stamp, rest
	}
	return time.Time{}, text
}

func recoverArchive(items []todo, fallback time.Time) {
	stamps := make([]time.Time, len(items))
	for i, item := range items {
		stamp, description := recoverTimestamp(item.text)
		if description != "" {
			stamps[i], items[i].text = stamp, description
		}
	}
	var before time.Time
	for i := 0; i < len(stamps); {
		if !stamps[i].IsZero() {
			before = stamps[i]
			i++
			continue
		}
		end := i + 1
		for end < len(stamps) && stamps[end].IsZero() {
			end++
		}
		for j := i; j < end; j++ {
			switch {
			case !before.IsZero() && end < len(stamps):
				delta := stamps[end].Unix() - before.Unix()
				stamps[j] = time.Unix(before.Unix()+delta*int64(j-i+1)/int64(end-i+1), 0)
			case !before.IsZero():
				stamps[j] = before
			case end < len(stamps):
				stamps[j] = stamps[end]
			default:
				stamps[j] = fallback
			}
		}
		i = end
	}
	for i, stamp := range stamps {
		items[i].text = stamp.Local().Format(archiveTimeLayout) + " " + items[i].text
	}
}

func sortArchive(items []todo) {
	// Normalized timestamps have a fixed width and sort lexicographically.
	slices.SortStableFunc(items, func(a, b todo) int {
		return cmp.Compare(b.text[:len(archiveTimeLayout)], a.text[:len(archiveTimeLayout)])
	})
}

// Serialize archive writers across STODO processes, including archive editors.
func updateArchive(filename string, update func(archiveFile) ([]todo, error)) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		return err
	}
	lock := filename + ".lock"
	if err := os.Mkdir(lock, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("archive is locked by another save or a stale lock at %q", lock)
		}
		return err
	}
	defer func() { _ = os.Remove(lock) }()

	current, err := loadArchive(filename)
	if err != nil {
		return err
	}
	items, err := update(current)
	if err != nil {
		return err
	}
	sortArchive(items)
	return saveTodos(filename, items)
}

func sameTodoPath(first, second string) bool {
	firstAbs, firstErr := filepath.Abs(first)
	secondAbs, secondErr := filepath.Abs(second)
	if firstErr == nil && secondErr == nil && (firstAbs == secondAbs || runtime.GOOS == "windows" && strings.EqualFold(firstAbs, secondAbs)) {
		return true
	}
	// Compare resolved parent directories even if both files are missing.
	firstDir, firstErr := os.Stat(filepath.Dir(first))
	secondDir, secondErr := os.Stat(filepath.Dir(second))
	firstBase, secondBase := filepath.Base(first), filepath.Base(second)
	sameBase := firstBase == secondBase || (runtime.GOOS == "windows" && strings.EqualFold(firstBase, secondBase))
	if sameBase && firstErr == nil && secondErr == nil && os.SameFile(firstDir, secondDir) {
		return true
	}
	firstFile, firstErr := os.Stat(first)
	secondFile, secondErr := os.Stat(second)
	return firstErr == nil && secondErr == nil && os.SameFile(firstFile, secondFile)
}

func (a *app) save(now time.Time) error {
	if a.filename == "" {
		return nil
	}
	if a.archiveView {
		if slices.Equal(a.items, a.originalArchive.items) {
			return nil
		}
		return updateArchive(a.filename, func(current archiveFile) ([]todo, error) {
			if !bytes.Equal(current.data, a.originalArchive.data) {
				return nil, errors.New("archive changed on disk; reopen it before editing again")
			}
			fallback := current.modified
			if fallback.IsZero() {
				fallback = now
			}
			items := slices.Clone(a.items)
			recoverArchive(items, fallback)
			return items, nil
		})
	}

	var batch []todo
	for i := len(a.items) - 1; i >= 0; i-- {
		if item := a.items[i]; item.category == categoryArchived {
			item.text = now.Local().Format(archiveTimeLayout) + " " + item.text
			item.category = categoryNormal
			batch = append(batch, item)
		}
	}
	if len(batch) > 0 {
		filename, err := archivePath()
		if err != nil {
			return fmt.Errorf("find archive: %w", err)
		}
		err = updateArchive(filename, func(current archiveFile) ([]todo, error) {
			if sameTodoPath(a.filename, filename) {
				return nil, errors.New("active file is the archive; open it with stodo --archive")
			}
			return append(batch, current.items...), nil
		})
		if err != nil {
			return fmt.Errorf("archive tasks: %w", err)
		}

		// This batch is already on disk. Remove it from the session before
		// saving the active file so retries can only transfer new batches.
		next := 0
		for _, item := range a.items[:a.current] {
			if item.category != categoryArchived {
				next++
			}
		}
		a.items = slices.DeleteFunc(a.items, func(item todo) bool { return item.category == categoryArchived })
		a.current = max(0, min(next, len(a.items)-1))
	}
	if err := saveTodos(a.filename, a.items); err != nil {
		if len(batch) > 0 {
			return fmt.Errorf("archive saved, but active file failed: %w", err)
		}
		return fmt.Errorf("active file: %w", err)
	}
	return nil
}

type options struct {
	filename     string
	help         bool
	version      bool
	archive      bool
	temporary    bool
	readOnly     bool
	noCompletion bool
}

func parseOptions(args []string) (options, error) {
	var opts options
	positional := false
	for _, arg := range args {
		if !positional && strings.HasPrefix(arg, "-") {
			switch arg {
			case "--":
				positional = true
			case "-h", "--help":
				opts.help = true
			case "--version":
				opts.version = true
			case "-a", "--archive":
				opts.archive = true
			case "-t", "--temporary":
				opts.temporary = true
			case "-r", "--read-only":
				opts.readOnly = true
			case "-n", "--no-completion":
				opts.noCompletion = true
			default:
				return options{}, fmt.Errorf("unknown option %q\n%s", arg, usage)
			}
			continue
		}
		if arg == "" || opts.filename != "" {
			return options{}, fmt.Errorf("expected at most one nonempty filename\n%s", usage)
		}
		opts.filename = arg
	}
	if opts.help || opts.version {
		if (opts.help && opts.version) || opts.archive || opts.temporary || opts.readOnly || opts.noCompletion || opts.filename != "" {
			return options{}, fmt.Errorf("request --help or --version on its own\n%s", usage)
		}
	}
	if opts.archive && opts.filename != "" {
		return options{}, fmt.Errorf("cannot combine archive selection with a filename\n%s", usage)
	}
	if opts.temporary && (opts.archive || opts.filename != "") {
		return options{}, fmt.Errorf("cannot combine a temporary list with the archive or a filename\n%s", usage)
	}
	return opts, nil
}

func openApp(opts options) (app, error) {
	ui := app{filename: opts.filename, readOnly: opts.readOnly}
	if opts.temporary {
		return ui, nil
	}
	if ui.filename == "" && !opts.archive {
		home, err := os.UserHomeDir()
		if err != nil {
			return app{}, fmt.Errorf("find default list: %w", err)
		}
		ui.filename = filepath.Join(home, ".todo")
	}
	filename, err := archivePath()
	if err != nil && (opts.archive || !opts.noCompletion) {
		return app{}, fmt.Errorf("find archive: %w", err)
	}
	if opts.archive || (filename != "" && sameTodoPath(ui.filename, filename)) {
		ui.filename, ui.archiveView, ui.readOnly = filename, true, true
	}
	if ui.archiveView || !opts.noCompletion {
		archive, err := loadArchive(filename)
		if err != nil {
			return app{}, fmt.Errorf("open archive %q: %w", filename, err)
		}
		if ui.archiveView {
			ui.items, ui.originalArchive = slices.Clone(archive.items), archive
		}
		if !opts.noCompletion {
			candidates := archive.items
			if ui.archiveView {
				// Keep the archive's on-disk order in the editor and its baseline.
				candidates = slices.Clone(candidates)
			}
			sortArchive(candidates)
			for _, item := range candidates {
				ui.completions = append(ui.completions, item.text[len(archiveTimeLayout)+1:])
			}
		}
	}
	if !ui.archiveView {
		items, err := loadTodos(ui.filename)
		if err != nil {
			return app{}, fmt.Errorf("open %q: %w", ui.filename, err)
		}
		ui.items = items
	}
	return ui, nil
}

func run(args []string) error {
	opts, err := parseOptions(args)
	if err != nil {
		return err
	}
	if opts.help {
		_, err := io.WriteString(os.Stdout, helpText)
		return err
	}
	if opts.version {
		_, err := fmt.Fprintln(os.Stdout, "stodo", version)
		return err
	}
	ui, err := openApp(opts)
	if err != nil {
		return err
	}
	// Keep the interactive UI on a console, even when tcell could open
	// a controlling terminal independently of redirected standard streams.
	null, _ := os.Stat(os.DevNull)
	for _, stream := range []*os.File{os.Stdin, os.Stdout} {
		info, err := stream.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice == 0 || (null != nil && os.SameFile(info, null)) {
			return errors.New("run STODO in an interactive terminal")
		}
	}
	if os.Getenv("TERM") == "dumb" {
		return errors.New("STODO requires a terminal with ANSI escape support")
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	screen, err := newScreen()
	if err != nil {
		return fmt.Errorf("open terminal: %w", err)
	}
	if err := screen.Init(); err != nil {
		return fmt.Errorf("initialize terminal: %w", err)
	}
	defer screen.Fini()
	screen.EnablePaste()
	ui.render(screen)
	screen.Show()

	events := screen.EventQ()
	for {
		select {
		case sig := <-signals:
			if sig != os.Interrupt {
				return nil
			}
			ui.handle(keyInterrupt)
			ui.render(screen)
			screen.Show()
		case event, ok := <-events:
			if !ok {
				return nil
			}
			if event, ok := event.(*tcell.EventError); ok {
				return fmt.Errorf("terminal: %w", event)
			}
			if ui.handleEvent(event) {
				return nil
			}
			ui.render(screen)
			screen.Show()
		}
	}
}

func newScreen() (tcell.Screen, error) {
	if runtime.GOOS == "windows" {
		// Let tcell open the native console handles and receive resize events.
		return tcell.NewScreen()
	}
	tty, err := tcell.NewStdIoTty()
	if err != nil {
		return nil, errors.New("run STODO in an interactive terminal")
	}
	return tcell.NewTerminfoScreenFromTty(tty)
}

func (a *app) handleEvent(event tcell.Event) bool {
	switch event := event.(type) {
	case *tcell.EventPaste:
		a.pasting = event.Start()
		if a.pasting {
			a.commandPrefix = 0
		}
	case *tcell.EventKey:
		mod := event.Modifiers()
		if !a.pasting && mod&(tcell.ModAlt|tcell.ModMeta|tcell.ModHyper) != 0 {
			return a.handle(keyUnbound)
		}
		switch event.Key() {
		case tcell.KeyRune:
			if !a.pasting && event.Modifiers()&tcell.ModCtrl != 0 {
				return a.handle(keyUnbound)
			}
			for _, r := range event.Str() {
				if a.handle(key(r)) {
					return true
				}
			}
		case tcell.KeyCtrlC:
			return a.handle(keyInterrupt)
		case tcell.KeyEnter:
			return a.handle('\r')
		case tcell.KeyCtrlJ:
			return a.handle('\n')
		case tcell.KeyTab:
			return a.handle('\t')
		case tcell.KeyEsc:
			return a.handle(keyEscape)
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if mod&tcell.ModCtrl != 0 {
				return a.handle(ctrlW)
			}
			return a.handle('\b')
		case tcell.KeyDelete:
			if mod&tcell.ModCtrl != 0 {
				return a.handle(keyDeleteWordRight)
			}
			return a.handle(keyDelete)
		case tcell.KeyHome, tcell.KeyCtrlA:
			return a.handle(keyHome)
		case tcell.KeyEnd, tcell.KeyCtrlE:
			return a.handle(keyEnd)
		case tcell.KeyCtrlD:
			return a.handle(keyDelete)
		case tcell.KeyLeft:
			if mod&tcell.ModCtrl != 0 {
				return a.handle(keyWordLeft)
			}
			return a.handle(ctrlB)
		case tcell.KeyRight:
			if mod&tcell.ModCtrl != 0 {
				return a.handle(keyWordRight)
			}
			return a.handle(ctrlF)
		case tcell.KeyPgUp:
			return a.handle(keyPageUp)
		case tcell.KeyPgDn:
			return a.handle(keyPageDown)
		case tcell.KeyCtrlB:
			return a.handle(ctrlB)
		case tcell.KeyCtrlF:
			return a.handle(ctrlF)
		case tcell.KeyCtrlW:
			return a.handle(ctrlW)
		default:
			return a.handle(keyUnbound)
		}
	}
	return false
}

func (a *app) handle(pressed key) bool {
	if pressed == keyInterrupt {
		// Replace any existing prompt, leaving the underlying mode intact.
		a.commandPrefix = 0
		a.pending = confirmExit
		return false
	}
	if a.pasting {
		if a.pending == noConfirmation && (a.mode == adding || a.mode == editing) {
			if pressed == '\r' || pressed == '\n' || pressed == '\t' {
				pressed = ' '
			}
			if pressed >= 0 && unicode.IsPrint(rune(pressed)) {
				a.insert(rune(pressed))
			}
		}
		return false
	}
	if a.pending != noConfirmation {
		return a.handleConfirmation(pressed)
	}
	if a.commandPrefix != 0 {
		commands := commandSequences[a.commandPrefix]
		a.commandPrefix = 0
		for _, command := range commands {
			if command.key == pressed {
				command.run(a)
				break
			}
		}
		return false
	}

	switch a.mode {
	case adding, editing:
		a.edit(pressed)
	case normal:
		switch pressed {
		case 'q':
			if err := a.save(time.Now()); err != nil {
				a.saveError = "Save failed: " + err.Error()
				return false
			}
			return true
		case 'r':
			if a.readOnly {
				a.pending = confirmEditing
			} else {
				a.readOnly = true
			}
		case 'a':
			if !a.readOnly {
				a.mode, a.draft, a.cursor = adding, nil, 0
			}
		default:
			if len(a.items) > 0 {
				a.handleSelected(pressed)
			}
		}
	}
	return false
}

func (a *app) handleConfirmation(pressed key) bool {
	switch pressed {
	case 'n', keyEscape:
		a.pending = noConfirmation
	case 'y':
		action := a.pending
		a.pending = noConfirmation
		switch action {
		case confirmDelete:
			a.remove()
		case confirmEditing:
			a.readOnly = false
		case confirmExit:
			return true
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
	case keyPageUp:
		a.page = -1
	case keyPageDown:
		a.page = 1
	}
	if a.readOnly {
		return
	}

	switch pressed {
	case 'K':
		a.moveSelected(-1)
	case 'J':
		a.moveSelected(1)
	case 'e', 'S':
		a.mode = editing
		a.draft = nil
		if pressed == 'e' {
			a.draft = []rune(a.items[a.current].text)
		}
		a.cursor = len(a.draft)
	case 'd':
		a.pending = confirmDelete
	case 'D':
		a.remove()
	default:
		if _, ok := commandSequences[pressed]; ok {
			a.commandPrefix = pressed
		}
	}
}

func (a *app) changeCategory(next category) {
	item := &a.items[a.current]
	if item.category == next {
		return
	}
	item.category = next
	if next != categoryRecurring {
		return
	}

	// Stop before the selected item or the first gap in the recurring group.
	target := 0
	for target < a.current && a.items[target].category == categoryRecurring {
		target++
	}
	moved := *item
	copy(a.items[target+1:a.current+1], a.items[target:a.current])
	a.items[target], a.current = moved, target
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

func (a *app) suggestion() string {
	if len(a.completions) == 0 || (a.mode != adding && a.mode != editing) || a.pending != noConfirmation || a.cursor != len(a.draft) {
		return ""
	}
	prefix := string(a.draft)
	if a.archiveView {
		_, prefix = recoverTimestamp(prefix)
	}
	if count := utf8.RuneCountInString(prefix); count >= 3 {
		for _, candidate := range a.completions {
			runes := 0
			for end := range candidate {
				if runes == count {
					if strings.EqualFold(prefix, candidate[:end]) {
						return candidate[end:]
					}
					break
				}
				runes++
			}
		}
	}
	return ""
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
		if a.archiveView {
			text = a.archiveDraft(text, time.Now())
		}
		if a.mode == adding {
			a.current = min(a.current+1, len(a.items))
			a.items = slices.Insert(a.items, a.current, todo{text: text})
		} else {
			a.items[a.current].text = text
		}
		a.mode, a.invalid = normal, false
		a.draft = nil
	case '\t':
		if suggestion := a.suggestion(); suggestion != "" {
			a.draft = append(a.draft, []rune(suggestion)...)
			a.cursor, a.invalid = len(a.draft), false
		}
	case ctrlB:
		a.cursor = max(0, a.cursor-1)
	case ctrlF:
		a.cursor = min(len(a.draft), a.cursor+1)
	case keyWordLeft:
		a.cursor = wordLeft(a.draft, a.cursor)
	case keyWordRight:
		a.cursor = wordRight(a.draft, a.cursor)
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
		start := wordLeft(a.draft, a.cursor)
		a.draft = slices.Delete(a.draft, start, a.cursor)
		a.cursor = start
	case keyDeleteWordRight:
		a.draft = slices.Delete(a.draft, a.cursor, wordRight(a.draft, a.cursor))
	default:
		if pressed >= 0 && unicode.IsPrint(rune(pressed)) {
			a.insert(rune(pressed))
		}
	}
}

func (a *app) archiveDraft(text string, now time.Time) string {
	if stamp, description := archiveTimestamp(text); !stamp.IsZero() && description != "" {
		return text
	}
	_, description := recoverTimestamp(text)
	if a.mode == adding {
		if description == "" {
			description = text
		}
		return now.Local().Format(archiveTimeLayout) + " " + description
	}
	if description == text {
		if original, _ := archiveTimestamp(a.items[a.current].text); !original.IsZero() {
			return original.Format(archiveTimeLayout) + " " + text
		}
	}
	return text
}

func wordLeft(text []rune, cursor int) int {
	for cursor > 0 && unicode.IsSpace(text[cursor-1]) {
		cursor--
	}
	for cursor > 0 && !unicode.IsSpace(text[cursor-1]) {
		cursor--
	}
	return cursor
}

func wordRight(text []rune, cursor int) int {
	for cursor < len(text) && !unicode.IsSpace(text[cursor]) {
		cursor++
	}
	for cursor < len(text) && unicode.IsSpace(text[cursor]) {
		cursor++
	}
	return cursor
}

func (a *app) render(screen tcell.Screen) {
	width, height := screen.Size()
	screen.Clear()
	screen.HideCursor()
	var status string
	if a.archiveView {
		status = "ARCHIVE | EDITABLE"
		if a.readOnly {
			status = "ARCHIVE | READ ONLY"
		}
	} else if a.readOnly {
		status = "Read-only"
	}
	if a.filename != "" {
		if status != "" {
			status += "  "
		}
		status += "File: " + strconv.QuoteToGraphic(a.filename)
	}
	footerRows := 1
	if status != "" {
		footerRows++
	}
	if width < 8 || height <= footerRows {
		if width > 0 && height > 0 {
			if a.archiveView {
				screen.PutStr(0, 0, status)
			} else {
				screen.PutStr(0, 0, "Too small")
			}
		}
		return
	}

	var widths tcell.CellBuffer
	widths.Resize(2, 1)
	var prompt, cancel string
	if a.pending != noConfirmation {
		prompt, cancel = confirmationMessages[a.pending], "(y/n)"
	} else if a.commandPrefix != 0 {
		var hint strings.Builder
		fmt.Fprintf(&hint, "%c:", a.commandPrefix)
		for _, command := range commandSequences[a.commandPrefix] {
			fmt.Fprintf(&hint, "  [%c] %s", command.key, command.description)
		}
		cancel = "[Esc] Cancel"
		prompt = hint.String() + "  " + cancel
	}
	var promptLines []string
	if prompt != "" {
		promptLines = wrapText(prompt, width, &widths)
		if len(promptLines) > height-footerRows {
			promptLines = append(promptLines[:height-footerRows], cancel)
		}
		footerRows += len(promptLines) - 1
	}
	visible := height - footerRows
	type listRow struct {
		marker string
		text   string
		style  tcell.Style
	}
	var rows []listRow
	var start, end int
	for i, item := range a.items {
		marker := item.marker()
		if i == a.current {
			start = len(rows)
		}
		for _, line := range wrapText(item.text, width-4, &widths) {
			rows = append(rows, listRow{marker, line, categories[item.category].textStyle})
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
		selected := index >= start && index < end
		row := rows[index]
		screen.PutStrStyled(0, index-a.top, row.marker, tcell.StyleDefault.Reverse(selected))
		screen.PutStrStyled(4, index-a.top, row.text, row.style.Reverse(selected))
	}

	if status != "" {
		screen.PutStr(0, visible, status)
	}
	if len(promptLines) > 0 {
		for i, line := range promptLines {
			screen.PutStr(0, height-len(promptLines)+i, line)
		}
		return
	}
	footer := height - 1
	switch a.mode {
	case adding, editing:
		prompt := "Add: "
		if a.mode == editing {
			prompt = "Edit: "
		}
		if a.invalid {
			prompt = "Text required"[:min(len("Text required"), width-3)] + ": "
		}
		if len(prompt) >= width-1 {
			prompt = "> "
		}
		draft, offset := editViewport(a.draft, a.cursor, width-len(prompt), &widths)
		cursorX := len(prompt) + offset
		screen.PutStr(0, footer, prompt)
		screen.PutStr(len(prompt), footer, draft)
		if suffix, _ := fitText(a.suggestion(), width-cursorX, &widths); suffix != "" {
			screen.PutStrStyled(cursorX, footer, suffix, tcell.StyleDefault.Dim(true))
		}
		screen.ShowCursor(cursorX, footer)
	default:
		if a.saveError != "" {
			screen.PutStr(0, footer, a.saveError)
		} else if a.readOnly {
			screen.PutStr(0, footer, "r Enable editing  q Quit")
		} else if len(a.items) == 0 {
			screen.PutStr(0, footer, "a Add  r Read-only  q Quit")
		} else {
			screen.PutStr(0, footer, "k/j Select  K/J Move  a Add  e/S Edit  d/D Delete  c Category  r Read-only  q Quit")
		}
	}
}

func wrapText(text string, width int, widths *tcell.CellBuffer) []string {
	var rows []string
	line := ""
	lineWidth := 0
	for _, word := range strings.Fields(text) {
		_, wordWidth := fitText(word, -1, widths)
		if lineWidth > 0 {
			if lineWidth+1+wordWidth <= width {
				line += " " + word
				lineWidth += 1 + wordWidth
				continue
			}
			rows = append(rows, line)
			line, lineWidth = "", 0
		}
		for wordWidth > width {
			var chunk string
			var used int
			chunk, used = fitText(word, width, widths)
			rows = append(rows, chunk)
			word, wordWidth = word[len(chunk):], wordWidth-used
		}
		line, lineWidth = word, wordWidth
	}
	return append(rows, line)
}

// Measure and clip using the same grapheme widths tcell uses when drawing.
// A negative limit only measures the text.
func fitText(text string, limit int, widths *tcell.CellBuffer) (string, int) {
	remaining, used := text, 0
	for remaining != "" {
		next, width := widths.Put(0, 0, remaining, tcell.StyleDefault)
		if limit >= 0 && used+width > limit {
			break
		}
		remaining, used = next, used+width
	}
	return text[:len(text)-len(remaining)], used
}

func editViewport(draft []rune, cursor, room int, widths *tcell.CellBuffer) (string, int) {
	text := string(draft)
	remaining, offset := text, 0
	bytesBeforeCursor := len(string(draft[:cursor]))
	for len(text)-len(remaining) < bytesBeforeCursor {
		var width int
		remaining, width = widths.Put(0, 0, remaining, tcell.StyleDefault)
		offset += width
	}
	for offset >= room {
		var width int
		text, width = widths.Put(0, 0, text, tcell.StyleDefault)
		offset -= width
	}
	visible, _ := fitText(text, room, widths)
	return visible, offset
}
