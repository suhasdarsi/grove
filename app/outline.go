package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// saveDelay is how long typing pauses before the page is written.
const saveDelay = 400 * time.Millisecond

// Guide line pieces a row draws for one ancestor level (DESIGN.md section
// 3: from a parent's bullet down to its last child shown).
const (
	guideNone uint8 = iota
	guideFull       // the line passes the whole row
	guideEnd        // the line ends at this row's bullet: its last child
)

// row is one visible block of the outline as drawn: the block, its depth,
// its parent (nil at the top), its guide pieces per ancestor level, and
// whether it shows children.
type row struct {
	b           *core.Block
	depth       int
	parent      *core.Block
	guides      []uint8
	open        bool
	p           *pageState // the page the block is on
	unlinked    bool
	ref         bool   // under the page's references: drawn small
	title       bool   // the zoomed-in block, drawn as the title
	noteLink    bool   // a structured note whose body opens on its own
	taggedTitle bool   // a zoomed supertag uses page title typography
	zoomField   string // a simple field child shown as a header field when zoomed
	afterFields bool   // the first note row following a run of zoom fields
	carryParent bool   // a normal block with carried tasks among its visible children
	projected   bool   // a carried occurrence, outside the editable row index
	queryBranch bool   // this row owns live Supertag results
	queryResult bool   // a projected result opens its original block
}

// font is the size and line height a row's text is drawn at: 15 in the
// outline, 14 in the references (DESIGN.md section 4).
func (r row) font() (size, lh float32) {
	st := tsBody
	switch lv, _, _ := headingAt(r.b.Content); {
	case r.taggedTitle:
		st = tsTitle
	case r.title: // DESIGN.md section 0: the zoomed block's title is h1
		st = tsH1
	case r.ref:
		st.size = max(12, st.size-1)
		// Keep the body baseline so bullets and checkboxes stay aligned.
	case lv > 0:
		st = headingStyle(lv)
	}
	return st.size, st.line
}

// headingStyle is the style of a heading of level lv: #, ##, then ###
// and deeper.
func headingStyle(lv int) textStyle {
	switch {
	case lv == 1:
		return tsH1
	case lv == 2:
		return tsH2
	}
	return tsH3
}

// heading reports a row drawn as a heading: 16 above it, 4 below.
func (r row) heading() bool {
	if r.title || r.ref {
		return false
	}
	lv, _, _ := headingAt(r.b.Content)
	return lv > 0
}

// editFont is the edited row's font.
func (a *app) editFont() (size, lh float32) {
	if i, ok := a.rowOf[a.editing]; ok && i < len(a.rows) && a.rows[i].b == a.editing {
		return a.rows[i].font()
	}
	return tsBody.size, tsBody.line
}

// snapshot is one step of undo: the whole document (a deep copy, so every
// node keeps its raw lines and the file stays lossless), and where the
// caret and the zoom were.
type snapshot struct {
	s     *sheet // where it was edited
	p     *pageState
	doc   *core.Document
	focus []int // the path of the block being edited, nil for none
	caret int
	zoom  []int
	size  int // blocks in doc, counted when the step is trimmed; 0 not yet
	// quiet: a step of the page's content alone (a tag's icon, set from
	// a menu): undone, it puts the document back and moves nothing of
	// the view: no navigation, zoom or editor change.
	quiet bool
}

// Undo keeps a whole copy of the page per step. The oldest steps are let
// go once there are more than maxUndo, or once together they hold more
// than undoBlocks blocks, but the newest minUndo always stay.
const (
	maxUndo    = 200
	minUndo    = 10
	undoBlocks = 500_000
)

// app is the outliner. Every change to the page is a core op: the view
// keeps no copy of the outline, only pointers into a.cur.doc. The editing
// approach is M0's: a virtualized list whose rows are styled text, except
// the one block being edited, which is the only text input.
// sheet is one outline on screen: the note's, or an entry of the right
// sidebar (DESIGN.md 0.12: the sidebar is the page). Each lists its own
// rows; the same code draws and edits them all. The app embeds the sheet
// being drawn or acted on, so a.rows, a.zoom and a.shown are its.
type sheet struct {
	shown   *pageState // the page shown
	journal bool       // the journal's days, the note only
	zoom    *core.Block

	// The visible rows and list items, rebuilt when the structure changes.
	// Zoomed rows also use the latest text to classify field children.
	rowsVersion int
	rowsGraph   int
	rowsEdits   int
	rows        []row
	rowOf       map[*core.Block]int
	items       []item

	list  ui.ListState
	gut   float32                 // the gutter either side of the content column: colLeft, or 24 in the right sidebar
	noteW float32                 // the outline's width, last frame
	boxes map[*core.Block]ui.Rect // each built row's bounds, last frame
	texts map[*core.Block]ui.Rect // each row's text's bounds at rest, last frame

	// Blocks edited in the references since the page was shown stay
	// listed (with their page) until another page is shown; whether the
	// unlinked ones are open.
	kept         map[*core.Block]keptReference
	unlinkedOpen bool
	linkedClosed map[*pageState]bool
}

func newSheet(gut float32) sheet {
	return sheet{gut: gut, rowsVersion: -1, boxes: map[*core.Block]ui.Rect{}, texts: map[*core.Block]ui.Rect{},
		kept: map[*core.Block]keptReference{}, rowOf: map[*core.Block]int{}}
}

// bulletAt is the x of the bullet's center at depth d, from the row's left.
func (s *sheet) bulletAt(d int) float32 { return s.gut + float32(24*d+bulletW/2) }

// use makes s the sheet acted on, until the returned func runs; nil
// keeps the one there is.
func (a *app) use(s *sheet) func() {
	old := a.sheet
	if s != nil {
		a.sheet = s
	}
	return func() { a.sheet = old }
}

type app struct {
	knowledge organizer
	chat      claudeChat
	daily     *dailyState
	dir       string
	g         *graph
	cur       *pageState // the page whose blocks are edited or chosen

	// The note's sheet, and the one acted on now: the note's, but while a
	// sidebar entry is drawn or its input takes a key, that entry's.
	note sheet
	*sheet
	editIn, selIn, titleIn, propIn *sheet // where the edited block, the chosen ones, the title and the property being edited are

	// Where Cmd+[ and Cmd+] go, and a page to open next frame.
	back, fwd         []place
	goTo              *place
	zoomNext          func() // a bullet click changes the sheet before the next list build
	supertagDirectory bool
	pageList          uint8           // pagesAll, pagesUntagged or pagesTrash: a list in the note's place; 0 none
	trash             []core.Recycled // grove/.recycle, newest first (loadTrash)
	trashSel          int             // the Trash screen's chosen row
	trashAsk          *trashAsk       // a question the Trash screen is asking
	trashListState    ui.ListState
	supertagDetail    bool
	supertagQuery     string
	supertagList      ui.ListState
	pageListState     ui.ListState
	cardList          ui.ListState
	cardsW            float32      // the card grid's width, last frame
	cardsOf           *arrangement // cardLines', kept for this arrangement and cardsCols
	cardsCols         int
	cardsView         tableView // the view the cards showed last frame
	cardsLines        []cardLine
	cardMemos         map[cardMemoKey]*cardMemo // cards' titles, previews and foot fields, kept until an edit
	cardMemoAt        [2]int
	tagFilter         string // the tag view's filter, for tagFilterFor
	tagFilterFor      string
	tagFilterOn       bool
	tagFilterRef      ui.Ref
	filtered          []taggedBlock
	filteredAt        filterKey
	pageRows          [3][]*pageState // pageListPages, by list, kept until pageRowsKey changes
	pageRowsKey       [3][2]int
	taggedOf          map[string][]taggedBlock // tagged, by lower name, kept until taggedAt changes
	taggedAt          [2]int
	captionWs         map[measureKey]float32  // textW's widths
	lineNs            map[measureKey]int      // linesOf's counts
	diagrams          map[mermaidKey]*diagram // successful and failed previews
	supertagNodes     ui.ListState
	supertagScroll    ui.ScrollState
	relations         relationIndex
	supertagEdit      *supertagEdit

	// Bumped when what the sheets show changes: each rebuilds its rows.
	version int

	// The journal: today's page alone; daysKey says what it was made from.
	days     []*pageState
	daysKey  string
	daysDate string // the "2006-01-02" day the journal was made for: titles may not tell days apart
	clock    func() time.Time

	ids     map[*core.Block]int // a stable key per block for the list
	pruneAt int                 // the size of ids at which pruneBlockMaps next looks
	nextID  int
	refs    map[*core.Block]*ui.Ref

	editing        *core.Block
	blockFocused   bool            // editing's text field has the keyboard this frame (not the palette, Find, a title…)
	outlineFocused bool            // the outline (which takes the keys for chosen blocks) has the keyboard this frame
	editTags       map[string]bool // tags already present or applied during this editing session
	selectPrefix   int
	text           string // the input's bound value
	lines          ui.TextLines
	anchor         int    // the input's selection, in runes, as last read
	caret          int    //
	caretText      string // the text when anchor and caret were read
	wantCaret      int    // where to put the caret as the input appears, -1 none
	typing         bool   // an undo step is open for the typing under way

	undo, redo []snapshot

	selAnchor, selHead *core.Block // several blocks chosen, nil for none
	outline            ui.Ref      // takes the keys while blocks are chosen

	unsaved map[*pageState]bool // pages with edits not written yet
	// post runs fn on the UI thread without drawing a frame (the window:
	// mygo.RunOnMain); with it, saves run on a wall-clock timer, so an edit
	// reaches the disk though the window draws nothing (a locked screen, a
	// hidden or minimised window). Nil in tests that step frames.
	post      func(fn func())
	saveArmed bool // the save timer is pending; UI thread only
	building  bool // inside view: a posted save waits until it returns
	nextPoll  time.Time
	scanAsync bool            // scan the folders off the UI thread (the window; tests scan in place)
	scanning  chan scanResult // the scan under way
	notice    string
	keptLater []keptBackup // backups pages let go in this action made: flushKept keeps them in the notice

	drag           *core.Block // the row a press started on
	dragged        bool        // that press chose blocks
	dragY          float32     // the pointer's y in the window, while it does
	th             *theme
	hover          hoverLink    // the link under the pointer, as last drawn
	ac             *completion  // the list under the caret, nil when closed
	acShut         string       // the text as Escape closed the list: it stays closed until the text changes
	prevText       string       // the edited text last frame, to see [[ just typed
	prevLo, prevHi int          // the selection last frame, to wrap it when [ is typed over it
	files          []*pageState // the sidebar's list, as of filesGen
	filesGen       int

	// The index generation the references were made from, and the pages
	// that mention the page, as of that.
	refsGen     int
	mentions    []*pageState
	mentionsKey string
	mentionOf   map[*pageState]mention // each page's answer for the name, as of its last reindex

	// The title as a name being edited: its text, whether it had the
	// keyboard yet, and how it ended (1 rename, -1 keep, 0 not yet). A
	// rename's undo: the new name and the old.
	titleEdit bool
	titleText string
	titleRef  ui.Ref
	titleHad  bool
	titleDone int
	renamed   *[2]string

	pane                     []paneEntry // the right sidebar's stack, newest first
	paneW                    float32
	panePreferred            float32
	compactSplit, sideDrawer bool
	paneDrag                 bool
	paneShut                 *sheet // the entry to close next frame
	paneCloseAll             bool
	switchedFile             *pageState          // added: the page is now another file, for replaceDoc
	paneGone                 map[*pageState]bool // pages removed: their entries close next frame
	paneBuilding             bool                // the stack's list is being drawn: pushPane waits (panePushes)
	panePushes               []paneEntry
	paneList                 ui.ListState

	anims         map[*core.Block]rowAnim // the rows opening or closing
	toggle        *toggle                 // a block to open or close next frame
	instantMotion bool                    // skip custom fold animation when motion is disabled
	now           time.Time               // this frame's

	// A property being edited: which (-1 none), its key (shown, not
	// edited), its value's text, and, as for the title, whether it had
	// the keyboard and how it ended.
	propEdit  int
	propPage  *pageState
	propBlock *core.Block
	propKey   string
	propLost  string // why the property's edit was dropped, said when it ends (after the reload's own notice)
	propText  string
	propRef   ui.Ref
	propHad   bool
	propDone  int

	// The window: the sidebar's rows and list, whether it is hidden, the
	// favorites (as the config holds them) and the recent pages, where
	// those are kept, the first key of a chord, and the search palette.
	side       []sideItem
	sideKey    [3]int
	sideList   ui.ListState
	failedPage *pageState // the outstanding failed write offered for recovery
	// quitAsked is a close refused for a failed save: asked again within
	// ten seconds, Grove keeps the unsaved pages in a recovery folder and
	// closes (recovered names it); installQuitAt does so for an update
	// still installing.
	quitAsked, installQuitAt time.Time
	recovered                string
	sideHidden               bool
	favorites                []string
	favGen                   int
	configStamp              stamp
	recent                   []string
	recentFile               string
	chordT                   time.Time
	chordG                   time.Time
	pal                      *palette
	viewAnchor               *core.Block // a tag view switching List and Cards: the result to keep in view
	anchorTries              int         // frames spent reaching it in the cards
	pageRowsOK               [3]bool     // pageRows[i] is for pageRowsKey[i] (an empty list too)
	markKey                  markKey
	markOK                   bool
	mark                     int
	anchorCards              bool        // the anchor is for the cards (else the list)
	renameBack               *place      // a tag's view a rename from its row returns to
	picker                   *iconPicker // the tag icon picker, when open

	// The header's menu and the journal's calendar: whether open, where
	// they hang from (their button's or the title's last bounds), and
	// the month the calendar shows (its first day).
	menuOpen      bool
	menuAt        ui.Rect
	deleteArmed   bool       // Delete page clicked once: the next click deletes
	deleteArmedAt time.Time  // when Delete page was armed, to ignore a double click
	menuRan       []string   // commands the menu bar chose, run next frame
	menuChanged   func()     // the menu bar is built again (a key changed); nil in tests
	menuSync      func(*app) // brings the menu bar's items up to date; nil in tests
	undoMenu      undoOwner  // who has Edit › Undo and Redo this frame (undoState)
	calOpen       bool
	calAt         ui.Rect
	calPick       *datePick                    // the calendar chooses a date field's value, not a day to open
	optionRename  *optionRename                // a renamed option notes use: its definition asks whether they follow
	fieldRename   *fieldRename                 // a renamed field notes have: its definition asks whether they follow
	fieldRenames  map[string]map[string]string // by tag view key: field names renamed this session, each to the other, so saved views follow an undo
	viewsBefore   map[string]tableView         // by tag view key: the saved view before a field it named was deleted, back when an undo brings the field back
	defsSeen      map[string][]core.Field      // tagDefs this frame, by tag as asked
	edits         int                          // counts every edit: arranged results are kept until the next
	arranged      map[arrangeKey]*arrangement
	dateWs        map[string]float32 // dateColumnW by journal format and type
	titleAt       ui.Rect            // a day page's title, last frame: the calendar keeps off it
	calMonth      time.Time
	popRef        ui.Ref // the open one

	// Settings: Grove's own (the graph folder, the theme) and where they
	// are kept ("" in tests), whether the panel is open, the folder
	// dialog (the system's in the window) and its answer, and a folder
	// chosen, which the shell opens after this frame.
	prefs            settings
	settingsFile     string
	forceTheme       string      // "light" or "dark" from GROVE_THEME; never saved
	prefsBad         bool        // the settings file could not be read: kept aside before the first save
	prefsSeen        []byte      // the settings file as this process last read or wrote it; nil unknown (see mergedSettings)
	folderSeen       folderPrefs // the launch folder as this process last read or wrote it
	pagesGone        bool        // the last scan could not read the pages folder (its pages are kept)
	prefsSaveErr     string      // why the last settings save failed; "" saved
	wantAnchor       int         // with wantCaret, the other end of the selection to put; -1 none
	zoomAcc          float32     // ⌘-scroll not yet a step of text size
	focusMode        bool        // only the note shows (writing.go)
	focusSide        bool        // the sidebar's hiding before focus mode
	twKey            [2]int      // typewriter: the block and line last scrolled to
	listH            float32     // the note's list's height, last frame
	find             *findState
	agentExe         func() (string, error) // the binary the grove command runs (agent.go)
	deleteAsk        *pageState             // a page the sidebar's menu would delete, asked about first
	tagDeleting      *tagDeleteAsk          // a tag about to be deleted, asked about first
	tagPlan          *core.TagPlan          // Settings › Library: the page-tag conversion previewed, before it runs
	tagResult        *core.TagResult        // and what Convert did with it
	tagConverting    int                    // 1: Convert clicked, its "Converting" frame not yet drawn; 2: drawn, runs next frame
	queryUnder       []*core.Block          // flatten's scratch: a query block's descendants
	carryNotice      string                 // what of logseq/ could not move to grove/ on open
	settingsOpen     bool
	settingsExpanded string
	settingsTab      string
	paletteDark      bool // appearance being configured in Themes
	settingsTabRefs  []ui.Ref
	recording        string // the command whose keys are being pressed anew
	keyNote          string // what the last key pressed there did
	keySearch        string
	recordRefs       map[string]*recordRef
	reveal           func(path string) // shows a folder in Finder; nil in tests
	upd              *updates          // in-app updates; nil in tests that don't set it
	settingsRef      ui.Ref
	pickFolder       func(from string) string
	picking          chan string
	switchTo         string
	drive            driveState
	publish          publishState
	phone            bool
	settingsIndex    bool
}

