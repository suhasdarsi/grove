package cli

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"grove/core"
)

// Guide is what grove help prints: how an agent reads and changes the
// notes. Settings › Agent installs it as Claude Code's skill too.
//
//go:embed guide.md
var Guide string

// now is the clock "today" reads; tests set it.
var now = time.Now

// DefaultGraph is the folder Grove opens: GROVE_GRAPH, else the one chosen
// in Settings (the "graph" of Grove/settings.json in the user's config
// folder), else ~/Documents/Grove.
func DefaultGraph() (string, error) {
	if d := os.Getenv("GROVE_GRAPH"); d != "" {
		return d, nil
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		if data, err := os.ReadFile(filepath.Join(cfg, "Grove", "settings.json")); err == nil {
			var s struct {
				Graph string `json:"graph"`
			}
			if json.Unmarshal(data, &s) == nil && s.Graph != "" {
				return s.Graph, nil
			}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Documents", "Grove"), nil
}

func cmdWhere(args []string) error {
	dir, err := DefaultGraph()
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "--plain" {
		_, err := fmt.Fprintln(stdout, dir)
		return err
	}
	return printJSON(struct {
		Graph string `json:"graph"`
	}{dir})
}

var isDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// target is a page named on the command line: its name and its file,
// relative to the graph, whether or not the file exists yet. "today" and
// a YYYY-MM-DD date name a journal day.
type target struct {
	name, file string
	exists     bool
}

func pageTarget(dir, name string) (target, *core.Graph, error) {
	g, err := core.LoadGraph(dir)
	if err != nil {
		return target{}, nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return target{}, nil, fmt.Errorf("no page named")
	}
	if strings.EqualFold(name, "today") {
		name = now().Format("2006-01-02")
	}
	if isDate.MatchString(name) {
		file, err := core.JournalFile(name)
		if err != nil {
			return target{}, nil, err
		}
		for _, p := range g.Pages {
			if p.Journal && p.Date == name {
				return target{p.Name, p.File, p.HasFile}, g, nil
			}
		}
		_, statErr := os.Stat(filepath.Join(dir, filepath.FromSlash(file)))
		if day, err := core.FormatJournalName(name, g.Format); err == nil { // the day's name, not its date
			name = day
		}
		return target{name, file, statErr == nil}, g, nil
	}
	if err := g.Unambiguous(name); err != nil {
		return target{}, nil, err
	}
	if p, ok := g.ByLower[strings.ToLower(name)]; ok && p.HasFile {
		return target{p.Name, p.File, true}, g, nil
	}
	cfg, _ := core.ReadConfig(dir) // one Grove can't read: config.edn's, as the app reads it
	format := cfg.Format()
	file := core.PageFileFor(name, format)
	// The file that name would have may be there already, under another
	// name ("A___B" is the file of "A/B"): that page, by its real name.
	for _, p := range g.Pages {
		if p.HasFile && strings.EqualFold(p.File, file) {
			return target{p.Name, p.File, true}, g, nil
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(file))); err == nil {
		return target{}, nil, fmt.Errorf("%s is there but is not a page Grove reads; nothing changed", file)
	}
	return target{name, file, false}, g, nil
}

type changed struct {
	Page    string `json:"page"`
	File    string `json:"file"`
	Created bool   `json:"created,omitempty"`
	Backup  string `json:"backup,omitempty"` // the page as it was, in grove/bak
}

func cmdRead(args []string) error {
	if err := need(args, 2, "read <graph> <page|today|YYYY-MM-DD>"); err != nil {
		return err
	}
	t, _, err := pageTarget(args[0], args[1])
	if err != nil {
		return err
	}
	if !t.exists {
		return fmt.Errorf("page %q has no file yet", t.name)
	}
	data, err := os.ReadFile(filepath.Join(args[0], filepath.FromSlash(t.file)))
	if err != nil {
		return err
	}
	_, err = stdout.Write(data)
	return err
}

// cmdWrite replaces a page's Markdown with a file's, or standard input's
// ("-" or nothing), making the page if it is new. The page as it was goes
// to grove/bak first, as the app keeps a version it writes over, and the
// output says where. A page written as it already is is left alone.
func cmdWrite(args []string) error {
	if err := need(args, 2, "write <graph> <page> [<file>|-]"); err != nil {
		return err
	}
	var data []byte
	var err error
	if len(args) > 2 && args[2] != "-" {
		data, err = os.ReadFile(args[2])
	} else {
		data, err = io.ReadAll(stdin)
	}
	if err != nil {
		return err
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	t, _, err := pageTarget(args[0], args[1])
	if err != nil {
		return err
	}
	out, err := changePage(args[0], t, func([]byte) ([]byte, error) { return data, nil })
	if err != nil {
		return err
	}
	return printJSON(out)
}

// cmdAppend adds a block at the end of a page, as one line; only the new
// line is added to the file. A new page is made.
func cmdAppend(args []string) error {
	if err := need(args, 3, "append <graph> <page|today|YYYY-MM-DD> <text>"); err != nil {
		return err
	}
	text := strings.Join(args[2:], " ")
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("nothing to append")
	}
	t, _, err := pageTarget(args[0], args[1])
	if err != nil {
		return err
	}
	if err := core.Inside(args[0], t.file); err != nil {
		return err
	}
	path := filepath.Join(args[0], filepath.FromSlash(t.file))
	var raw []byte
	if t.exists {
		if raw, err = os.ReadFile(path); err != nil {
			return err
		}
	}
	doc := core.ParseBytes(raw)
	core.AppendBlock(doc, nil, text)
	data := core.Serialize(doc)
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Only the new line is added, so no backup; but not over a change
	// made since the read.
	if err := core.ReplaceFile(path, raw, t.exists, data); err != nil {
		return err
	}
	return printJSON(changed{Page: t.name, File: t.file, Created: !t.exists})
}

// cmdDelete moves a page's file to grove/.recycle, as Grove's Delete
// page does; links to the page stay.
func cmdDelete(args []string) error {
	if err := need(args, 2, "delete <graph> <page>"); err != nil {
		return err
	}
	t, g, err := pageTarget(args[0], args[1]) // as read and append: today and YYYY-MM-DD name a day
	if err != nil {
		return err
	}
	var page *core.Page
	for _, p := range g.Pages {
		if p.HasFile && p.File == t.file {
			page = p
		}
	}
	if page == nil {
		return fmt.Errorf("no such page %q", args[1])
	}
	rel, err := g.TrashPage(page)
	if err != nil {
		return err
	}
	return printJSON(struct {
		Page  string `json:"page"`
		Moved string `json:"moved_to"`
	}{page.Name, rel})
}
