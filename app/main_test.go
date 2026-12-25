package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Every test runs on a graph in t.TempDir(): no test touches a real folder.

type harness struct {
	t  *testing.T
	a  *app
	tt *ui.Tester
}

// open makes a graph holding files (relative path to content) and shows
// the first page given, in a 1000x700 window.
func open(t *testing.T, first string, files map[string]string) *harness {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ensureGraph(dir); err != nil {
		t.Fatal(err)
	}
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range a.g.files() {
		if p.rel == first {
			a.show(place{p: p})
		}
	}
	tt := ui.NewTester(a.view, 1000, 700)
	t.Cleanup(func() { a.closeAll() })
	t.Cleanup(func() { useType(settings{}) }) // the theme and type are package state, set each frame
	return &harness{t, a, tt}
}

func page(content string) map[string]string { return map[string]string{"pages/p.md": content} }

func openPage(t *testing.T, content string) *harness {
	return open(t, "pages/p.md", page(content))
}

// file lets the save delay pass and returns the page's bytes on disk.
func (h *harness) file() string {
	h.t.Helper()
	h.tt.Advance(time.Second)
	h.a.shown.st.flush()
	data, err := os.ReadFile(h.a.shown.st.path)
	if err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}

func (h *harness) wantFile(want string) {
	h.t.Helper()
	if got := h.file(); got != want {
		h.t.Fatalf("file:\ngot:  %q\nwant: %q", got, want)
	}
}

// input is the edited block's text, as assistive technology reads it.
func (h *harness) input() string {
	h.t.Helper()
	info, ok := h.tt.AccessByRole(ui.RoleTextField, "block")
	if !ok {
		h.t.Fatalf("no block is being edited; texts %q", h.tt.Texts())
	}
	return info.Value
}

func (h *harness) noInput() {
	h.t.Helper()
	if _, ok := h.tt.AccessByRole(ui.RoleTextField, "block"); ok {
		h.t.Fatalf("a block is still being edited")
	}
}

// click clicks the row showing s, which starts editing it (caret at end).
func (h *harness) click(s string) {
	h.t.Helper()
	if err := h.tt.Click(s); err != nil {
		h.t.Fatalf("click %q: %v; texts %q", s, err, h.tt.Texts())
	}
}

// unfold shows the empty fields a page or a tag's table keeps out of the way,
// where there are any.
func (h *harness) unfold() {
	h.t.Helper()
	for _, s := range h.tt.Texts() {
		if (strings.HasSuffix(s, " empty field") || strings.HasSuffix(s, " empty fields")) && s[0] >= '1' && s[0] <= '9' {
			h.click(s)
			h.tt.Frame()
			h.tt.Frame()
			return
		}
	}
}

// editAt edits the block whose content is s with the caret at caret.
func (h *harness) editAt(s string, caret int) {
	h.t.Helper()
	h.a.flatten()
	for _, r := range h.a.rows {
		if r.b.Content == s {
			h.a.edit(r.b, caret)
			h.tt.Frame()
			if !h.tt.Focused("block") {
				h.t.Fatalf("block %q not focused", s)
			}
			return
		}
	}
	h.t.Fatalf("no block %q", s)
}

func (h *harness) key(mods ui.Modifiers, k ui.Key) { h.tt.Key(mods, k) }

// shown checks texts are on screen: as text, or as the edited block's.
func (h *harness) shown(texts ...string) {
	h.t.Helper()
	info, editing := h.tt.AccessByRole(ui.RoleTextField, "block")
	for _, s := range texts {
		if !h.tt.HasText(s) && !(editing && info.Value == s) {
			h.t.Fatalf("%q not shown; texts %q", s, h.tt.Texts())
		}
	}
}

func (h *harness) notShown(texts ...string) {
	h.t.Helper()
	for _, s := range texts {
		for _, got := range h.tt.Texts() {
			if !chrome[got] && strings.Contains(got, s) {
				h.t.Fatalf("%q shown; texts %q", s, h.tt.Texts())
			}
		}
	}
}

// chrome is the window's own words, which hold no page's text.
var chrome = map[string]bool{
	"Hide sidebar": true, "Show sidebar": true, "Back": true, "Forward": true, "Search": true, "More": true,
	"Calendar": true, "Unlinked references": true, "Journals": true, "Favorites": true, "Recent": true, "All pages": true,
	"Add to favorites": true, "Remove from favorites": true, "Notes": true, "Untagged": true, "Tags": true,
}

func (h *harness) caret(want int) {
	h.t.Helper()
	h.tt.Frame()
	if h.a.caret != want || h.a.anchor != want {
		h.t.Fatalf("caret %d..%d, want %d", h.a.anchor, h.a.caret, want)
	}
}

// --- The graph folder ---------------------------------------------------

