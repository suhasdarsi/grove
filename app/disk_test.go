package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"grove/core"
	"grove/internal/testdisk"
)

func TestMain(m *testing.M) {
	switch os.Getenv(testdisk.Env) {
	case "simulated":
		core.PlainDisk = func(string) bool { return true }
	case "mounted": // never a pass that was really run on APFS
		if !core.PlainDisk(os.TempDir()) {
			panic("not on the test volume: " + os.TempDir())
		}
	}
	os.Exit(m.Run())
}

// Pages' files and copying a library work the same with no atomic steps,
// and on exFAT and FAT32.
func TestPagesWithoutAtomicSteps(t *testing.T) {
	if os.Getenv(testdisk.Env) != "" {
		t.Skip("already run again")
	}
	testdisk.Rerun(t, "simulated", "", "OnPlainDisk", "")
}

func TestPagesOnVolumes(t *testing.T) {
	if os.Getenv(testdisk.Env) != "" {
		t.Skip("already run again")
	}
	for _, kind := range testdisk.Volumes {
		t.Run(kind, func(t *testing.T) {
			testdisk.Rerun(t, "mounted", testdisk.Mount(t, kind), "OnPlainDisk|Copying|AFailedCopy|UndoingACopy|CheckShared", "AFailedCopyLeaves")
		})
	}
}

func disk(t *testing.T, h *harness, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(h.a.dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func gone(t *testing.T, h *harness, rel string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(h.a.dir, filepath.Dir(rel)))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == filepath.Base(rel) {
			t.Fatalf("%s is still there", rel)
		}
	}
}

func TestPageLifecycleOnPlainDisk(t *testing.T) {
	h := open(t, "pages/Other.md", map[string]string{"pages/Other.md": "- see [[Apple]]\n"})
	write := func(name, text string) *pageState {
		t.Helper()
		p := h.a.g.page(name)
		h.a.navigate(place{p: p})
		h.tt.Frame()
		h.a.cur = p
		h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: text})
		h.a.save(p)
		p.st.flush()
		if err := p.st.lastWriteError(); err != nil {
			t.Fatal(err)
		}
		if got := disk(t, h, p.rel); got != "- "+text+"\n" {
			t.Fatalf("%s: %q", p.rel, got)
		}
		return p
	}
	write("Apple", "new")
	p := write("Apple", "edited")
	rename := func(to string) {
		t.Helper()
		if !h.a.renamePage(p, to) || !strings.HasPrefix(h.a.notice, "Renamed") {
			t.Fatalf("rename to %s: %q", to, h.a.notice)
		}
		if got := disk(t, h, "pages/"+to+".md"); got != "- edited\n" {
			t.Fatalf("%s: %q", to, got)
		}
		if got := disk(t, h, "pages/Other.md"); got != "- see [["+to+"]]\n" {
			t.Fatalf("after %s, links: %q", to, got)
		}
	}
	rename("Pear")
	gone(t, h, "pages/Apple.md")
	rename("pear") // only the case
	gone(t, h, "pages/Pear.md")
	write("Alone", "no links")
	if alone := h.a.g.page("Alone"); !h.a.renamePage(alone, "Lone") || disk(t, h, "pages/Lone.md") != "- no links\n" {
		t.Fatalf("rename: %q", h.a.notice)
	}
	h.a.deletePage(p)
	gone(t, h, "pages/pear.md")
	list, err := core.ListRecycled(h.a.dir)
	if err != nil || len(list) != 1 {
		t.Fatalf("Trash %v %v (%q)", list, err, h.a.notice)
	}
	h.a.restoreTrash(list[0], "")
	if got := disk(t, h, "pages/pear.md"); got != "- edited\n" {
		t.Fatalf("restored %q (%q)", got, h.a.notice)
	}
	if list, _ := core.ListRecycled(h.a.dir); len(list) != 0 {
		t.Fatalf("Trash still holds %v", list)
	}
}

// An empty page's file is deleted and restored too.
func TestEmptyPageInTrashOnPlainDisk(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- p\n", "pages/Empty.md": ""})
	h.a.deletePage(h.a.g.page("Empty"))
	list, err := core.ListRecycled(h.a.dir)
	if err != nil || len(list) != 1 {
		t.Fatalf("Trash %v %v (%q)", list, err, h.a.notice)
	}
	h.a.restoreTrash(list[0], "")
	if got := disk(t, h, "pages/Empty.md"); got != "" {
		t.Fatalf("%q (%q)", got, h.a.notice)
	}
}

