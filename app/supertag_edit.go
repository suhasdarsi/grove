package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

type supertagCell struct {
	newNote bool
	table   bool
	tag     string // In a table, use the column’s tag even on a note with multiple tags.
	p       *pageState
	b       *core.Block // nil when adding a field to the definition
	field   string
	in      *sheet // the sheet it is drawn in: one cell per sheet (nil for the results table's add-field)
	def     bool   // a default in tag p's definition
	addTag  bool   // the input for a new tag on page p
	newType bool   // with addTag: the name is a type's, made if there is none
	opt     int    // an option of choice field in tag p's definition: k+1 the kth, -1 a new one
	name    bool   // the field's name in tag p's definition
}

func (cell supertagCell) textStyle() textStyle {
	if cell.table || (cell.b != nil && cell.b.Pre && !cell.def && !cell.addTag) {
		return listText()
	}
	if cell.in != nil && cell.b != nil && cell.b == cell.in.zoom && !cell.def {
		return tsBody
	}
	return tsUI
}

type supertagEdit struct {
	titleError string
	supertagCell
	text, before string
	ref          ui.Ref
	focused      bool
	waiting      bool // its row was keyed anew: the focus is on its way back
	keys         bool // the input had the keyboard last frame
	anchor       int  // what was selected in it then, to the caret
	caret        int
	seen         bool
	done         int      // 1 commits edits, 2 confirms new notes, -1 cancels
	colorMenu    bool     // The option menu temporarily holds keyboard focus.
	choices      []string // a choice field's options: offered under the input
	multi        bool     // a multi-select: Enter and a click add or take out an option, and the list stays
	toEnd        bool     // the text was rewritten: put the caret after it next frame
	hi           int      // the option arrows have reached, among those shown; -1 none
	moved        bool     // the arrows moved: Enter then takes the option reached
	reveal       bool     // scroll to the active option on open or keyboard navigation
	at           ui.Rect  // the input, last frame: the options hang from it
	caretTo      int      // a completion put text in: the caret goes to caretTo-1 next frame; 0 none
}

// shown are the options the typed text leaves: all of them until the
// text is changed, then those holding it (case ignored).
func (e *supertagEdit) shown() []string {
	q := strings.ToLower(strings.TrimSpace(e.text))
	if e.multi {
		q = strings.ToLower(e.multiQuery())
	}
	if !e.multi && e.text == e.before || q == "" {
		return e.choices
	}
	var out []string
	for _, o := range e.choices {
		if strings.Contains(strings.ToLower(o), q) {
			out = append(out, o)
		}
	}
	return out
}

// lit is the option Enter takes, among those shown: the one the arrows
// reached, else the first once the text is typed; -1 when the user has
// done neither, so Enter keeps the value (one that fits no option stays
// as written, nothing highlighted for it).
func (e *supertagEdit) lit(shown []string) int {
	if len(shown) == 0 {
		return -1
	}
	if e.hi >= 0 {
		return min(e.hi, len(shown)-1)
	}
	if e.multi {
		if e.multiQuery() != "" {
			return 0
		}
	} else if e.text != e.before && strings.TrimSpace(e.text) != "" {
		return 0
	}
	return -1
}

const supertagCellPad = 4

// findSupertagField is b's "Name: value" child for a field, read as core
// reads it (core.BlockField).
func findSupertagField(b *core.Block, name string) (*core.Block, string) {
	for _, child := range b.Children {
		if f, ok := core.ReadField(firstLine(child.Content)); ok && strings.EqualFold(f.Name, name) {
			return child, f.Value
		}
	}
	return nil, ""
}

// fieldValue is b's value for a field its tags define, read by the one
// rule the query and the grove command use (core.BlockField).
func (a *app) fieldValue(b *core.Block, name string) string {
	v, _ := core.BlockField(b, name, a.tagDefs)
	return v
}

func (a *app) tagButton(c *ui.Context, key, label string, primary bool) bool {
	b := a.button(c, key, label, primary).Role(ui.RoleButton).Focusable()
	return b.Clicked() || b.Shortcut(0, ui.KeyEnter)
}

func (a *app) finishPageEditors() {
	a.finishSupertagEdit(true)
	if a.editing != nil {
		defer a.use(a.editIn)()
		a.syncText(a.text)
		a.stopEditing()
	}
}

func (a *app) startSupertagEdit(c *ui.Context, cell supertagCell, value string) {
	a.finishPageEditors()
	edit := &supertagEdit{supertagCell: cell, text: value, before: value}
	if def := a.cellDef(cell); core.HasOptions(def.TypeOf()) && !cell.addTag && !cell.name && cell.field != "" {
		edit.choices = append([]string{}, def.Options...)
		edit.reveal = true
		edit.multi = def.TypeOf() == core.TypeMulti
		edit.hi = -1
		if edit.multi { // type on after the options chosen
			if v := strings.TrimRight(strings.TrimSpace(value), ", "); v != "" {
				edit.text = v + ", "
			}
			edit.toEnd = true
		} else {
			edit.hi = slices.IndexFunc(def.Options, func(o string) bool { return strings.EqualFold(o, strings.TrimSpace(value)) })
		}
	}
	a.supertagEdit = edit
	a.ac, a.acShut, a.prevText = nil, edit.text, edit.text // [[ or @ opens a list once typed
	a.prevLo, a.prevHi = 0, 0
	if a.fieldCompletes() && a.refType(a.cellDef(cell)) != "" {
		a.acShut = "\x00" // a reference field lists its type's things as it opens
	}
	edit.ref.Focus()
	c.Invalidate()
}

// fieldCompletes is whether a field's value is being typed, where [[, ((
// and @ offer what to refer to.
func (a *app) fieldCompletes() bool {
	e := a.supertagEdit
	return a.editing == nil && e != nil && e.choices == nil && !e.addTag && !e.name && !e.newNote && e.opt == 0 && e.field != ""
}