func newApp(dir string) (*app, error) {
	a := &app{dir: dir, agentExe: groveExe, wantCaret: -1, wantAnchor: -1, propEdit: -1, th: lightTheme, unsaved: map[*pageState]bool{}, clock: localNow, note: newSheet(colLeft)}
	a.sheet = &a.note
	// An older graph's logseq/ housekeeping moves to grove/ first; what
	// can't move stays where it was, and the notice says so once.
	_, carryErr := core.CarryLogseq(dir)
	a.g = loadGraph(dir)
	a.loadOrganizer()
	a.pruneSources()
	a.forget()
	a.loadFavorites()
	a.loadTrash()
	a.configStamp, _ = stampOf(a.configPath())
	a.show(place{journal: true})
	var say []string
	if carryErr != nil { // said until clicked away: navigating doesn't clear it
		say = append(say, "Grove keeps its backups and settings in grove/ now. "+carryErr.Error())
	}
	if _, err := core.ReadConfig(dir); err != nil { // the user's own, maybe: left as it is
		say = append(say, err.Error()+". Grove leaves it as it is and uses logseq/config.edn's settings, or the defaults, until it is fixed.")
	}
	for _, c := range a.g.clashes { // never one hidden in silence
		say = append(say, fmt.Sprintf("%s and %s are one page's name, so only %s is shown. Rename one of the files to see both.", c[0], c[1], c[1]))
	}
	a.carryNotice = strings.Join(say, " ")
	return a, nil
}

// journalDays brings the journal up to date: it is today, written or
// not. Other days open as their own pages, by the arrows beside the title,
// the calendar, or g p and g n.
func (a *app) journalDays() {
	date := a.clock().Format("2006-01-02")
	today := a.g.dayName(date)
	key := date + "|" + strconv.Itoa(a.g.filesGen)
	if key == a.daysKey && a.days != nil {
		return
	}
	if a.editing != nil && a.cur != nil && slices.Contains(a.days, a.cur) && a.daysDate != "" && a.daysDate != date {
		return // past midnight mid-edit: the open day stays until the edit ends, so no keystroke goes to a block no longer shown
	}
	a.daysKey, a.daysDate = key, date
	p := a.g.page(today)
	a.toTodaysFile(p, date)
	a.days = []*pageState{p}
	a.version++
}

// toTodaysFile points today's journal at today's own file. A title
// format without the day ("MMMM yyyy") names every day of a month alike,
// and the title then holds the newest earlier day's file: today is
// written to its own file instead, the earlier day left as it is on
// disk. Never while that page has edits unsaved or open.
func (a *app) toTodaysFile(p *pageState, date string) {
	want, err := core.JournalFile(date)
	if err != nil || !p.journal() || p.rel >= want || p.unsaved() || p.dirty ||
		a.editing != nil && p.doc != nil && p.doc.PathOf(a.editing) != nil {
		return
	}
	a.undo = slices.DeleteFunc(a.undo, func(s snapshot) bool { return s.p == p })
	a.redo = slices.DeleteFunc(a.redo, func(s snapshot) bool { return s.p == p })
	delete(a.knowledge.pending, p)
	if a.chat.attached == p {
		a.chat.attached = nil
	}
	a.dropStore(p)
	doc := core.ParseBytes(nil)
	_ = core.ApplyOps(doc, []core.Op{{Op: "paste", Content: "- "}})
	p.rel, p.exists, p.gone, p.stamp = want, false, false, stamp{}
	a.setDoc(p, doc)
	a.g.filesGen++
}

// rolloverWaits: the journal stays on its day (both what is drawn and
// what Keep writing writes to) while anything is being edited anywhere,
// the palette or a menu is open, or another screen is shown.
func (a *app) rolloverWaits() bool {
	return a.editing != nil || a.titleEdit || a.propEdit >= 0 || a.supertagEdit != nil || a.calPick != nil || a.pal != nil || a.menuOpen || a.offNote()
}

// dayChanged: the journal shows another day than today.
func (a *app) dayChanged() bool {
	return len(a.days) > 0 && a.daysDate != a.clock().Format("2006-01-02")
}

// purgeIfPrivate drops what the organizer took from p once p is marked
// private, however that happened (an edit, a reload).
func (a *app) purgeIfPrivate(p *pageState) {
	if p != nil && p.doc != nil && privateBlock(p.doc.Pre()) {
		a.knowledge.moveSource(p.rel, "")
		delete(a.knowledge.pending, p)
	}
}

// pruneSources drops, at launch, what the organizer kept from files
// marked private, or deleted, while Grove was closed: every path it
// names, in its sources and in its undo history, read from disk (a day
// whose title another file took is still read). A file counts as
// deleted only when nothing is at its name (not even a link to a disk
// away), its folder lists other notes (a folder Grove has just made,
// holding at most its Getting started page, keeps everything) and no
// iCloud placeholder stands for it.
func (a *app) pruneSources() {
	k := &a.knowledge
	rels := map[string]bool{}
	for rel := range k.Sources {
		rels[rel] = true
	}
	for _, r := range k.History {
		rels[r.Page] = true
	}
	var drop []string
	for rel := range rels {
		path := filepath.Join(a.dir, filepath.FromSlash(rel))
		data, err := readHead(path, 64<<10) // a page's properties open it: its head is enough
		if err == nil {
			if privateBlock(core.ParseBytes(data).Pre()) {
				drop = append(drop, rel)
			}
			continue
		}
		if !os.IsNotExist(err) {
			continue
		}
		if _, err := os.Lstat(path); err == nil { // a link to somewhere away (an unplugged disk): not deleted
			continue
		}
		dir := filepath.Dir(path)
		entries, err := os.ReadDir(dir)
		if err != nil || !slices.ContainsFunc(entries, func(e os.DirEntry) bool {
			n := e.Name()
			return !e.IsDir() && strings.HasSuffix(strings.ToLower(n), ".md") && n != gettingStartedName+".md" && !strings.HasPrefix(n, ".")
		}) {
			continue // empty, or only what Grove writes into a folder it has just made
		}
		if _, err := os.Lstat(filepath.Join(dir, "."+filepath.Base(path)+".icloud")); err == nil {
			continue
		}
		drop = append(drop, rel)
	}
	k.moveSources(drop, "")
}

