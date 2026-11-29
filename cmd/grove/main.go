// Command grove is the CLI over core, per SPEC.md's CLI contract.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"grove/core"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: grove <command> [args...]")
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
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
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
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
	fmt.Println(string(out))
	return nil
}

type parseResult struct {
	Blocks []*core.Block `json:"blocks"`
}

func docBlocks(doc *core.Document) []*core.Block {
	var blocks []*core.Block
	if doc.Pre != nil {
		blocks = append(blocks, doc.Pre)
	}
	blocks = append(blocks, doc.Blocks...)
	if blocks == nil {
		blocks = []*core.Block{}
	}
	return blocks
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
	os.Stdout.Write(core.Serialize(doc))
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
	os.Stdout.Write(core.Serialize(doc))
	return nil
}

func cmdJournal(args []string) error {
	if err := need(args, 1, "journal <YYYY-MM-DD>"); err != nil {
		return err
	}
	name, err := core.JournalName(args[0])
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
	g, err := core.LoadGraph(args[0])
	if err != nil {
		return err
	}
	return g.Rename(args[1], args[2])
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