func (a *app) supertagInput(c *ui.Context, edit *supertagEdit, label string) {
	th := a.th
	edit.seen = true
	input := edit.textStyle().on(ui.TextInputBase(c.Key("input"), &edit.text).Bind(&edit.ref).Label(label)).
		Placeholder(pick(edit.choices != nil, "Search…", label)).TextColor(th.text).PlaceholderColor(th.text2).CaretColor(th.accent).
		SelectionColor(th.textSel).FocusRingColor(th.accent).Grow(1).MinWidth(0).
		OnTextKey(func(k ui.TextKey) bool {
			if a.ac != nil && a.fieldCompletes() {
				text := k.Text()
				_, caret := a.caretFor(text)
				a.text, a.caret = text, caret
				if a.completionKey(k, text, caret) {
					return true
				}
			}
			if edit.choices != nil && k.Mods == 0 { // a choice: arrows walk the options, Enter takes one
				shown := edit.shown()
				switch k.Key {
				case ui.KeyDown, ui.KeyUp:
					if len(shown) > 0 {
						edit.moved, edit.reveal = true, true
						if at := edit.lit(shown); at < 0 {
							edit.hi = pick(k.Key == ui.KeyDown, 0, len(shown)-1)
						} else {
							edit.hi = (at + pick(k.Key == ui.KeyDown, 1, len(shown)-1)) % len(shown)
						}
					}
					return true
				case ui.KeyEnter:
					edit.text = k.Text()
					if edit.multi { // an option reached or typed goes in (or out); else Enter is done
						if shown = edit.shown(); edit.lit(shown) >= 0 && (edit.moved || edit.multiQuery() != "") {
							edit.toggle(shown[edit.lit(shown)])
							return true
						}
						edit.done = 1
						return true
					}
					if shown = edit.shown(); edit.lit(shown) >= 0 && (edit.moved || edit.text != edit.before) { // untouched: as written
						edit.text = shown[edit.lit(shown)]
					}
					edit.done = 1
					return true
				}
			}
			switch {
			case k.Key == ui.KeyEnter && k.Mods == 0:
				edit.text, edit.done = k.Text(), pick(edit.newNote, 2, 1)
			case k.Key == ui.KeyEscape && k.Mods == 0:
				edit.done = -1
			default:
				return false
			}
			return true
		})
	if edit.newNote && input.Changed() {
		edit.titleError = ""
	}
	if edit.choices != nil {
		if input.Changed() {
			edit.hi, edit.moved, edit.reveal = -1, false, true
		}
		edit.at = input.Bounds()
		edit.colorMenu = false
		a.choiceList(c, edit, input)
	}
	if edit.toEnd { // the text was rewritten (a multi-select's option toggled): type on after it
		edit.toEnd = false
		input.ReplaceText(0, math.MaxInt, edit.text) // the input's own copy too, caret after it
	}
	if edit.waiting && !input.Focused() { // a new input: what was selected in the old one
		input.SetTextSelection(edit.anchor, edit.caret)
	}
	if a.fieldCompletes() {
		a.fieldCompletion(c, edit, input)
	}
	if input.Focused() {
		edit.waiting = false
	}
	if input.Focused() && !edit.focused {
		if !edit.multi { // a multi-select types on after its options
			input.SetTextSelection(0, runeLen(edit.text))
		}
		edit.focused = true
	} else if !input.Focused() && edit.focused && !edit.waiting && !edit.colorMenu && !edit.newNote && edit.done == 0 {
		edit.done = 1
		c.Invalidate()
	}
	if input.Focused() {
		edit.anchor, edit.caret = input.TextAnchorCaret()
	}
	if !edit.waiting {
		edit.keys = input.FocusWithin()
	}
}

// fieldCompletion runs the list of references under a field's input.
func (a *app) fieldCompletion(c *ui.Context, edit *supertagEdit, input ui.Element) {
	if edit.caretTo > 0 {
		at := edit.caretTo - 1
		edit.caretTo = 0
		input.ReplaceText(0, math.MaxInt, edit.text)
		input.SetTextSelection(at, at)
		a.anchor, a.caret = at, at
	} else {
		a.anchor, a.caret = input.TextAnchorCaret()
	}
	a.text, a.caretText = edit.text, edit.text
	a.wantCaret = -1
	a.autoPair(c)
	if a.text != edit.text { // [[ or (( was closed
		edit.text, edit.caretTo = a.text, max(a.wantCaret, 0)+1
		a.wantCaret = -1
		c.Invalidate()
	}
	a.updateCompletion()
	a.completionView(c, input)
}

// Inline fields, headings and tables share the editor and checkbox lifecycle.
// A raw outline keeps its own caret positioning and link hit testing.
func (a *app) fieldControl(c *ui.Context, cell supertagCell, def core.Field, value, label string, pad float32) bool {
	if edit := a.supertagEdit; edit != nil && edit.supertagCell == cell {
		ui.Row(c.Key("value editor")).PaddingX(pad).Grow(1).MinWidth(0).Children(func() { a.supertagInput(c, edit, label) })
		return true
	}
	return a.checkboxValue(c, cell, def, value, label)
}

func (a *app) supertagValue(c *ui.Context, cell supertagCell, value, label string) {
	a.propertyValue(c, cell, a.cellDef(cell), value, label)
}

