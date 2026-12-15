package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"grove/core"

	"github.com/egoist/mygo/ui"
)

// A save that keeps failing does not keep Grove open for good: closing
// again keeps the unsaved page in a recovery folder, named at the next
// launch, and lets Grove close.
func TestClosingTwiceWithAFailedSaveKeepsTheChanges(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := links(t, "- one\n", nil)
	p := h.a.shown
	dir := filepath.Join(h.a.dir, "pages")
	os.Chmod(dir, 0o555)
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	h.a.cur = p
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: "edited"})
	h.a.save(p)
	if !h.a.unsavedOnClose() {
		t.Fatal("closed at once with unsaved changes")
	}
	if h.a.unsavedOnClose() {
		t.Fatalf("the second close was refused: %q", h.a.notice)
	}
	data, err := os.ReadFile(filepath.Join(h.a.recovered, "pages", "p.md"))
	if err != nil || !strings.Contains(string(data), "edited") {
		t.Fatalf("recovered %q, %v", data, err)
	}
	if h.a.unsavedOnClose() { // OnClose after OnBeforeQuit
		t.Fatal("refused after keeping the changes")
	}
	if n := recoveredNotice(); !strings.Contains(n, h.a.recovered) || recoveredNotice() != "" {
		t.Fatalf("notice %q", n)
	}
}

// Quitting while an update installs is refused once: the disk image
// would stay mounted. A second quit goes, should the install hang.
func TestQuitWaitsForAnInstallingUpdate(t *testing.T) {
	h := openPage(t, "- x\n")
	r := withUpdates(t, h, "0.2.0")
	r.phase = updInstalling
	if !h.a.unsavedOnClose() || h.a.notice != installingNotice {
		t.Fatalf("quit during an install: %q", h.a.notice)
	}
	if h.a.unsavedOnClose() {
		t.Fatal("a second quit was refused")
	}
}

// While an update is on offer, a newer release is still found, and the
// offer stays on show while a check runs; a check that fails keeps it.
func TestAnOfferedUpdateStaysWhileANewerOneIsFound(t *testing.T) {
	f := serveRelease(t, "0.3.0")
	h := openPage(t, "- x\n")
	r := withUpdates(t, h, "0.2.0")
	h.tt.Frame()
	h.tt.Advance(10 * time.Second)
	h.tt.Frame()
	h.shown("Update to 0.3.0")
	f.version = "0.4.0"
	var pending func()
	r.run = func(fn func()) { pending = fn } // the check waits on the network
	h.a.checkUpdate(true)
	h.tt.Frame()
	h.shown("Update to 0.3.0")
	if pending == nil {
		t.Fatal("no check started")
	}
	pending()
	h.tt.Frame()
	h.shown("Update to 0.4.0")
	r.run = func(fn func()) { fn() }
	f.version = "0.5.0"
	h.tt.Advance(25 * time.Hour) // the background check runs with an update on offer
	h.tt.Frame()
	h.shown("Update to 0.5.0")
	f.srv.Close() // offline: the offer stays
	h.a.checkUpdate(true)
	h.tt.Frame()
	h.shown("Update to 0.5.0")
}

// A download can be canceled; the update stays on offer.
func TestCancelingTheUpdateDownload(t *testing.T) {
	serveRelease(t, "0.3.0")
	h := openPage(t, "- x\n")
	r := withUpdates(t, h, "0.2.0")
	h.tt.Frame()
	h.tt.Advance(10 * time.Second)
	h.tt.Frame()
	var pending func()
	r.run = func(fn func()) { pending = fn }
	h.a.beginInstall()
	if r.phase != updDownloading || r.stopDL == nil {
		t.Fatalf("phase %v", r.phase)
	}
	r.stopDL() // Cancel download
	pending()
	h.tt.Frame()
	if r.phase != updAvailable || r.installs != 0 {
		t.Fatalf("phase %v, installs %d", r.phase, r.installs)
	}
}

// Text typed in the frame a page's file appears on disk is kept.
func TestTextTypedAsThePageFileAppearsIsKept(t *testing.T) {
	h := openPage(t, "- one\n")
	h.click("one")
	p := h.a.shown
	h.a.text = h.a.editing.Content + " typed" // not yet synced
	h.a.added(pageFile{name: p.name, rel: p.rel}, stamp{})
	if !strings.Contains(string(core.Serialize(p.doc)), "one typed") {
		t.Fatalf("typed text lost: %q", core.Serialize(p.doc))
	}
}