// readHead is at most n bytes from the start of the file at path, cut
// at the last whole line.
func readHead(path string, n int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, n)
	m, err := io.ReadFull(f, buf)
	if err == io.ErrUnexpectedEOF || err == io.EOF {
		return buf[:m], nil
	}
	if err != nil {
		return nil, err
	}
	if i := bytes.LastIndexByte(buf, '\n'); i >= 0 {
		return buf[:i+1], nil
	}
	return buf, nil
}

// place is where the note is: a page, zoomed or not, the block being
// edited and the caret, and the first row in view. Back and forward go
// between places.
type place struct {
	section, object string
	back            int // -1 or 1: not a place but a step back or forward (a.goTo)
	journal         bool
	supertags       bool
	pages           uint8 // pagesAll, pagesUntagged: a list of pages
	tagDetail       bool
	p               *pageState
	fp              *pageState // the page of focus: in the journal, any day
	zoom            []int
	focus           []int
	caret           int
	selectPrefix    int // select the starter title of a new tagged block
	top             int
}

func (a *app) here() place {
	defer a.use(&a.note)()
	if a.pageList == knowledgePage {
		return place{pages: knowledgePage, section: a.knowledge.section, object: a.knowledge.object}
	}
	if a.supertagDirectory {
		return place{supertags: true}
	}
	if a.pageList != 0 {
		return place{pages: a.pageList}
	}
	first, _ := a.list.Visible()
	return place{journal: a.journal, p: a.shown, tagDetail: a.supertagDetail, fp: a.cur, zoom: a.pathIn(a.shown, a.zoom), focus: a.pathIn(a.cur, a.editing), caret: a.caret, top: first}
}

// openPage opens p as following a link does: back comes here.
func (a *app) openPage(p *pageState) error {
	a.navigate(place{p: p})
	return nil
}

// navigate shows to, remembering where the note was for back.
func (a *app) navigate(to place) {
	defer a.use(&a.note)()
	if to.pages != knowledgePage && (to.supertags && a.supertagDirectory || to.pages != 0 && to.pages == a.pageList ||
		!to.supertags && !a.supertagDirectory && to.pages == a.pageList && to.tagDetail == a.supertagDetail && to.journal == a.journal &&
			(to.journal || to.p == a.shown) && to.zoom == nil && a.zoom == nil) {
		return
	}
	a.back = append(a.back, a.here())
	a.fwd = nil
	a.show(to)
}

func (a *app) goBack()    { a.stepHistory(&a.back, &a.fwd) }
func (a *app) goForward() { a.stepHistory(&a.fwd, &a.back) }

func (a *app) stepHistory(from, to *[]place) {
	if len(*from) == 0 {
		return
	}
	defer a.use(&a.note)()
	*to = append(*to, a.here())
	last := len(*from) - 1
	dest := (*from)[last]
	(*from)[last] = place{}
	*from = (*from)[:last]
	a.show(dest)
}

// show puts the note at to. Leaving a page saves what is not saved yet;
// opening one writes nothing.
func (a *app) show(to place) {
	a.dismissNavigation()
	defer a.use(&a.note)()
	a.finishSupertagEdit(true)
	a.supertagDirectory = to.supertags
	a.pageList = to.pages
	a.knowledge.section, a.knowledge.object = to.section, to.object
	a.supertagDetail = to.tagDetail
	if to.tagDetail {
		a.supertagNodes.ScrollTo(0, ui.Start)
		a.cardList.ScrollTo(0, ui.Start)
		a.supertagScroll.X = 0
	}
	if to.supertags || to.pages != 0 {
		a.flushEditing()
		a.stopEditing()
		a.selAnchor, a.selHead = nil, nil
		a.notice = ""
		return
	}
	if to.journal {
		a.daysKey = ""
		a.journalDays()
		to.p = a.days[0]
	}
	p := to.p
	if a.editing != nil {
		a.syncText(a.text)
		a.finishOutlineSupertags()
	}
	if a.shown != nil && a.shown != p {
		for q := range a.unsaved {
			a.save(q)
		}
	}
	if !to.tagDetail {
		if err := a.open(p); err != nil {
			a.notice = err.Error()
		}
	}
	if a.shown != p || a.journal != to.journal {
		a.kept = map[*core.Block]keptReference{}
		a.unlinkedOpen = false
		a.linkedClosed = nil
		a.titleEdit, a.titleDone = false, 0
		a.propEdit, a.propDone = -1, 0
	}
	a.shown, a.cur, a.journal = p, p, to.journal
	if !to.journal && !to.tagDetail {
		a.visit(p)
	}
	a.zoom, a.editing, a.selAnchor, a.selHead = nil, nil, nil, nil
	a.typing = false
	a.notice = ""
	if p.gone && !p.exists && !p.journal() { // from Recent, Back or a favorite: never a blank page that looks like the old one
		a.notice = fmt.Sprintf("%q was deleted. Writing here makes it again; Settings › Trash can restore it.", p.name)
	}
	a.zoom = p.doc.At(to.zoom)
	a.version++
	a.list.ScrollTo(to.top, ui.Start)
	fp := to.fp
	if fp == nil {
		fp = p
	}
	if b := fp.doc.At(to.focus); b != nil && to.focus != nil {
		a.edit(b, to.caret)
		a.selectPrefix = to.selectPrefix
	} else {
		a.outline.Focus()
	}
}

// open opens p's file, to save it and watch it, unless it is open. A
// file that changed since launch is read again.
func (a *app) open(p *pageState) error { return a.openStoreOf(p, true) }

// openQuiet is open for a page that is not shown or edited: what the
// view keeps for other pages' blocks (the one being edited) stays.
func (a *app) openQuiet(p *pageState) error { return a.openStoreOf(p, false) }

func (a *app) openStoreOf(p *pageState, forgetView bool) error {
	if p.st != nil {
		return nil
	}
	path := filepath.Join(a.dir, filepath.FromSlash(p.rel))
	if p.exists {
		if _, err := os.Stat(filepath.Dir(path)); err != nil {
			// Its folder gone (renamed, unmounted): the page as Grove has
			// it stays, and nothing is written until the folder is back.
			return fmt.Errorf("%s can't be opened: its folder can't be read (%w)", p.name, err)
		}
	}
	st, data, err := openStore(path)
	if err != nil {
		return err
	}
	p.st = st
	rel := p.rel
	st.keep = func(data []byte) (string, error) { return backup(a.dir, rel, data, time.Now()) }
	// A file read where the page had none (it appeared just now, or its
	// name is spelled another way, as macOS's é in two forms): the page
	// shows the file, never an empty outline that the first edit would
	// save over it.
	if (p.exists && data != nil && st.stamp != p.stamp || !p.exists && len(data) > 0) && !p.dirty { // a file gone since is no empty page
		p.doc = core.ParseBytes(data)
		a.purgeIfPrivate(p)
		if forgetView {
			a.forget()
		}
		a.forgetDefs()
		a.version++
		a.g.reindex(p)
	}
	if p.dirty && st.stamp != p.stamp && len(data) > 0 {
		// The edits were made on a version the file no longer holds (it
		// could not be read, or changed since): keep the file's first.
		bak, err := backup(a.dir, rel, data, time.Now())
		if err != nil {
			p.st = nil
			st.close()
			return fmt.Errorf("not saved: %s changed on disk and could not be backed up: %w", p.name, err)
		}
		a.notice = fmt.Sprintf("%s changed on disk while you had unsaved edits. Kept your edits; the disk version is in %s.", p.name, bak)
	}
	if data != nil && !p.exists {
		p.exists, p.gone = true, false
		a.g.filesGen++ // the page list and its counts gain it
	}
	return nil
}

// setDoc replaces p's document (undo, reload): every block is a new
// pointer, so the per-block maps start over.
func (a *app) setDoc(p *pageState, doc *core.Document) {
	a.forgetDefs()
	p.doc = doc
	a.forget()
	a.g.reindex(p)
}

// forget drops what the view keeps per block: after blocks are replaced.
func (a *app) forget() {
	a.ids = map[*core.Block]int{}
	a.refs = map[*core.Block]*ui.Ref{}
	for _, s := range a.sheets() {
		s.boxes = map[*core.Block]ui.Rect{}
		s.texts = map[*core.Block]ui.Rect{}
	}
	a.version++
}

// shutdown writes what is not saved yet and waits for it.
func (a *app) shutdown() error {
	a.knowledge.stop()
	a.chat.stop()
	a.finishSupertagEdit(true)
	if a.editing != nil {
		a.syncText(a.text)
		a.finishOutlineSupertags()
	}
	for _, p := range a.g.byName {
		if p.openErr != nil || p.st != nil && p.st.writeFailed() { // a failed save is tried again, not left behind
			p.dirty = true
			a.unsaved[p] = true
		}
	}
	for p := range a.unsaved {
		a.save(p)
	}
	for _, p := range a.g.byName {
		if p.st != nil {
			p.st.flush()
		}
	}
	// A save that failed while it waited is tried once more; one that
	// fails again leaves its page unsaved, and the error names it.
	return a.flushPages(true)
}

// closeAll stops every file's writer, after shutdown; it refuses, and
// stops nothing, while a page can't be saved.
func (a *app) closeAll() error {
	if err := a.shutdown(); err != nil {
		return err
	}
	for _, p := range a.g.byName {
		if p.st != nil {
			p.st.close()
			p.st = nil
		}
	}
	return nil
}

// pruneBlockMaps lets go of what the view keeps for blocks that no page
// holds any more (deleted by an edit), once ids has doubled since it last
// looked: a long session of writing and deleting stays bounded.
func (a *app) pruneBlockMaps() {
	if len(a.ids) < max(a.pruneAt, 1024) {
		return
	}
	live := make(map[*core.Block]bool, len(a.ids))
	for _, p := range a.g.byName {
		walk(p.doc.Blocks, func(b *core.Block) {
			if _, ok := a.ids[b]; ok {
				live[b] = true
			}
		})
	}
	gone := func(b *core.Block) bool { return !live[b] }
	maps.DeleteFunc(a.ids, func(b *core.Block, _ int) bool { return gone(b) })
	maps.DeleteFunc(a.knowledge.stamps, func(b *core.Block, _ string) bool { return gone(b) })
	maps.DeleteFunc(a.refs, func(b *core.Block, _ *ui.Ref) bool { return gone(b) })
	for _, s := range a.sheets() {
		maps.DeleteFunc(s.boxes, func(b *core.Block, _ ui.Rect) bool { return gone(b) })
		maps.DeleteFunc(s.texts, func(b *core.Block, _ ui.Rect) bool { return gone(b) })
	}
	a.pruneAt = 2 * len(a.ids)
}

func (a *app) id(b *core.Block) int {
	if id, ok := a.ids[b]; ok {
		return id
	}
	a.nextID++
	a.ids[b] = a.nextID
	return a.nextID
}

func (a *app) ref(b *core.Block) *ui.Ref {
	r := a.refs[b]
	if r == nil {
		r = new(ui.Ref)
		a.refs[b] = r
	}
	return r
}

