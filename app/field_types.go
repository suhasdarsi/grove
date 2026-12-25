package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Field types as the app shows and edits them (core/fieldtype.go holds
// what each takes): text, number, single select, multi-select, date,
// checkbox, URL and email.

// fieldTypeName is a type as menus name it.
func fieldTypeName(t string) string {
	switch t {
	case core.TypeChoice:
		return "Single select"
	case core.TypeMulti:
		return "Multi-select"
	case core.TypeURL:
		return "URL"
	case core.TypeRef:
		return "From type"
	}
	return strings.ToUpper(t[:1]) + t[1:]
}

// fieldLabel is a field's type as its definition says it: a reference
// with the type it takes.
func fieldLabel(f core.Field) string {
	if f.TypeOf() == core.TypeRef {
		return "From #" + f.From
	}
	return fieldTypeName(f.TypeOf())
}

// openExternal opens a URL or mailto: address in the system's handler;
// tests replace it.
var openExternal = func(u string) { mygo.Shell.OpenExternal(u) }

// multiQuery is what a multi-select's input is filtering by: the text
// after its last comma, when that is not an option already.
func (e *supertagEdit) multiQuery() string {
	parts := strings.Split(e.text, ",")
	last := strings.TrimSpace(parts[len(parts)-1])
	if slices.ContainsFunc(e.choices, func(o string) bool { return strings.EqualFold(o, last) }) {
		return ""
	}
	return last
}

// multiChosen is whether option o is in the multi-select's text.
func (e *supertagEdit) multiChosen(o string) bool {
	return slices.ContainsFunc(core.MultiValues(e.text), func(p string) bool { return strings.EqualFold(p, o) })
}

// toggle adds option o to a multi-select's text, or takes it out: the
// options chosen keep the order the field lists them in, parts that are
// no option stay after them, and a part being typed is replaced. The
// text ends in ", " to type the next on.
func (e *supertagEdit) toggle(o string) {
	on := !e.multiChosen(o)
	parts := core.MultiValues(e.text)
	if q := e.multiQuery(); q != "" && len(parts) > 0 && parts[len(parts)-1] == q {
		parts = parts[:len(parts)-1]
	}
	var out []string
	for _, opt := range e.choices {
		if strings.EqualFold(opt, o) {
			if on {
				out = append(out, opt)
			}
		} else if e.multiChosen(opt) {
			out = append(out, opt)
		}
	}
	for _, p := range parts {
		if !slices.ContainsFunc(e.choices, func(opt string) bool { return strings.EqualFold(opt, p) }) {
			out = append(out, p)
		}
	}
	e.text = strings.Join(out, ", ")
	if e.text != "" {
		e.text += ", "
	}
	e.hi, e.moved, e.toEnd = -1, false, true
}

// multiPills draws a multi-select's options as pills, one each.
func (a *app) multiPills(c *ui.Context, def core.Field, value string, width float32) bool {
	clipped := false
	st := tsCaption
	st.face = faceUI
	ui.Row(c.Key("pills")).Gap(4).AlignItems(ui.Center).Shrink(1).MinWidth(0).ClipX().Children(func() {
		values := core.MultiValues(value)
		for i, o := range values {
			if width > 0 {
				w := a.textW(c, o, st.w(500)) + 2*pillPad
				more := len(values) - i - 1
				reserve := float32(0)
				if more > 0 {
					reserve = 4 + a.textW(c, "+"+itoa(more), tsCaption)
				}
				if w+reserve > width {
					clipped = true
					if len(values) == 1 {
						a.statePill(c.Key("pill "+o), st, o, def.OptionColor(o)).Shrink(1).MinWidth(0)
						return
					}
					if i == 0 {
						a.statePill(c.Key("pill "+o), st, o, def.OptionColor(o)).Shrink(1).MinWidth(0)
					} else {
						more++
					}
					tsCaption.on(ui.Text(c, "+"+itoa(more))).TextColor(a.th.text2).Shrink(0)
					return
				}
				width -= w + 4
			}
			a.statePill(c.Key("pill "+o), st, o, def.OptionColor(o)).Shrink(0)
		}
	})
	return clipped
}

// openValueButton is a small link button after a URL or email value that
// fits: it opens the address, while a click on the value itself edits it.
func (a *app) openValueButton(c *ui.Context, def core.Field, value string) {
	t := def.TypeOf()
	if t != core.TypeURL && t != core.TypeEmail || strings.TrimSpace(value) == "" {
		return
	}
	if _, fits := def.Fit(value, a.g.dateFmt); !fits {
		return
	}
	th := a.th
	what := pick(t == core.TypeEmail, "Email ", "Open ") + strings.TrimSpace(value)
	size := a.controlHeight(20)
	b := ui.Row(c.Key("open value")).Size(size, size).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Radius(4).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label(what).Tooltip(what)
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() { ui.Icon(c, icon("link")).Size(13, 13).TextColor(pick(b.Hovered(), th.text, th.text3)) })
	if b.Clicked() || b.Shortcut(0, ui.KeyEnter) || b.Shortcut(0, ui.KeySpace) {
		openExternal(core.URLOf(t, value))
	}
}