// A double click on Delete page is one click: the page stays until a
// second, separate click.
func TestADoubleClickOnDeletePageDoesNotDelete(t *testing.T) {
	h := links(t, "- body\n", nil)
	p := h.a.shown
	h.more("Delete page")
	h.click("Click again to delete") // the same double click
	h.tt.Advance(300 * time.Millisecond)
	if !p.exists {
		t.Fatal("a double click deleted the page")
	}
}

// A restart that cannot start the new Grove says so.
func TestAFailedRestartSaysSo(t *testing.T) {
	h := openPage(t, "- x\n")
	r := withUpdates(t, h, "0.2.0")
	r.relaunch = func(string) error { return errors.New("open failed") }
	r.start = true
	h.a.updateClicks()
	if !strings.Contains(h.a.notice, "Couldn't restart Grove") {
		t.Fatalf("notice %q", h.a.notice)
	}
}

// Two recoveries before the next launch are both named.
func TestEveryRecoveryFolderIsNamed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfg, _ := os.UserConfigDir()
	mark := filepath.Join(cfg, "Grove", "Recovered", "unseen")
	os.MkdirAll(filepath.Dir(mark), 0o755)
	os.WriteFile(mark, []byte("/r/2026-12-15 100000\n/r/2026-12-15 100500\n"), 0o644)
	n := recoveredNotice()
	if !strings.Contains(n, "/r/2026-12-15 100000") || !strings.Contains(n, "/r/2026-12-15 100500") {
		t.Fatalf("notice %q", n)
	}
}

// The palette offers no Create page for a name with [[ or ]], which
// rename refuses too.
func TestThePaletteOffersNoPageWithBrackets(t *testing.T) {
	h := searching(t)
	h.tt.Type("a]]b")
	h.tt.Frame()
	for _, n := range palNames(h) {
		if strings.HasPrefix(n, "Create page") {
			t.Fatalf("offered %q", n)
		}
	}
}

// A page whose name starts with "." is saved under a name that is not
// hidden, so it loads at the next launch.
func TestAPageStartingWithADotLoadsAgain(t *testing.T) {
	h := openPage(t, "- x\n")
	p := h.a.g.page(".NET")
	if strings.HasPrefix(filepath.Base(p.rel), ".") {
		t.Fatalf("file %q is hidden", p.rel)
	}
}

// An exported site can be read by a web server it is copied to.
func TestAnExportedSiteIsReadableByOthers(t *testing.T) {
	s := &siteSnapshot{files: map[string][]byte{"index.html": []byte("<p>x</p>")}}
	index, err := s.write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(index); st.Mode().Perm() != 0o644 {
		t.Fatalf("file mode %v", st.Mode().Perm())
	}
	if st, _ := os.Stat(filepath.Dir(index)); st.Mode().Perm() != 0o755 {
		t.Fatalf("folder mode %v", st.Mode().Perm())
	}
}

// A date format whose day names would take a page's name is refused.
func TestADateFormatClashingWithAPageIsRefused(t *testing.T) {
	h := links(t, "- x\n", map[string]string{
		"journals/2026_01_05.md": "- day\n",
		"pages/2026-01-05.md":    "- a page\n",
	})
	before := h.a.g.dateFmt
	h.a.setDateFormat("yyyy-MM-dd")
	if h.a.g.dateFmt != before || !strings.Contains(h.a.notice, "Rename it first") {
		t.Fatalf("format %q, notice %q", h.a.g.dateFmt, h.a.notice)
	}
}

// Switching folders loads the new one off the UI thread: the window
// keeps drawing and says it is opening.
func TestSwitchingFoldersLoadsWithoutBlocking(t *testing.T) {
	h := openPage(t, "- first\n")
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "pages"), 0o755)
	os.WriteFile(filepath.Join(other, "pages", "elsewhere.md"), []byte("- second\n"), 0o644)
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	s := &shell{a: h.a}
	tt := ui.NewTester(s.view, 1000, 700)
	t.Cleanup(func() { s.a.closeAll() })
	tt.Frame()
	h.a.switchTo = other
	tt.Frame()
	if s.a != h.a || !strings.HasPrefix(h.a.notice, "Opening ") {
		t.Fatalf("switched in the frame: notice %q", h.a.notice)
	}
	for i := 0; i < 40 && s.a == h.a; i++ {
		tt.Advance(60 * time.Millisecond)
	}
	if s.a == h.a || s.a.dir != other {
		t.Fatal("never switched")
	}
}