// flatten lists the visible rows: the outline, or the zoomed block and
// what is under it, without the pre-block and without the children of
// collapsed blocks.
func (a *app) flatten() {
	if a.rowsVersion == a.version && a.rowsGraph == a.g.gen && a.rows != nil &&
		(a.zoom == nil || a.rowsEdits == a.edits) {
		return
	}
	a.rowsVersion = a.version
	a.rowsEdits = a.edits
	a.rows = a.rows[:0]
	a.items = a.items[:0]
	a.rowOf = make(map[*core.Block]int, len(a.rowOf))
	var pg *pageState
	inRefs, unlinked := false, false
	var parentBlock *core.Block
	var carried []row
	if a.sheet == &a.note {
		day := a.shown
		if a.journal && len(a.days) != 0 {
			day = a.days[0]
		}
		if carried = a.dailyCarry(day); len(carried) != 0 {
			parentBlock = dailyParent(day)
		}
	}
	carryRoots := make(map[*core.Block]bool, len(carried))
	for _, r := range carried {
		carryRoots[r.b] = true
	}
	guides := func(prefix []uint8, depth int, last bool) (own, desc []uint8) {
		if depth == 0 {
			return prefix, prefix
		}
		own = append(append([]uint8(nil), prefix...), pick(last, guideEnd, guideFull))
		desc = append(append([]uint8(nil), prefix...), pick(last, guideNone, guideFull))
		return own, desc
	}
	var project func(r row, depth int, prefix []uint8, last bool)
	project = func(r row, depth int, prefix []uint8, last bool) {
		children := make([]*core.Block, 0, len(r.b.Children))
		for _, b := range r.b.Children {
			if !b.Pre && !carryRoots[b] {
				children = append(children, b)
			}
		}
		own, desc := guides(prefix, depth, last)
		r.depth, r.guides = depth, own
		r.noteLink = a.isSupertagNote(r.b)
		r.open = len(children) != 0 && !r.b.Collapsed && !r.noteLink
		a.items = append(a.items, item{kind: itemProjection, projection: r})
		if r.open {
			for i, b := range children {
				project(row{b: b, p: r.p, ref: true, projected: true}, depth+1, desc, i == len(children)-1)
			}
		}
	}
	var walk func(bs []*core.Block, parent *core.Block, depth int, prefix []uint8)
	var zoomFields map[*core.Block]string
	appendQuery := func(block *core.Block, q supertagQuery, entries []taggedBlock, depth int) {
		if !q.valid {
			a.items = append(a.items, item{kind: itemQueryError, query: block, projection: row{depth: depth}})
			return
		}
		if _, unknown := a.checkView(q.tag, q.view(), false); unknown != "" { // a sort or group on no field of the tag
			a.items = append(a.items, item{kind: itemQueryError, query: block, label: "No field " + unknown + " on #" + a.g.supertagName(q.tag),
				projection: row{depth: depth}})
			return
		}
		if len(entries) == 0 {
			a.items = append(a.items, item{kind: itemQueryEmpty, query: block, projection: row{depth: depth}})
		} else {
			a.items = append(a.items, item{kind: itemQueryHead, p: pg, query: block, projection: row{depth: depth}})
		}
		under := a.queryUnder[:0] // the query's own descendants: shown already, as originals
		if len(entries) > 0 {
			var add func([]*core.Block) // only what the outline shows
			add = func(bs []*core.Block) {
				for _, b := range bs {
					under = append(under, b)
					if !b.Collapsed && !a.isSupertagNote(b) {
						add(b.Children)
					}
				}
			}
			if !block.Collapsed {
				add(block.Children)
			}
			a.queryUnder = under
		}
		shown := make([]taggedBlock, 0, len(entries))
		for _, entry := range entries {
			if entry.p == pg && slices.Contains(under, entry.b) {
				continue
			}
			shown = append(shown, entry)
		}
		shown, groups := a.arrange(q.tag, shown, q.view())
		k := 0
		for i, entry := range shown {
			for ; k < len(groups) && groups[k].start == i; k++ {
				a.items = append(a.items, item{kind: itemQueryGroup, p: pg, query: block, row: groups[k].count,
					label: groups[k].label, group: groups[k].id, projection: row{depth: depth}})
			}
			a.items = append(a.items, a.queryResultItem(block, entry, depth))
		}
	}
	walk = func(bs []*core.Block, parent *core.Block, depth int, prefix []uint8) {
		hasCarry := parent != nil && parent == parentBlock
		for i, b := range bs {
			if _, dup := a.rowOf[b]; b.Pre || dup {
				continue
			}
			own, desc := guides(prefix, depth, i == len(bs)-1 && !hasCarry)
			carryParent := b == parentBlock
			query, branch := parseSupertagQuery(b.Content)
			noteLink := !carryParent && a.isSupertagNote(b)
			open := (len(b.Children) > 0 || carryParent || branch) && !b.Collapsed && !noteLink
			a.rowOf[b] = len(a.rows)
			a.items = append(a.items, item{kind: itemRow, p: pg, row: len(a.rows)})
			a.rows = append(a.rows, row{b: b, depth: depth, parent: parent, guides: own, open: open, p: pg, ref: inRefs, unlinked: unlinked, zoomField: zoomFields[b], noteLink: noteLink,
				afterFields: i > 0 && zoomFields[bs[i-1]] != "" && zoomFields[b] == "",
				carryParent: carryParent, queryBranch: branch})
			if open {
				walk(b.Children, b, depth+1, desc)
				if branch {
					appendQuery(b, query, a.querySupertags(query), depth+1)
				}
			}
		}
		if hasCarry {
			for i, r := range carried {
				project(r, depth, prefix, i == len(carried)-1)
			}
		}
	}
	page := func(p *pageState, bs []*core.Block) {
		pg = p
		n := len(a.rows)
		walk(bs, nil, 0, nil)
		if len(a.rows) == n {
			a.items = append(a.items, item{kind: itemEmpty, p: p})
		}
	}
	switch {
	case a.zoom != nil: // the block as a title, its children as the outline
		a.items = append(a.items, item{kind: itemHeader, p: a.shown})
		pg = a.shown
		a.rowOf[a.zoom] = len(a.rows)
		a.items = append(a.items, item{kind: itemRow, p: pg, row: len(a.rows)})
		tagged := len(core.BlockTags(a.zoom)) > 0
		a.rows = append(a.rows, row{b: a.zoom, p: pg, title: true, taggedTitle: tagged})
		zoomFields = a.zoomFields(a.zoom)
		walk(a.zoom.Children, a.zoom, 0, nil) // a leaf: Enter in the title adds its first child
		if tagged && len(zoomFields) == len(a.zoom.Children) {
			a.items = append(a.items, item{kind: itemZoomEmpty, p: pg})
		}
		if query, branch := parseSupertagQuery(a.zoom.Content); branch {
			appendQuery(a.zoom, query, a.querySupertags(query), 0)
		}
	case a.journal:
		for _, d := range a.days {
			a.items = append(a.items, item{kind: itemDay, p: d})
			page(d, d.doc.Blocks)
		}
	default:
		a.items = append(a.items, item{kind: itemHeader, p: a.shown})
		page(a.shown, a.shown.doc.Blocks)
		inRefs = true
		a.references(a.shown, func(section int, g refGroup) {
			unlinked = section == 1
			a.items = append(a.items, item{kind: itemRefPage, p: g.p, row: section})
			pg = g.p
			walk(g.blocks, nil, 0, nil)
		})
	}
	a.rowsGraph = a.g.gen
}

// item is one entry of the note's list: the page's header (title and
// properties, or the breadcrumb), a day's heading in the journal, a row,
// or the invitation to write on a page with no blocks.
type item struct {
	kind       uint8
	p          *pageState
	row        int // itemRow: the index in a.rows; see the kinds
	projection row // an occurrence of a block on another page
	query      *core.Block
	label      string // itemQueryGroup: the group's value; itemQueryError: what is wrong, when not the syntax
	group      string // itemQueryGroup: the group's id (resultGroup)
}

const (
	itemHeader = iota
	itemProjection
	itemQueryResult
	itemQueryError
	itemQueryEmpty
	itemQueryHead  // a query's field column names, above its results
	itemQueryGroup // a group of a query's results: label, and row its count
	itemDay
	itemRow
	itemEmpty
	itemZoomEmpty
	itemRefs     // "3 linked references"; row is the count
	itemRefPage  // a page in the references; row is 0 linked, 1 unlinked
	itemUnlinked // "Unlinked references", opening them; row is the count
)

