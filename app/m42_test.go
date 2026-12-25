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

// M4.2, the design pass: DESIGN.md 0.9 (Revision 2.1).

func rgbAt(h *harness, x, y int) [3]uint8 {
	c := h.tt.Image().RGBAAt(x, y)
	return [3]uint8{c.R, c.G, c.B}
}

// 0.10: the dark sidebar is a step lighter than the note.
func TestTheDarkSidebarAndNoteMeetAtASeam(t *testing.T) {
	h := openPage(t, "- a\n")
	h.tt.SetDark(true)
	h.tt.Frame()
	y := h.tt.Image().Bounds().Dy() - 10
	side, note := rgbAt(h, 10, y), rgbAt(h, sidebarW+60, y)
	if side != [3]uint8{0x25, 0x24, 0x22} {
		t.Errorf("sidebar %x, want #252422", side)
	}
	if note != [3]uint8{0x1F, 0x1E, 0x1C} {
		t.Errorf("note %x, want #1F1E1C", note)
	}
	if side[0] <= note[0] {
		t.Errorf("sidebar %x not lighter than the note %x", side, note)
	}
	want := map[string][2]ui.Color{
		"background": {darkTheme.background, ui.Hex("#252422")},
		"surface":    {darkTheme.surface, ui.Hex("#1F1E1C")},
		"raised":     {darkTheme.raised, ui.Hex("#2D2C2A")},
		"text":       {darkTheme.text, ui.Hex("#ECEBE8")},
		"text2":      {darkTheme.text2, ui.Hex("#A3A19F")},
		"text3":      {darkTheme.text3, ui.Hex("#878683")},
		"link":       {darkTheme.link, ui.Hex("#6EA6DD")},
		"linkHover":  {darkTheme.linkHover, ui.Hex("#7FB3E8")},
		"tag":        {darkTheme.tag, ui.Hex("#34C796")},
		"textSel":    {darkTheme.textSel, ui.Hex("#3A85F7").Alpha(0.28)},
		"selection":  {darkTheme.selection, ui.Hex("#3A85F7").Alpha(0.18)},
		"hover":      {darkTheme.hover, ui.Hex("#F8F7F4").Alpha(0.06)},
		"sideChosen": {darkTheme.sideChosen, ui.Hex("#F8F7F4").Alpha(0.07)},
		"divider":    {darkTheme.divider, ui.Hex("#3B3A38")},
		"border":     {darkTheme.border, ui.Hex("#3B3A38")},
		"codeBg":     {darkTheme.codeBg, ui.Hex("#2D2C2A")},
		"highlight":  {darkTheme.highlight, ui.Hex("#423800")},
		"doing":      {darkTheme.doing, ui.Hex("#E0983A")},
		"canceled":   {darkTheme.canceled, ui.Hex("#EB6676")},
	}
	for k, v := range want {
		if v[0] != v[1] {
			t.Errorf("dark %s is %v, want %v", k, v[0], v[1])
		}
	}
}

// calendarRect is the open calendar's panel.
func calendarRect(t *testing.T, h *harness) ui.Rect {
	t.Helper()
	for _, d := range h.tt.AccessAll() {
		if d.Name == "Calendar" && d.Bounds.H > 100 {
			return d.Bounds
		}
	}
	t.Fatal("no calendar panel")
	return ui.Rect{}
}