// A newer choice stops a folder still loading: only the folder last
// asked for may open.
func TestANewerChoiceStopsAFolderStillLoading(t *testing.T) {
	h := openPage(t, "- first\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	s := &shell{a: h.a}
	tt := ui.NewTester(s.view, 1000, 700)
	t.Cleanup(func() { s.a.closeAll() })
	tt.Frame()
	slow := &graphLoad{dir: "A", done: make(chan loadedGraph, 1)}
	s.loading = slow
	h.a.publish.pending = make(chan publishResult) // the newer choice is refused: publishing
	h.a.switchTo = t.TempDir()
	tt.Frame()
	h.a.publish.pending = nil
	slow.done <- loadedGraph{a: &app{g: &graph{byName: map[string]*pageState{}}}}
	tt.Advance(time.Second)
	if s.a != h.a || s.loading != nil {
		t.Fatal("the earlier folder opened after a newer choice")
	}
}

// A store let go while its save kept the disk version still names the
// backup: the disk check that would have said so no longer sees it.
func TestABackupMadeAsAPageIsLetGoIsNamed(t *testing.T) {
	h := openPage(t, "- one\n")
	h.click("one")
	h.tt.Type(" mine")
	os.WriteFile(h.a.shown.st.path, []byte("- theirs\n"), 0o644)
	h.a.nextPoll = time.Now().Add(time.Hour) // the save comes, the check does not
	h.tt.Advance(2 * saveDelay)
	if !h.a.renamePage(h.a.shown, "q") { // lets the store go, before any check
		t.Fatalf("not renamed: %q", h.a.notice)
	}
	h.tt.Frame()
	if n := h.a.notice; !strings.Contains(n, "Renamed") || !strings.Contains(n, "Kept your edits; the disk version is in grove/bak/pages/p/") {
		t.Fatalf("notice %q", n)
	}
}

// Two recoveries in the same second each get a folder: the second never
// writes into the first.
func TestTwoRecoveriesInOneSecondKeepBoth(t *testing.T) {
	parent := t.TempDir()
	a, err := freshDir(parent, "2026-12-15 100000")
	if err != nil {
		t.Fatal(err)
	}
	b, err := freshDir(parent, "2026-12-15 100000")
	if err != nil || a == b || filepath.Base(b) != "2026-12-15 100000 2" {
		t.Fatalf("%q %q %v", a, b, err)
	}
}

// A ".NET.md" an older version wrote loads, as the command line reads it;
// macOS's "._p.md" metadata copies do not.
func TestAnOlderDotNamedPageLoads(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":    "- x\n",
		"pages/.NET.md": "- dotnet notes\n",
		"pages/._p.md":  "\x00\x05\x16\x07",
	})
	if p := h.a.g.byName[".net"]; p == nil || !p.exists {
		t.Fatalf("pages %v", h.a.g.byName)
	}
	if p := h.a.g.byName["._p"]; p != nil && p.exists {
		t.Fatal("metadata copy loaded as a page")
	}
}

// A folder that does not open (iCloud downloading, a disk not answering)
// says so after a while, and how to stop; a newer choice takes it down.
func TestAFolderSlowToOpenSaysHowToStop(t *testing.T) {
	h := openPage(t, "- first\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	s := &shell{a: h.a}
	tt := ui.NewTester(s.view, 1000, 700)
	t.Cleanup(func() { s.a.closeAll() })
	tt.Frame()
	stuck := &graphLoad{dir: "/stuck", done: make(chan loadedGraph, 1), since: h.a.now, shown: "Opening /stuck…"}
	s.loading, h.a.notice = stuck, stuck.shown
	tt.Advance(slowLoad + time.Second)
	if !strings.HasPrefix(h.a.notice, "Still opening /stuck") {
		t.Fatalf("notice %q", h.a.notice)
	}
	s.dropLoad()
	if h.a.notice != "" {
		t.Fatalf("notice stayed: %q", h.a.notice)
	}
	stuck.done <- loadedGraph{}
}

// Every backup pages let go in one action made is named, of one page or
// of several: none is left unsaid by the next.
func TestEveryBackupOfOneActionIsNamed(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- one\n", "pages/o.md": "- [[p]]\n"})
	for name, kept := range map[string][]string{"p": {"bak/1.md", "bak/2.md"}, "o": {"bak/3.md"}} {
		p := h.a.g.find(name)
		if p.st == nil {
			st, _, err := openStore(filepath.Join(h.a.dir, filepath.FromSlash(p.rel)))
			if err != nil {
				t.Fatal(err)
			}
			p.st = st
		}
		p.st.kept = kept
	}
	h.a.dropStore(h.a.g.find("p"))
	h.a.dropStore(h.a.g.find("o"))
	h.a.notice = "Renamed." // the action's own notice, set after its pages were let go
	h.a.flushKept()
	msg := h.a.notice
	for _, want := range []string{"Renamed.", "p and o", "bak/1.md, bak/2.md and bak/3.md", "versions are"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("%q lacks %q", msg, want)
		}
	}
	h.a.notice = "Next."
	h.a.flushKept()
	if h.a.notice != "Next." {
		t.Fatal("named twice")
	}
}