func TestFirstRunMakesAGraphWithAGettingStartedPage(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Grove")
	t.Setenv("GROVE_GRAPH", dir)
	got, err := graphDir("")
	if err != nil || got != dir {
		t.Fatalf("graphDir = %q, %v", got, err)
	}
	made, err := ensureGraph(dir)
	if err != nil || !made {
		t.Fatalf("ensureGraph = %v, %v", made, err)
	}
	for _, sub := range []string{"pages", "journals"} {
		if st, err := os.Stat(filepath.Join(dir, sub)); err != nil || !st.IsDir() {
			t.Fatalf("%s: %v", sub, err)
		}
	}
	gs := filepath.Join(dir, "pages", "Getting started.md")
	data, err := os.ReadFile(gs)
	if err != nil || string(data) != gettingStarted(dir) {
		t.Fatalf("getting started page %q, %v", data, err)
	}
	if !strings.Contains(string(data), "`"+dir+"`") && !strings.Contains(string(data), "`~/") {
		t.Fatalf("the page does not name the graph folder: %q", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "Welcome.md")); !os.IsNotExist(err) {
		t.Fatalf("Welcome.md written: %v", err)
	}
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.closeAll()
	// The launch that wrote the page opens on it, as main does.
	a.showGettingStarted()
	tt := ui.NewTester(a.view, 1000, 700)
	if a.journal || a.shown.name != gettingStartedName {
		t.Fatalf("first launch shows %q, not Getting started", a.shown.name)
	}
	if !tt.HasText("Grove is an outliner. Every line is a block, and blocks nest under each other.") || !tt.HasText("Try it") {
		t.Fatalf("texts %q", tt.Texts())
	}
	// Its tasks tick off with the box Grove draws for every task.
	if err := tt.Click("TODO"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	a.shown.st.flush()
	if data, _ := os.ReadFile(gs); !strings.Contains(string(data), "\t- DONE Click at the end of this line") {
		t.Fatalf("first task not ticked: %q", data)
	}
	if ents, _ := os.ReadDir(filepath.Join(dir, "journals")); len(ents) != 0 {
		t.Fatalf("journal written without writing: %v", ents)
	}
	// A second run leaves a graph with pages as it is, and opens on the
	// journal, today on top, with Getting started still in the sidebar.
	os.WriteFile(gs, []byte("- mine\n"), 0o644)
	if made, err := ensureGraph(dir); err != nil || made {
		t.Fatalf("second run: ensureGraph = %v, %v", made, err)
	}
	if data, _ := os.ReadFile(gs); string(data) != "- mine\n" {
		t.Fatalf("getting started page rewritten: %q", data)
	}
	b, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.closeAll()
	bt := ui.NewTester(b.view, 1000, 700)
	today, _ := core.JournalName(time.Now().Format("2006-01-02"))
	if !b.journal || b.shown.name != today || !bt.HasText(shownDay(time.Now().Format("2006-01-02"))) || b.g.find(gettingStartedName) == nil {
		t.Fatalf("later launch not on the journal: %q; texts %q", b.shown.name, bt.Texts())
	}
	// Deleted, it does not come back, even with no page left at all.
	os.Remove(gs)
	if made, err := ensureGraph(dir); err != nil || made {
		t.Fatalf("after delete: ensureGraph = %v, %v", made, err)
	}
	if _, err := os.Stat(gs); !os.IsNotExist(err) {
		t.Fatalf("deleted getting started page came back: %v", err)
	}
	// So does a graph whose only page is the user's own.
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "pages"), 0o755)
	os.WriteFile(filepath.Join(other, "pages", "Mine.md"), []byte("- x\n"), 0o644)
	if _, err := ensureGraph(other); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(other, "pages", "Getting started.md")); !os.IsNotExist(err) {
		t.Fatalf("starter page added to a graph with pages: %v", err)
	}
}

// Every key the Getting started page names is one Grove answers, as the
// Keyboard shortcuts panel lists it; the typed triggers are the slash
// menu (whose TODO row the page names) and the link and tag syntax.
func TestGettingStartedNamesOnlyRealShortcuts(t *testing.T) {
	known := map[string]bool{}
	add := func(k combo) { // as keycaps, and with the key by name: ⌘↩ and ⌘Enter
		known[k.label()] = true
		name, _ := keyName(k.key)
		known[strings.TrimSuffix(k.label(), k.caps()[len(k.caps())-1])+name] = true
	}
	for _, c := range commands {
		if k := parseCombo(c.key); !k.zero() {
			add(k)
		}
		for _, k := range c.alsoKeys() {
			add(k)
		}
		for _, chord := range strings.Split(c.shows, "   ") {
			known[strings.TrimSpace(chord)] = true
		}
	}
	typed := map[string]bool{"[[": true, "#": true, "/": true}
	page := gettingStarted("/g")
	for i, part := range strings.Split(page, "`") {
		if i%2 == 0 || part == "/g" {
			continue
		}
		if !known[part] && !typed[part] {
			t.Errorf("the page names %q, which is not in commands.go", part)
		}
	}
	todo := false
	for _, it := range slashCmds {
		todo = todo || it.name == "TODO"
	}
	if !todo || !strings.Contains(page, "pick TODO") {
		t.Error("the page's slash step does not name the menu's TODO row")
	}
}

func TestDefaultGraphFolderIsDocumentsGrove(t *testing.T) {
	t.Setenv("GROVE_GRAPH", "")
	home, _ := os.UserHomeDir()
	if got, _ := graphDir(""); got != filepath.Join(home, "Documents", "Grove") {
		t.Fatalf("graphDir = %q", got)
	}
}

func TestPageListOpensAnotherPageSavingThisOne(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{
		"pages/a.md":             "- in a\n",
		"pages/b.md":             "- in b\n",
		"pages/x___y.md":         "- namespaced\n",
		"journals/2026_11_30.md": "- today\n",
		"journals/2026_11_29.md": "- yesterday\n",
	})
	h.shown("All pages", "in a")
	var names []string
	for _, p := range h.a.g.files() {
		names = append(names, p.name)
	}
	if strings.Join(names, ",") != "Nov 30th, 2026,Nov 29th, 2026,a,b,x/y" {
		t.Fatalf("page order %q", names)
	}
	h.click("in a")
	h.tt.Type("!")
	h.click("All pages") // before the save delay: leaving a saves it first
	h.tt.Frame()
	h.shown("a", "b", "x/y")
	h.notShown("Nov 30th, 2026")
	h.click("b")
	h.shown("in b")
	h.notShown("in a!")
	h.a.g.find("a").st.flush()
	data, _ := os.ReadFile(filepath.Join(h.a.dir, "pages", "a.md"))
	if string(data) != "- in a!\n" {
		t.Fatalf("a.md = %q", data)
	}
	h.wantFile("- in b\n")
}

