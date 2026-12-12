package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

type linkTypeForm struct {
	name, err string
	ref       ui.Ref
	done      int // 1 creates the type, -1 returns to the picker
}

// Configured types use the link picker. Action Item remains part of
// Grove's task workflow, independent of assigning a note's type.
func (a *app) pickerType(name string) bool {
	return !strings.EqualFold(name, actionSupertag) && templateBlock(a.g.find(name)) != nil
}

// Keep newly authored type hashtags as literal Markdown. Saved tags
// still round-trip and live queries use the same syntax as before.
func (a *app) escapeTypeHashtags(text string, existing map[string]bool) (string, []int) {
	if !strings.ContainsRune(text, '#') || core.IsQuery(text) {
		return text, nil
	}
	var starts []int
	core.ScanTagsAt(text, func(name string, start, _ int) {
		if !existing[strings.ToLower(name)] && a.pickerType(name) {
			starts = append(starts, start)
		}
	})
	if len(starts) == 0 {
		return text, nil
	}
	runes := []rune(text)
	var out strings.Builder
	from := 0
	for _, at := range starts {
		out.WriteString(string(runes[from:at]))
		out.WriteByte('\\')
		from = at
	}
	out.WriteString(string(runes[from:]))
	return out.String(), starts
}

func (a *app) finishTypeHashtags() {
	if a.editing == nil {
		return
	}
	text, starts := a.escapeTypeHashtags(a.editing.Content, a.editTags)
	if len(starts) == 0 {
		return
	}
	reposition := func(at int) int {
		return at + sort.Search(len(starts), func(i int) bool { return starts[i] >= at })
	}
	anchor, caret := reposition(a.anchor), reposition(a.caret)
	ac := a.ac
	a.putText(text, caret)
	a.anchor, a.wantAnchor = anchor, anchor
	if ac != nil && ac.kind == tokLinkType {
		ac.start = reposition(ac.start)
		a.ac = ac
	}
	a.notice = "Use the [[link]] picker to assign a note type."
}

func linkEndingAt(text string, caret int) string {
	for _, t := range tokenize(text) {
		if t.kind == tokLink && t.end+2 == caret {
			return strings.TrimSpace(t.target)
		}
	}
	return ""
}

// closeTypedLink accepts typed closers as well as the ones Grove paired
// for the user. Typing over an automatic bracket advances the caret.
func (a *app) closeTypedLink(c *ui.Context, prev, text string, caret int) bool {
	before := []rune(prev)
	if at := caret - 1; at < len(before) && before[at] == ']' {
		if name := linkEndingAt(prev, caret); name != "" {
			a.putText(prev, caret)
			a.offerLinkType(name, prev, caret)
			c.Invalidate()
			return true
		}
		if name := linkEndingAt(prev, caret+1); name != "" {
			a.putText(prev, caret)
			c.Invalidate()
			return true
		}
	}
	if name := linkEndingAt(text, caret); name != "" {
		a.offerLinkType(name, text, caret)
	}
	return false
}

func (a *app) newLinkTarget(name string) bool {
	if name == "" || strings.ContainsAny(name, "[]\r\n") || strings.HasPrefix(core.PageFileFor(name, a.g.dateFmt), "journals/") {
		return false
	}
	p := a.g.find(name)
	return p == nil || p != a.cur && !p.exists && !p.unsaved()
}

// A link alone can be saved before the user leaves its closing brackets.
// Ignore that occurrence when checking whether the target is new.
func (a *app) linkPreviouslyUsed(name, text string) bool {
	for p, n := range a.g.linked[strings.ToLower(name)] {
		if p != a.cur || n > 1 {
			return true
		}
		found := false
		walk(p.doc.Blocks, func(b *core.Block) {
			if b != a.editing {
				for _, ref := range b.PageRefs {
					found = found || strings.EqualFold(ref, name)
				}
			}
		})
		if found {
			return true
		}
	}
	n := 0
	for _, t := range tokenize(text) {
		if t.kind == tokLink && strings.EqualFold(strings.TrimSpace(t.target), name) {
			n++
		}
	}
	return n > 1
}