// Another program's save of the same length, right after Grove read the
// file, is seen: in the open page and in one opened later. FAT32 dates
// both alike.
func TestASaveOfTheSameLengthIsSeenOnPlainDisk(t *testing.T) {
	was := core.PlainDisk
	core.PlainDisk = func(string) bool { return true }
	disks.Clear()
	t.Cleanup(func() { core.PlainDisk = was; disks.Clear() })
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- aaaa\n", "pages/q.md": "- cccc\n"})
	h.tt.Frame()
	// in place, its file time put back: on FAT32 only the bytes tell.
	save := func(rel, text string) {
		t.Helper()
		path := filepath.Join(h.a.dir, filepath.FromSlash(rel))
		before, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, before.ModTime(), before.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	p := h.a.shown
	first, err := stampOf(p.st.path)
	if err != nil {
		t.Fatal(err)
	}
	save("pages/p.md", "- bbbb\n")
	if now, _ := stampOf(p.st.path); now.sum == first.sum {
		t.Fatal("the stamp did not see it")
	}
	h.a.poll(time.Now())
	if got := string(core.Serialize(p.doc)); got != "- bbbb\n" {
		t.Fatalf("the open page reads %q (%q)", got, h.a.notice)
	}
	q := h.a.g.page("q")
	save("pages/q.md", "- dddd\n")
	if err := h.a.open(q); err != nil {
		t.Fatal(err)
	}
	if got := string(core.Serialize(q.doc)); got != "- dddd\n" {
		t.Fatalf("the page opened later reads %q", got)
	}
}

// A copy onto such a disk that fails is taken back out, an empty note
// with it, and another program's file is put back where it was.
func TestCopyingOntoAPlainDisk(t *testing.T) {
	src := t.TempDir()
	for rel, text := range map[string]string{"pages/a.md": "- a\n", "pages/empty.md": "", "journals/2026_12_01.md": "- j\n", "assets/x.png": "png"} {
		os.MkdirAll(filepath.Join(src, filepath.Dir(rel)), 0o755)
		os.WriteFile(filepath.Join(src, rel), []byte(text), 0o644)
	}
	dst := t.TempDir()
	if err := copyGraph(src, dst); err != nil {
		t.Fatal(err)
	}
	for rel, text := range map[string]string{"pages/a.md": "- a\n", "pages/empty.md": "", "assets/x.png": "png"} {
		if got, err := os.ReadFile(filepath.Join(dst, rel)); err != nil || string(got) != text {
			t.Fatalf("%s: %q %v", rel, got, err)
		}
	}

	back := t.TempDir()
	root, err := os.OpenRoot(back)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	root.Mkdir("pages", 0o755)
	root.Mkdir("journals", 0o755)
	var made []madeFile
	for _, rel := range []string{"pages/a.md", "pages/empty.md"} {
		from, err := os.OpenRoot(src)
		if err != nil {
			t.Fatal(err)
		}
		info, err := copyGraphFile(from, root, rel, rel)
		from.Close()
		if err != nil {
			t.Fatal(err)
		}
		made = append(made, madeFile{rel, info})
	}
	undoCopy(root, made, false)
	left, err := os.ReadDir(back)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range left {
		if !strings.HasPrefix(e.Name(), "._") {
			t.Fatalf("left %s", e.Name())
		}
	}

	link := linkIn
	linkIn = func(*os.Root, string, string) error { return os.ErrInvalid }
	defer func() { linkIn = link }()
	os.WriteFile(filepath.Join(back, "moved"), []byte("theirs"), 0o644)
	linkBack(root, "moved", "place")
	if got, err := os.ReadFile(filepath.Join(back, "place")); err != nil || string(got) != "theirs" {
		t.Fatalf("%q %v", got, err)
	}
	os.WriteFile(filepath.Join(back, "moved"), []byte("second"), 0o644)
	linkBack(root, "moved", "place")
	if got, _ := os.ReadFile(filepath.Join(back, "place")); string(got) != "theirs" {
		t.Fatalf("written over: %q", got)
	}
}

// An accented page is one page, whatever form the drive gives its name back
// in: listed once, found by its link, renamed, and copied under that name.
func TestAccentedNamesOnPlainDisk(t *testing.T) {
	const name = "Café"
	h := open(t, "pages/Link.md", map[string]string{"pages/Link.md": "- [[" + name + "]]\n"})
	t.Cleanup(func() { removeComposed(h.a.dir) })
	p := h.a.g.page(name)
	h.a.navigate(place{p: p})
	h.tt.Frame()
	h.a.cur = p
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: "body"})
	h.a.save(p)
	p.st.flush()
	h.a.poll(time.Now())
	h.tt.Frame()
	names := func() []string {
		var out []string
		for _, q := range h.a.g.files() {
			out = append(out, q.name)
		}
		slices.Sort(out)
		return out
	}
	if got := names(); !slices.Equal(got, []string{name, "Link"}) {
		t.Fatalf("listed %+q (%q)", got, h.a.notice)
	}
	if got := loadGraph(h.a.dir).find(name); got == nil || !got.exists {
		t.Fatal("not found on the next launch")
	}
	if !h.a.renamePage(h.a.g.page(name), "Plain") {
		t.Fatalf("rename: %q", h.a.notice)
	}
	if got := disk(t, h, "pages/Plain.md"); got != "- body\n" {
		t.Fatalf("renamed to %q (%q)", got, h.a.notice)
	}
	if !h.a.renamePage(h.a.g.page("Plain"), name) {
		t.Fatalf("rename back: %q", h.a.notice)
	}
	h.a.poll(time.Now())
	if got := names(); !slices.Equal(got, []string{name, "Link"}) {
		t.Fatalf("listed %+q (%q)", got, h.a.notice)
	}
	// Saved, deleted and restored by it.
	q := h.a.g.page(name)
	h.a.navigate(place{p: q})
	h.tt.Frame()
	h.a.cur = q
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: "edited"})
	h.a.save(q)
	q.st.flush()
	if err := q.st.lastWriteError(); err != nil {
		t.Fatal(err)
	}
	h.a.deletePage(q)
	list, err := core.ListRecycled(h.a.dir)
	if err != nil || len(list) != 1 || list[0].Page != name {
		t.Fatalf("Trash %v %v (%q)", list, err, h.a.notice)
	}
	h.a.restoreTrash(list[0], "")
	if got := disk(t, h, "pages/"+name+".md"); got != "- edited\n" {
		t.Fatalf("restored %q (%q)", got, h.a.notice)
	}
	// Copied off the drive, the name is as typed.
	os.MkdirAll(filepath.Join(h.a.dir, "assets", name), 0o755)
	os.WriteFile(filepath.Join(h.a.dir, "assets", name, name+".png"), []byte("png"), 0o644)
	dst := t.TempDir()
	t.Cleanup(func() { removeComposed(dst) })
	if err := copyGraph(h.a.dir, dst); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"pages/" + name + ".md", "assets/" + name + "/" + name + ".png"} {
		at := dst
		for _, part := range strings.Split(rel, "/") {
			entries, err := os.ReadDir(at)
			if err != nil {
				t.Fatal(err)
			}
			listed := core.Listed(at)
			if !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return listed(e.Name()) == part }) {
				t.Fatalf("%+q: %+q is not in %v", rel, part, entries)
			}
			at = filepath.Join(at, part)
		}
	}
}