// Editing a color changes the tag definition, not the notes using it.
func (a *app) optionColorMenu(m *ui.Menu, p *pageState, def core.Field, o string) {
	m.Submenu("Color", func(menu *ui.Menu) {
		current := def.Colors[strings.ToLower(o)]
		for _, col := range append([]string{"", core.NoColor}, core.TagColors...) {
			label := "Automatic"
			hue := col
			if col == "" {
				hue = def.AutomaticColor(o)
			} else if col == core.NoColor {
				label = "Gray"
			} else {
				label = strings.ToUpper(col[:1]) + col[1:]
			}
			item := menu.Item(label).Checked(current == col).Content(func(x ui.MenuItemContent) {
				ink, _ := a.optionTint(hue)
				ui.Row(x.Context).Gap(9).AlignItems(ui.Center).Children(func() {
					ui.Box(x.Context).Size(11, 11).Radius(6).Background(ink)
					tsUI.on(ui.Text(x.Context, label)).TextColor(x.Text)
				})
			})
			if item.Chosen() && col != current {
				if err := a.open(p); err != nil {
					a.notice = err.Error()
					return
				}
				defer a.use(&a.note)()
				a.cur = p
				a.change(func() error { return core.SetOptionColor(p.doc, core.TemplateBlock(p.doc), def.Name, o, col) })
			}
		}
	})
}

// tablePreview keeps the row above readable and leaves clicks on the cell.
func (a *app) tablePreview(c *ui.Context, anchor ui.Element, value string, def core.Field) {
	anchor.Description(value)
	ui.TooltipBase(c, anchor, func(tip ui.Element) {
		th := a.th
		w, h := c.Size()
		at := anchor.Bounds()
		// Expand from the cell itself so the preview replaces the compact value.
		width := min(float32(300), max(at.X+at.W, w-at.X)-12)
		if w-at.X >= width+12 {
			tip.AttachTo(anchor, ui.AnchorStart, ui.AnchorStart)
		} else {
			tip.AttachTo(anchor, ui.AnchorEnd, ui.AnchorEnd)
		}
		tip.MinHeight(at.H).Justify(ui.Center).MinWidth(min(at.W, width)).MaxWidth(width).MaxHeight(h*.45).Clip().Padding(7, 24, 7, supertagCellPad).Radius(8).Background(th.raised).Shadow(0, 3, 14, 0, th.shadow).Children(func() {
			switch def.TypeOf() {
			case core.TypeMulti, core.TypeChoice:
				values := []string{value}
				if def.TypeOf() == core.TypeMulti {
					values = core.MultiValues(value)
				}
				st := tsCaption
				st.face = faceUI
				ui.Row(c).Wrap().Gap(5).MaxWidth(width - 24 - supertagCellPad).Children(func() {
					for i, o := range values {
						a.statePill(c.Key(i), st, o, def.OptionColor(o)).MaxWidth(width - 24 - supertagCellPad)
					}
				})
			default:
				tsUI.on(ui.Text(c, value)).TextColor(th.text).MaxWidth(width - 24 - supertagCellPad)
			}
		})
	})
}

func (a *app) optionTint(color string) (ui.Color, ui.Color) {
	if color == core.NoColor {
		return a.th.text2, a.th.hover
	}
	if color == "yellow" && !a.th.dark {
		return ui.Hex("#8A5A12"), ui.Hex("#F6EBD3")
	}
	ink := a.hueOf(color, a.th.text2)
	return ink, a.th.tagFill(ink)
}

func (a *app) statePill(k *ui.Context, st textStyle, value, color string) ui.Element {
	ink, fill := a.optionTint(color)
	return st.w(500).on(ui.Text(k, value)).TextColor(ink).Background(fill).Radius(pillRadius).Padding(2, pillPad).SingleLine().Shrink(0)
}

// pillRadius and pillPad are a state pill's corner and side padding.
const (
	pillRadius = 9
	pillPad    = 8
)

// spanIn is text as a span of style st, as st.on draws it.
func spanIn(text string, st textStyle) ui.Span {
	return ui.Span{Text: text, Size: st.size, Weight: st.weight, Font: faceName(st.face),
		LetterSpacing: st.track * st.size}
}

// measureKey is what a measurement depends on: the span as drawn (its
// text, family, effective weight, features, size and spacing, which the
// fonts and weight in Settings change) and the width it wraps at (0 for
// none).
type measureKey struct {
	text, font       string
	size, spacing, w float32
	weight           int
}

func keyOf(sp ui.Span, w float32) measureKey {
	return measureKey{text: sp.Text, font: sp.Font, size: sp.Size, spacing: sp.LetterSpacing, w: w, weight: int(sp.Weight)}
}

// textW is text's width in style st, kept per what is measured
// (measureKey).
func (a *app) textW(c *ui.Context, text string, st textStyle) float32 {
	sp := spanIn(text, st)
	key := keyOf(sp, 0)
	if w, ok := a.captionWs[key]; ok {
		return w
	}
	if a.captionWs == nil || len(a.captionWs) > 4096 {
		a.captionWs = map[measureKey]float32{}
	}
	w, _ := c.MeasureText(0, sp)
	a.captionWs[key] = w
	return w
}