func (a *app) propertyValue(c *ui.Context, cell supertagCell, def core.Field, value, label string) {
	if a.fieldControl(c, cell, def, value, label, supertagCellPad) {
		return
	}
	th := a.th
	v := ui.Row(c.Key("value")).Label(label).Role(ui.RoleButton).Focusable().
		Cursor(ui.CursorText).Grow(1).Shrink(1).MinWidth(0).PaddingX(supertagCellPad).Radius(4)
	choice := core.HasOptions(def.TypeOf())
	date := def.TypeOf() == core.TypeDate
	if date {
		_, date = def.Fit(value, a.g.dateFmt)
	}
	if choice || date {
		v.Cursor(ui.CursorPointer).AlignItems(ui.Center)
	}
	if cell.table {
		v.HeightPercent(100).AlignItems(ui.Center)
		if v.Focused() || v.Hovered() {
			v.Background(th.hover)
		}
	} else {
		v.Transition(hoverMotion).Tooltip(pick(value == "", label, value))
		if a.phone || onIOS {
			v.MinHeight(a.controlHeight(28)).AlignItems(ui.Center)
		}
		if v.Hovered() || v.Focused() {
			v.Background(th.raised)
		}
	}
	elsewhere := false // a click on the text of a value with links, off them
	v.Children(func() {
		kind, fit := a.displayField(def, value)
		switch {
		case value != "" && kind == core.TypeChoice:
			// The note keeps the author's capitalization. Tables group by the declared spelling.
			if !cell.table && !cell.def && cell.tag == "" {
				fit = strings.TrimSpace(value)
			}
			st := tsCaption
			st.face = faceUI
			a.statePill(c.Key("pill"), st, fit, def.OptionColor(fit)).Shrink(1).MinWidth(0)
			if cell.table && a.textW(c, fit, st.w(500))+2*pillPad > v.Bounds().W-2*supertagCellPad {
				a.tablePreview(c, v, value, def)
			}
		case value != "" && kind == core.TypeMulti:
			if a.multiPills(c, def, fit, pick(cell.table, v.Bounds().W-2*supertagCellPad, 0)) {
				a.tablePreview(c, v, value, def)
			}
		case value == "":
			if cell.table && !v.Hovered() && !v.Focused() {
				break
			}
			cell.textStyle().on(ui.Text(c, "Empty")).SingleLine().Shrink(1).MinWidth(0).TextColor(th.text3)
		default:
			said := value // a ((reference)) is read as its block's title
			if kind == core.TypeRef {
				said = a.refName(value)
			}
			if cell.table && (kind == core.TypeURL || kind == core.TypeEmail || a.textW(c, said, cell.textStyle()) > v.Bounds().W-2*supertagCellPad) {
				a.tablePreview(c, v, said, def)
			}
			runs, st := a.displayRuns(def, value, kind, fit), cell.textStyle()
			if !slices.ContainsFunc(runs, func(r run) bool { return r.target != "" }) {
				st.on(a.mentionText(c.Key("shown"), runs, st.size)).SingleLine().Shrink(1).MinWidth(0)
				break
			}
			// Its links open; anywhere else edits.
			t, _, onText := a.linkText(c, "shown", cell, runs, pick(st.face == faceText, textFace, uiFace), st.size, st.lh())
			t.SingleLine().Shrink(1).MinWidth(0)
			elsewhere = onText
		}
		a.unfitMark(c, def, value)
		a.openValueButton(c, def, value)
		if !cell.table && (choice || date) && (v.Hovered() || v.Focused()) {
			ui.Box(c).Grow(1)
			iconEl(c, pick(date, "calendar", "chevron-down"), th.text2).Size(14, 14)
		}
	})
	if v.Clicked() || elsewhere || v.Shortcut(0, ui.KeyEnter) {
		a.openCell(c, cell, def, value, v.Bounds())
	}
}

// cellDef is the definition of a cell's field: the tag's own for a
// default in its definition, else the first a tag of the block (or the
// page) gives; text when none does.
func (a *app) cellDef(cell supertagCell) core.Field {
	def, _ := a.cellDefinition(cell)
	return def
}

func (a *app) cellDefinition(cell supertagCell) (core.Field, string) {
	if cell.field == "" || cell.addTag || cell.opt != 0 {
		return core.Field{}, ""
	}
	if cell.tag != "" {
		return a.fieldDefOf(cell.tag, cell.field), cell.tag
	}
	if cell.def && cell.p != nil {
		return a.fieldDefOf(cell.p.name, cell.field), cell.p.name
	}
	if cell.b != nil {
		for _, tag := range core.BlockTags(cell.b) {
			for _, f := range a.tagDefs(tag) {
				if strings.EqualFold(f.Name, cell.field) {
					return f, tag
				}
			}
		}
	}
	return core.Field{Name: cell.field, Type: core.TypeText}, ""
}

// openCell starts changing a cell's value: a date in the calendar,
// anything else in the input (a choice with its options under it).
func (a *app) openCell(c *ui.Context, cell supertagCell, def core.Field, value string, at ui.Rect) {
	if def.TypeOf() == core.TypeDate {
		if _, fits := def.Fit(value, a.g.dateFmt); fits {
			a.finishSupertagEdit(true)
			a.pickDate(cell, value, at)
			c.Invalidate()
			return
		}
	}
	a.startSupertagEdit(c, cell, value)
}

// checkboxValue draws a checkbox field's value as a box that a click or
// Space ticks; false when the field is no checkbox or its value is not a
// box's (that shows as written).
func (a *app) checkboxValue(c *ui.Context, cell supertagCell, def core.Field, value, label string) bool {
	if def.TypeOf() != core.TypeCheckbox {
		return false
	}
	if _, fits := def.Fit(value, a.g.dateFmt); !fits {
		return false
	}
	th := a.th
	on := core.Checked(value)
	box := ui.Row(c.Key("value")).Grow(1).MinWidth(0).MinHeight(a.controlHeight(24)).PaddingX(supertagCellPad).AlignItems(ui.Center).
		Role(ui.RoleCheckBox).Checked(on).Label(label).Focusable().Cursor(ui.CursorPointer)
	box.Children(func() {
		ui.Box(c.Key("box")).Size(16, 16).Shrink(0).Draw(func(p *ui.Painter, rc ui.Rect) {
			if on {
				p.Fill(rc, th.accent, 4)
				drawIcon(p, rc, "check", 12, th.checkInk)
				return
			}
			p.Stroke(rc, th.text3, 4, 1.2)
		})
	})
	if box.Clicked() || box.Shortcut(0, ui.KeySpace) || box.Shortcut(0, ui.KeyEnter) {
		a.finishSupertagEdit(true)
		a.writeCell(cell, value, pick(on, core.CheckboxNo, core.CheckboxYes))
		c.Invalidate()
	}
	return true
}