// --- Saving ---------------------------------------------------------------

func TestTypingSavesAfterAPauseAtomicallyAndLosslessly(t *testing.T) {
	odd := "title:: Odd\r\n\r\n- one\r\n  id:: 6513e7c4-0000-4000-8000-000000000001\r\n* not a block\r\n- two\r\n    - deep\r\n"
	h := openPage(t, odd)
	h.click("two")
	h.tt.Type(" more")
	if got := h.input(); got != "two more" {
		t.Fatalf("input %q", got)
	}
	h.tt.Advance(saveDelay / 2)
	h.a.shown.st.flush()
	if data, _ := os.ReadFile(h.a.shown.st.path); string(data) != odd {
		t.Fatalf("written before the pause: %q", data)
	}
	h.wantFile(strings.Replace(odd, "- two\r\n", "- two more\r\n", 1))
	entries, _ := os.ReadDir(filepath.Dir(h.a.shown.st.path))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temporary file left: %s", e.Name())
		}
	}
}

func TestUnchangedContentIsNeverWritten(t *testing.T) {
	h := openPage(t, "- one\n- two\n")
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(h.a.shown.st.path, old, old); err != nil {
		t.Fatal(err)
	}
	h.a.shown.st.stamp, _ = stampOf(h.a.shown.st.path)
	h.click("one")
	h.tt.Type("x")
	h.key(0, ui.KeyBackspace) // back to what the file holds
	h.wantFile("- one\n- two\n")
	if st, _ := os.Stat(h.a.shown.st.path); !st.ModTime().Equal(old) {
		t.Fatalf("file written: mtime %v", st.ModTime())
	}
}

func TestFileChangedOnDiskIsReloadedWithoutUnsavedEdits(t *testing.T) {
	h := openPage(t, "- one\n")
	h.shown("one")
	os.WriteFile(h.a.shown.st.path, []byte("- changed elsewhere\n- and more\n"), 0o644)
	h.tt.Advance(2 * pollEvery)
	h.shown("changed elsewhere", "and more", "p changed on disk and was reloaded.")
	h.notShown("one")
	h.wantFile("- changed elsewhere\n- and more\n")
}

func TestFileChangedOnDiskWithUnsavedEditsKeepsTheEditsAndABackup(t *testing.T) {
	h := openPage(t, "- one\n")
	h.click("one")
	h.tt.Type(" mine")
	os.WriteFile(h.a.shown.st.path, []byte("- theirs\n"), 0o644)
	h.a.nextPoll = time.Time{} // the check comes before the save
	h.tt.Frame()
	if !strings.Contains(strings.Join(h.tt.Texts(), "\n"), "Kept your edits; the disk version is in grove/bak/pages/p/") {
		t.Fatalf("no notice; texts %q", h.tt.Texts())
	}
	h.wantFile("- one mine\n")
	baks, _ := filepath.Glob(filepath.Join(h.a.dir, "grove", "bak", "pages", "p", "*.md"))
	if len(baks) != 1 {
		t.Fatalf("backups %q", baks)
	}
	if data, _ := os.ReadFile(baks[0]); string(data) != "- theirs\n" {
		t.Fatalf("backup %q", data)
	}
}

// The real window found it: a file changed between two disk checks, then
// our save, wrote over it with no backup. The writer now keeps it.
func TestFileChangedOnDiskJustBeforeASaveIsBackedUp(t *testing.T) {
	h := openPage(t, "- one\n")
	h.click("one")
	h.tt.Type(" mine")
	os.WriteFile(h.a.shown.st.path, []byte("- theirs\n"), 0o644)
	h.a.nextPoll = time.Now().Add(time.Hour) // the save comes before the check
	h.tt.Advance(2 * saveDelay)
	h.wantFile("- one mine\n")
	baks, _ := filepath.Glob(filepath.Join(h.a.dir, "grove", "bak", "pages", "p", "*.md"))
	if len(baks) != 1 {
		t.Fatalf("backups %q", baks)
	}
	if data, _ := os.ReadFile(baks[0]); string(data) != "- theirs\n" {
		t.Fatalf("backup %q", data)
	}
	h.a.nextPoll = time.Time{}
	h.tt.Frame()
	if !strings.Contains(strings.Join(h.tt.Texts(), "\n"), "Kept your edits; the disk version is in grove/bak/pages/p/") {
		t.Fatalf("no notice; texts %q", h.tt.Texts())
	}
}

// --- Enter ----------------------------------------------------------------

func TestEnterSplitsAtTheCaret(t *testing.T) {
	h := openPage(t, "- hello world\n- next\n")
	h.editAt("hello world", 5)
	h.key(0, ui.KeyEnter)
	if got := h.input(); got != " world" {
		t.Fatalf("editing %q", got)
	}
	h.caret(0)
	h.shown("hello")
	h.wantFile("- hello\n-  world\n- next\n")
}

func TestEnterAtTheStartAddsABlockAboveAndKeepsTheCaret(t *testing.T) {
	h := openPage(t, "- hello\n")
	h.editAt("hello", 0)
	h.key(0, ui.KeyEnter)
	if got := h.input(); got != "hello" {
		t.Fatalf("editing %q", got)
	}
	h.caret(0)
	h.wantFile("- \n- hello\n")
}

func TestEnterAtTheEndOfABlockWithChildrenAddsItsFirstChild(t *testing.T) {
	h := openPage(t, "- parent\n\t- child\n")
	h.editAt("parent", 6)
	h.key(0, ui.KeyEnter)
	h.tt.Type("new")
	h.wantFile("- parent\n\t- new\n\t- child\n")
}