// One disk check finding backups on two pages names both: the second
// page's never hides the first's.
func TestADiskCheckNamesTheBackupsOfEveryPage(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- one\n", "pages/o.md": "- two\n"})
	for name, kept := range map[string][]string{"p": {"bak/1.md"}, "o": {"bak/2.md"}} {
		p := h.a.g.find(name)
		if p.st == nil {
			st, _, err := openStore(filepath.Join(h.a.dir, filepath.FromSlash(p.rel)))
			if err != nil {
				t.Fatal(err)
			}
			p.st = st
		}
		p.st.kept = kept
	}
	h.a.nextPoll = time.Time{}
	h.tt.Frame()
	h.tt.Frame()
	for _, want := range []string{"bak/1.md", "bak/2.md"} {
		if !strings.Contains(h.a.notice, want) {
			t.Fatalf("%q lacks %q", h.a.notice, want)
		}
	}
}

// A page Grove had no file for that opens onto one (it appeared just now,
// or macOS found it under é's other spelling) shows the file, and an edit
// never saves an empty outline over it.
func TestAPageOpeningOntoAFileShowsIt(t *testing.T) {
	h := openPage(t, "- x\n")
	p := h.a.g.page("Fresh")
	if p.exists {
		t.Fatal("exists already")
	}
	os.WriteFile(filepath.Join(h.a.dir, filepath.FromSlash(p.rel)), []byte("- written elsewhere\n"), 0o644)
	gen := h.a.g.filesGen
	if err := h.a.open(p); err != nil {
		t.Fatal(err)
	}
	if got := string(core.Serialize(p.doc)); !strings.Contains(got, "written elsewhere") {
		t.Fatalf("shows %q", got)
	}
	if h.a.g.filesGen == gen { // the page list gains it now, not at the next save
		t.Fatal("the page list was not told")
	}
}

// A page read again from disk while not shown loses the undo steps made
// on the version before: Undo never puts that back over the new one.
func TestUndoNeverOverwritesAPageReadAgainUnseen(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- one\n", "pages/o.md": "- other\n"})
	h.click("one")
	h.tt.Type(" mine")
	h.a.stopEditing()
	h.tt.Advance(2 * saveDelay)
	h.a.g.find("p").st.flush() // the save written: a check during it reports nothing
	h.a.navigate(place{p: h.a.g.find("o")})
	h.tt.Frame()
	path := filepath.Join(h.a.dir, "pages", "p.md")
	os.WriteFile(path, []byte("- from another device\n"), 0o644)
	h.a.nextPoll = time.Time{}
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.tt.Advance(2 * saveDelay)
	if st := h.a.g.find("p").st; st != nil {
		st.flush()
	}
	if got, _ := os.ReadFile(path); string(got) != "- from another device\n" {
		t.Fatalf("file %q", got)
	}
}

// Renaming a page onto a name that has only an empty linked page leaves
// no stale page behind: Back goes to the renamed page, with its text.
func TestRenamingOntoAnEmptyLinkedPageLeavesNoStalePage(t *testing.T) {
	h := open(t, "pages/Bar.md", map[string]string{"pages/Bar.md": "- bar text\n", "pages/x.md": "- [[Foo]]\n"})
	foo := h.a.g.page("Foo")
	h.a.navigate(place{p: foo})
	h.tt.Frame()
	h.a.navigate(place{p: h.a.g.find("Bar")})
	h.tt.Frame()
	if !h.a.renamePage(h.a.shown, "Foo") {
		t.Fatalf("refused: %q", h.a.notice)
	}
	for _, pl := range h.a.back {
		if pl.p != nil && pl.p != h.a.g.find("Foo") && strings.EqualFold(pl.p.name, "Foo") {
			t.Fatal("Back holds the stale empty page")
		}
	}
}