// unfitMark quietly marks a value its field's type does not take: the
// value stays as written, with a small ring after it that says so.
func (a *app) unfitMark(c *ui.Context, def core.Field, value string) {
	if _, fits := def.Fit(value, a.g.dateFmt); fits {
		return
	}
	th := a.th
	why := "Doesn't match " + def.Name + ": it takes " + def.Allowed(a.g.dateFmt)
	ui.Box(c.Key("unfit")).Size(14, 14).Shrink(0).Label(why).Tooltip(why).Draw(func(p *ui.Painter, rc ui.Rect) {
		r := ui.Rect{X: rc.X + 4, Y: rc.Y + 4, W: 6, H: 6}
		p.Stroke(r, th.text3, 3, 1.2)
	})
}

// Keep the editor visible. Prefer below it, flipping up when more of
// the list would fit there. Long lists scroll independently of the table.
func (a *app) choiceList(c *ui.Context, edit *supertagEdit, input ui.Element) {
	at := edit.at
	if at.W <= 0 {
		return
	}
	th := a.th
	def, tag := a.cellDefinition(edit.supertagCell)
	owner := a.g.find(tag)
	shown := edit.shown()
	lit := edit.lit(shown)
	rowH := a.controlHeight(34)
	w, h := c.Size()
	top, right, bottom, left := c.SafeArea()
	left, top = left+8, top+8
	right, bottom = w-right-8, h-bottom-8
	width := min(max(224, at.W), 320, right-left)
	height := 10 + rowH*float32(max(1, min(8, len(shown))))
	y := at.Y + at.H + 4
	if above, below := at.Y-4-top, bottom-y; below < height && above > below {
		height = min(height, above)
		y = at.Y - 4 - height
	} else {
		height = min(height, below)
	}
	if height <= 0 || width <= 0 {
		return
	}
	x := max(left, min(at.X, right-width))
	ui.Overlay(c, func() {
		list := a.popover(ui.Column(c.Key("choices")).Absolute().Left(x).Top(max(top, min(y, bottom-height))).Size(width, height).
			Padding(5).Label("Options for " + edit.field).Role(ui.RoleListBox))
		input.HasPopup(ui.PopupListBox).Expanded(true)
		list.KeepFocus().Multiselectable(edit.multi).Children(func() {
			if len(shown) == 0 {
				tsCaption.on(ui.Text(c, pick(len(edit.choices) == 0, "No options defined", "No matching options"))).TextColor(th.text2).Padding(6, 9)
				return
			}
			ui.Scroll(c.Key("options")).Grow(1).Shrink(1).MinHeight(0).Clip().Children(func() {
				for i, o := range shown {
					on := strings.EqualFold(o, strings.TrimSpace(edit.before))
					if edit.multi {
						on = edit.multiChosen(o)
					}
					r := ui.Row(c.Key("option " + o)).Height(rowH).Shrink(0).PaddingX(9).Gap(8).AlignItems(ui.Center).Radius(6).
						Cursor(ui.CursorPointer).Role(ui.RoleOption).Label(o).Checked(on).Tooltip(o)
					if owner != nil {
						r.Tooltip(o + " · Right-click to change color")
						a.contextMenu(c, r, func(m *ui.Menu) {
							edit.colorMenu = true
							a.optionColorMenu(m, owner, def, o)
						})
					}
					if i == lit {
						input.ActiveDescendant(r)
						if edit.reveal {
							r.ScrollIntoView()
						}
						r.Background(th.sideChosen)
					} else if r.Hovered() {
						r.Background(th.hover)
					}
					r.Children(func() {
						a.statePill(c.Key("pill"), tsCaption, o, def.OptionColor(o)).Shrink(1).MinWidth(0)
						ui.Box(c).Grow(1)
						if on {
							iconEl(c, "check", th.accentText)
						}
					})
					if r.Clicked() {
						if edit.multi {
							edit.toggle(o)
						} else {
							edit.text, edit.done = o, 1
						}
						c.Invalidate()
					}
				}
			})
		})
		edit.reveal = false
	})
}

func (a *app) supertagFieldAction(c *ui.Context, p *pageState, in *sheet) {
	cell := supertagCell{p: p, in: in}
	ui.Row(c.Key("add tag field")).AlignItems(ui.Center).Justify(pick(in == nil, ui.End, ui.Start)).
		Gap(8).Shrink(0).Children(func() {
		if edit := a.supertagEdit; edit != nil && edit.supertagCell == cell {
			ui.Row(c.Key("field name")).Width(pick(in == nil, float32(110), 0)).Grow(pick(in == nil, float32(0), 1)).
				MinWidth(0).Children(func() { a.supertagInput(c, edit, "Field name") })
			if in != nil && a.tagButton(c, "save field", "Add", true) {
				edit.done = 1
				c.Invalidate()
			}
		} else if in == nil {
			add := a.iconButton(c, "add field", "plus", "Add field", true).Focusable().Tooltip("Add field")
			if add.Clicked() || add.Shortcut(0, ui.KeyEnter) || add.Shortcut(0, ui.KeySpace) {
				a.startSupertagEdit(c, cell, "")
			}
		} else if a.tagButton(c, "add field", "Add field", false) {
			a.startSupertagEdit(c, cell, "")
		}
	})
}

// Commit between frames so row lists don't change while they are drawn.
func (a *app) supertagEditTick() {
	if edit := a.supertagEdit; edit != nil {
		switch {
		case edit.done != 0:
			a.finishSupertagEdit(edit.done > 0)
		case edit.focused && !edit.seen:
			a.finishSupertagEdit(true)
		default:
			edit.seen = false
		}
	}
}