func TestEnterOnACollapsedBlockAddsASiblingAfterIt(t *testing.T) {
	h := openPage(t, "- parent\n  collapsed:: true\n\t- child\n- after\n")
	h.notShown("child")
	h.editAt("parent", 6)
	h.key(0, ui.KeyEnter)
	h.tt.Type("new")
	h.wantFile("- parent\n  collapsed:: true\n\t- child\n- new\n- after\n")
}

func TestEnterOnAnEmptyLastChildOutdentsIt(t *testing.T) {
	h := openPage(t, "- parent\n\t- child\n")
	h.editAt("child", 5)
	h.key(0, ui.KeyEnter) // an empty child
	h.key(0, ui.KeyEnter) // outdents it
	h.tt.Type("out")
	h.wantFile("- parent\n\t- child\n- out\n")
}

func TestShiftEnterBreaksTheLineInTheBlock(t *testing.T) {
	h := openPage(t, "- ab\n")
	h.editAt("ab", 1)
	h.key(ui.Shift, ui.KeyEnter)
	if got := h.input(); got != "a\nb" {
		t.Fatalf("input %q", got)
	}
	h.wantFile("- a\n  b\n")
}

// --- Tab, Shift+Tab, moves ----------------------------------------------

func TestTabIndentsAndShiftTabOutdentsKeepingTheCaret(t *testing.T) {
	h := openPage(t, "- a\n- b\n- c\n")
	h.editAt("b", 1)
	h.key(0, ui.KeyTab)
	h.caret(1)
	if !h.tt.Focused("block") || h.input() != "b" {
		t.Fatal("lost the edit")
	}
	h.wantFile("- a\n\t- b\n- c\n")
	h.key(0, ui.KeyTab) // no sibling above under a: nothing
	h.wantFile("- a\n\t- b\n- c\n")
	h.key(ui.Shift, ui.KeyTab)
	h.caret(1)
	h.wantFile("- a\n- b\n- c\n")
}

func TestShiftTabTakesTheFollowingSiblingsAsChildren(t *testing.T) {
	h := openPage(t, "- p\n  - a\n  - b\n  - c\n")
	h.editAt("b", 0)
	h.key(ui.Shift, ui.KeyTab)
	h.wantFile("- p\n  - a\n- b\n  - c\n")
}

func TestAltShiftUpAndDownMoveTheBlock(t *testing.T) {
	h := openPage(t, "- a\n- b\n\t- b1\n- c\n")
	h.editAt("b", 1)
	h.key(ui.Alt|ui.Shift, ui.KeyUp)
	h.caret(1)
	h.wantFile("- b\n\t- b1\n- a\n- c\n")
	h.key(ui.Alt|ui.Shift, ui.KeyDown)
	h.key(ui.Alt|ui.Shift, ui.KeyDown)
	h.wantFile("- a\n- c\n- b\n\t- b1\n")
	if h.input() != "b" {
		t.Fatal("lost the edit")
	}
}

// --- Backspace and Delete -----------------------------------------------

func TestBackspaceAtTheStartMergesIntoTheBlockAbove(t *testing.T) {
	h := openPage(t, "- one\n- two\n")
	h.editAt("two", 0)
	h.key(0, ui.KeyBackspace)
	if got := h.input(); got != "onetwo" {
		t.Fatalf("input %q", got)
	}
	h.caret(3)
	h.wantFile("- onetwo\n")
}

func TestBackspaceIntoTheParentKeepsChildrenInPlace(t *testing.T) {
	h := openPage(t, "- p\n\t- a\n\t\t- a1\n\t- b\n")
	h.editAt("a", 0)
	h.key(0, ui.KeyBackspace)
	h.caret(1)
	h.wantFile("- pa\n\t- a1\n\t- b\n")
}

func TestBackspaceIntoTheLastVisibleRowAbove(t *testing.T) {
	h := openPage(t, "- a\n\t- a1\n- b\n")
	h.editAt("b", 0)
	h.key(0, ui.KeyBackspace)
	if got := h.input(); got != "a1b" {
		t.Fatalf("input %q", got)
	}
	h.wantFile("- a\n\t- a1b\n")
}

func TestBackspaceInsideTextDeletesACharacter(t *testing.T) {
	h := openPage(t, "- one\n- two\n")
	h.editAt("two", 2)
	h.key(0, ui.KeyBackspace)
	h.wantFile("- one\n- to\n")
}

func TestDeleteAtTheEndMergesTheNextBlock(t *testing.T) {
	h := openPage(t, "- one\n- two\n\t- kid\n")
	h.editAt("one", 3)
	h.key(0, ui.KeyDelete)
	if got := h.input(); got != "onetwo" {
		t.Fatalf("input %q", got)
	}
	h.caret(3)
	h.wantFile("- onetwo\n\t- kid\n")
}

// --- Tasks ----------------------------------------------------------------

func TestCmdEnterCyclesTheTaskMarker(t *testing.T) {
	h := openPage(t, "- ship it\n")
	h.editAt("ship it", 4)
	want := []string{"TODO ship it", "DOING ship it", "DONE ship it", "ship it"}
	carets := []int{9, 10, 9, 4}
	for i, w := range want {
		h.key(ui.Cmd, ui.KeyEnter)
		if got := h.input(); got != w {
			t.Fatalf("step %d: %q", i, got)
		}
		h.caret(carets[i])
		h.wantFile("- " + w + "\n")
	}
}