func (a *app) hasNoteType() bool {
	for p := range a.g.templates {
		if a.pickerType(p.name) {
			return true
		}
	}
	return false
}

func (a *app) noteTypes() []acItem {
	var types []acItem
	for p := range a.g.templates {
		if a.pickerType(p.name) {
			types = append(types, acItem{name: p.name, p: p})
		}
	}
	sort.Slice(types, func(i, j int) bool {
		return strings.ToLower(types[i].name) < strings.ToLower(types[j].name)
	})
	return types
}

func (a *app) pageType(tags []string) string {
	for _, tag := range tags {
		if a.pickerType(tag) {
			return tag
		}
	}
	return ""
}

func (a *app) offerLinkType(name, text string, caret int) {
	if !a.newLinkTarget(name) || a.linkPreviouslyUsed(name, text) {
		return
	}
	types := a.noteTypes()
	a.acShut = text
	a.ac = &completion{kind: tokLinkType, start: caret, target: name, chosen: len(types) + 1,
		items: append(types, acItem{name: "New type…", create: true}, acItem{name: "Just link"})}
}

func (ac *completion) typeCount() int { return len(ac.items) - 2 }

func (ac *completion) revealType() {
	if ac.kind == tokLinkType && ac.chosen < ac.typeCount() {
		ac.list.ScrollIntoView(ac.chosen)
	}
}

func (a *app) linkTypeChoices(c *ui.Context, ac *completion) {
	if ac.newType != nil {
		a.linkTypeName(c, ac)
		return
	}
	tsCaption.on(ui.Text(c.Key("type title"), "Choose type for "+ac.target)).
		TextColor(a.th.text2).Height(acHeadH).Padding(6, 8, 0, 8).SingleLine().Shrink(0)
	row := func(i int) {
		it := ac.items[i]
		r := ui.Row(c.Key(i)).Height(acRowH).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).
			Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(it.name)
		if i == ac.chosen || r.Hovered() {
			r.Background(a.th.hover)
		}
		r.Children(func() {
			switch {
			case it.create:
				iconEl(c, "plus", a.th.text2)
			case it.p == nil:
				iconEl(c, "link", a.th.text2)
			default:
				a.tagIcon(c, it.name, 19, a.th.text2)
			}
			tsUI.on(ui.Text(c, it.name)).TextColor(a.th.text).SingleLine().Grow(1)
		})
		if r.Clicked() {
			a.selectCompletion(a.text, a.caret, it)
			if a.editing != nil && ac.newType == nil {
				a.ref(a.editing).Focus()
			}
			c.Invalidate()
		}
	}
	n := ac.typeCount()
	if n > 0 {
		ui.List(c.Key("link types"), &ac.list, n, row).Height(float32(min(acTypeRows, n) * acRowH))
	}
	row(n)
	row(n + 1)
}

func (a *app) linkTypeName(c *ui.Context, ac *completion) {
	form := ac.newType
	th := a.th
	tsCaption.on(ui.Text(c.Key("type title"), "New type for "+ac.target)).
		TextColor(th.text2).Height(acHeadH).Padding(6, 8, 0, 8).SingleLine().Shrink(0)
	tsUI.on(ui.TextInputBase(c.Key("type name"), &form.name).Bind(&form.ref).Label("Type name")).
		Placeholder("Type name").Height(acRowH).Margin(0, 6).PaddingX(8).Radius(6).Background(th.surface).
		TextColor(th.text).PlaceholderColor(th.text2).FocusRingColor(th.accent).
		OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Key == ui.KeyEnter && k.Mods == 0:
				form.name, form.done = k.Text(), 1
			case k.Key == ui.KeyEscape && k.Mods == 0:
				form.done = -1
			default:
				return false
			}
			c.Invalidate()
			return true
		})
	if form.err != "" {
		tsUI.on(ui.Text(c.Key("type error"), form.err)).TextColor(th.canceledText).Padding(4, 8)
	}
	ui.Row(c.Key("type actions")).Padding(2, 6).Gap(6).Justify(ui.End).Children(func() {
		if a.button(c, "cancel type", "Cancel", false).Clicked() {
			form.done = -1
		}
		if a.button(c, "create type", "Create type", true).Clicked() {
			form.done = 1
		}
	})
	if form.done == 0 {
		return
	}
	done := form.done
	form.done = 0
	if done > 0 {
		if err := a.createLinkType(ac.target, form.name); err != nil {
			form.err = err.Error()
			form.ref.Focus()
			c.Invalidate()
			return
		}
		a.ac = nil
	} else {
		ac.newType = nil
		ac.chosen = len(ac.items) - 1
	}
	if a.editing != nil {
		a.refocusEditor()
	}
	c.Invalidate()
}