func (a *app) finishSupertagEdit(save bool) {
	edit := a.supertagEdit
	if edit == nil {
		return
	}
	a.supertagEdit = nil
	if a.editing == nil {
		a.ac = nil
	}
	if edit.done != 0 {
		save = edit.done > 0
	}
	if a.editing == nil {
		a.outline.Focus()
	}
	if !save {
		return
	}
	if edit.newNote {
		a.commitTagNote(edit)
		return
	}
	text := edit.text
	if edit.multi { // the separator left to type on after
		if text = strings.TrimRight(strings.TrimSpace(text), ", "); text == strings.TrimRight(strings.TrimSpace(edit.before), ", ") {
			return // opened and closed: as written
		}
	}
	a.writeCell(edit.supertagCell, edit.before, text)
}

// writeCell writes a cell's new value: a field's value, a default, a new
// field or a new tag. A field's value must fit its type (a choice is
// written as its option is spelled); one that does not is refused with
// a notice and nothing written.
func (a *app) writeCell(cell supertagCell, before, value string) {
	if value == before { // untouched: as written, spaces and all
		return
	}
	value = strings.TrimSpace(value)
	if value == before {
		return
	}
	if cell.opt != 0 {
		a.writeOption(cell, before, value)
		return
	}
	if cell.name {
		a.askFieldRename(cell.p, before, value)
		return
	}
	if cell.field != "" && !cell.addTag {
		def := a.cellDef(cell)
		v, fits := def.Fit(value, a.g.dateFmt)
		if !fits {
			a.notice = def.Refusal(value, a.g.dateFmt).Error() + ". Nothing was changed."
			return
		}
		if value = v; value == before {
			return
		}
	}
	if err := a.open(cell.p); err != nil {
		a.notice = err.Error()
		return
	}
	defer a.use(&a.note)()
	if cell.newType {
		a.addNewType(cell.p, value)
		return
	}
	if cell.addTag {
		a.addPageTag(cell.p, value)
		return
	}
	if cell.field == "" {
		a.addSupertagField(cell.p, value)
		return
	}
	if cell.def {
		template := templateBlock(cell.p)
		if template != cell.b || template != nil && a.fieldValue(template, cell.field) != before {
			a.notice = "This default changed while you were editing it."
			return
		}
		a.cur = cell.p
		a.change(func() error {
			template, err := ensureSupertagTemplate(cell.p)
			if err != nil {
				return err
			}
			return core.SetBlockField(cell.p.doc, template, cell.field, value, a.tagDefs)
		})
		return
	}
	if cell.p.doc.PathOf(cell.b) == nil || a.fieldValue(cell.b, cell.field) != before {
		a.notice = "This field changed while you were editing it."
		return
	}
	a.cur = cell.p
	if a.change(func() error {
		return core.SetBlockField(cell.p.doc, cell.b, cell.field, value, a.tagDefs)
	}) {
		a.g.reindex(cell.p)
	}
}

func (a *app) addSupertagField(p *pageState, name string) {
	if err := core.CheckNewFieldName(name); err != nil {
		a.notice = "Could not add the field: " + err.Error() + ". Nothing was changed."
		return
	}
	for _, f := range a.tagDefs(p.name) {
		if strings.EqualFold(f.Name, name) {
			a.notice = "That field already exists."
			return
		}
	}
	a.cur = p
	if a.change(func() error {
		template, err := ensureSupertagTemplate(p)
		if err != nil {
			return err
		}
		return core.AppendField(p.doc, template, core.Field{Name: name})
	}) {
		a.keepColumn(p.name, name) // empty, and asked for
	}
}

func ensureSupertagTemplate(p *pageState) (*core.Block, error) {
	if template := templateBlock(p); template != nil {
		return template, nil
	}
	return appendSupertagRoot(p, supertagTemplate, [2]string{"supertag-template", "true"})
}

func appendSupertagRoot(p *pageState, content string, props ...[2]string) (*core.Block, error) {
	blocks := p.doc.Blocks
	if !p.exists && len(blocks) == 1 && blocks[0].Content == "" && len(blocks[0].Properties) == 0 && len(blocks[0].Children) == 0 {
		if err := core.ApplyOps(p.doc, []core.Op{{Op: "delete", At: []int{0}}}); err != nil {
			return nil, err
		}
	}
	return core.AppendBlock(p.doc, nil, content, props...), nil
}

func (a *app) openSupertagDefinition(p *pageState) {
	a.pushPane(paneEntry{p: p, definition: true})
}

func (a *app) supertagDefinitionSheet(p *pageState) *sheet {
	for _, entry := range a.pane {
		if entry.definition && entry.p == p {
			return entry.s
		}
	}
	return nil
}