func TestTaskCheckboxAtRestAndClickingIt(t *testing.T) {
	h := openPage(t, "- TODO [#A] write\n- DONE shipped\n- other\n")
	h.shown("A write", "shipped") // the markers are boxes, labelled with them; the priority a chip
	h.notShown("TODO [#A] write", "[#A] write", "DONE shipped")
	if err := h.tt.Click("TODO"); err != nil { // the box, labelled with its marker
		t.Fatal(err)
	}
	h.wantFile("- DONE [#A] write\n- DONE shipped\n- other\n")
	if err := h.tt.Click("DONE"); err != nil {
		t.Fatal(err)
	}
	h.wantFile("- TODO [#A] write\n- DONE shipped\n- other\n")
}

// --- The caret across blocks ----------------------------------------------

func TestUpAndDownCrossBlocksKeepingTheX(t *testing.T) {
	// Paper Mono gives letters one advance; its ⌘ is wider, so a line of
	// them still tells keeping the x from keeping the character count.
	h := openPage(t, "- ⌘⌘⌘⌘⌘⌘⌘⌘\n- iiiiiii\n- abcdefgh\n")
	h.editAt("iiiiiii", 7)
	before, ok := h.tt.TextCaret()
	if !ok {
		t.Fatal("no caret")
	}
	h.key(0, ui.KeyUp)
	h.tt.Frame()
	after, _ := h.tt.TextCaret()
	// The error the M2 report states: how far the rendered caret moved
	// sideways, against the best a caret between ⌘'s can do (half a ⌘).
	half := advances([]rune("⌘"), weightsOf("⌘"), 15)[1] / 2
	t.Logf("rendered caret x %.1f -> %.1f: off by %.1f DIPs (best possible: within %.1f)", before.X, after.X, abs(after.X-before.X), half)
	if abs(after.X-before.X) > half+0.5 {
		t.Fatalf("caret moved %.1f DIPs sideways", abs(after.X-before.X))
	}
	if got := h.input(); got != "⌘⌘⌘⌘⌘⌘⌘⌘" {
		t.Fatalf("Up edits %q", got)
	}
	// 7 i's are narrower than 7 ⌘'s: the nearest x is before the 7th.
	ix := advances([]rune("iiiiiii"), weightsOf("iiiiiii"), 15)[7]
	wx := advances([]rune("⌘⌘⌘⌘⌘⌘⌘⌘"), weightsOf("⌘⌘⌘⌘⌘⌘⌘⌘"), 15)
	want := 0
	for k := range wx {
		if abs(wx[k]-ix) < abs(wx[want]-ix) {
			want = k
		}
	}
	h.caret(want)
	t.Logf("x %.1f lands at %d of 8 (error %.1f DIPs)", ix, want, abs(wx[want]-ix))
	if want == 0 || want == 8 || want == 7 { // 7 is where keeping the count would land
		t.Fatalf("test text does not exercise x: lands at %d", want)
	}
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyDown)
	if got := h.input(); got != "abcdefgh" {
		t.Fatalf("Down edits %q", got)
	}
	h.tt.Type("|")
	f := h.file()
	if i := strings.Index(f, "\n- abc"); i < 0 || !strings.Contains(f[i:], "|") || strings.Count(f, "|") != 1 {
		t.Fatalf("typing did not reach the block: %q", f)
	}
}

func TestUpWithinAMultiLineBlockStaysInIt(t *testing.T) {
	h := openPage(t, "- above\n- first\n  second\n")
	h.editAt("first\nsecond", 10)
	h.key(0, ui.KeyUp)
	if got := h.input(); got != "first\nsecond" {
		t.Fatalf("left the block: %q", got)
	}
	h.key(0, ui.KeyUp)
	if got := h.input(); got != "above" {
		t.Fatalf("Up from the first line edits %q", got)
	}
}

func TestLeftAtTheStartAndRightAtTheEndCrossBlocks(t *testing.T) {
	h := openPage(t, "- one\n- two\n")
	h.editAt("two", 0)
	h.key(0, ui.KeyLeft)
	if h.input() != "one" {
		t.Fatal("Left did not go up")
	}
	h.caret(3)
	h.key(0, ui.KeyRight)
	if h.input() != "two" {
		t.Fatal("Right did not go down")
	}
	h.caret(0)
}

func TestWrapRowsBreaksAtSpaces(t *testing.T) {
	rs := []rune("aaa bbb ccc")
	xs := make([]float32, len(rs)+1)
	for i := range xs {
		xs[i] = float32(10 * i)
	}
	got := wrapRows(rs, xs, 65) // "aaa bbb" is 70 wide
	if len(got) != 3 || got[1] != 4 || got[2] != 8 {
		t.Fatalf("rows %v", got)
	}
}

// --- Collapse --------------------------------------------------------------

func TestCollapseByArrowAndByKeys(t *testing.T) {
	h := openPage(t, "- parent\n\t- kid\n- leaf\n")
	h.shown("kid")
	if err := h.tt.Click("Collapse"); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(collapseFor) // the rows close, then it collapses
	h.notShown("kid")
	h.wantFile("- parent\n  collapsed:: true\n\t- kid\n- leaf\n")
	if err := h.tt.Click("Expand"); err != nil {
		t.Fatal(err)
	}
	h.shown("kid")
	h.wantFile("- parent\n\t- kid\n- leaf\n")
	h.editAt("parent", 0)
	h.key(ui.Cmd, ui.KeyUp)
	h.tt.Advance(collapseFor)
	h.notShown("kid")
	h.wantFile("- parent\n  collapsed:: true\n\t- kid\n- leaf\n")
	h.key(ui.Cmd, ui.KeyDown)
	h.shown("kid")
	h.wantFile("- parent\n\t- kid\n- leaf\n")
}

