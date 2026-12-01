package main

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"grove/core"
)

// onboardingTable stands in for the agent's six onboarding screens; the
// sixth row is long, and cells carry bold, a page link and code.
const onboardingTable = "| Screen | Copy | Button |\n" +
	"|---|---|---|\n" +
	"| 1. Meet Grove | Turn rough notes into an outline you can act on. | Get started |\n" +
	"| 2. Your first page | Every thought is a block. Press Tab to nest it under the one above. | Next |\n" +
	"| 3. Tasks | Type TODO to make a task, and tick it off when it is done. | Next |\n" +
	"| 4. Today | Today gathers what needs you: tasks due, and work agents finished. | Next |\n" +
	"| 5. Agents | Mention **@agent** under a task to hand it off; the reply lands beneath it. | Next |\n" +
	"| 6. You're set | Open [[Getting started]] any time to see these steps again, try the Board for everything agents are working on, and press `Cmd K` to search every page and block you have written so far. | Open my journal |"

const onboardingReply = "Six onboarding screens for Grove\n\n" + onboardingTable + "\n\nShorter copy is possible if you want it."

func tableHarness(t *testing.T) (*harness, *pageState, *core.Block) {
	t.Helper()
	h := openPage(t, "- TODO Write the onboarding copy\n")
	h.tt.SetSize(1360, 900)
	p := h.a.shown
	return h, p, p.doc.Blocks[0]
}

func TestAgentReplyKeepsATableAsOneBlock(t *testing.T) {
	h, p, task := tableHarness(t)
	appendDraft(p, task, "reply-1", "@agent: ", onboardingReply)
	reply := task.Children[0]
	if reply.Content != "@agent: Six onboarding screens for Grove" {
		t.Fatalf("reply head %q", reply.Content)
	}
	var got []string
	for _, b := range reply.Children {
		got = append(got, b.Content)
	}
	want := []string{onboardingTable, "Shorter copy is possible if you want it."}
	if !slices.Equal(got, want) {
		t.Fatalf("reply blocks\n got %q\nwant %q", got, want)
	}
	// Saved and read again, the table is still one block, unchanged.
	h.a.dailyEdit(p)
	h.tt.Frame()
	saved := h.file()
	again := core.ParseBytes([]byte(saved))
	if len(again.Blocks) == 0 || len(again.Blocks[0].Children) == 0 || len(again.Blocks[0].Children[0].Children) == 0 ||
		again.Blocks[0].Children[0].Children[0].Content != onboardingTable {
		t.Fatalf("the table did not survive a save:\n%s", saved)
	}
	if strings.Count(saved, "\n\t\t- ") != 2 && strings.Count(saved, "\n    - ") != 2 {
		t.Fatalf("the reply should have two blocks under it:\n%s", saved)
	}

	// A reply that opens with its table keeps it whole too.
	appendDraft(p, task, "reply-2", "@agent: ", onboardingTable)
	second := task.Children[1]
	if second.Content != "@agent:" || len(second.Children) != 1 || second.Children[0].Content != onboardingTable {
		t.Fatalf("a reply opening with a table: %q, %d children", second.Content, len(second.Children))
	}
}

func TestATableBlockDrawsAsATableAndEditsAsMarkdown(t *testing.T) {
	h, p, task := tableHarness(t)
	appendDraft(p, task, "reply-1", "@agent: ", onboardingReply)
	h.a.dailyEdit(p)
	h.tt.Frame()
	before := h.file()
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Screen", "Copy", "Button", "1. Meet Grove", "Get started", "Open my journal",
		"Shorter copy is possible if you want it.")
	h.notShown("|---|", "| Screen |")
	// Header above the first row, columns side by side.
	head, _ := h.tt.Find("Screen")
	copyHead, _ := h.tt.Find("Copy")
	first, _ := h.tt.Find("1. Meet Grove")
	if !(copyHead.X > head.X && first.Y > head.Y && first.X == head.X) {
		t.Fatalf("not laid out as a table: Screen %v, Copy %v, row %v", head, copyHead, first)
	}
	// The long sixth row wraps inside its column rather than widening it.
	long, _ := h.tt.Find("Open [[Getting started]] any time")
	short, _ := h.tt.Find("Turn rough notes into an outline you can act on.")
	if long.W > 0 && short.W > 0 && long.X != short.X {
		t.Fatalf("the long cell left its column: %v vs %v", long, short)
	}

	// Clicking a cell edits the raw Markdown, at that cell.
	h.click("Get started")
	h.tt.Frame()
	table := task.Children[0].Children[0]
	if h.a.editing != table || h.input() != onboardingTable {
		t.Fatalf("editing %v, input %q", h.a.editing, h.input())
	}
	if at, caret := strings.Index(onboardingTable, "Get started"), h.a.caret; caret < at || caret > at+len("Get started") {
		t.Fatalf("caret at %d, want inside the cell at %d", caret, at)
	}
	h.a.stopEditing()
	h.tt.Frame()
	if table.Content != onboardingTable || h.file() != before {
		t.Fatalf("editing without typing changed the table:\n%s", h.file())
	}
}