func (a *app) supertagDefinition(c *ui.Context, e paneEntry) {
	th := a.th
	name := a.g.supertagName(e.p.name)
	ui.Column(c.Key("tag definition")).Padding(16, paneGut, 20, paneGut).Gap(12).Children(func() {
		ui.Row(c.Key("title")).AlignItems(ui.Center).Gap(8).Children(func() {
			tsUI.on(ui.Text(c, "Definition")).TextColor(th.text2).Grow(1)
			if len(a.pane) > 1 {
				close := a.iconButton(c, "close definition", "x", "Close definition", true).
					Tooltip("Close definition").Focusable()
				if close.Clicked() || close.Shortcut(0, ui.KeyEnter) {
					a.paneShut = e.s
					c.Invalidate()
				}
			}
		})
		ui.Row(c.Key("name")).AlignItems(ui.Center).Gap(4).MinWidth(0).Children(func() {
			a.tagIconButton(c, name, 24)
			tsTitle.on(ui.Text(c, name)).Label("#" + name).TextColor(th.text).SingleLine().Shrink(1)
		})
		tsCaption.on(ui.Text(c, "Defaults apply when this tag is added to a page or block. Existing ones keep their values.")).TextColor(th.text2)
		ui.Row(c.Key("definition headings")).Padding(6, 8).Background(th.hover).Radius(5).Gap(12).Children(func() {
			tsCaption.on(ui.Text(c, "Field and type")).TextColor(th.text2).Width(0).Grow(1).MinWidth(0).SingleLine()
			ui.Row(c).Width(0).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).PaddingX(supertagCellPad).Children(func() {
					tsCaption.on(ui.Text(c, "Default value")).TextColor(th.text2).MinWidth(0).Shrink(1).SingleLine()
				})
			})
			ui.Box(c.Key("menu column")).Width(28).Shrink(0) // over each field's menu button
		})
		template := templateBlock(e.p)
		for _, def := range a.tagDefs(name) {
			ui.Column(c.Key(def.Name)).Gap(2).Children(func() {
				ui.Row(c.Key("row")).PaddingX(8).MinHeight(30).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Row(c).Width(0).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
						a.fieldName(c, supertagCell{p: e.p, field: def.Name, in: e.s, def: true, name: true})
						a.fieldTypeMenu(c, e.p, def)
					})
					ui.Row(c).Width(0).Grow(1).MinWidth(0).Children(func() {
						a.propertyValue(c, supertagCell{p: e.p, b: template, field: def.Name, in: e.s, def: true}, def, def.Value, "Default for "+def.Name)
					})
					a.iconButton(c, "field menu", "ellipsis", "Field "+def.Name, true).Focusable().Tooltip("Move or delete " + def.Name).
						Menu(func(m *ui.Menu) { a.fieldMenu(m, e.p, def.Name) })
				})
				if core.HasOptions(def.TypeOf()) {
					a.optionsEditor(c, e, def)
				}
			})
		}
		if r := a.optionRename; r != nil && r.p == e.p {
			a.optionRenamePrompt(c, r)
		}
		if r := a.fieldRename; r != nil && r.p == e.p {
			a.fieldRenamePrompt(c, r)
		}
		a.supertagFieldAction(c, e.p, e.s)
		if template != nil { // what else the definition holds is copied in with the tag
			starter := tsCaption.on(ui.Text(c.Key("starter content"), "Edit starter content")).Padding(4, 8).Radius(6).
				Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer).TextColor(th.text2).Transition(hoverMotion)
			if starter.Hovered() || starter.Focused() {
				starter.Background(th.hover).TextColor(th.text)
			}
			if starter.Clicked() || starter.Shortcut(0, ui.KeyEnter) {
				a.openSource(c, e.p, template, false)
			}
		}
	})
}

func (a *app) createTaggedBlock(tag *pageState) {
	name := a.g.supertagName(tag.name)
	const title = "Untitled"
	p := a.g.page(a.g.dayName(a.clock().Format("2006-01-02")))
	if err := a.open(p); err != nil {
		a.notice = err.Error()
		return
	}
	a.cur = p
	var b *core.Block
	if !a.change(func() error {
		var err error
		b, err = appendSupertagRoot(p, title+" "+supertagMarkdown(name))
		if err != nil {
			return err
		}
		for _, field := range a.tagDefs(name) {
			if field.Legacy {
				continue
			}
			if err := core.AppendField(p.doc, b, field); err != nil {
				return err
			}
		}
		core.AddStarter(p.doc, b, core.Starter(tag.doc))
		return nil
	}) {
		return
	}
	a.g.reindex(p)
	path := p.doc.PathOf(b)
	a.goTo = &place{p: p, zoom: path, focus: path, selectPrefix: runeLen(title)}
}

func supertagMarkdown(name string) string {
	if strings.ContainsFunc(name, func(r rune) bool { return !isTagChar(r) }) {
		return "#[[" + name + "]]"
	}
	return "#" + name
}

// fieldTypeMenu is a field's type in its definition: a button whose menu
// sets it.
func (a *app) fieldTypeMenu(c *ui.Context, p *pageState, def core.Field) {
	th := a.th
	b := ui.Row(c.Key("type")).Height(22).PaddingX(6).Gap(2).AlignItems(ui.Center).Radius(5).Shrink(0).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Type of " + def.Name).Tooltip("Type of " + def.Name)
	b.Transition(hoverMotion)
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() {
		tsCaption.on(ui.Text(c, fieldLabel(def))).TextColor(th.text2).SingleLine().Shrink(1).MinWidth(0)
		iconEl(c, "chevron-down", th.text3)
	})
	a.pickerMenu(c, b, func(m *ui.Menu) { a.fieldTypeItems(c, m, p, def, false) })
}