func pick[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

func (a *app) path(b *core.Block) []int { return a.pathIn(a.cur, b) }

func (a *app) pathIn(p *pageState, b *core.Block) []int {
	if b == nil || p == nil || p.doc == nil {
		return nil
	}
	return p.doc.PathOf(b)
}

func (a *app) current() snapshot {
	return snapshot{s: a.sheet, p: a.cur, doc: a.cur.doc, focus: a.path(a.editing), caret: a.caret, zoom: a.pathIn(a.shown, a.zoom)}
}

func (a *app) pushUndo() {
	s := a.current()
	s.doc = a.cur.doc.Clone()
	a.undo = append(a.undo, s)
	a.redo = nil
	a.trimUndo()
}

// trimUndo lets go of the oldest steps beyond maxUndo and undoBlocks.
func (a *app) trimUndo() {
	total, keep := 0, 0
	for i := len(a.undo) - 1; i >= 0; i-- {
		if a.undo[i].size == 0 {
			a.undo[i].size = countBlocks(a.undo[i].doc.Blocks)
		}
		total += a.undo[i].size
		if keep >= minUndo && (keep >= maxUndo || total > undoBlocks) {
			break
		}
		keep++
	}
	if drop := len(a.undo) - keep; drop > 0 {
		clear(a.undo[:drop]) // the copies go with the steps
		a.undo = append(a.undo[:0], a.undo[drop:]...)
	}
}

func countBlocks(bs []*core.Block) int {
	n := len(bs)
	for _, b := range bs {
		n += countBlocks(b.Children)
	}
	return n
}

// change runs fn, which changes a.cur.doc through core ops, as one step of
// undo. A change that leaves the file's bytes as they were (an indent with
// nothing above, a move at the edge) is no step and no save.
func (a *app) change(fn func() error) bool {
	a.typing = false
	a.pushUndo()
	before := a.undo[len(a.undo)-1].doc
	if err := fn(); err != nil {
		a.restore(a.undo[len(a.undo)-1])
		a.undo = a.undo[:len(a.undo)-1]
		a.notice = "That edit failed: " + err.Error()
		return false
	}
	if bytes.Equal(core.Serialize(before), core.Serialize(a.cur.doc)) {
		a.undo = a.undo[:len(a.undo)-1]
		return false
	}
	a.touch()
	return true
}

// do applies ops as one step of undo.
func (a *app) do(ops ...core.Op) bool {
	return a.change(func() error { return core.ApplyOps(a.cur.doc, ops) })
}

// touch marks the page changed: the rows are rebuilt and a save is due.
func (a *app) touch() {
	a.forgetDefs()
	a.version++
	a.markDirty(a.cur)
}

// markDirty makes a save of p due, after the save delay: at the next
// frame past it, or by the save timer, whichever comes first.
func (a *app) markDirty(p *pageState) {
	a.forgetDefs()
	p.dirty, p.changed = true, true
	a.unsaved[p] = true
	if a.post != nil {
		p.saveBy = time.Now().Add(saveDelay)
		a.armSave(saveDelay)
	}
}

// restore puts a snapshot back: its page's document, and where the
// caret was. A page not shown is opened first.
func (a *app) restore(s snapshot) {
	a.forgetDefs()
	if s.quiet {
		a.restoreQuiet(s)
		return
	}
	if !a.live(s.s) {
		s.s, s.zoom = &a.note, nil
	}
	defer a.use(s.s)()
	a.cur = s.p
	a.setDoc(s.p, s.doc)
	// Looked for after the page is put back: undoing a carried task's tick
	// on Today brings its row back there, and the note stays on Today.
	a.version++
	a.dailyTick()
	if !a.visible(s.p) {
		a.navigate(place{p: s.p})
		a.cur = s.p
	}
	a.zoom = a.shown.doc.At(s.zoom)
	a.selAnchor, a.selHead = nil, nil
	a.editing = nil
	if b := a.cur.doc.At(s.focus); b != nil {
		a.edit(b, s.caret)
	}
	a.typing = false
	a.markDirty(s.p)
}

// restoreQuiet puts back a quiet step's document. The view stays: each
// sheet showing the page keeps its zoom, and a block edited there its
// caret, found again by path in the document put back.
func (a *app) restoreQuiet(s snapshot) {
	type kept struct {
		s    *sheet
		zoom []int
	}
	var zooms []kept
	for _, sh := range a.sheets() {
		if sh.shown == s.p && sh.zoom != nil {
			zooms = append(zooms, kept{sh, s.p.doc.PathOf(sh.zoom)})
		}
	}
	var focus []int
	editing := a.editing != nil && a.cur == s.p
	if editing {
		focus = s.p.doc.PathOf(a.editing)
	}
	if a.selAnchor != nil && a.cur == s.p {
		a.selAnchor, a.selHead = nil, nil
	}
	a.setDoc(s.p, s.doc)
	for _, z := range zooms {
		z.s.zoom = s.doc.At(z.zoom)
	}
	if editing {
		a.editing = nil
		if b := s.doc.At(focus); b != nil {
			a.edit(b, a.caret)
		}
	} else if a.editing != nil { // on another page: the same block, its input given the keys again
		a.refocusEditor()
	}
	a.markDirty(s.p)
}

// visible reports whether p's blocks are in the note: the page shown or,
// in the journal, one of its days.
func (a *app) visible(p *pageState) bool {
	if a.sheet == &a.note && (a.pageList != 0 || a.supertagDirectory) {
		return false // a list of pages or tags: no outline shown
	}
	if p == a.shown {
		return true
	}
	if a.supertagDetail {
		return a.g.supertags[strings.ToLower(a.shown.name)][p] != ""
	}
	a.flatten()
	for _, r := range a.rows {
		if r.p == p {
			return true
		}
	}
	if day := a.shown; a.sheet == &a.note && day != nil {
		for _, r := range a.dailyCarry(day) { // a task Today carries from p
			if r.p == p {
				return true
			}
		}
	}
	if a.journal {
		for _, d := range a.days {
			if d == p {
				return true
			}
		}
	}
	return false
}

func (a *app) oppositeSnapshot(target snapshot) snapshot {
	if target.quiet {
		return snapshot{s: target.s, p: target.p, doc: target.p.doc, quiet: true}
	}
	if a.cur == target.p {
		return a.current()
	}
	return snapshot{s: target.s, p: target.p, doc: target.p.doc, zoom: target.zoom}
}

func (a *app) undoStep() {
	if len(a.undo) == 0 {
		a.undoRename()
		return
	}
	s := a.undo[len(a.undo)-1]
	a.undo = a.undo[:len(a.undo)-1]
	a.redo = append(a.redo, a.oppositeSnapshot(s))
	a.restore(s)
}

func (a *app) redoStep() {
	if len(a.redo) == 0 {
		return
	}
	s := a.redo[len(a.redo)-1]
	a.redo = a.redo[:len(a.redo)-1]
	a.undo = append(a.undo, a.oppositeSnapshot(s))
	a.restore(s)
}

// edit makes b the block being edited, with its caret at caret runes.
func (a *app) edit(b *core.Block, caret int) {
	if b == nil {
		return
	}
	if a.editing != b {
		a.finishOutlineSupertags()
		a.editTags = make(map[string]bool)
		supertagNames(b.Content, func(name string) { a.editTags[strings.ToLower(name)] = true })
		a.typing = false
	}
	caret = min(max(caret, 0), runeLen(b.Content))
	if p := a.pageOf(b); p != nil {
		a.cur = p
	}
	if a.cur != a.shown && !a.journal && a.kept[b].p == nil { // stays in the references while edited
		i, ok := a.rowOf[b]
		if !ok {
			i, ok = a.rowOf[a.editing]
		}
		a.kept[b] = keptReference{p: a.cur, unlinked: ok && a.rows[i].unlinked}
		a.version++
	}
	if a.editing != b { // a caret put inside a link opens no list: typing does
		a.ac, a.acShut = nil, b.Content
	}
	a.editing, a.editIn = b, a.sheet
	a.text = b.Content
	a.prevText = b.Content
	a.caretText = b.Content
	a.anchor, a.caret, a.wantCaret = caret, caret, caret
	a.wantAnchor = -1
	a.selectPrefix = 0
	a.selAnchor, a.selHead = nil, nil
	a.ref(b).Focus()
}

// stopEditing ends editing; the keyboard goes to the outline.
func (a *app) stopEditing() {
	a.finishOutlineSupertags()
	a.editing = nil
	a.typing = false
	a.outline.Focus()
}

// syncText makes the edited block's content the input's text: typing is a
// set_content op, one step of undo per run of typing in one block.
func (a *app) syncText(text string) {
	b := a.editing
	if b == nil || text == b.Content {
		return
	}
	if !a.typing {
		a.pushUndo()
		a.typing = true
	}
	wasNote := a.isSupertagNote(b)
	if err := core.ApplyOps(a.cur.doc, []core.Op{{Op: "set_content", At: a.path(b), Content: text}}); err != nil {
		a.notice = "That edit failed: " + err.Error()
		return
	}
	if wasNote != a.isSupertagNote(b) {
		a.version++
	}
	a.markDirty(a.cur)
}

// selection returns the chosen rows, lo to hi, when blocks are chosen.
func (a *app) selection() (lo, hi int, ok bool) {
	if a.selAnchor == nil || a.selIn != a.sheet {
		return 0, 0, false
	}
	a.flatten()
	i, ok1 := a.rowOf[a.selAnchor]
	j, ok2 := a.rowOf[a.selHead]
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	// A choice stays on one page: in the journal, the anchor's day.
	if a.rows[j].p != a.rows[i].p {
		for a.rows[j].p != a.rows[i].p {
			j += pick(j > i, -1, 1)
		}
		a.selHead = a.rows[j].b
	}
	return min(i, j), max(i, j), true
}

func (a *app) selected(i int) bool {
	lo, hi, ok := a.selection()
	return ok && i >= lo && i <= hi
}

// tops are the chosen blocks whose parent is not chosen too, in order:
// what a structural op on the selection moves (their children go along).
func (a *app) tops() []*core.Block {
	lo, hi, ok := a.selection()
	if !ok {
		return nil
	}
	var out []*core.Block
	for i := lo; i <= hi; i++ {
		r := a.rows[i]
		if p, ok := a.rowOf[r.parent]; r.parent != nil && ok && p >= lo && p <= hi {
			continue
		}
		out = append(out, r.b)
	}
	return out
}

// pageOf is the page a row's block is on; nil for a block not shown.
func (a *app) pageOf(b *core.Block) *pageState {
	a.flatten()
	if i, ok := a.rowOf[b]; ok {
		return a.rows[i].p
	}
	return nil
}

func (a *app) choose(anchor, head *core.Block) {
	if a.editing != nil {
		a.stopEditing()
	}
	if p := a.pageOf(anchor); p != nil {
		a.cur = p
	}
	a.selAnchor, a.selHead, a.selIn = anchor, head, a.sheet
	a.outline.Focus()
}

// --- Structural edits on the edited block -------------------------------

// caretFor returns the input's selection for the text a key came with.
// The key handler runs between frames, where the input's selection cannot
// be read: the last frame's is used, moved by however much was typed
// since (typing is at the caret).
func (a *app) caretFor(text string) (anchor, caret int) {
	if text == a.caretText {
		return a.anchor, a.caret
	}
	c := min(max(a.caret+runeLen(text)-runeLen(a.caretText), 0), runeLen(text))
	return c, c
}

func (a *app) onKey(k ui.TextKey) bool {
	b := a.editing
	if b == nil {
		return false
	}
	text := k.Text()
	anchor, caret := a.caretFor(text)
	a.caret = caret
	plain := anchor == caret
	n := runeLen(text)
	a.flatten()
	i, inView := a.rowOf[b]
	if !inView {
		return false
	}
	r := a.rows[i]
	if a.ac != nil && a.completionKey(k, text, caret) {
		return true
	}
	// The structural keys act on the block as typed so far.
	sync := func() { a.syncText(text) }
	cmd := ui.Cmd

	// The commands' keys (commands.go), as the user has them.
	if c := a.keyCommand(k.Mods, k.Key, scopeEdit, scopeBlock); c != nil {
		sync()
		if c.enabled == nil || c.enabled(a) {
			c.run(a, nil)
		}
		if a.editing == b && b.Content != text {
			k.SetText(b.Content)
		}
		return true
	}

	switch {
	case k.Key == ui.KeyEnter && k.Mods == 0 && inFence(text, caret):
		return false // a new line of the code, as the input types it: never a split through the fence
	case k.Key == ui.KeyEnter && k.Mods == 0:
		sync()
		if plain && caret == n {
			a.finishOutlineSupertags()
			if a.text != text {
				caret = a.caret
				k.SetText(a.text)
			}
			if b == a.zoom && len(core.BlockTags(b)) > 0 && len(a.zoomFields(b)) == len(b.Children) {
				a.startZoomNote(r.p)
				return true
			}
		}
		return a.enter(r, caret)
	case k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift):
		sync()
		a.moveLevel(r, caret, k.Mods == ui.Shift)
		return true
	case k.Key == ui.KeyBackspace && k.Mods == 0 && plain && caret == 0:
		if i == 0 || b == a.zoom || a.rows[i-1].p != a.rows[i].p || r.ref && r.parent == nil {
			return false
		}
		sync()
		target := a.rows[i-1].b
		at := runeLen(target.Content)
		if a.mergePrevious(b, target) {
			a.edit(target, at)
		}
		return true
	case k.Key == ui.KeyDelete && k.Mods == 0 && plain && caret == n:
		if i+1 >= len(a.rows) || a.rows[i+1].p != a.rows[i].p || a.rows[i+1].ref && a.rows[i+1].parent == nil {
			return false
		}
		sync()
		next := a.rows[i+1].b
		if a.mergePrevious(next, b) {
			a.text, a.caretText = b.Content, b.Content
			k.SetText(b.Content)
			a.edit(b, caret)
		}
		return true
	case k.Key == ui.KeyUp && (k.Mods == 0 || k.Mods == ui.Shift):
		if !a.onFirstRow(text, caret) {
			return false
		}
		sync()
		if k.Mods == ui.Shift {
			a.choose(b, b)
			return true
		}
		if i == 0 {
			return false
		}
		a.crossTo(a.rows[i-1], text, caret, true)
		return true
	case k.Key == ui.KeyDown && (k.Mods == 0 || k.Mods == ui.Shift):
		if !a.onLastRow(text, caret) {
			return false
		}
		sync()
		if k.Mods == ui.Shift {
			a.choose(b, b)
			return true
		}
		if i+1 >= len(a.rows) {
			return false
		}
		a.crossTo(a.rows[i+1], text, caret, false)
		return true
	case k.Key == ui.KeyLeft && k.Mods == 0 && plain && caret == 0 && i > 0:
		sync()
		p := a.rows[i-1].b
		a.edit(p, runeLen(p.Content))
		return true
	case k.Key == ui.KeyRight && k.Mods == 0 && plain && caret == n && i+1 < len(a.rows):
		sync()
		a.edit(a.rows[i+1].b, 0)
		return true
	case k.Key == ui.KeyEscape && k.Mods == 0:
		sync()
		a.choose(b, b)
		return true
	case k.Key == ui.KeyZ && (k.Mods == cmd || k.Mods == cmd|ui.Shift):
		sync()
		if k.Mods == cmd {
			a.undoStep()
		} else {
			a.redoStep()
		}
		return true
	}
	return false
}