// One page file that cannot be read (a broken link, a cloud file not
// downloaded) never blocks renaming another page.
func TestAnUnreadableFileDoesNotBlockRenames(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- one\n"})
	os.Symlink(filepath.Join(h.a.dir, "missing.md"), filepath.Join(h.a.dir, "pages", "dead.md"))
	if !h.a.renamePage(h.a.shown, "q") {
		t.Fatalf("refused: %q", h.a.notice)
	}
}

// A page whose name is too long for a file never blocks work on the
// others, and renaming it shorter saves it.
func TestAPageNameTooLongForAFileBlocksNothing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- one\n", "pages/o.md": "- other\n"})
	long := strings.Repeat("é", 300)
	lp := h.a.g.page(long)
	h.a.navigate(place{p: lp})
	h.tt.Frame()
	h.a.cur = lp
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: "kept text"})
	h.a.save(lp)
	if lp.openErr == nil {
		t.Skip("this disk takes names that long")
	}
	if !h.a.renamePage(h.a.g.find("o"), "o2") {
		t.Fatalf("another page's rename refused: %q", h.a.notice)
	}
	// Quitting is not let through: the text would be lost. Asked again,
	// it is kept in a recovery folder, under a name a file can have.
	if !h.a.unsavedOnClose() {
		t.Fatal("quit with a page no file can hold")
	}
	if h.a.unsavedOnClose() {
		t.Fatalf("not kept: %q", h.a.notice)
	}
	names, err := os.ReadFile(filepath.Join(h.a.recovered, "names.txt"))
	if err != nil || !strings.Contains(string(names), "is the page "+long) {
		t.Fatalf("names.txt %q, %v", names, err)
	}
	short, _, _ := strings.Cut(string(names), " is the page ")
	if got, _ := os.ReadFile(filepath.Join(h.a.recovered, filepath.FromSlash(short))); !strings.Contains(string(got), "kept text") {
		t.Fatalf("recovered %q", got)
	}
	h.a.recovered = ""
	if !h.a.renamePage(lp, "short") {
		t.Fatalf("renaming it shorter refused: %q", h.a.notice)
	}
	h.a.save(h.a.g.find("short"))
	h.a.g.find("short").st.flush()
	if got, _ := os.ReadFile(filepath.Join(h.a.dir, "pages", "short.md")); !strings.Contains(string(got), "kept text") {
		t.Fatalf("saved %q", got)
	}
}

// Two files read as one page's name say so; neither is hidden in silence.
func TestTwoFilesForOnePageNameAreNamed(t *testing.T) {
	h := open(t, "pages/x.md", map[string]string{"pages/x.md": "- x\n", "pages/A B.md": "- one\n", "pages/A%20B.md": "- two\n"})
	if !strings.Contains(h.a.carryNotice, "A B.md") || !strings.Contains(h.a.carryNotice, "A%20B.md") {
		t.Fatalf("notice %q", h.a.carryNotice)
	}
}

// The whole pages folder gone (renamed, a disk unmounted) is not every
// page deleted: they stay as they were, and the notice says why. A page
// whose file alone goes is let go of, as before.
func TestAGonePagesFolderKeepsItsPages(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{"pages/a.md": "- kept\n", "pages/b.md": "- b\n"})
	os.Rename(filepath.Join(h.a.dir, "pages"), filepath.Join(h.a.dir, "pages moved"))
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	if p := h.a.g.find("a"); !p.exists || !strings.Contains(string(core.Serialize(p.doc)), "kept") {
		t.Fatalf("page a blanked: %q", core.Serialize(p.doc))
	}
	if !strings.Contains(h.a.notice, "pages folder can't be read") {
		t.Fatalf("notice %q", h.a.notice)
	}
	if b := h.a.g.find("b"); b.st != nil {
		t.Fatal("b was opened already")
	} else { // never opened yet: opening it keeps it, writes nothing
		if err := h.a.open(b); err == nil {
			t.Fatal("opened a page whose folder is gone")
		}
		if !strings.Contains(string(core.Serialize(b.doc)), "- b") {
			t.Fatalf("page b blanked: %q", core.Serialize(b.doc))
		}
	}
	os.Rename(filepath.Join(h.a.dir, "pages moved"), filepath.Join(h.a.dir, "pages"))
	os.Remove(filepath.Join(h.a.dir, "pages", "b.md"))
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	if h.a.g.find("b").exists {
		t.Fatal("a removed file kept")
	}
}