// optionsEditor lists a choice field's options under it: each a chip a
// click renames, with an × that removes it, then a button to add one.
func (a *app) optionsEditor(c *ui.Context, e paneEntry, def core.Field) {
	th := a.th
	ui.Row(c.Key("options")).Wrap().Gap(6).Padding(0, 8, 6, 20).AlignItems(ui.Center).Label("Options of " + def.Name).Children(func() {
		for k, o := range def.Options {
			cell := supertagCell{p: e.p, field: def.Name, in: e.s, def: true, opt: k + 1}
			if edit := a.supertagEdit; edit != nil && edit.supertagCell == cell {
				ui.Row(c.Key("option editor " + o)).Width(140).Children(func() { a.supertagInput(c, edit, "Rename "+o) })
				continue
			}
			ink, fill := a.optionTint(def.OptionColor(o))
			chip := ui.Row(c.Key("option "+o)).AlignItems(ui.Center).Gap(4).Padding(2, 8).Radius(5).Background(fill).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Option " + o).Tooltip("Click to rename · Right-click for color and order")
			removed := false
			chip.Children(func() {
				tsUI.on(ui.Text(c, o)).TextColor(ink).SingleLine()
				x := tsUI.on(ui.Text(c.Key("remove"), "×")).TextColor(th.text3).Label("Remove option " + o).
					Role(ui.RoleButton).Cursor(ui.CursorPointer)
				if x.Clicked() {
					removed = true
					a.removeOption(e.p, def.Name, o)
					c.Invalidate()
				}
			})
			a.contextMenu(c, chip, func(m *ui.Menu) { // the order is the choice's order: sorting and groups follow it
				a.optionColorMenu(m, e.p, def, o)
				move := func(to int) {
					opts := slices.Clone(def.Options)
					opts[k], opts[to] = opts[to], opts[k]
					a.setOptions(e.p, def.Name, opts)
				}
				if m.Item("Move left").Disabled(k == 0).Chosen() && k > 0 {
					move(k - 1)
				}
				if m.Item("Move right").Disabled(k == len(def.Options)-1).Chosen() && k < len(def.Options)-1 {
					move(k + 1)
				}
				if m.Item("Remove option").Chosen() {
					a.removeOption(e.p, def.Name, o)
				}
			})
			if !removed && (chip.Clicked() || chip.Shortcut(0, ui.KeyEnter)) {
				a.startSupertagEdit(c, cell, o)
			}
		}
		add := supertagCell{p: e.p, field: def.Name, in: e.s, def: true, opt: -1}
		if edit := a.supertagEdit; edit != nil && edit.supertagCell == add {
			ui.Row(c.Key("new option")).Width(140).Children(func() { a.supertagInput(c, edit, "New option") })
		} else if a.tagButton(c, "add option", "Add option", false) {
			a.startSupertagEdit(c, add, "")
		}
	})
}

// setOptions writes a choice field's options in the tag's definition.
func (a *app) setOptions(p *pageState, field string, options []string) bool {
	if err := a.open(p); err != nil {
		a.notice = err.Error()
		return false
	}
	defer a.use(&a.note)()
	a.cur = p
	return a.change(func() error {
		template, err := ensureSupertagTemplate(p)
		if err != nil {
			return err
		}
		return core.SetFieldOptions(p.doc, template, field, options)
	})
}

// removeOption takes option o off a choice field, and off its default
// when the default is o (or, for a multi-choice, holds it): one edit. A
// default naming no option would read as invalid.
func (a *app) removeOption(p *pageState, field, o string) {
	if err := a.open(p); err != nil {
		a.notice = err.Error()
		return
	}
	defer a.use(&a.note)()
	a.cur = p
	a.change(func() error {
		template, err := ensureSupertagTemplate(p)
		if err != nil {
			return err
		}
		def := a.cellDefOf(p, field)
		opts := slices.DeleteFunc(slices.Clone(def.Options), func(x string) bool { return strings.EqualFold(x, o) })
		if err := core.SetFieldOptions(p.doc, template, field, opts); err != nil {
			return err
		}
		if v, held := core.RenamedValue(def.TypeOf(), def.Value, o, ""); held {
			var keep []string
			for _, part := range core.MultiValues(v) {
				if strings.TrimSpace(part) != "" {
					keep = append(keep, part)
				}
			}
			return core.SetBlockField(p.doc, template, field, strings.Join(keep, ", "), a.tagDefs)
		}
		return nil
	})
}

// renameInDefinition writes options, in which from was renamed to to, and
// the field's default with it when the default was from: one edit.
func (a *app) renameInDefinition(p *pageState, field string, from, to string) {
	if err := a.open(p); err != nil {
		a.notice = err.Error()
		return
	}
	defer a.use(&a.note)()
	a.cur = p
	a.change(func() error {
		template, err := ensureSupertagTemplate(p)
		if err != nil {
			return err
		}
		if err := core.RenameFieldOption(p.doc, template, field, from, to); err != nil {
			return err
		}
		def := a.cellDefOf(p, field)
		if v, held := core.RenamedValue(def.TypeOf(), def.Value, from, to); held {
			return core.SetBlockField(p.doc, template, field, v, a.tagDefs)
		}
		return nil
	})
}

// optionRename is an option renamed whose old name notes still use:
// the definition asks whether they follow.
type optionRename struct {
	p        *pageState
	field    string
	from, to string
	uses     int
}

// writeOption adds or renames an option. A rename that notes use asks
// first (optionRenamePrompt); one no note uses just happens.
func (a *app) writeOption(cell supertagCell, before, value string) {
	def := a.cellDefOf(cell.p, cell.field)
	if err := core.CheckOption(value); err != nil {
		a.notice = err.Error() + ". Nothing was changed."
		return
	}
	options := slices.Clone(def.Options)
	if cell.opt < 0 {
		a.setOptions(cell.p, cell.field, append(options, value))
		return
	}
	if k := cell.opt - 1; k >= len(options) || options[k] != before {
		a.notice = "The options changed while you were editing them."
		return
	}
	uses := 0
	for _, entry := range a.g.taggedBlocks(cell.p.name) {
		if _, held := core.RenamedValue(def.TypeOf(), a.fieldValue(entry.b, cell.field), before, value); held {
			uses++
		}
	}
	if uses == 0 {
		a.renameInDefinition(cell.p, cell.field, before, value)
		return
	}
	a.optionRename = &optionRename{p: cell.p, field: cell.field, from: before, to: value, uses: uses}
}

// cellDefOf is the definition of a field of tag page p.
func (a *app) cellDefOf(p *pageState, field string) core.Field {
	return a.cellDef(supertagCell{p: p, field: field, def: true})
}