// removeComposed empties dir by the composed names: exFAT won't remove a
// file by the decomposed one, which is all a test's clean-up has.
func removeComposed(dir string) {
	entries, _ := os.ReadDir(dir)
	listed := core.Listed(dir)
	for _, e := range entries {
		path := filepath.Join(dir, listed(e.Name()))
		if e.IsDir() {
			removeComposed(path)
		}
		os.Remove(path)
	}
}

// A "._x" with no x beside it is the user's own file: copied.
func TestCopyingKeepsAFileOfItsOwn(t *testing.T) {
	src := t.TempDir()
	for rel, text := range map[string]string{"pages/a.md": "- a\n", "journals/2026_12_01.md": "- j\n", "assets/._mine.txt": "mine"} {
		os.MkdirAll(filepath.Join(src, filepath.Dir(rel)), 0o755)
		os.WriteFile(filepath.Join(src, rel), []byte(text), 0o644)
	}
	dst := t.TempDir()
	if err := copyGraph(src, dst); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "assets", "._mine.txt")); err != nil || string(got) != "mine" {
		t.Fatalf("%q %v", got, err)
	}
}

// A file dated far ahead (FAT32 keeps local time) is read once, not at
// every look at the disk.
func TestAFileDatedAheadIsSummedOnce(t *testing.T) {
	was := core.PlainDisk
	core.PlainDisk = func(string) bool { return true }
	disks.Clear()
	t.Cleanup(func() { core.PlainDisk = was; disks.Clear() })
	path := filepath.Join(t.TempDir(), "p.md")
	os.WriteFile(path, []byte("- p\n"), 0o644)
	later := time.Now().Add(3 * time.Hour)
	os.Chtimes(path, later, later)
	if _, err := stampOf(path); err != nil {
		t.Fatal(err)
	}
	if v, ok := sums.Load(path); !ok || !v.(summed).settled {
		t.Fatal("read again every time")
	}
}
