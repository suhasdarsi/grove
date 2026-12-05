// Package cli is the grove command over core, per SPEC.md's CLI contract:
// cmd/grove runs it, and so does the app's own binary ("Grove cli …"),
// which Settings › Agent puts on the PATH as a small script.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"grove/core"
)

// stdout and stdin are where the commands print and read; Run sets them.
var (
	stdout io.Writer = os.Stdout
	stdin  io.Reader = os.Stdin
)

// Main runs the command in args and returns the exit status, an error
// printed to standard error.
func Main(args []string) int {
	if err := Run(args, os.Stdout, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// Run runs one command, printing to out and reading (write -) from in.
func Run(args []string, out io.Writer, in io.Reader) error {
	stdout, stdin = out, in
	if len(args) == 0 {
		return fmt.Errorf("usage: grove <command> [args...]; grove help explains them")
	}
	cmd, rest := args[0], args[1:]
	rest, err := checkFlags(cmd, rest)
	if err != nil {
		return err
	}
	if writes[cmd] && len(rest) > 0 && (cmd != "migrate-tags" || len(rest) == 3) && !(cmd == "tag-delete" && slices.Contains(rest, "--dry-run")) {
		// An older graph's logseq/ housekeeping moves to grove/ before the
		// first write; what can't move stays, said once on stderr.
		if _, err := core.CarryLogseq(rest[0]); err != nil {
			fmt.Fprintln(os.Stderr, "grove:", err)
		}
	}
	switch cmd {
	case "help", "-h", "--help":
		_, err := io.WriteString(stdout, Guide)
		return err
	case "where":
		return cmdWhere(rest)
	case "read":
		return cmdRead(rest)
	case "write":
		return cmdWrite(rest)
	case "append":
		return cmdAppend(rest)
	case "delete":
		return cmdDelete(rest)
	case "parse":
		return cmdParse(rest)
	case "format":
		return cmdFormat(rest)
	case "apply":
		return cmdApply(rest)
	case "journal":
		return cmdJournal(rest)
	case "pages":
		return cmdPages(rest)
	case "backlinks":
		return cmdBacklinks(rest)
	case "unlinked":
		return cmdUnlinked(rest)
	case "resolve":
		return cmdResolve(rest)
	case "search":
		return cmdSearch(rest)
	case "rename":
		return cmdRename(rest)
	case "stats":
		return cmdStats(rest)
	case "tags":
		return cmdTags(rest)
	case "tagged":
		return cmdTagged(rest)
	case "tag":
		return cmdTag(rest, true)
	case "untag":
		return cmdTag(rest, false)
	case "set":
		return cmdSet(rest)
	case "migrate-tags":
		return cmdMigrateTags(rest)
	case "tag-icon":
		return cmdTagIcon(rest)
	case "tag-color":
		return cmdTagColor(rest)
	case "tag-delete":
		return cmdTagDelete(rest)
	case "rename-option":
		return cmdRenameOption(rest)
	case "rename-field":
		return cmdRenameField(rest)
	case "recycled":
		return cmdRecycled(rest)
	case "restore":
		return cmdRestore(rest)
	case "purge":
		return cmdPurge(rest)
	case "favorites":
		return cmdFavorites(rest)
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
}

// writes are the commands that change the graph's files.
var writes = map[string]bool{"write": true, "append": true, "delete": true, "rename": true, "tag": true, "untag": true, "set": true, "migrate-tags": true, "tag-icon": true, "tag-color": true, "tag-delete": true, "rename-option": true, "rename-field": true, "restore": true, "purge": true, "favorites": true}

// commandFlags are the flags each command takes; any other argument that
// starts with "--" is refused, so a mistyped flag never runs the command
// as if it were absent. A lone "--" ends the flags: what follows is text;
// a command that has flags refuses it.
var commandFlags = map[string][]string{
	"where":         {"--plain"},
	"migrate-tags":  {"--apply"},
	"tag-delete":    {"--dry-run", "--remove-fields"},
	"rename-option": {"--definition-only"},
	"rename-field":  {"--dry-run"},
	"restore":       {"--as"},
	"purge":         {"--all", "--dry-run"},
}

func checkFlags(cmd string, args []string) ([]string, error) {
	seen := map[string]bool{}
	for i, a := range args {
		if a == "--" && commandFlags[cmd] != nil { // its flags would read as text: refuse, never guess
			return nil, fmt.Errorf("grove %s: takes no --; its arguments are names and flags", cmd)
		}
		if a == "--" {
			return append(append([]string(nil), args[:i]...), args[i+1:]...), nil
		}
		if !strings.HasPrefix(a, "--") {
			continue
		}
		known := false
		for _, f := range commandFlags[cmd] {
			known = known || f == a
		}
		switch {
		case !known:
			return nil, fmt.Errorf("grove %s: unknown flag %s (put -- before text that starts with --)", cmd, a)
		case seen[a]:
			return nil, fmt.Errorf("grove %s: %s given twice", cmd, a)
		}
		seen[a] = true
	}
	return args, nil
}

func need(args []string, n int, usage string) error {
	if len(args) < n {
		return fmt.Errorf("usage: grove %s", usage)
	}
	return nil
}

func printJSON(v interface{}) error {
	out, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, string(out))
	return err
}

type parseResult struct {
	Blocks []*core.Block `json:"blocks"`
}

func docBlocks(doc *core.Document) []*core.Block {
	return doc.Blocks
}

func cmdParse(args []string) error {
	if err := need(args, 1, "parse <file>"); err != nil {
		return err
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	doc := core.ParseBytes(raw)
	return printJSON(parseResult{Blocks: docBlocks(doc)})
}

func cmdFormat(args []string) error {
	if err := need(args, 1, "format <file>"); err != nil {
		return err
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	doc := core.ParseBytes(raw)
	stdout.Write(core.Serialize(doc))
	return nil
}

func cmdApply(args []string) error {
	if err := need(args, 2, "apply <file> <ops.json>"); err != nil {
		return err
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	opsRaw, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	var ops []core.Op
	if err := json.Unmarshal(opsRaw, &ops); err != nil {
		return fmt.Errorf("bad ops.json: %w", err)
	}
	doc := core.ParseBytes(raw)
	if err := core.ApplyOps(doc, ops); err != nil {
		return err
	}
	stdout.Write(core.Serialize(doc))
	return nil
}

// cmdJournal names a day's journal and its file, in the format of the
// folder given, else of the one grove where names (the default format
// when there is none).
func cmdJournal(args []string) error {
	if err := need(args, 1, "journal <YYYY-MM-DD> [<graph>]"); err != nil {
		return err
	}
	format := ""
	dir, err := DefaultGraph()
	if len(args) > 1 {
		dir, err = args[1], nil
	}
	if err == nil {
		cfg, _ := core.ReadConfig(dir)
		format = cfg.Format()
	}
	name, err := core.FormatJournalName(args[0], format)
	if err != nil {
		return err
	}
	file, err := core.JournalFile(args[0])
	if err != nil {
		return err
	}
	return printJSON(struct {
		Name string `json:"name"`
		File string `json:"file"`
	}{name, file})
}

type pageJSON struct {
	Name    string  `json:"name"`
	Journal bool    `json:"journal"`
	Date    *string `json:"date,omitempty"`
	File    *string `json:"file"`
}

func cmdPages(args []string) error {
	if err := need(args, 1, "pages <graph>"); err != nil {
		return err
	}
	g, err := core.LoadGraph(args[0])
	if err != nil {
		return err
	}
	out := make([]pageJSON, 0, len(g.Pages))
	for _, p := range g.Pages {
		pj := pageJSON{Name: p.Name, Journal: p.Journal}
		if p.Journal {
			date := p.Date
			pj.Date = &date
		}
		if p.HasFile {
			file := p.File
			pj.File = &file
		}
		out = append(out, pj)
	}
	return printJSON(out)
}

func cmdBacklinks(args []string) error {
	if err := need(args, 2, "backlinks <graph> <page>"); err != nil {
		return err
	}
	g, err := core.LoadGraph(args[0])
	if err != nil {
		return err
	}
	return printJSON(g.Backlinks(args[1]))
}

func cmdUnlinked(args []string) error {
	if err := need(args, 2, "unlinked <graph> <page>"); err != nil {
		return err
	}
	g, err := core.LoadGraph(args[0])
	if err != nil {
		return err
	}
	return printJSON(g.Unlinked(args[1]))
}

func cmdResolve(args []string) error {
	if err := need(args, 2, "resolve <graph> <uuid>"); err != nil {
		return err
	}
	g, err := core.LoadGraph(args[0])
	if err != nil {
		return err
	}
	ref, err := g.Resolve(args[1])
	if err != nil {
		return err
	}
	return printJSON(ref)
}

func cmdSearch(args []string) error {
	if err := need(args, 2, "search <graph> <query>"); err != nil {
		return err
	}
	g, err := core.LoadGraph(args[0])
	if err != nil {
		return err
	}
	return printJSON(g.Search(args[1]))
}

func cmdRename(args []string) error {
	if err := need(args, 3, "rename <graph> <old> <new>"); err != nil {
		return err
	}
	shared := func(name string) error { // a day keeps its file (its date): a rename rewrites the links to its name, the other days' too
		return fmt.Errorf("%q is the name of more than one journal day: renaming one would change the links to all of them; nothing renamed. Choose a journal title format with the day, month and year", name)
	}
	if g, err := core.LoadGraph(args[0]); err == nil {
		if err := g.Unambiguous(args[1]); err != nil {
			if ps := g.Clashes[strings.ToLower(strings.TrimSpace(args[1]))]; len(ps) > 0 && ps[0].Journal {
				return shared(args[1])
			}
			return err // two files for one page: neither is renamed
		}
	}
	t, g, err := pageTarget(args[0], args[1]) // as read and append: today and YYYY-MM-DD name a day
	if err != nil {
		return err
	}
	name := t.name
	if !t.exists && g.ByLower[strings.ToLower(name)] == nil {
		return fmt.Errorf("no such page %q", args[1])
	}
	if g.Unambiguous(name) != nil {
		return shared(name)
	}
	if p, ok := g.ByLower[strings.ToLower(name)]; ok {
		name = p.Name
		if p.HasFile { // the page and where it goes: inside the graph
			if err := core.Inside(args[0], p.File); err != nil {
				return err
			}
		}
	}
	if err := core.Inside(args[0], "pages/x.md"); err != nil {
		return err
	}
	// Every file the rename rewrites is kept first, as write keeps a page;
	// a file that changes while the rename runs stops it there.
	backups := []string{}
	at := now()
	err = g.RenameKeeping(name, args[2], func(rel string, old []byte) error {
		if err := core.Inside(args[0], rel); err != nil {
			return err
		}
		b, err := core.Backup(args[0], rel, old, at)
		if err != nil {
			return fmt.Errorf("not renamed further: could not keep %s as it was: %w", rel, err)
		}
		backups = append(backups, b)
		return nil
	})
	if err != nil {
		return err
	}
	return printJSON(struct {
		Page    string   `json:"page"`
		Renamed string   `json:"renamed_to"`
		Backups []string `json:"backups"`
	}{name, args[2], backups})
}

func cmdStats(args []string) error {
	if err := need(args, 1, "stats <graph>"); err != nil {
		return err
	}
	g, err := core.LoadGraph(args[0])
	if err != nil {
		return err
	}
	pages, blocks, links := g.Stats()
	return printJSON(struct {
		Pages  int `json:"pages"`
		Blocks int `json:"blocks"`
		Links  int `json:"links"`
	}{pages, blocks, links})
}