func TestArrowShowsOnHoverOrCollapsedNeverOnALeaf(t *testing.T) {
	h := openPage(t, "- parent\n\t- kid\n- folded\n  collapsed:: true\n\t- hidden\n- leaf\n")
	h.tt.Frame()
	if _, ok := h.tt.Access("Expand"); !ok {
		t.Fatal("collapsed block has no arrow")
	}
	n := 0
	for _, info := range h.tt.AccessAll() {
		if info.Name == "Collapse" || info.Name == "Expand" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("%d arrows; only blocks with children get one", n)
	}
}

// --- Several blocks chosen -------------------------------------------------

func TestShiftArrowsChooseBlocksAndDeleteThem(t *testing.T) {
	h := openPage(t, "- a\n- b\n\t- b1\n- c\n- d\n")
	h.editAt("c", 0)
	h.key(ui.Shift, ui.KeyUp) // chooses c
	h.noInput()
	h.key(ui.Shift, ui.KeyUp) // and b1
	h.key(ui.Shift, ui.KeyUp) // and b
	if lo, hi, _ := h.a.selection(); lo != 1 || hi != 3 {
		t.Fatalf("chosen rows %d..%d", lo, hi)
	}
	h.key(0, ui.KeyBackspace)
	h.shown("a", "d")
	h.notShown("b", "b1", "c")
	h.wantFile("- a\n- d\n")
}

func TestChosenBlocksIndentAndOutdentTogether(t *testing.T) {
	h := openPage(t, "- a\n- b\n- c\n- d\n")
	h.editAt("b", 0)
	h.key(ui.Shift, ui.KeyDown)
	h.key(ui.Shift, ui.KeyDown) // b and c
	h.key(0, ui.KeyTab)
	h.wantFile("- a\n\t- b\n\t- c\n- d\n")
	h.key(ui.Shift, ui.KeyTab)
	h.wantFile("- a\n- b\n- c\n- d\n")
	h.key(ui.Alt|ui.Shift, ui.KeyUp)
	h.wantFile("- b\n- c\n- a\n- d\n")
}

func TestEscapeChoosesTheBlockAndEnterEditsIt(t *testing.T) {
	h := openPage(t, "- a\n- b\n")
	h.editAt("b", 1)
	h.key(0, ui.KeyEscape)
	h.noInput()
	if lo, hi, ok := h.a.selection(); !ok || lo != 1 || hi != 1 {
		t.Fatal("b not chosen")
	}
	h.key(0, ui.KeyUp)
	h.key(0, ui.KeyEnter)
	if h.input() != "a" {
		t.Fatal("Enter does not edit the chosen block")
	}
}

func TestDraggingAcrossRowsChoosesThem(t *testing.T) {
	h := openPage(t, "- one\n- two\n- three\n")
	r1, ok1 := h.tt.Find("one")
	r3, ok3 := h.tt.Find("three")
	if !ok1 || !ok3 {
		t.Fatal("rows not found")
	}
	h.tt.Press(r1.X+5, r1.Y+r1.H/2)
	h.tt.Move(r1.X+5, r3.Y+r3.H/2)
	h.tt.Release(r1.X+5, r3.Y+r3.H/2)
	if lo, hi, ok := h.a.selection(); !ok || lo != 0 || hi != 2 {
		t.Fatalf("chosen %d..%d %v", lo, hi, ok)
	}
	h.noInput()
	h.key(0, ui.KeyDelete)
	h.wantFile("")
	h.shown("Click to start writing")
	h.click("Click to start writing")
	h.tt.Type("fresh")
	h.wantFile("- fresh\n")
}

// --- Clipboard ---------------------------------------------------------------

func TestCopyAndCutChosenBlocksAsAnIndentedOutline(t *testing.T) {
	h := openPage(t, "- a\n- b\n  - b1\n    more\n- c\n")
	h.editAt("b", 0)
	h.key(0, ui.KeyEscape)
	h.key(ui.Cmd, ui.KeyC)
	if got := h.tt.Clipboard(); got != "- b\n\t- b1\n\t  more\n" {
		t.Fatalf("clipboard %q", got)
	}
	h.wantFile("- a\n- b\n  - b1\n    more\n- c\n")
	h.key(ui.Cmd, ui.KeyX)
	h.notShown("b1")
	h.wantFile("- a\n- c\n")
}

func TestPastingAnOutlineMakesBlocks(t *testing.T) {
	h := openPage(t, "- a\n- c\n")
	h.editAt("a", 1)
	h.key(0, ui.KeyEnter) // an empty block to paste into
	h.tt.SetClipboard("- x\n\t- y\n- z\n")
	h.key(ui.Cmd, ui.KeyV)
	if got := h.input(); got != "z" {
		t.Fatalf("editing %q after paste", got)
	}
	h.shown("x", "y", "z")
	h.wantFile("- a\n- x\n\t- y\n- z\n- c\n") // the pasted lines, as they came
}

func TestPastingPlainTextGoesIntoTheBlock(t *testing.T) {
	h := openPage(t, "- a\n")
	h.editAt("a", 1)
	h.tt.SetClipboard("bc")
	h.key(ui.Cmd, ui.KeyV)
	if got := h.input(); got != "abc" {
		t.Fatalf("input %q", got)
	}
	h.wantFile("- abc\n")
}

func TestCutAndPasteMovesBlocksWithTheirChildren(t *testing.T) {
	h := openPage(t, "- a\n\t- a1\n- b\n")
	h.editAt("a", 0)
	h.key(0, ui.KeyEscape)
	h.key(ui.Cmd, ui.KeyX)
	h.wantFile("- b\n")
	h.key(ui.Cmd, ui.KeyV) // b is chosen now: paste after it
	h.wantFile("- b\n- a\n\t- a1\n")
}