func overlaps(a, b ui.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

func TestTheCalendarNeverCoversTheDaysTitle(t *testing.T) {
	const title = "Nov 29, 2026"
	for _, w := range []int{640, 1000, 1440} {
		for _, from := range []string{"Calendar", title} {
			h := openDay(t, "2026-11-29", map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
			h.tt.SetSize(w, 760)
			h.tt.Frame()
			h.tt.Frame()
			tr := findIn(h, title, sidebarW+1) // the title, not the breadcrumb
			clicked, ok := h.tt.Find(from)
			if !ok {
				t.Fatalf("no %q", from)
			}
			if from == title {
				clicked = tr
				clickTitle(h, title)
			} else {
				h.click(from)
				h.tt.Frame()
			}
			cal := calendarRect(t, h)
			if overlaps(cal, tr) {
				t.Errorf("width %d, from %q: calendar %v covers the title %v", w, from, cal, tr)
			}
			if cal.Y < clicked.Y+clicked.H {
				t.Errorf("width %d, from %q: calendar %v is not under what was clicked %v", w, from, cal, clicked)
			}
			// The panel scales in, so a few points off.
			if from == title && (cal.X < tr.X-4 || cal.X > tr.X+4) {
				t.Errorf("width %d: calendar at x %v, want under the title at %v", w, cal.X, tr.X)
			}
		}
	}
}

// --- The palette (0.9) ---------------------------------------------------------

func paletteRect(t *testing.T, h *harness) ui.Rect {
	t.Helper()
	for _, d := range h.tt.AccessAll() {
		if d.Name == "Search" && d.Bounds.W > 400 {
			return d.Bounds
		}
	}
	t.Fatal("no palette panel")
	return ui.Rect{}
}

func TestThePaletteIsCentered560Wide(t *testing.T) {
	for _, w := range []int{900, 1440, 2560} {
		h := searching(t)
		h.tt.SetSize(w, 900)
		h.tt.Frame()
		h.tt.Advance(300 * time.Millisecond)
		h.tt.Frame()
		r := paletteRect(t, h)
		if r.W < 559 || r.W > 561 {
			t.Errorf("width %d: palette %v wide, want 560", w, r.W)
		}
		if mid := r.X + r.W/2; mid < float32(w)/2-1 || mid > float32(w)/2+1 {
			t.Errorf("width %d: palette centred at %v, want %v", w, mid, w/2)
		}
		h.shown(palHint)
	}
}

func TestAnEmptyQueryListsRecent(t *testing.T) {
	h := open(t, "pages/home.md", map[string]string{
		"pages/home.md": "- start\n", "pages/apple.md": "- red\n", "pages/pear.md": "- green\n",
	})
	h.a.visit(h.a.g.find("apple"))
	h.a.visit(h.a.g.find("pear"))
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	got := strings.Join(palNames(h), "|")
	if !strings.HasPrefix(got, "Recent|pear|apple") {
		t.Fatalf("empty query lists %q, want Recent first", got)
	}
	h.shown("Recent", palHint)
}

func TestPaletteRowsDrawTasksAsTheOutlineDoes(t *testing.T) {
	h := open(t, "pages/home.md", map[string]string{
		"pages/home.md":  "- start\n",
		"pages/notes.md": "- TODO [#A] Write the release notes\n- DONE Bundle the release fonts\n",
	})
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	h.tt.Type("release")
	h.tt.Frame()
	h.shown("Write the release notes", "Bundle the release fonts")
	for _, s := range h.tt.Texts() {
		if strings.Contains(s, "[#A]") || strings.HasPrefix(s, "TODO ") || strings.HasPrefix(s, "DONE ") {
			t.Errorf("raw marker text in a row: %q", s)
		}
	}
	pal := paletteRect(t, h)
	for _, m := range []string{"TODO", "DONE"} {
		if r, ok := h.tt.Find(m); !ok || !overlaps(r, pal) {
			t.Errorf("no %s box in the palette: %v %v", m, r, ok)
		}
	}
}

func TestALongPaletteRowEndsInsideThePalette(t *testing.T) {
	long := "Pages link with double brackets [[Outliner Design]] and [[Release Plan]]; tags like #design and #native make this row wider than the palette"
	h := open(t, "pages/home.md", map[string]string{
		"pages/home.md":  "- start\n",
		"pages/notes.md": "- " + long + "\n",
	})
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	h.tt.Type("brackets")
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	h.tt.Frame()
	pal := paletteRect(t, h)
	named := false
	var text, name ui.Rect
	for _, n := range h.tt.AccessAll() {
		b := n.Bounds
		if b.Y < pal.Y || b.Y > pal.Y+pal.H || b.X < pal.X || b.X > pal.X+pal.W {
			continue
		}
		if n.Name == "notes" && b.W > 0 {
			named, name = true, b
		}
		if strings.Contains(n.Name, "double brackets") {
			text = b
		}
		if n.Name != "notes" && !strings.Contains(n.Name, "double brackets") {
			continue // the page behind the palette
		}
		if n.Bounds.X+n.Bounds.W > pal.X+pal.W+1 {
			t.Errorf("%q ends at %v, past the palette's %v", n.Name, n.Bounds.X+n.Bounds.W, pal.X+pal.W)
		}
	}
	if !named {
		t.Fatal("the row lost its page name")
	}
	// Drawn, not only laid out: the text ends in an ellipsis inside its
	// box, so nothing is painted in the gap before the page name.
	gap := ui.Rect{X: text.X + text.W + 1, Y: text.Y, W: name.X - text.X - text.W - 2, H: text.H}
	if gap.W <= 0 {
		t.Fatalf("text %v runs into the page name %v", text, name)
	}
	if n := ink(h.tt.Image(), gap, 1); n > 0 {
		t.Errorf("%d pixels of text drawn in the gap %v before the page name", n, gap)
	}
}

// --- References (0.9) ----------------------------------------------------------

func TestReferenceExcerptsAreDrawnAsTheOutline(t *testing.T) {
	h := open(t, "pages/Gardening.md", map[string]string{
		"pages/Gardening.md": "- my notes\n",
		"pages/apples.md":    "- TODO [#B] see [[Gardening]] #fruit\n",
		"pages/cider.md":     "- DONE gardening tips with [[Bees]]\n",
	})
	h.tt.Frame()
	h.click("1 unlinked reference")
	h.tt.Frame()
	h.shown("1 linked reference", "1 unlinked reference")
	h.shown("B see Gardening #fruit", "gardening tips with Bees")
	h.notShown("TODO [#B]", "[#B]", "DONE gardening")
	label, _ := h.tt.Find("1 linked reference")
	for _, m := range []string{"TODO", "DONE"} {
		if r, ok := h.tt.Find(m); !ok || r.Y < label.Y {
			t.Errorf("no %s box among the references: %v %v", m, r, ok)
		}
	}
	// The same rows as the outline's: each reference's row is a.rows' with
	// ref set, drawn by rowView with restRuns.
	h.a.flatten()
	n := 0
	for _, r := range h.a.rows {
		if r.ref {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("%d reference rows, want 2", n)
	}
	// A link's brackets are dim, its name in link color, the tag in tag color.
	runs := restRuns("TODO [#B] see [[Gardening]] #fruit", h.a.th, nil)
	for _, r := range runs {
		switch r.span.Text {
		case "[[", "]]":
			if r.span.Color != h.a.th.text3 {
				t.Errorf("bracket %v", r.span.Color)
			}
		case "Gardening":
			if r.span.Color != h.a.th.link {
				t.Errorf("link %v", r.span.Color)
			}
		case "#fruit":
			if ink, _ := tagColors("fruit", h.a.th); r.span.Color != ink {
				t.Errorf("tag %v", r.span.Color)
			}
		}
	}
}

// The / menu lists two labelled groups, Basic then Common, rows 32 tall
// with an icon and a label; a filter keeps a group's label only while one
// of its commands is left.
func TestTheSlashMenuIsInTwoLabelledGroups(t *testing.T) {
	h := links(t, "- buy milk\n", nil)
	h.editAt("buy milk", 8)
	h.typeEach(" /")
	h.tt.Advance(300 * time.Millisecond) // past the scale-in
	box, ok := h.tt.Find("Suggestions")
	if !ok || box.Y < 0 || box.Y+box.H > 700 {
		t.Fatalf("menu %v not in the window", box)
	}
	basic, ok1 := h.tt.Find("Basic")
	common, ok2 := h.tt.Find("Common")
	if !ok1 || !ok2 || basic.Y >= common.Y || basic.Y < box.Y || common.Y+common.H > box.Y+box.H+1 {
		t.Fatalf("group labels %v %v in %v", basic, common, box)
	}
	todo, _ := h.tt.Find("TODO")
	page, _ := h.tt.Find("Page reference")
	if !(basic.Y < todo.Y && todo.Y < common.Y && common.Y < page.Y) {
		t.Fatalf("TODO %v, Page reference %v not under their groups", todo, page)
	}
	if want := float32(len(slashCmds)*acRowH+2*acPadding) + 2*acHeadH; box.H < want-1 || box.H > want+1 {
		t.Fatalf("menu %v tall, want %v (rows of %d)", box.H, want, acRowH)
	}
	if got := len(slashIcons); got != len(slashCmds) {
		t.Fatalf("%d icons for %d commands", got, len(slashCmds))
	}
	for _, c := range slashCmds {
		if _, err := iconFiles.ReadFile("icons/" + slashIcons[c.name] + ".svg"); err != nil {
			t.Fatalf("%s has no icon", c.name)
		}
	}
	h.typeEach("head")
	if _, ok := h.tt.Find("Common"); ok {
		t.Fatal("Common labelled with none of its commands left")
	}
	if _, ok := h.tt.Find("Basic"); !ok {
		t.Fatal("Basic unlabelled")
	}
}

// A breadcrumb shows at most three segments: the page, "…" for the blocks
// between (it goes back one level), and the shown block in the secondary
// text color at 500; the header's page crumb is the same.
func TestTheBreadcrumbShowsAtMostThreeSegments(t *testing.T) {
	h := openPage(t, "- top\n\t- mid\n\t\t- low\n\t\t\t- leaf\n")
	h.editAt("low", 0)
	h.key(ui.Cmd, ui.KeyPeriod)
	h.key(0, ui.KeyEscape)
	h.key(0, ui.KeyEscape)
	h.shown("Back to p", "Hidden crumbs")
	h.notShown("Back to top", "Back to mid")
	if tsCrumbHere.weight != 500 {
		t.Fatalf("current crumb weight %d", tsCrumbHere.weight)
	}
	crumbInk(t, h, "low")
	h.click("Hidden crumbs")
	h.tt.Frame()
	if h.a.zoom == nil || h.a.zoom.Content != "mid" {
		t.Fatalf("… went to %v", h.a.zoom)
	}
	h.shown("Back to p", "Back to top") // p › top › mid: three, none hidden
	h.notShown("Hidden crumbs")
	h.click("Back to p")
	h.tt.Frame()
	if h.a.zoom != nil {
		t.Fatal("still zoomed")
	}
	crumbInk(t, h, "p")
}

// crumbInk checks the header's text s is drawn in the text color: its
// darkest pixel is th.text's.
func crumbInk(t *testing.T, h *harness, s string) {
	t.Helper()
	for _, d := range h.tt.AccessAll() {
		if d.Name != s || d.Bounds.Y > headerH {
			continue
		}
		r := d.Bounds
		dark := [3]uint8{255, 255, 255}
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				if c := rgbAt(h, x, y); int(c[0])+int(c[1])+int(c[2]) < int(dark[0])+int(dark[1])+int(dark[2]) {
					dark = c
				}
			}
		}
		want := h.a.th.text2
		if d := int(dark[0]) - int(want.R); d < -6 || d > 6 {
			t.Fatalf("%q darkest ink %x, want the secondary text color %v", s, dark, want)
		}
		return
	}
	t.Fatalf("no %q in the header", s)
}

// moreItems are the rows in a regular page's More menu.
var moreItems = []string{"Add tag to page", "Configure supertag", "Add to favorites", "Rename", "Copy page as Markdown", "Open in sidebar", "Delete page", "Keyboard shortcuts", "Settings"}

// more opens the "more" menu and clicks item.
func (h *harness) more(item string) {
	h.t.Helper()
	h.tt.Frame()
	h.click("More")
	h.tt.Advance(300 * time.Millisecond)
	h.click(item)
	h.tt.Advance(300 * time.Millisecond)
}

// The More menu lists the available page actions in order.
func TestTheMoreMenuHoldsOnlyWhatGroveHas(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":     "- alpha\n\t- beta\n",
		"pages/Other.md": "- see [[p]]\n",
	})
	h.tt.Frame()
	h.click("More")
	h.tt.Advance(300 * time.Millisecond)
	var menu ui.Rect
	for _, d := range h.tt.AccessAll() {
		if d.Name == "More" && d.Bounds.H > 100 {
			menu = d.Bounds
		}
	}
	if menu.H == 0 {
		t.Fatal("no menu")
	}
	var got []string
	for _, d := range h.tt.AccessAll() {
		if d.Bounds.Y > menu.Y && d.Bounds.H == 30 && d.Bounds.X >= menu.X-1 {
			got = append(got, d.Name)
		}
	}
	if strings.Join(got, "|") != strings.Join(moreItems, "|") {
		t.Fatalf("menu rows %q, want %q", got, moreItems)
	}
	for _, gone := range []string{"Search pages", "Journals"} {
		for _, n := range got {
			if n == gone {
				t.Fatalf("%q is still in the menu", gone)
			}
		}
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()

	t.Run("Add to favorites", func(t *testing.T) {
		h.more("Add to favorites")
		cfg, _ := core.ReadConfig(h.a.dir)
		if strings.Join(cfg.Favorites, "|") != "p" || !h.a.isFavorite("p") {
			t.Fatalf("config %+v", cfg)
		}
		h.more("Remove from favorites")
		if h.a.isFavorite("p") {
			t.Fatal("still a favorite")
		}
	})
	t.Run("Copy page as Markdown", func(t *testing.T) {
		h.tt.SetClipboard("")
		h.more("Copy page as Markdown")
		if got := h.tt.Clipboard(); got != "- alpha\n\t- beta\n" {
			t.Fatalf("clipboard %q", got)
		}
	})
	t.Run("Open in sidebar", func(t *testing.T) {
		h.more("Open in sidebar")
		if len(h.a.pane) != 1 || h.a.pane[0].p != h.a.shown || h.a.pane[0].path != nil {
			t.Fatalf("pane %+v", h.a.pane)
		}
		h.shown("Close p")
	})
	t.Run("Keyboard shortcuts", func(t *testing.T) {
		h.more("Keyboard shortcuts")
		if !h.a.settingsOpen || h.a.settingsTab != "Shortcuts" {
			t.Fatalf("settings %v on %q", h.a.settingsOpen, h.a.settingsTab)
		}
		h.shown("Search pages and blocks", "Cycle TODO, DOING, DONE")
		h.key(0, ui.KeyEscape)
		h.tt.Frame()
		if h.a.settingsOpen {
			t.Fatal("Escape left it open")
		}
	})
	t.Run("Settings", func(t *testing.T) {
		h.more("Settings")
		if !h.a.settingsOpen || h.a.menuOpen {
			t.Fatalf("settings %v, menu %v", h.a.settingsOpen, h.a.menuOpen)
		}
		h.key(0, ui.KeyEscape)
		h.tt.Frame()
	})
	t.Run("Rename", func(t *testing.T) {
		h.more("Rename")
		if !h.a.titleEdit {
			t.Fatal("the title is not being edited")
		}
		h.tt.Frame()
		if !h.tt.Focused("title") {
			t.Fatal("the title input does not have the keyboard")
		}
		for range "p" {
			h.tt.Key(0, ui.KeyBackspace)
		}
		h.tt.Type("Renamed")
		h.tt.Key(0, ui.KeyEnter)
		h.tt.Frame()
		h.tt.Frame()
		if h.a.shown.name != "Renamed" {
			t.Fatalf("shown %q", h.a.shown.name)
		}
		h.wantFileOf("pages/Other.md", "- see [[Renamed]]\n")
	})
	t.Run("Delete page", func(t *testing.T) {
		p := h.a.shown
		h.more("Delete page")
		if !h.a.menuOpen || !h.a.deleteArmed {
			t.Fatal("one click deleted: it should ask again")
		}
		if _, err := os.Stat(filepath.Join(h.a.dir, "pages", "Renamed.md")); err != nil {
			t.Fatalf("the file went on the first click: %v", err)
		}
		h.tt.Advance(500 * time.Millisecond) // a second click, not a double click
		h.click("Click again to delete")
		h.tt.Advance(300 * time.Millisecond)
		if _, err := os.Stat(filepath.Join(h.a.dir, "pages", "Renamed.md")); !os.IsNotExist(err) {
			t.Fatalf("the file is still there: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(h.a.dir, "grove", ".recycle", "pages_Renamed.md"))
		if err != nil || string(data) != "- alpha\n\t- beta\n" {
			t.Fatalf("recycled %q, %v", data, err)
		}
		if p.exists || !h.a.journal {
			t.Fatalf("exists %v, journal shown %v", p.exists, h.a.journal)
		}
		h.wantFileOf("pages/Other.md", "- see [[Renamed]]\n") // links stay
		h.tt.Advance(2 * time.Second)                         // no save writes it back
		if _, err := os.Stat(filepath.Join(h.a.dir, "pages", "Renamed.md")); !os.IsNotExist(err) {
			t.Fatalf("the file came back: %v", err)
		}
	})
}

// On the journal feed, which is no one page, the page's actions are
// dimmed and do nothing; a journal day cannot be renamed.
func TestTheMoreMenusPageActionsNeedAPage(t *testing.T) {
	h := openPage(t, "- a\n")
	h.a.navigate(place{journal: true})
	h.tt.Frame()
	h.click("More")
	h.tt.Advance(300 * time.Millisecond)
	h.shown("Keyboard shortcuts", "Settings")
	h.notShown("Add to favorites", "Delete page", "Rename", "Copy page as Markdown")
	if len(h.a.favorites) != 0 || h.a.deleteArmed || h.a.titleEdit || !h.a.menuOpen {
		t.Fatalf("favorites %q, delete armed %v", h.a.favorites, h.a.deleteArmed)
	}
}

// Long crumbs give way (ellipsis) rather than push the header's buttons
// and the note's rows past the window's edge; the page's crumb stays whole.
func TestLongCrumbsStayInTheWindow(t *testing.T) {
	long := "Grove ships an outliner on **plain Markdown** files and more words"
	mid := "Pages link with [[Outliner Design]] and [[Release Plan]]; tags gather blocks."
	h := openPage(t, "- "+long+"\n\t- "+mid+"\n\t\t- leaf\n")
	h.editAt(mid, 0)
	h.key(ui.Cmd, ui.KeyPeriod)
	h.key(0, ui.KeyEscape)
	h.key(0, ui.KeyEscape)
	h.tt.SetSize(860, 700) // two crumbs at their 240 cap do not fit
	h.tt.Advance(300 * time.Millisecond)
	for _, d := range h.tt.AccessAll() {
		if d.Bounds.W > 0 && d.Bounds.X+d.Bounds.W > 860+0.5 {
			t.Errorf("%.30q reaches %v, past the 860 wide window", d.Name, d.Bounds.X+d.Bounds.W)
		}
	}
	page, _ := h.tt.Find("Back to p")
	if page.W < 6 {
		t.Errorf("the page's crumb gave way: %v", page)
	}
}

// The page shown is one sidebar row washed with sideChosen (0.9), though it
// is listed under Favorites and All pages: tested in the pixels
// after the wash's transition, in both themes.
func TestExactlyOneSidebarRowIsChosenInBothThemes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		h := open(t, "pages/p.md", map[string]string{
			"pages/p.md":        "- a #p\n", // p and q are favorites and tags
			"pages/q.md":        "- b #q\n",
			"logseq/config.edn": "{:favorites [\"p\" \"q\"]}\n",
		})
		h.tt.SetDark(dark)
		h.tt.Frame()
		h.tt.Advance(300 * time.Millisecond)
		h.tt.Frame()
		th := h.a.th
		var washed []string
		var got [3]uint8
		rows := 0
		for _, n := range h.tt.AccessAll() {
			b := n.Bounds
			if b.X < 30 || b.X > sidebarW || b.H < 14 || b.H > 24 || (n.Name != "p" && n.Name != "q") {
				continue
			}
			rows++
			y := int(b.Y + b.H/2)
			bg, at := rgbAt(h, 4, y), rgbAt(h, 16, y)
			if at != bg {
				washed = append(washed, n.Name)
				got = at
			}
		}
		if rows != 4 {
			t.Fatalf("dark %v: %d sidebar rows for p and q, want both pages in Favorites and Tags", dark, rows)
		}
		if len(washed) != 1 || washed[0] != "p" {
			t.Fatalf("dark %v: washed rows %q, want only p's", dark, washed)
		}
		// sideChosen over the sidebar.
		side := rgbAt(h, 4, 4)
		a := float32(th.sideChosen.A) / 255
		for i, c := range []uint8{th.sideChosen.R, th.sideChosen.G, th.sideChosen.B} {
			want := float32(side[i])*(1-a) + float32(c)*a
			if d := float32(got[i]) - want; d > 2 || d < -2 {
				t.Errorf("dark %v: chosen row %v, want sideChosen over %v", dark, got, side)
				break
			}
		}
	}
}