// Create a header with the chosen tag. The regular page view exposes
// its fields on demand, even before their lines are written.
func (a *app) createTypedLinkPage(name string, definition *pageState) error {
	if templateBlock(definition) == nil {
		return fmt.Errorf("%s has no template", definition.name)
	}
	rel, doc, err := a.typedLinkDoc(name, definition.name)
	if err != nil {
		return err
	}
	return a.writeTypedLink(name, definition.name, rel, doc)
}

func (a *app) typedLinkDoc(name, tag string) (string, *core.Document, error) {
	if !a.newLinkTarget(name) {
		return "", nil, fmt.Errorf("%q already exists", name)
	}
	rel, err := a.tagPageFile(name, a.g.find(name))
	if err != nil {
		return "", nil, err
	}
	doc := core.ParseBytes(nil)
	if _, err := core.AddPageTag(doc, tag, func(string) []core.Field { return nil }); err != nil {
		return "", nil, err
	}
	return rel, doc, nil
}

func (a *app) writeTypedLink(name, tag, rel string, doc *core.Document) error {
	if err := a.writeNewLinkPage(name, rel, doc); err != nil {
		return err
	}
	a.notice = fmt.Sprintf("Created %q as %s.", name, tag)
	return nil
}

func (a *app) writeNewLinkPage(name, rel string, doc *core.Document) error {
	if _, err := core.WriteBacked(a.dir, rel, nil, false, core.Serialize(doc), a.clock()); err != nil {
		return err
	}
	st, err := stampOf(filepath.Join(a.dir, filepath.FromSlash(rel)))
	if err != nil {
		return err
	}
	a.added(pageFile{name: name, rel: rel}, st)
	return nil
}

func (a *app) createLinkType(target, typed string) error {
	name := tagName(typed)
	if name == "" || strings.ContainsAny(name, "[]#\r\n") {
		return errors.New("Enter a type name without brackets, # or line breaks.")
	}
	if strings.EqualFold(target, name) {
		return errors.New("Give the type a different name from the linked note.")
	}
	p := a.g.find(name)
	if templateBlock(p) != nil {
		return a.createTypedLinkPage(target, p)
	}
	if !a.newLinkTarget(name) {
		return fmt.Errorf("%q is already a page. Configure its supertag there or choose another name.", name)
	}
	rel, doc, err := a.typedLinkDoc(target, name)
	if err != nil {
		return err
	}
	typeRel, err := a.tagPageFile(name, p)
	if err != nil {
		return err
	}
	if strings.EqualFold(typeRel, rel) {
		return errors.New("The type and the linked note would use the same file.")
	}
	typePage := &pageState{doc: core.ParseBytes(nil)}
	if _, err := ensureSupertagTemplate(typePage); err != nil {
		return err
	}
	if err := a.writeNewLinkPage(name, typeRel, typePage.doc); err != nil {
		return err
	}
	if err := a.writeTypedLink(target, name, rel, doc); err != nil {
		return fmt.Errorf("Created the %q type. Could not create %q: %w", name, target, err)
	}
	return nil
}