// --- Undo ------------------------------------------------------------------

func TestUndoAndRedoRestoreTheCaret(t *testing.T) {
	h := openPage(t, "- hello\n- next\n")
	h.editAt("hello", 2)
	h.key(0, ui.KeyEnter) // he | llo
	h.tt.Type("XY")
	h.wantFile("- he\n- XYllo\n- next\n")
	h.key(ui.Cmd, ui.KeyZ) // the typing
	if h.input() != "llo" {
		t.Fatalf("undo typing: %q", h.input())
	}
	h.caret(0)
	h.wantFile("- he\n- llo\n- next\n")
	h.key(ui.Cmd, ui.KeyZ) // the split
	if h.input() != "hello" {
		t.Fatalf("undo split: %q", h.input())
	}
	h.caret(2)
	h.wantFile("- hello\n- next\n")
	h.key(ui.Cmd|ui.Shift, ui.KeyZ)
	if h.input() != "llo" {
		t.Fatalf("redo split: %q", h.input())
	}
	h.caret(0)
	h.key(ui.Cmd|ui.Shift, ui.KeyZ)
	if h.input() != "XYllo" {
		t.Fatalf("redo typing: %q", h.input())
	}
	h.caret(2)
	h.wantFile("- he\n- XYllo\n- next\n")
}

func TestUndoAfterDeletingChosenBlocks(t *testing.T) {
	h := openPage(t, "- a\n- b\n")
	h.editAt("b", 0)
	h.key(0, ui.KeyEscape)
	h.key(0, ui.KeyDelete)
	h.wantFile("- a\n")
	h.key(ui.Cmd, ui.KeyZ)
	h.shown("b")
	h.wantFile("- a\n- b\n")
}

// --- Zoom ------------------------------------------------------------------

func TestZoomInAndBackOut(t *testing.T) {
	h := openPage(t, "- top\n\t- mid\n\t\t- leaf\n- other\n")
	h.editAt("mid", 0)
	h.key(ui.Cmd, ui.KeyPeriod)
	h.shown("p", "›", "top", "mid", "leaf")
	h.notShown("other")
	h.key(ui.Cmd|ui.Alt, ui.KeyComma)
	h.shown("top", "mid", "leaf")
	h.notShown("other")
	h.key(ui.Cmd|ui.Alt, ui.KeyComma)
	h.shown("other")
	// The bullet zooms too; the breadcrumb goes back.
	if err := h.tt.Click("Zoom in"); err != nil {
		t.Fatal(err)
	}
	h.notShown("other")
	h.click("Back to p")
	h.shown("other")
}

func TestEnterInAZoomedLeafAddsAChild(t *testing.T) {
	h := openPage(t, "- top\n- other\n")
	h.editAt("top", 3)
	h.key(ui.Cmd, ui.KeyPeriod)
	h.key(0, ui.KeyEnter)
	h.tt.Type("kid")
	h.shown("kid")
	h.wantFile("- top\n\t- kid\n- other\n")
}

// --- Rendering ---------------------------------------------------------------

func TestRestRowsAreStyledTextAndOnlyTheEditedBlockIsAnInput(t *testing.T) {
	h := openPage(t, "- see **bold** and [[My Page]] #tag\n- `code` ~~gone~~ ^^lit^^ *it*\n")
	h.noInput()
	h.shown("see bold and My Page #tag", "code gone lit it") // brackets hidden at rest
	h.click("see bold and My Page #tag")
	if h.input() != "see **bold** and [[My Page]] #tag" {
		t.Fatalf("input %q", h.input())
	}
}

func TestRestSpansStyleEveryInlineKind(t *testing.T) {
	useType(settings{ShowBrackets: true})
	t.Cleanup(func() { useType(settings{}) })
	th := lightTheme
	tagLook = nil
	got := map[string]ui.Span{}
	var texts []string
	for _, s := range restSpans("a **b** *i* `c` ~~s~~ ^^h^^ [[L]] #t #[[two words]] ((x))", th, func(string) string { return "ref text" }) {
		got[s.Text] = s
		texts = append(texts, s.Text)
	}
	if j := strings.Join(texts, ""); j != "a b i c s h [[L]] #t #two\u00a0words ref text" {
		t.Fatalf("runs %q", texts)
	}
	switch {
	case got["b"].Weight != 600:
		t.Errorf("bold %+v", got["b"])
	case !got["i"].Italic:
		t.Errorf("italic %+v", got["i"])
	case got["c"].Font != fontMono || got["c"].Size != tsBody.size || got["c"].Color != th.text || got["c"].Background != th.codeBg:
		t.Errorf("code %+v", got["c"])
	case !got["s"].Strikethrough:
		t.Errorf("strike %+v", got["s"])
	case got["h"].Background != th.highlight:
		t.Errorf("highlight %+v", got["h"])
	case got["L"].Color != th.link || got["L"].Weight != 0 || got["[["].Color != th.text3:
		t.Errorf("link %+v %+v", got["L"], got["[["])
	case got["#t"].Color != th.tag || got["#two\u00a0words"].Color != th.tag:
		t.Errorf("tags %+v %+v", got["#t"], got["two words"])
	case !got["ref text"].Italic || got["ref text"].Color != th.text2 || got["ref text"].Background != th.hover:
		t.Errorf("block ref %+v", got["ref text"])
	}
	done := restSpans("DONE ship", th, nil)
	if len(done) != 1 || done[0].Text != "ship" || !done[0].Strikethrough || done[0].Color != th.text2 {
		t.Errorf("DONE %+v", done)
	}
	doing := restSpans("DOING ship", th, nil)
	if doing[0].Color != th.doing {
		t.Errorf("DOING %+v", doing)
	}
	canceled := restSpans("CANCELED ship", darkTheme, nil)
	if canceled[0].Color != darkTheme.text2 || !canceled[0].Strikethrough {
		t.Errorf("CANCELED %+v", canceled)
	}
	pri := restSpans("TODO [#A] x", th, nil)
	if pri[0].Text != "A" || pri[0].Size != tsCaption.size || pri[0].Background != th.hover || pri[0].Radius == 0 {
		t.Errorf("priority %+v", pri)
	}
}