// optionRenamePrompt asks whether the notes using a renamed option follow.
func (a *app) optionRenamePrompt(c *ui.Context, r *optionRename) {
	th := a.th
	ui.Column(c.Key("option rename")).Padding(10).Gap(8).Background(th.hover).Radius(6).Label("Rename option").Children(func() {
		tsUI.on(ui.Text(c, fmt.Sprintf("%s %s %q. Change %s to %q too? Each file is kept in grove/bak first.",
			plural(r.uses, "note"), pick(r.uses == 1, "has "+r.field, "have "+r.field), r.from, pick(r.uses == 1, "it", "them"), r.to))).TextColor(th.text)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if a.tagButton(c, "rename update notes", "Update "+plural(r.uses, "note"), true) {
				a.renameOption(r, true)
				c.Invalidate()
			}
			if a.tagButton(c, "rename option only", "Rename only the option", false) {
				a.renameOption(r, false)
				c.Invalidate()
			}
			if a.tagButton(c, "rename cancel", "Cancel", false) {
				a.optionRename = nil
				c.Invalidate()
			}
		})
	})
}

// renameOption renames the option: in the definition alone, as an edit
// of the tag's page; or there and in every note that uses it, on disk
// through core (each file kept in grove/bak first), then read back.
func (a *app) renameOption(r *optionRename, notes bool) {
	a.optionRename = nil
	def := a.cellDefOf(r.p, r.field)
	k := slices.Index(def.Options, r.from)
	if k < 0 {
		a.notice = "The options changed while you were editing them."
		return
	}
	if !notes {
		a.renameInDefinition(r.p, r.field, r.from, r.to)
		return
	}
	if err := a.leaveForFiles(); err != nil { // core works on the files: they must hold everything first
		a.notice = "Could not rename the option: " + err.Error()
		return
	}
	res, err := core.RenameOption(a.dir, r.p.name, r.field, r.from, r.to, true, time.Now())
	a.reloadFiles(res.Files())
	a.notice = renameNotice(r.from, r.to, res, err)
}

// renameNotice says what a rename wrote and what it did not.
func renameNotice(from, to string, res core.OptionRename, err error) string {
	var sb strings.Builder
	if err != nil && !errors.Is(err, core.ErrNotRenamed) { // refused before writing, or failed: not a stop it reports
		sb.WriteString("Could not rename the option: " + err.Error() + ".")
		for _, f := range res.Written { // what was written before it failed
			fmt.Fprintf(&sb, " Written: %s (%s).", f.File, plural(f.Values, "value"))
		}
		return sb.String()
	}
	switch {
	case res.Definition:
		fmt.Fprintf(&sb, "Renamed %q to %q in the definition", from, to)
		if res.Default {
			sb.WriteString(" (its default too)")
		}
		fmt.Fprintf(&sb, " and %s.", plural(res.Values, "note"))
	case len(res.Written) > 0:
		fmt.Fprintf(&sb, "Not renamed: %s still %s %q and the definition still lists %q.", plural(len(res.Written), "note"), pick(len(res.Written) == 1, "has", "have"), to, from)
	default:
		fmt.Fprintf(&sb, "Nothing was renamed; the definition still lists %q.", from)
	}
	for _, f := range res.NotWritten {
		fmt.Fprintf(&sb, " Not written: %s (%s).", f.File, f.Error)
	}
	if len(res.RolledBack) > 0 { // stopped partway: what was renamed went back
		var files []string
		for _, f := range res.RolledBack {
			files = append(files, f.File)
		}
		fmt.Fprintf(&sb, " Put back as they were: %s.", strings.Join(files, ", "))
	}
	for _, f := range res.Changed {
		fmt.Fprintf(&sb, " %s changed after it was written; left as it is now.", f.File)
	}
	return sb.String()
}

// reloadFiles reads back pages core wrote on disk. Undo has nothing
// older: it would put back what the files no longer hold.
func (a *app) reloadFiles(rels []string) {
	if len(rels) == 0 {
		return
	}
	for _, q := range a.g.byName {
		if !q.exists || !slices.Contains(rels, q.rel) {
			continue
		}
		path := filepath.Join(a.dir, filepath.FromSlash(q.rel))
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		a.dropStore(q)
		q.stamp, _ = stampOf(path)
		a.replaceDoc(q, core.ParseBytes(data)) // nothing is being edited: callers left edit mode first

	}
	a.g.filesGen++
	a.undo, a.redo = nil, nil
	a.version++
}

// fieldMenu moves a field up or down in its tag's definition, or deletes
// it there: one edit of the tag's page, one undo step. Notes keep their
// lines of a deleted field, as text (Delete tag removes them, chosen).
func (a *app) fieldMenu(m *ui.Menu, p *pageState, field string) {
	template := templateBlock(p)
	var i, n int
	if template != nil {
		for k, row := range template.Children {
			if core.FieldRow(template, field) == row {
				i = k
			}
		}
		n = len(template.Children)
	}
	edit := func(op string) bool {
		if err := a.open(p); err != nil {
			a.notice = err.Error()
			return false
		}
		defer a.use(&a.note)()
		a.cur = p
		ok := a.change(func() error {
			row := core.FieldRow(templateBlock(p), field)
			if row == nil {
				return fmt.Errorf("#%s has no field %q", p.name, field)
			}
			return core.ApplyOps(p.doc, []core.Op{{Op: op, At: p.doc.PathOf(row)}})
		})
		a.g.reindex(p)
		a.forgetDefs()
		return ok
	}
	if m.Item("Move up").Disabled(template == nil || i == 0).Chosen() && i > 0 {
		edit("move_up")
	}
	if m.Item("Move down").Disabled(template == nil || i >= n-1).Chosen() && i < n-1 {
		edit("move_down")
	}
	m.Separator()
	if m.Item("Delete field").Disabled(template == nil).Chosen() && template != nil {
		key := tagViewKey(a.dir, p.name)
		v, named := a.prefs.TagViews[key]
		named = named && (strings.EqualFold(v.Sort, field) || strings.EqualFold(v.Group, field))
		if edit("delete") {
			if named { // only for a delete that happened
				if a.viewsBefore == nil {
					a.viewsBefore = map[string]tableView{}
				}
				a.viewsBefore[key] = v
			}
			a.notice = fmt.Sprintf("Deleted the field %s from #%s. Notes keep their %s lines as text.", field, p.name, field)
		}
	}
}