func (a *app) mergePrevious(b, target *core.Block) bool {
	return a.change(func() error {
		return a.withNoteFolded(target, func() error {
			return core.ApplyOps(a.cur.doc, []core.Op{{Op: "merge_prev", At: a.path(b)}})
		})
	})
}

// enter is Enter in the edited block (Logseq's rules as far as known):
//   - an empty last child with no children outdents;
//   - at the start of a block with text, an empty block goes above and the
//     caret stays;
//   - otherwise the block splits at the caret and the caret goes to the new
//     block: the first child when the block shows children, else the next
//     sibling.
func (a *app) enter(r row, caret int) bool {
	b := r.b
	if b == a.zoom {
		return a.enterTitle(b, caret)
	}
	switch {
	case b.Content == "" && r.parent != nil && r.parent != a.zoom && len(b.Children) == 0 &&
		r.parent.Children[len(r.parent.Children)-1] == b:
		a.do(core.Op{Op: "outdent", At: a.path(b)})
		a.edit(b, 0)
	case caret == 0 && b.Content != "":
		a.do(core.Op{Op: "split", At: a.path(b), Offset: 0})
		a.edit(b, 0)
	default:
		p := a.path(b)
		zoomed := b == a.zoom && len(b.Children) == 0
		inlineNote := b != a.zoom && a.isSupertagNote(b)
		if !a.change(func() error {
			ops := []core.Op{{Op: "split", At: p, Offset: caret}}
			if zoomed { // the zoomed block's new block is its child
				q := append(append([]int(nil), p[:len(p)-1]...), p[len(p)-1]+1)
				ops = append(ops, core.Op{Op: "indent", At: q})
			}
			return a.withNoteFolded(b, func() error { return core.ApplyOps(a.cur.doc, ops) })
		}) {
			return true
		}
		var next *core.Block
		if len(b.Children) > 0 && (b == a.zoom || !b.Collapsed && !inlineNote) {
			next = b.Children[0]
		} else {
			next = a.cur.doc.At(append(append([]int(nil), p[:len(p)-1]...), p[len(p)-1]+1))
		}
		a.edit(next, 0)
	}
	return true
}

// enterTitle is Enter in the zoomed block's title: the text after the
// caret becomes its first child (an empty one at the title's start), and
// an empty title goes to its first child. Nothing lands beside the zoomed
// block, out of view, folded or not.
func (a *app) enterTitle(b *core.Block, caret int) bool {
	p := a.path(b)
	q := append(append([]int(nil), p[:len(p)-1]...), p[len(p)-1]+1)
	rs := []rune(b.Content)
	if len(rs) == 0 {
		if len(b.Children) == 0 {
			a.do(core.Op{Op: "paste", At: p, Content: "- "}, core.Op{Op: "indent", At: q})
		}
		if len(b.Children) > 0 {
			a.edit(b.Children[0], 0)
		}
		return true
	}
	off := caret
	if off <= 0 {
		off = len(rs)
	}
	if !a.change(func() error {
		ops := []core.Op{{Op: "split", At: p, Offset: off}}
		if len(b.Children) == 0 {
			ops = append(ops, core.Op{Op: "indent", At: q})
		}
		folded := b.Collapsed // shown open while zoomed: split puts the text under it
		b.Collapsed = false
		defer func() { b.Collapsed = folded }()
		return core.ApplyOps(a.cur.doc, ops)
	}) {
		return true
	}
	if len(b.Children) > 0 {
		a.edit(b.Children[0], 0)
	}
	return true
}

// move moves b up or down among its siblings (core's move_up/move_down,
// which go past the parent's edge into its neighbour), never out of the
// zoomed block.
func (a *app) move(b *core.Block, up bool) {
	if b == a.zoom {
		return
	}
	if a.zoom != nil {
		if p := a.parentOf(b); p == a.zoom {
			s := a.zoom.Children
			if up && s[0] == b || !up && s[len(s)-1] == b {
				return
			}
		}
	}
	p := a.path(b)
	if a.canMoveAcrossParent(p, up) {
		a.do(core.Op{Op: pick(up, "move_up", "move_down"), At: p})
	}
}

func (a *app) parentOf(b *core.Block) *core.Block {
	p := a.path(b)
	if len(p) < 2 {
		return nil
	}
	return a.cur.doc.At(p[:len(p)-1])
}

func (a *app) zoomTo(b *core.Block) {
	a.zoom = b
	a.version++
	a.list.ScrollTo(0, ui.Start)
}

func (a *app) zoomOut() {
	if a.zoom == nil {
		return
	}
	a.zoomBack(a.parentOf(a.zoom))
}

func (a *app) zoomBack(to *core.Block) {
	a.zoom = to
	a.version++
	if a.editing != nil && a.editIn == a.sheet {
		a.flatten()
		if _, visible := a.rowOf[a.editing]; !visible {
			a.syncText(a.text)
			a.stopEditing()
		}
	}
}

// --- The caret across blocks ---------------------------------------------

// rowStarts returns where the visual rows of logical line i of the edited
// block start, in runes from the line's start, as the input laid it out.
func (a *app) rowStarts(line int) []int {
	if rs := a.lines.Rows(line); len(rs) > 0 {
		return rs
	}
	return []int{0}
}

// lineOf returns the logical line holding caret, where it starts, and the
// caret's column in it.
func lineOf(text []rune, caret int) (line, start, col int) {
	caret = min(max(caret, 0), len(text))
	for i := 0; i < caret; i++ {
		if text[i] == '\n' {
			line++
			start = i + 1
		}
	}
	return line, start, caret - start
}

func visualRow(starts []int, col int) int {
	for k := len(starts) - 1; k >= 0; k-- {
		if col >= starts[k] {
			return k
		}
	}
	return 0
}

func (a *app) onFirstRow(text string, caret int) bool {
	line, _, col := lineOf([]rune(text), caret)
	return line == 0 && visualRow(a.rowStarts(0), col) == 0
}

func (a *app) onLastRow(text string, caret int) bool {
	line, _, col := lineOf([]rune(text), caret)
	starts := a.rowStarts(line)
	return line == strings.Count(text, "\n") && visualRow(starts, col) == len(starts)-1
}