// m3/linked-references-dark.png showed a blank Release Plan: the shot was
// taken in the first frame of the page's 120 ms fade, not a fault in the
// app. Once the fade is over, an opened page's blocks and references are
// drawn, in the dark theme too; mustShow guards every shot the same way.
func TestAnOpenedPageIsDrawnOnceItsFadeEnds(t *testing.T) {
	h := open(t, "pages/Home.md", map[string]string{
		"pages/Home.md":         "- see [[Release Plan]]\n",
		"pages/Release Plan.md": "- M2: the editor.\n",
		"pages/Garden.md":       "- Plant the apple trees in [[Release Plan]] week.\n",
	})
	h.tt.SetDark(true)
	h.tt.Frame()
	h.a.navigate(place{p: h.a.g.find("Release Plan")})
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	h.tt.Frame()
	onScreen(t, h, 1, "M2: the editor.", 0)
	onScreen(t, h, 1, "Plant the apple trees", 0)
}

// GROVE_THEME forces a theme over the setting and the system, and is
// never written to the settings file.
func TestGROVETHEMEForcesATheme(t *testing.T) {
	for env, want := range map[string]string{"dark": "dark", "light": "light", "": "", "blue": ""} {
		if got := themeOverride(env); got != want {
			t.Errorf("themeOverride(%q) = %q, want %q", env, got, want)
		}
	}
	h := openPage(t, "- a\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.a.prefs.Theme = "light"
	h.a.forceTheme = "dark"
	if !h.a.dark(false) {
		t.Error("forced dark draws light")
	}
	h.tt.Frame()
	if y := h.tt.Image().Bounds().Dy() - 10; rgbAt(h, sidebarW+60, y) != [3]uint8{0x1F, 0x1E, 0x1C} {
		t.Errorf("forced dark note %x, want #1F1E1C", rgbAt(h, sidebarW+60, y))
	}
	h.a.forceTheme = "light"
	if h.a.dark(true) {
		t.Error("forced light on a dark system draws dark")
	}
	h.a.forceTheme = ""
	if h.a.dark(true) {
		t.Error("without the override the light setting is ignored")
	}
	h.a.forceTheme = "dark"
	h.a.saveSettings()
	data, err := os.ReadFile(h.a.settingsFile)
	if err != nil || strings.Contains(string(data), "dark") {
		t.Errorf("saved settings %q (%v) carry the override", data, err)
	}
}