func TestEditRangesDimPunctuationCountingRunes(t *testing.T) {
	th := lightTheme
	tagLook = nil
	got := editRanges("é **b** [[P]] #t", th)
	want := []ui.TextRange{
		{Start: 2, End: 4, Color: th.text3},
		{Start: 4, End: 5, Weight: 600},
		{Start: 5, End: 7, Color: th.text3},
		{Start: 8, End: 10, Color: th.text3},
		{Start: 10, End: 11, Color: th.link},
		{Start: 11, End: 13, Color: th.text3},
		{Start: 14, End: 16, Color: th.tag},
	}
	if len(got) != len(want) {
		t.Fatalf("ranges %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("range %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestPageTitleAndProperties(t *testing.T) {
	h := openPage(t, "alias:: [[Other]]\ntags:: #x\n\n- body\n")
	h.shown("p", "alias", "Other", "tags", "#x", "body")
	if h.tt.HasText("::") || h.tt.HasText("[[Other]]") {
		t.Fatalf("raw property text at rest: %q", h.tt.Texts())
	}
	h.wantFile("alias:: [[Other]]\ntags:: #x\n\n- body\n")
}

func TestThemeFollowsTheSystem(t *testing.T) {
	h := openPage(t, "- a\n")
	h.tt.Frame()
	if h.a.th != lightTheme {
		t.Fatal("not light")
	}
	px := func() [3]uint8 {
		img := h.tt.Image()
		c := img.RGBAAt(5, 5) // the sidebar, on background
		return [3]uint8{c.R, c.G, c.B}
	}
	if got := px(); got != [3]uint8{0xF1, 0xEC, 0xE2} {
		t.Fatalf("light background %x", got)
	}
	h.tt.SetDark(true)
	h.tt.Frame()
	if h.a.th != darkTheme {
		t.Fatal("not dark")
	}
	if got := px(); got != [3]uint8{0x25, 0x24, 0x22} {
		t.Fatalf("dark background %x", got)
	}
}

func TestFontsAreBundled(t *testing.T) {
	for _, f := range paperMonoFiles {
		if _, err := fontFiles.ReadFile("fonts/" + f); err != nil {
			t.Error(err)
		}
	}
	if data, err := os.ReadFile("fonts/PaperMono-OFL.txt"); err != nil || !strings.Contains(string(data), "SIL OPEN FONT LICENSE") || !strings.Contains(string(data), "Paper Mono") {
		t.Errorf("fonts/PaperMono-OFL.txt: %v", err)
	}
	if fontText != fontSans || fontMono != "Paper Mono" {
		t.Fatalf("fonts %q, %q; want the system sans for notes and Paper Mono for code", fontText, fontMono)
	}
	// Mono: every character the same advance, at every weight Grove draws.
	var adv float32
	for _, w := range []int{400, 500, 600, 700} {
		for _, s := range []string{"W", "i", "↑"} { // ⌘ and ⇧ are drawn wider
			g := ui.Shape(s, ui.Font{Family: fontMono, Size: 15, Weight: w})
			if len(g) != 1 || g[0].Advance <= 0 {
				t.Fatalf("Paper Mono %d does not shape %q: %+v", w, s, g)
			}
			if adv == 0 {
				adv = g[0].Advance
			}
			if g[0].Advance != adv {
				t.Errorf("Paper Mono %d %q advance %v, want %v", w, s, g[0].Advance, adv)
			}
		}
	}
}

func TestGuideLinesFollowTheTree(t *testing.T) {
	h := openPage(t, "- a\n\t- a1\n\t\t- a11\n\t- a2\n- b\n")
	h.a.flatten()
	want := map[string][]uint8{
		"a": nil, "a1": {guideFull}, "a11": {guideFull, guideEnd}, "a2": {guideEnd}, "b": nil,
	}
	for _, r := range h.a.rows {
		if g := want[r.b.Content]; string(g) != string(r.guides) {
			t.Errorf("%s guides %v, want %v", r.b.Content, r.guides, g)
		}
	}
}

// A crumb's link opens its page; the rest of the crumb zooms to it.
func TestABreadcrumbsLinkOpens(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":   "- about [[Far]]\n\t- kid\n\t\t- leaf\n",
		"pages/Far.md": "- far body\n",
	})
	h.editAt("kid", 0) // p › about Far › kid: three segments, none hidden
	h.key(ui.Cmd, ui.KeyPeriod)
	h.key(0, ui.KeyEscape)
	h.key(0, ui.KeyEscape)
	h.shown("Back to about Far")
	box, _ := h.tt.Find("Back to about Far")
	h.tt.ClickAt(box.X+box.W-4, box.Y+box.H/2) // "Far"
	h.tt.Frame()
	h.showing("Far")
	h.key(ui.Cmd, ui.KeyBracketLeft)
	h.tt.Frame()
	box, _ = h.tt.Find("Back to about Far")
	h.tt.ClickAt(box.X+4, box.Y+box.H/2) // "about"
	h.tt.Frame()
	if h.a.zoom == nil || h.a.zoom.Content != "about [[Far]]" {
		t.Fatalf("zoom %v", h.a.zoom)
	}
}