func TestPipesThatAreNotATableStayText(t *testing.T) {
	h := openPage(t, "- Choose red | green | blue\n- | only a row |\n  | no delimiter |\n- A | B\n  -- | --\n")
	h.tt.Frame()
	h.shown("Choose red | green | blue", "| only a row |\n| no delimiter |")
	if parseTables("| only a row |\n| no delimiter |") != nil || parseTables("Choose red | green | blue") != nil {
		t.Fatal("pipes alone made a table")
	}
	// Without a leading pipe GFM still has a table, when the delimiter is right.
	if got := parseTables("A | B\n-- | --"); len(got) != 1 || got[0].rows[0][1].text != "B" {
		t.Fatalf("a table without outer pipes: %+v", got)
	}
	// An escaped pipe and one inside code stay in their cell.
	if got := parseTables("| a | b |\n|---|---|\n| x \\| y | `p|q` |"); len(got[0].rows[1]) != 2 ||
		got[0].rows[1][0].text != "x \\| y" || got[0].rows[1][1].text != "`p|q`" {
		t.Fatalf("escaped pipes: %+v", got[0].rows)
	}
}

// legacyTable is a table as replies were saved before: a block per line.
func legacyTable() string {
	var b strings.Builder
	b.WriteString("- @agent: Six onboarding screens for Grove\n")
	for _, line := range strings.Split(onboardingTable, "\n") {
		b.WriteString("\t- " + line + "\n")
	}
	return b.String()
}

func TestATableSavedARowPerBlockDrawsAsOne(t *testing.T) {
	src := legacyTable()
	h := openPage(t, src)
	h.tt.SetSize(1360, 900)
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Screen", "1. Meet Grove", "Open my journal")
	h.notShown("|---|---|---|", "| Screen |")
	if n := len(h.a.rows); n != 2 {
		t.Fatalf("rows %d, want the reply and one table row", n)
	}
	// Drawing it rewrites nothing.
	if got := h.file(); got != src {
		t.Fatalf("the file changed:\n%s", got)
	}
	// A click edits that row's own block; the rows show as saved meanwhile.
	h.click("Get started")
	h.tt.Frame()
	row := h.a.shown.doc.Blocks[0].Children[2]
	if h.a.editing != row || h.input() != row.Content {
		t.Fatalf("editing %q, want %q", h.input(), row.Content)
	}
	h.shown("|---|---|---|")
	h.a.stopEditing()
	h.tt.Frame()
	h.notShown("|---|---|---|")
	if got := h.file(); got != src {
		t.Fatalf("the file changed after editing nothing:\n%s", got)
	}
}

// TestTableShots renders both tables for design review:
//
//	GROVE_TABLE_SHOTS=/tmp/tables CGO_ENABLED=0 go test ./app -run TestTableShots
func TestTableShots(t *testing.T) {
	out := os.Getenv("GROVE_TABLE_SHOTS")
	if out == "" {
		t.Skip("set GROVE_TABLE_SHOTS to render tables")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		mode := pick(dark, "dark", "light")
		shoot := func(h *harness, name string) {
			t.Helper()
			h.tt.SetSize(1360, 900)
			h.tt.SetScale(1)
			h.tt.SetTitleBar(lightsBar)
			h.tt.SetDark(dark)
			for range 3 {
				h.tt.Frame()
			}
			h.tt.Advance(300 * time.Millisecond)
			h.tt.Frame()
			file, err := os.Create(filepath.Join(out, name+"-"+mode+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(file, h.tt.Image()); err != nil {
				file.Close()
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
		}
		h, p, task := tableHarness(t)
		appendDraft(p, task, "reply-1", "@agent: ", onboardingReply)
		h.a.dailyEdit(p)
		shoot(h, "01-table-reply")
		h.click("Get started")
		shoot(h, "02-table-editing")
		shoot(openPage(t, legacyTable()), "03-table-saved-per-row")
	}
}