// Two days a partial title format names alike: the newest is the page
// shown, and the notice names the other.
func TestTheNewestDayOfOneTitleIsShown(t *testing.T) {
	h := open(t, "pages/x.md", map[string]string{
		"pages/x.md":             "- x\n",
		"grove/config.json":      `{"journalTitleFormat":"MMMM yyyy"}`,
		"journals/2026_12_01.md": "- first\n",
		"journals/2026_12_14.md": "- latest\n",
	})
	var shown *pageState
	for _, p := range h.a.g.byName {
		if p.journal() {
			shown = p
		}
	}
	if shown == nil || shown.rel != "journals/2026_12_14.md" {
		t.Fatalf("shown %+v", shown)
	}
	if !strings.Contains(h.a.carryNotice, "2026_12_01.md") {
		t.Fatalf("notice %q", h.a.carryNotice)
	}
}

// A shortened recovery name that is another page's own file name, or two
// names that differ in case alone, never write over one another.
func TestRecoveryNeverWritesOverAPage(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("a", 300)
	short := shortName(long, maxRecoveredName-16) + " (1)"
	for _, p := range []struct{ rel, name, text string }{
		{"pages/" + long + ".md", long, "the long one"},
		{"pages/" + short + ".md", short, "the short one"},
		{"pages/Case.md", "Case", "upper"},
		{"pages/case.md", "case", "lower"},
	} {
		if err := keepRecovered(dir, p.rel, p.name, []byte(p.text)); err != nil {
			t.Fatal(err)
		}
	}
	var texts []string
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if !d.IsDir() && d.Name() != "names.txt" {
			b, _ := os.ReadFile(path)
			texts = append(texts, string(b))
		}
		return nil
	})
	slices.Sort(texts)
	if strings.Join(texts, "|") != "lower|the long one|the short one|upper" {
		t.Fatalf("kept %q", texts)
	}
}

// A newer day that appears under a title an older day has (a partial
// title format) is the one shown from then on.
func TestANewerDayOfOneTitleThatAppearsIsShown(t *testing.T) {
	h := open(t, "pages/x.md", map[string]string{
		"pages/x.md":             "- x\n",
		"grove/config.json":      `{"journalTitleFormat":"MMMM yyyy"}`,
		"journals/2026_12_01.md": "- first\n",
	})
	old := h.a.g.find("December 2026")
	h.a.cur = old
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: "first, edited"})
	h.a.save(old)
	old.st.flush()
	os.WriteFile(filepath.Join(h.a.dir, "journals", "2026_12_14.md"), []byte("- latest\n"), 0o644)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.a.undoStep() // the older day's edit: never undone into the newer day
	if err := h.a.flushEditing(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(h.a.dir, "journals", "2026_12_14.md")); string(got) != "- latest\n" {
		t.Fatalf("the newer day was written: %q", got)
	}
	p := h.a.g.find("December 2026")
	if p == nil || p.rel != "journals/2026_12_14.md" || !strings.Contains(string(core.Serialize(p.doc)), "latest") {
		t.Fatalf("shown %v", p)
	}
}

// The newest day of one title goes away and the page falls back to an
// older day's file: Undo never writes the newer day's text into it.
func TestUndoNeverCrossesToAnOlderDayOfOneTitle(t *testing.T) {
	h := open(t, "pages/x.md", map[string]string{
		"pages/x.md":             "- x\n",
		"grove/config.json":      `{"journalTitleFormat":"MMMM yyyy"}`,
		"journals/2026_12_01.md": "- first\n",
		"journals/2026_12_14.md": "- latest\n",
	})
	p := h.a.g.find("December 2026")
	h.a.cur = p
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: "latest, edited"})
	h.a.save(p)
	p.st.flush()
	os.Remove(filepath.Join(h.a.dir, "journals", "2026_12_14.md"))
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	if p.rel != "journals/2026_12_01.md" {
		t.Fatalf("no fallback to the older day: %s", p.rel)
	}
	h.a.undoStep()
	if err := h.a.flushEditing(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(h.a.dir, "journals", "2026_12_01.md")); string(got) != "- first\n" {
		t.Fatalf("the older day was written: %q", got)
	}
}
