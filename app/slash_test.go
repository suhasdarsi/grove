package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSlashCommandsChangeTheText(t *testing.T) {
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.Local)
	name := func(d time.Time) string { return d.Format("Jan 2") }
	for _, tc := range []struct{ text, cmd, want string }{
		// | is the caret; the /query is typed just before it
		{"buy milk /to|", "TODO", "TODO buy milk |"},
		{"TODO buy /do|", "DONE", "DONE buy |"},
		{"DOING x /|", "TODO", "TODO x |"},
		{"TODO buy /pa|", "Priority A", "TODO [#A] buy |"},
		{"[#C] buy /pb|", "Priority B", "[#B] buy |"},
		{"title /h1|", "Heading 1", "# title |"},
		{"## title /h3|", "Heading 3", "### title |"},
		{"TODO [#A] x /h2|", "Heading 2", "TODO [#A] ## x |"},
		{"said /quo|", "Quote", "> said |"},
		{"see /pa|", "Page reference", "see [[|]]"},
		{"see /bl|", "Block reference", "see ((|))"},
		{"due /tod|", "Today", "due [[Nov 30]]|"},
		{"due /tom| x", "Tomorrow", "due [[Dec 1]]| x"},
		{"/yes|", "Yesterday", "[[Nov 29]]|"},
		{"/code|", "Code block", "```\n|\n```"},
		{"run /code|", "Code block", "run \n```\n|\n```"},
		{"run /code| more", "Code block", "run \n```\n|\n```\nmore"},
	} {
		in := strings.Replace(tc.text, "|", "", 1)
		caret := runeLen(tc.text[:strings.Index(tc.text, "|")])
		r := []rune(in)
		ls := 0
		start, ok := slashAt(r, ls, caret)
		if !ok {
			t.Fatalf("%q: no command at the caret", tc.text)
		}
		got, at, _ := applySlash(in, start, caret, tc.cmd, now, name)
		gr := []rune(got)
		if shown := string(gr[:at]) + "|" + string(gr[at:]); shown != tc.want {
			t.Errorf("%q %s: got %q, want %q", tc.text, tc.cmd, shown, tc.want)
		}
	}
}

func TestASlashOpensOnlyAtAWordStart(t *testing.T) {
	for _, s := range []string{"a/b", "http://x/y", "`/code`"} {
		if k, _, ok := completionAt(s, runeLen(s)); ok && k == tokSlash {
			t.Errorf("%q opens the menu", s)
		}
	}
	for _, s := range []string{"/", "x /h", "line\n/to"} {
		if k, _, ok := completionAt(s, runeLen(s)); !ok || k != tokSlash {
			t.Errorf("%q opens no menu", s)
		}
	}
	if got := findCommands("h2"); len(got) != 1 || got[0].name != "Heading 2" {
		t.Errorf("h2: %v", got)
	}
	if got := findCommands("zzz"); len(got) != 0 {
		t.Errorf("zzz: %v", got)
	}
}

// Typing / lists the commands under the caret in the autocomplete's
// treatment; Enter runs the chosen one, writing the file through core.
func TestTheSlashMenuRunsACommand(t *testing.T) {
	h := links(t, "- buy milk\n", nil)
	h.editAt("buy milk", 8)
	h.typeEach(" /")
	if _, ok := h.tt.Find("Suggestions"); !ok || len(h.suggestions()) != len(slashCmds) {
		t.Fatalf("no full menu: %q", h.suggestions())
	}
	h.typeEach("do")
	if got := strings.Join(h.suggestions(), "|"); got != "DOING|DONE|TODO" {
		t.Fatalf("suggestions %q", got)
	}
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	if got := h.input(); got != "DONE buy milk " {
		t.Fatalf("input %q", got)
	}
	if h.a.ac != nil {
		t.Fatal("menu still open")
	}
	h.key(0, ui.KeyEscape)
	h.wantFile("- DONE buy milk \n")

	// A page reference leaves the caret in [[ ]] with the page list open.
	h.editAt("DONE buy milk ", 14)
	h.typeEach(" /page")
	h.key(0, ui.KeyEnter)
	if got := h.input(); got != "DONE buy milk  [[]]" || h.a.ac == nil || h.a.ac.kind != tokLink {
		t.Fatalf("input %q, list %+v", got, h.a.ac)
	}
}

// A heading shows larger at 600 without its #; a quote without its >.
func TestHeadingsAndQuotesAtRest(t *testing.T) {
	h := links(t, "- # Big\n- ### Small\n- > said\n", nil)
	for _, raw := range []string{"# Big", "### Small", "> said"} {
		if h.tt.HasText(raw) {
			t.Fatalf("%q shown raw: %q", raw, h.tt.Texts())
		}
	}
	big, ok1 := h.tt.Find("Big")
	small, ok2 := h.tt.Find("Small")
	_, ok3 := h.tt.Find("said")
	if !ok1 || !ok2 || !ok3 || big.H <= small.H {
		t.Fatalf("big %v small %v; texts %q", big, small, h.tt.Texts())
	}
}