// crossTo moves the caret from the edited block into the row above (up)
// or below, keeping its place on screen. Both blocks are laid out as the
// input draws them (MyGo's shaping: font fallback, bidi, ligatures and
// wrapping), and the caret lands at the grapheme nearest its x in the
// target's last row (up) or first (down), so right-to-left and mixed text
// keep it as left-to-right text does.
func (a *app) crossTo(t row, text string, caret int, up bool) {
	srcSize, srcWeight := tsBody.size, tsBody.weight
	srcW, srcLeft := a.textWidth(0), float32(0)
	if i, ok := a.rowOf[a.editing]; ok && i < len(a.rows) && a.rows[i].b == a.editing {
		r := a.rows[i]
		srcSize, srcWeight = a.editStyle(r)
		srcW, srcLeft = a.rowText(r)
	}
	src := shapeBlock(text, srcSize, srcWeight, srcW)
	rs := []rune(text)
	at := src.CaretAt(ui.TextCaretPosition{Index: utf16Len(rs[:min(max(caret, 0), len(rs))])})
	tw, tLeft := a.rowText(t)
	tSize, tWeight := a.editStyle(t)
	dst := shapeBlock(t.b.Content, tSize, tWeight, tw)
	target := []rune(t.b.Content)
	edge := ui.TextCaretPosition{} // the first row, going down
	if up {
		edge.Index = utf16Len(target) // the last, going up
	}
	row := dst.CaretAt(edge)
	x := at.X + srcLeft - tLeft
	got := dst.PositionAt(ui.Point{X: x, Y: row.Y + row.H/2})
	// The input puts the caret on the downstream side of an offset, always
	// (SetTextSelection takes no affinity): where text changes direction,
	// or a wrapped row ends, that side can be elsewhere on screen. So of
	// the hit and the grapheme edges either side of it, the one drawn
	// nearest x in the target's row is taken.
	best, bestD := -1, float32(0)
	for _, i := range []int{got.Index, dst.PreviousBoundary(got.Index), dst.NextBoundary(got.Index)} {
		c := dst.CaretAt(ui.TextCaretPosition{Index: i})
		if abs(c.Y-row.Y) > 0.5 {
			continue // another row: the end of a wrapped one is the next's start
		}
		if d := abs(c.X - x); best < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	if best < 0 {
		best = got.Index
	}
	k := runeAt(target, best)
	a.edit(t.b, k)
}

// editStyle is the size and weight a row's text is edited at (input).
func (a *app) editStyle(r row) (size float32, weight int) {
	size, _ = r.font()
	weight = tsBody.weight
	if r.b == a.zoom {
		weight = pick(len(core.BlockTags(r.b)) > 0, tsTitle.weight, tsH1.weight)
	} else if lv, _, _ := headingAt(r.b.Content); lv > 0 {
		weight = headingStyle(lv).weight
	}
	return size, weight
}

// rowText is the width a row's text wraps at while edited, and how far
// its text starts right of a top-level row's (rowView, titleRow).
func (a *app) rowText(r row) (width, left float32) {
	width, left = a.textWidth(r.depth), float32(24*r.depth)
	if r.title { // no arrow or bullet: the text starts at the gutter
		width += bulletW + bulletGap + float32(24*r.depth)
		left = -(bulletW + bulletGap)
	}
	return max(1, width-a.stampW(r)), left
}

// stampW is the room a wide journal's time stamp takes right of a
// top-level block (outlineRowView): its text wraps that much sooner.
func (a *app) stampW(r row) float32 {
	if !a.journal || r.depth != 0 || !a.knowledge.wide || r.ref || r.projected || r.title {
		return 0
	}
	stamp := a.knowledge.stamps[r.b]
	if stamp == "" && r.b.Content != "" && a.sheet == &a.note {
		stamp = a.clock().Format("3:04 PM") // the one input gives it once edited
	}
	if stamp == "" {
		return 0
	}
	st := tsCaption.w(400)
	var w float32
	for _, g := range ui.Shape(stamp, fontIn(uiFace, st.size, wt(st.weight))) {
		w = max(w, g.X+g.Advance)
	}
	return 8 + w + st.track*st.size*float32(runeLen(stamp)) // its left padding
}

// shapeBlock lays a block's Markdown out as the input draws it: at its
// weight, bold at 600 and markers at 500 (editRanges).
func shapeBlock(text string, size float32, base int, width float32) *ui.TextLayout {
	rs, ws := []rune(text), weightsAt(text, base)
	var spans []ui.Span
	for s := 0; s < len(rs); {
		e := s + 1
		for e < len(rs) && ws[e] == ws[s] {
			e++
		}
		spans = append(spans, ui.Span{Text: string(rs[s:e]), Weight: ws[s], Size: size, Font: textFace})
		s = e
	}
	if len(spans) == 0 {
		spans = []ui.Span{{Size: size, Font: textFace}}
	}
	return ui.ShapeRichText(spans, textFont(size, wt(base)), width)
}

// weightsAt is the weight (moved by wt) each rune of s is edited at, its
// plain text at base, as editRanges gives the input.
func weightsAt(s string, base int) []int {
	w := make([]int, runeLen(s))
	for i := range w {
		w[i] = base
	}
	for _, t := range tokenize(s) {
		weight := base
		if t.style&styleBold != 0 {
			weight = 600
		}
		switch t.kind {
		case tokPunct, tokPriority:
			weight = base
		case tokMarker:
			weight = 500
		}
		for i := t.start; i < t.end && i < len(w); i++ {
			w[i] = weight
		}
	}
	for i := range w {
		w[i] = wt(w[i])
	}
	return w
}

func utf16Len(rs []rune) int {
	n := 0
	for _, r := range rs {
		n += utf16.RuneLen(r)
	}
	return n
}

// runeAt is the rune offset of the UTF-16 offset u in rs.
func runeAt(rs []rune, u int) int {
	n := 0
	for i, r := range rs {
		if n >= u {
			return i
		}
		n += utf16.RuneLen(r)
	}
	return len(rs)
}

func indexRune(rs []rune, r rune) int {
	for i, c := range rs {
		if c == r {
			return i
		}
	}
	return -1
}

func abs(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// textWidth is the width of a block's text at depth while it is edited:
// the outline's width less the row's indent, arrow, bullet and margins
// (see rowView).
// Before the first layout (noteW unknown) it is unbounded; once space
// runs out it is 1, never more: a deep row has no room to give.
func (a *app) textWidth(depth int) float32 {
	if a.noteW <= 0 {
		return 1e9
	}
	return max(1, a.noteW-2*a.gut-float32(bulletW+bulletGap+24*depth))
}

// weightsOf gives the weight each rune of a block's Markdown is drawn at
// while it is edited (editRanges).
func weightsOf(s string) []int {
	w := make([]int, runeLen(s))
	for i := range w {
		w[i] = 400
	}
	for _, t := range tokenize(s) {
		weight := 400
		if t.style&styleBold != 0 && t.kind != tokPunct {
			weight = 600
		}
		switch t.kind {
		case tokLink, tokTag, tokMarker:
			weight = max(weight, 500)
		case tokPriority:
			weight = 400
		}
		for i := t.start; i < t.end && i < len(w); i++ {
			w[i] = weight
		}
	}
	for i := range w {
		w[i] = wt(w[i])
	}
	return w
}

// advances returns the x of every caret position in rs (len(rs)+1 of
// them), shaping each run of one weight in Paper Mono at size, with the
// chosen options.
func advances(rs []rune, weights []int, size float32) []float32 {
	xs := make([]float32, len(rs)+1)
	var base float32
	for s := 0; s < len(rs); {
		e := s + 1
		for e < len(rs) && weights[e] == weights[s] {
			e++
		}
		glyphs := ui.Shape(string(rs[s:e]), textFont(size, weights[s]))
		var width float32
		for _, g := range glyphs {
			for k := 0; k < max(g.Runes, 1) && s+g.Cluster+k < e; k++ {
				xs[s+g.Cluster+k] = base + g.X
			}
			width = max(width, g.X+g.Advance)
		}
		base += width
		s = e
	}
	xs[len(rs)] = base
	// positions inside a ligature or lost by shaping keep the x before them
	for i := 1; i < len(rs); i++ {
		if xs[i] < xs[i-1] {
			xs[i] = xs[i-1]
		}
	}
	return xs
}

// wrapRows breaks a line whose caret positions are at xs into rows no
// wider than width, at spaces where it can: where each row starts.
func wrapRows(rs []rune, xs []float32, width float32) []int {
	starts := []int{0}
	start, space := 0, -1
	for i := 0; i < len(rs); i++ {
		if rs[i] == ' ' {
			space = i
		}
		if xs[i+1]-xs[start] > width && i > start {
			next := i
			if space >= start {
				next = space + 1
			}
			if next <= start {
				next = i
			}
			starts = append(starts, next)
			start, space = next, -1
		}
	}
	return starts
}

// --- Clipboard ----------------------------------------------------------

// isOutline reports whether pasted text is an outline (it has a "- "
// bullet line), which pastes as blocks; other text pastes into the block.
func isOutline(s string) bool {
	for _, ln := range strings.Split(s, "\n") {
		t := strings.TrimLeft(strings.TrimSuffix(ln, "\r"), " \t")
		if t == "-" || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "-\t") {
			return true
		}
	}
	return false
}

// onPaste pastes an outline after the edited block as its siblings (in
// place of it when it is empty), and edits the end of the last block
// pasted.
func (a *app) onPaste(text string) bool {
	b := a.editing
	if b == nil || !isOutline(text) {
		return false
	}
	return a.pasteAfter(b, text, b.Content == "" && len(b.Children) == 0)
}

func (a *app) pasteAfter(b *core.Block, text string, replace bool) bool {
	if b == a.zoom {
		return a.pasteUnder(b, text)
	}
	p := a.path(b)
	count := 0
	if !a.change(func() error {
		before := len(a.siblings(p))
		ops := []core.Op{{Op: "paste", At: p, Content: text}}
		if err := core.ApplyOps(a.cur.doc, ops); err != nil {
			return err
		}
		count = len(a.siblings(p)) - before
		if replace {
			return core.ApplyOps(a.cur.doc, []core.Op{{Op: "delete", At: p}})
		}
		return nil
	}) {
		return true
	}
	last := p[len(p)-1] + count
	if replace {
		last--
	}
	q := append(append([]int(nil), p[:len(p)-1]...), last)
	if lb := a.cur.doc.At(q); lb != nil {
		for len(lb.Children) > 0 && !lb.Collapsed && !a.isSupertagNote(lb) {
			lb = lb.Children[len(lb.Children)-1]
		}
		a.edit(lb, runeLen(lb.Content))
	}
	return true
}

// pasteUnder pastes an outline into the zoomed block's title: as its
// last children, shown, never beside it out of view; the title stays.
func (a *app) pasteUnder(b *core.Block, text string) bool {
	p := a.path(b)
	q := append(append([]int(nil), p[:len(p)-1]...), p[len(p)-1]+1)
	if !a.change(func() error {
		before := len(a.siblings(p))
		if err := core.ApplyOps(a.cur.doc, []core.Op{{Op: "paste", At: p, Content: text}}); err != nil {
			return err
		}
		folded := b.Collapsed
		b.Collapsed = false
		defer func() { b.Collapsed = folded }()
		for range len(a.siblings(p)) - before {
			if err := core.ApplyOps(a.cur.doc, []core.Op{{Op: "indent", At: q}}); err != nil {
				return err
			}
		}
		return nil
	}) {
		return true
	}
	if n := len(b.Children); n > 0 {
		lb := b.Children[n-1]
		for len(lb.Children) > 0 && !lb.Collapsed && !a.isSupertagNote(lb) {
			lb = lb.Children[len(lb.Children)-1]
		}
		a.edit(lb, runeLen(lb.Content))
	}
	return true
}

func (a *app) siblings(p []int) []*core.Block {
	if len(p) <= 1 {
		return a.cur.doc.Blocks
	}
	if parent := a.cur.doc.At(p[:len(p)-1]); parent != nil {
		return parent.Children
	}
	return nil
}

// --- Several blocks chosen ----------------------------------------------

func (a *app) deleteChosen() {
	tops := a.tops()
	if len(tops) == 0 {
		return
	}
	lo, _, _ := a.selection()
	var ops []core.Op
	for i := len(tops) - 1; i >= 0; i-- { // later first: earlier paths hold
		ops = append(ops, core.Op{Op: "delete", At: a.path(tops[i])})
	}
	if a.zoom != nil && tops[0] == a.zoom {
		a.zoom = a.parentOf(a.zoom)
	}
	a.selAnchor, a.selHead = nil, nil
	a.do(ops...)
	a.flatten()
	if len(a.rows) > 0 {
		b := a.rows[max(lo-1, 0)].b
		a.choose(b, b)
	}
}

// indentChosen indents the chosen blocks under the block above the first,
// in order; nothing moves when the first has no sibling above it.
func (a *app) indentChosen() {
	tops := a.tops()
	if len(tops) == 0 || tops[0] == a.zoom {
		return
	}
	if !a.canIndent(a.path(tops[0])) {
		return
	}
	a.change(func() error {
		for _, b := range tops {
			if err := core.ApplyOps(a.cur.doc, []core.Op{{Op: "indent", At: a.path(b)}}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a *app) canIndent(p []int) bool {
	if len(p) == 0 || p[len(p)-1] == 0 {
		return false
	}
	prev := a.siblings(p)[p[len(p)-1]-1]
	return !prev.Pre && a.canMoveInto(prev)
}

func (a *app) canMoveAcrossParent(p []int, up bool) bool {
	if len(p) < 2 {
		return true
	}
	at := p[len(p)-1]
	if at != pick(up, 0, len(a.siblings(p))-1) {
		return true
	}
	parent := p[:len(p)-1]
	neighbors := a.siblings(parent)
	next := parent[len(parent)-1] + pick(up, -1, 1)
	return next < 0 || next >= len(neighbors) || a.canMoveInto(neighbors[next])
}

func (a *app) canMoveInto(parent *core.Block) bool {
	if parent != a.zoom && a.isSupertagNote(parent) {
		a.notice = "Open the note to move blocks inside it."
		return false
	}
	return true
}

// outdentChosen outdents them, last first, so they land after their old
// parent in their order (each block's later siblings become its children,
// as one block's outdent does).
func (a *app) outdentChosen() {
	tops := a.tops()
	a.change(func() error {
		for i := len(tops) - 1; i >= 0; i-- {
			p := a.path(tops[i])
			if len(p) < 2 || a.cur.doc.At(p[:len(p)-1]) == a.zoom {
				continue
			}
			if err := core.ApplyOps(a.cur.doc, []core.Op{{Op: "outdent", At: p}}); err != nil {
				return err
			}
		}
		return nil
	})
}

// moveChosen moves the chosen blocks up or down together, when they are
// siblings.
func (a *app) moveChosen(up bool) {
	tops := a.tops()
	if len(tops) == 0 {
		return
	}
	parent := a.parentOf(tops[0])
	for _, b := range tops {
		if a.parentOf(b) != parent || b == a.zoom {
			return
		}
	}
	sib := a.siblings(a.path(tops[0]))
	if parent == a.zoom && a.zoom != nil && (up && sib[0] == tops[0] || !up && sib[len(sib)-1] == tops[len(tops)-1]) {
		return
	}
	if !a.canMoveAcrossParent(a.path(pick(up, tops[0], tops[len(tops)-1])), up) {
		return
	}
	a.change(func() error {
		for k := range tops {
			b := tops[k]
			if !up {
				b = tops[len(tops)-1-k]
			}
			if err := core.ApplyOps(a.cur.doc, []core.Op{{Op: pick(up, "move_up", "move_down"), At: a.path(b)}}); err != nil {
				return err
			}
		}
		return nil
	})
}

// chosenMarkdown is the chosen blocks as an indented Markdown outline.
func (a *app) chosenMarkdown() string { return core.Markdown(a.tops()) }

// selectionKeys handles the keys while blocks are chosen; el is the
// outline, which has the keyboard then.
func (a *app) selectionKeys(c *ui.Context, el ui.Element) {
	lo, hi, ok := a.selection()
	cmd := ui.Cmd
	if ok {
		for i := range commands {
			bc := &commands[i]
			if bc.fixed || bc.scope != scopeBlock {
				continue
			}
			if k := a.binding(bc.id); !k.zero() && el.Shortcut(k.mods, k.key) {
				bc.run(a, c)
				return
			}
		}
	}
	switch {
	case !ok:
		if el.Shortcut(cmd, ui.KeyZ) {
			a.undoStep()
		} else if el.Shortcut(cmd|ui.Shift, ui.KeyZ) {
			a.redoStep()
		}
		return
	case el.Shortcut(ui.Shift, ui.KeyUp):
		if i := a.rowOf[a.selHead]; i > 0 {
			a.selHead = a.rows[i-1].b
		}
	case el.Shortcut(ui.Shift, ui.KeyDown):
		if i := a.rowOf[a.selHead]; i+1 < len(a.rows) {
			a.selHead = a.rows[i+1].b
		}
	case el.Shortcut(0, ui.KeyUp):
		b := a.rows[max(lo-1, 0)].b
		a.choose(b, b)
	case el.Shortcut(0, ui.KeyDown):
		b := a.rows[min(hi+1, len(a.rows)-1)].b
		a.choose(b, b)
	case el.Shortcut(0, ui.KeyBackspace), el.Shortcut(0, ui.KeyDelete):
		a.deleteChosen()
	case el.Shortcut(0, ui.KeyTab):
		a.indentChosen()
	case el.Shortcut(ui.Shift, ui.KeyTab):
		a.outdentChosen()
	case el.Shortcut(cmd, ui.KeyC):
		c.WriteClipboard(a.chosenMarkdown())
	case el.Shortcut(cmd, ui.KeyX):
		c.WriteClipboard(a.chosenMarkdown())
		a.deleteChosen()
	case el.Shortcut(cmd, ui.KeyV):
		if text := c.ReadClipboard(); text != "" {
			tops := a.tops()
			a.pasteAfter(tops[len(tops)-1], text, false)
		}
	case el.Shortcut(0, ui.KeyEscape):
		a.selAnchor, a.selHead = nil, nil
	case el.Shortcut(0, ui.KeyEnter):
		b := a.selHead
		a.edit(b, runeLen(b.Content))
	case el.Shortcut(cmd, ui.KeyZ):
		a.undoStep()
	case el.Shortcut(cmd|ui.Shift, ui.KeyZ):
		a.redoStep()
	}
}

// --- Saving and the disk -----------------------------------------------

// save serializes p and queues it to be written, if it changed, and
// brings the index up to date with it. A page with no file gets one.
func (a *app) save(p *pageState) {
	if a.cur == p && a.editing != nil {
		a.finishTypeHashtags()
	}
	delete(a.unsaved, p)
	if !p.dirty {
		return
	}
	p.openErr = a.open(p)
	if p.openErr != nil {
		a.failedPage = p
		return
	}
	p.st.save(core.Serialize(p.doc))
	a.purgeIfPrivate(p)
	if k := &a.knowledge; k.running == p { // written in while being organized: that run would be thrown away, so it stops now
		k.stop()
		if !k.Automatic { // automatic organizing tries again after a pause
			k.problem = "This page changed during organization. Try again."
		}
	}
	if a.knowledge.Automatic && !onIOS && !privateBlock(p.doc.Pre()) {
		a.knowledge.pending[p] = a.now.Add(organizePause)
	}
	p.dirty, p.changed = false, false
	if !p.exists {
		p.exists, p.gone = true, false
		a.g.filesGen++
	}
	a.g.reindex(p)
}

// armSave starts the save timer unless it is pending. Later keystrokes
// leave it alone: when it fires, saveTick saves what is due and starts it
// again for the rest, so typing costs no timer work. The timer's own
// goroutine touches nothing of the app: it hands saveTick to the UI
// thread with post, where all of the model lives, so no lock is needed.
func (a *app) armSave(d time.Duration) {
	if a.saveArmed || a.post == nil {
		return
	}
	a.saveArmed = true
	post := a.post
	time.AfterFunc(d, func() { post(a.saveTick) })
}

// saveTick, on the UI thread from the save timer, saves the pages whose
// delay has passed and starts the timer for the next. Run inside a
// frame's build (a nested event loop), it waits a little instead.
func (a *app) saveTick() {
	a.saveArmed = false
	if a.building {
		a.armSave(20 * time.Millisecond)
		return
	}
	now := time.Now()
	var next time.Duration
	for p := range a.unsaved {
		if !now.Before(p.saveBy) {
			a.save(p)
		} else if d := p.saveBy.Sub(now); next == 0 || d < next {
			next = d
		}
	}
	if next > 0 {
		a.armSave(next)
	}
}

// flushNow writes every edit at once, for the window closing, the app
// quitting or going to the background, and the window hiding: a collapse
// still animating is applied, the edited block's text synced and every
// unsaved page written, and the writes waited for. Inside a frame's build
// it leaves the work to the save timer, due at once.
func (a *app) flushNow() error {
	if a.building {
		a.armSave(0)
		return nil
	}
	if a.toggle != nil {
		a.runToggle(a.toggle.at)
	}
	a.finishSupertagEdit(true)
	return a.flushPages(true)
}

// unsavedOnClose is flushNow before the window closes or Grove quits: a
// page that can't be saved stops it, and the notice says which.
//
// A save that keeps failing (a read-only file, a full or unplugged disk)
// must not keep Grove open for good: asked again within ten seconds,
// Grove writes the unsaved pages into a folder of its own and closes.
func (a *app) unsavedOnClose() bool {
	if a.recovered != "" { // kept already: OnBeforeQuit then OnClose both ask
		return false
	}
	now := time.Now()
	if a.upd != nil && a.upd.view().phase == updInstalling {
		// Quitting now would leave the update's disk image mounted; a
		// second quit within 10 s goes anyway, should the install hang.
		if a.installQuitAt.IsZero() || now.Sub(a.installQuitAt) > 10*time.Second {
			a.installQuitAt = now
			a.notice = installingNotice
			return true
		}
	}
	err := a.flushNow()
	if err == nil {
		return false
	}
	if a.quitAsked.IsZero() || now.Sub(a.quitAsked) > 10*time.Second {
		a.quitAsked = now
		a.notice = "Not closed: " + err.Error() + ". Close again to keep the unsaved changes in a recovery folder."
		return true
	}
	dir, rerr := a.recoverUnsaved(now)
	if rerr != nil {
		a.notice = "Not closed: could not keep the unsaved changes (" + rerr.Error() + ")."
		return true
	}
	a.recovered = dir
	return false
}

// keepUnsavedAtSessionEnd writes pages that cannot be saved into a
// recovery folder when the Mac logs out or restarts: Grove cannot refuse.
func (a *app) keepUnsavedAtSessionEnd() {
	if a.recovered != "" || a.flushNow() == nil {
		return
	}
	if dir, err := a.recoverUnsaved(time.Now()); err == nil {
		a.recovered = dir
	}
}

// freshDir makes a new folder named name in parent, or "name 2", "name 3"…
// when one is there already: a recovery never writes into an earlier one.
func freshDir(parent, name string) (string, error) {
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	for i := 1; ; i++ {
		dir := filepath.Join(parent, name)
		if i > 1 {
			dir = filepath.Join(parent, fmt.Sprintf("%s %d", name, i))
		}
		err := os.Mkdir(dir, 0o755)
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, fs.ErrExist) || i > 999 {
			return "", err
		}
	}
}

// recoverUnsaved writes every page whose save failed into a folder of its
// own under Grove's settings folder, as the Markdown Grove would have saved.
func (a *app) recoverUnsaved(now time.Time) (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir, err := freshDir(filepath.Join(cfg, "Grove", "Recovered"), now.Format("2006-01-02 150405"))
	if err != nil {
		return "", err
	}
	kept := 0
	for _, p := range a.g.byName {
		failed := p.openErr != nil || p.st != nil && p.st.lastWriteError() != nil
		if p.doc == nil || !failed {
			continue
		}
		if err := keepRecovered(dir, p.rel, p.name, core.Serialize(p.doc)); err != nil {
			return "", err
		}
		kept++
	}
	if kept == 0 {
		os.Remove(dir)
		return "", errors.New("no page to keep")
	}
	// Named at the next launch: Grove is gone before a notice could show.
	// Each recovery adds a line, so none goes unmentioned.
	if f, err := os.OpenFile(filepath.Join(cfg, "Grove", "Recovered", "unseen"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintln(f, dir)
		f.Close()
	}
	return dir, nil
}

// keepRecovered writes one page's text into the recovery folder dir, at
// rel, or, when no file can have that name or one is there already
// (another page's, a name that differs in case alone), at a numbered
// short one, named in names.txt with the page it is. Every file is made
// new: one page never writes over another's.
func keepRecovered(dir, rel, name string, data []byte) error {
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	base := strings.TrimSuffix(filepath.Base(path), ".md")
	short := shortName(base, maxRecoveredName-16)
	for i := 0; i <= 1000; i++ {
		try := path
		if i > 0 || len(filepath.Base(path)) > maxRecoveredName {
			try = filepath.Join(filepath.Dir(path), fmt.Sprintf("%s (%d).md", short, max(i, 1)))
		}
		f, err := os.OpenFile(try, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil || try == path {
			return err
		}
		names, err := os.OpenFile(filepath.Join(dir, "names.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		r, _ := filepath.Rel(dir, try)
		_, err = fmt.Fprintf(names, "%s is the page %s\n", filepath.ToSlash(r), name)
		if cerr := names.Close(); err == nil {
			err = cerr
		}
		return err
	}
	return fmt.Errorf("no free name for %s in %s", name, dir)
}

// maxRecoveredName is the longest file name a recovery writes, in bytes:
// under every disk's 255.
const maxRecoveredName = 200

// shortName is name cut to at most n bytes, at a character's end.
func shortName(name string, n int) string {
	if len(name) <= n {
		return name
	}
	for n > 0 && !utf8.RuneStart(name[n]) {
		n--
	}
	return name[:n]
}

// recoveredNotice names the folder unsaved pages were kept in when Grove
// last quit, once.
func recoveredNotice() string {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	mark := filepath.Join(cfg, "Grove", "Recovered", "unseen")
	dir, err := os.ReadFile(mark)
	if err != nil {
		return ""
	}
	os.Remove(mark)
	var dirs []string
	for _, d := range strings.Split(string(dir), "\n") {
		if d = strings.TrimSpace(d); d != "" {
			dirs = append(dirs, d)
		}
	}
	if len(dirs) == 0 {
		return ""
	}
	where := dirs[len(dirs)-1]
	if len(dirs) > 1 {
		where = strings.Join(dirs[:len(dirs)-1], ", ") + " and " + where
	}
	return "Grove quit with changes it could not save; they are in " + where + "."
}

// saveDue saves the pages whose save delay has passed, and asks for a
// frame when the next one is due.
func (a *app) saveDue(c *ui.Context, now time.Time) {
	for p := range a.unsaved {
		if p.changed {
			p.saveAt = now.Add(saveDelay)
			p.changed = false
		}
		if !now.Before(p.saveAt) {
			a.save(p)
		} else {
			c.After(p.saveAt.Sub(now))
		}
	}
}

// The hardware Tab key and the touch toolbar use the same outline operations.
func (a *app) moveLevel(r row, caret int, out bool) {
	b := a.editing
	if !out {
		p := a.path(b)
		if b != a.zoom && a.canIndent(p) {
			a.do(core.Op{Op: "indent", At: p})
		}
	} else if r.parent != nil && r.parent != a.zoom {
		a.do(core.Op{Op: "outdent", At: a.path(b)})
	}
	a.edit(b, caret)
}

// inFence reports whether the caret (a rune offset) is inside a fenced
// code block of text: after its opening line, before its closing one.
func inFence(text string, caret int) bool {
	rs := []rune(text)
	before := string(rs[:min(max(caret, 0), len(rs))])
	lines := strings.Split(text, "\n")
	upto := strings.Count(before, "\n") // the caret's line
	var f core.Fence
	for i := 0; i <= upto && i < len(lines); i++ {
		line := lines[i]
		if i == upto {
			line = before[strings.LastIndex(before, "\n")+1:]
		}
		rest := lines[i+1:]
		f.Line(line, func(yield func(string) bool) {
			for _, l := range rest {
				if !yield(l) {
					return
				}
			}
		})
	}
	return f.In()
}
