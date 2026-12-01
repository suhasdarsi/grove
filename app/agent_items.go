package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

const agentField = "Agent"

type agentItemKind struct {
	section, tag, legacy, singular string
}

var agentItemKinds = [...]agentItemKind{
	{"instructions", "instructions", "Agent instruction", "instruction"},
	{"memory", "memories", "Agent memory", "memory"},
	{"skills", "skills", "Agent skill", "skill"},
}

func agentKind(section string) agentItemKind {
	for _, kind := range agentItemKinds {
		if kind.section == section {
			return kind
		}
	}
	return agentItemKind{}
}

func agentItemTag(name string) agentItemKind {
	for _, kind := range agentItemKinds {
		if strings.EqualFold(kind.tag, name) || strings.EqualFold(kind.legacy, name) {
			return kind
		}
	}
	return agentItemKind{}
}

func agentTags(b *core.Block) (kind agentItemKind, count int) {
	supertagNames(b.Content, func(name string) {
		if match := agentItemTag(name); match.tag != "" && match != kind {
			kind, count = match, count+1
		}
	})
	return
}

func tagAgentItem(doc *core.Document, b *core.Block, kind agentItemKind, page string) error {
	content := addSupertag(b.Content, kind.tag)
	tagged := false
	supertagNames(content, func(name string) { tagged = tagged || strings.EqualFold(name, kind.tag) })
	if !tagged {
		// A tag beside a fenced line belongs to the code. Keep it on its own line.
		content = "#[[" + kind.tag + "]]\n" + b.Content
	}
	if err := core.ApplyOps(doc, []core.Op{{Op: "set_content", At: doc.PathOf(b), Content: content}}); err != nil {
		return err
	}
	return appendSupertagField(doc, b, supertagField{name: agentField, value: "[[" + page + "]]"})
}

func (a *app) migrateAgentItems(page *pageState) error {
	pre := page.doc.Pre()
	if pre == nil || property(pre, "agent-items-version") == "2" {
		return nil
	}
	id := agentNoteID(page)
	if err := a.refreshAgentItemPage(page); err != nil {
		return err
	}
	if agentNoteID(page) != id {
		return fmt.Errorf("The agent note identity changed. Reopen it before continuing.")
	}
	version := property(page.doc.Pre(), "agent-items-version")
	if version == "2" {
		return nil
	}
	profile, known := a.daily.agentProfileByID(id)
	if !known {
		return nil
	}
	// Work on a copy so an unsuccessful migration leaves the old note intact.
	doc := page.doc.Clone()
	for _, kind := range agentItemKinds {
		section := agentSectionIn(doc, kind.section)
		query := queryBlockFor(kind, profile.Handle)
		if section == nil {
			core.AppendBlock(doc, nil, query, [2]string{"agent-section", kind.section},
				[2]string{"id", agentSectionID(profile, kind.section)})
			continue
		}
		originalLabel := ""
		if _, tagged := parseSupertagQuery(section.Content); !tagged {
			originalLabel = strings.TrimSpace(section.Content)
			if err := core.ApplyOps(doc, []core.Op{{Op: "set_content", At: doc.PathOf(section), Content: query}}); err != nil {
				return err
			}
		}
		// A previously migrated item may have been deliberately untagged.
		var oldEntries []*core.Block
		if version == "" {
			oldEntries = section.Children
		}
		for _, b := range oldEntries {
			existing, count := agentTags(b)
			if count > 1 || count == 1 && existing != kind || valueOfSupertagField(b, agentField) != "" {
				continue
			}
			if field, _ := findSupertagField(b, agentField); field != nil {
				continue
			}
			field := supertagField{name: agentField, value: "[[" + page.name + "]]"}
			var err error
			if count == 1 {
				err = appendSupertagField(doc, b, field)
			} else {
				err = tagAgentItem(doc, b, kind, page.name)
			}
			if err != nil {
				return err
			}
		}
		if originalLabel != "" && !strings.EqualFold(originalLabel, kind.section) &&
			!strings.EqualFold(originalLabel, kind.tag) {
			core.AppendBlock(doc, section, originalLabel)
		}
	}
	offset := len(doc.Pre().Properties)
	for i, kv := range doc.Pre().Properties {
		if kv[0] == "agent-items-version" {
			offset = i
			break
		}
	}
	if err := core.ApplyOps(doc, []core.Op{{Op: "set_property", At: doc.PathOf(doc.Pre()),
		Offset: offset, Content: "agent-items-version:: 2"}}); err != nil {
		return err
	}
	a.replaceDoc(page, doc)
	a.version++
	a.markDirty(page)
	return a.dailySave(page)
}

// Read the reference from the same field the Supertags table edits. Multiple
// Agent values and free text are ambiguous, even if the first link is valid.
func agentItemTarget(b *core.Block) string {
	value, count := "", 0
	for _, child := range b.Children {
		if field, ok := readSupertagField(child.Content); ok && strings.EqualFold(field.name, agentField) {
			value, count = field.value, count+1
		}
	}
	for _, kv := range b.Properties {
		if strings.EqualFold(kv[0], agentField) {
			value, count = kv[1], count+1
		}
	}
	if count != 1 || !strings.HasPrefix(value, "[[") || !strings.HasSuffix(value, "]]") {
		return ""
	}
	name := value[2 : len(value)-2]
	if strings.ContainsAny(name, "[]\r\n") {
		return ""
	}
	return strings.TrimSpace(name)
}

func (a *app) isAssignedAgentItem(b *core.Block) bool {
	_, tags := agentTags(b)
	return tags != 0 && agentNoteID(a.g.find(agentItemTarget(b))) != ""
}

func agentEntryText(text string) string {
	runes := []rune(text)
	var out strings.Builder
	from := 0
	for _, token := range tokenize(text) {
		if token.kind != tokTag {
			continue
		}
		start, end := token.start, token.end
		if start >= 3 && end+2 <= len(runes) && string(runes[start-3:start]) == "#[[" && string(runes[end:end+2]) == "]]" {
			start, end = start-3, end+2
		}
		out.WriteString(string(runes[from:start]))
		from = end
	}
	out.WriteString(string(runes[from:]))
	return strings.TrimSpace(out.String())
}

type agentItem struct {
	taggedBlock
	kind     agentItemKind
	agent    string
	local    bool
	approved bool
	title    string
	lines    []string
	seal     string
}

type agentItemGrant struct {
	Agent, Entry, Tag, Source string
}

func (it agentItem) grant() agentItemGrant {
	return agentItemGrant{it.agent, it.b.ID, it.kind.legacy, it.p.rel}
}

func (g agentItemGrant) key() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{g.Agent, g.Entry, g.Tag, g.Source}, "\x00"))))
}

func (a *app) agentItemLines(b *core.Block) []string {
	var out []string
	var visit func(*core.Block)
	visit = func(parent *core.Block) {
		var fields []supertagField
		blockSupertagNames(parent, func(name string) { fields = append(fields, a.supertagFields(name)...) })
		for _, child := range parent.Children {
			field, fieldLike := readSupertagField(firstLine(child.Content))
			if fieldLike && (strings.EqualFold(field.name, agentField) || slices.ContainsFunc(fields, func(f supertagField) bool {
				return strings.EqualFold(field.name, f.name)
			})) {
				continue
			}
			if a.isAssignedAgentItem(child) || isSupertagQuerySource(child.Content) || strings.HasPrefix(strings.TrimSpace(child.Content), "@") || strings.HasPrefix(child.Content, "Codex: ") || strings.HasPrefix(child.Content, "Claude: ") || strings.HasPrefix(child.Content, "Grove status: ") {
				continue
			}
			if line := agentEntryText(child.Content); line != "" {
				out = append(out, line)
			}
			visit(child)
		}
	}
	visit(b)
	return out
}

func (a *app) agentItemFor(owner *pageState, kind agentItemKind, entry taggedBlock) agentItem {
	section := agentSection(owner, kind.section)
	it := agentItem{taggedBlock: entry, kind: kind, agent: agentNoteID(owner),
		local: entry.p == owner && section != nil && slices.Contains(section.Children, entry.b),
		title: agentEntryText(entry.b.Content), lines: a.agentItemLines(entry.b)}
	effective, _ := json.Marshal(append([]string{it.title}, it.lines...))
	it.seal = fmt.Sprintf("%x", sha256.Sum256(effective))
	it.approved = it.local || it.b.ID != "" && a.daily.AgentItemGrants[it.grant().key()] == it.seal && uniqueEntryID(it)
	return it
}

func (a *app) agentItems(page *pageState, kind agentItemKind) []agentItem {
	if page == nil || kind.tag == "" {
		return nil
	}
	return a.agentItemsFromQuery(page, kind, agentSupertagQuery(kind, page))
}

func (a *app) agentItemsFromQuery(page *pageState, kind agentItemKind, query supertagQuery) []agentItem {
	var local, external []agentItem
	for _, entry := range a.querySupertags(query) {
		tag, count := agentTags(entry.b)
		if count != 1 || tag != kind || a.g.find(agentItemTarget(entry.b)) != page {
			continue
		}
		it := a.agentItemFor(page, kind, entry)
		if it.local {
			local = append(local, it)
		} else {
			external = append(external, it)
		}
	}
	return append(local, external...)
}

func uniqueEntryID(it agentItem) bool {
	count := 0
	walk(it.p.doc.Blocks, func(b *core.Block) {
		if b.ID == it.b.ID {
			count++
		}
	})
	return count == 1
}

// Refresh only sources that could have an effect. A future approval always
// rechecks its source, so a new unindexed external tag cannot confer access.
func (a *app) refreshAgentItemSources(page *pageState, kinds ...agentItemKind) error {
	if err := a.refreshAgentItemPage(page); err != nil {
		return err
	}
	visited := map[*pageState]bool{page: true}
	if len(kinds) == 0 {
		kinds = agentItemKinds[:]
	}
	for _, kind := range kinds {
		for _, entry := range a.agentItems(page, kind) {
			if entry.approved && !visited[entry.p] {
				visited[entry.p] = true
				if err := a.refreshAgentItemPage(entry.p); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (a *app) refreshAgentItemPage(page *pageState) error {
	if err := a.open(page); err != nil {
		return err
	}
	page.st.flush()
	if _, err := os.Stat(page.st.path); err != nil {
		return err
	}
	if data, changed := page.st.changedOnDisk(); changed {
		dirty := page.dirty
		a.reload(page, data, a.now)
		if dirty {
			return fmt.Errorf("%s changed on disk. Save and review the source before continuing.", page.name)
		}
	}
	if !page.exists {
		return fmt.Errorf("Could not find %s. Review the source before running the agent.", page.name)
	}
	if page.dirty {
		a.g.reindex(page)
	}
	return nil
}

func (a *app) setAgentItemApproval(page *pageState, shown agentItem, approve bool) {
	foundPage, err := a.findAgentNote(shown.agent)
	if err != nil || foundPage != page || a.refreshAgentItemPage(page) != nil || agentNoteID(page) != shown.agent ||
		shown.p != page && a.refreshAgentItemPage(shown.p) != nil {
		a.notice = "Could not verify this agent item. Open its source and try again."
		return
	}
	for _, it := range a.agentItems(page, shown.kind) {
		if it.b != shown.b || it.p != shown.p || it.seal != shown.seal || it.local {
			continue
		}
		if approve {
			if a.blockID(acItem{p: it.p, b: it.b}) == "" || a.dailySave(it.p) != nil {
				a.notice = "Could not save the item identity."
				return
			}
		}
		if approve && (it.title == "" || !uniqueEntryID(it)) {
			a.notice = "Give this item a unique identity and some text before approving it."
			return
		}
		key := it.grant().key()
		grants := a.daily.AgentItemGrants
		before, had := grants[key]
		if approve {
			grants[key] = it.seal
		} else {
			delete(grants, key)
		}
		if err := a.daily.persist(); err != nil {
			if had {
				grants[key] = before
			} else {
				delete(grants, key)
			}
			a.notice = err.Error()
		}
		a.version++
		return
	}
	a.notice = "The item changed. Review its current text before approving it."
}

func boundedAgentLines(lines []string, maxEntries, maxBytes int) (text string, loaded, skipped int) {
	var out strings.Builder
	for _, line := range lines {
		if skipped != 0 || loaded == maxEntries || out.Len()+len(line)+1 > maxBytes {
			skipped++
			continue
		}
		out.WriteString(line)
		out.WriteByte('\n')
		loaded++
	}
	return out.String(), loaded, skipped
}

func (a *app) agentEntriesText(page *pageState, kind string, maxEntries, maxBytes int) (string, int, int) {
	var lines []string
	for _, it := range a.agentItems(page, agentKind(kind)) {
		if it.approved && it.title != "" {
			lines = append(lines, strings.Join(append([]string{it.title}, it.lines...), "\n"))
		}
	}
	return boundedAgentLines(lines, maxEntries, maxBytes)
}

func (a *app) supertagQueryProjection(c *ui.Context, r row, it agentItem, query *core.Block) {
	ownerView := it.agent != "" && !it.local && agentNoteID(a.shown) == it.agent
	var menu func(*ui.Menu)
	page := a.shown
	if ownerView && it.approved {
		menu = func(m *ui.Menu) {
			if m.Item("Revoke access").Chosen() {
				a.queueThreadAction(c, func() { a.setAgentItemApproval(page, it, false) })
			}
		}
	}
	a.outlineRowView(c.Key("item"), r, false, menu, func() {
		source := tsCaption.on(ui.Text(c.Key("source"), r.p.name)).SingleLine().Shrink(1).MinWidth(0).
			TextColor(a.th.link).Label("Open original in " + r.p.name).Role(ui.RoleButton).Focusable().
			Tooltip("Open original in " + r.p.name).Cursor(ui.CursorPointer)
		if source.Clicked() || source.Shortcut(0, ui.KeyEnter) {
			a.openOutlineSource(c, r)
		}
		if it.agent != "" {
			q, _ := parseSupertagQuery(query.Content)
			ownerImplied := strings.EqualFold(q.field, agentField) && agentNoteID(a.queryAgent(q.value)) == it.agent
			if profile, found := a.daily.agentProfileByID(it.agent); found && !ownerImplied {
				tsCaption.on(ui.Text(c, "@"+profile.Handle)).SingleLine().Shrink(1).TextColor(a.th.text2)
			}
		}
		if it.agent != "" && !it.local {
			state := pick(it.approved, "Approved", "Pending approval")
			tsCaption.on(ui.Text(c, state)).SingleLine().Shrink(0).TextColor(a.th.text2)
			if ownerView && !it.approved {
				approve := a.threadSecondary(c, "Approve").Focusable().Role(ui.RoleButton)
				if approve.Clicked() || approve.Shortcut(0, ui.KeyEnter) || approve.Shortcut(0, ui.KeySpace) {
					a.queueThreadAction(c, func() { a.setAgentItemApproval(page, it, true) })
				}
			}
		}
	})
	if it.agent != "" && !it.approved && len(it.lines) != 0 {
		preview, _, more := boundedAgentLines(it.lines, 8, 1100)
		preview = strings.TrimSpace(preview)
		if more > 0 {
			preview += "\nOpen the original to review the rest."
		}
		tsCaption.on(ui.Text(c, preview)).TextColor(a.th.text2).Padding(0, a.gut, 8, a.gut+float32(r.depth+1)*24)
	}
}

func (a *app) ownedAgentQuery(r row) agentItemKind {
	kind := agentKind(property(r.b, "agent-section"))
	if a.daily == nil || r.projected || r.ref || r.p != a.shown || kind.tag == "" || agentSection(r.p, kind.section) != r.b {
		return agentItemKind{}
	}
	q, parsed := parseSupertagQuery(r.b.Content)
	if !parsed || !q.valid || agentItemTag(q.tag) != kind ||
		!strings.EqualFold(q.field, agentField) || a.queryAgent(q.value) != r.p {
		return agentItemKind{}
	}
	_, known := a.daily.agentProfileByID(agentNoteID(r.p))
	if !known {
		return agentItemKind{}
	}
	return kind
}

func (a *app) agentMemoryCount(c *ui.Context, page *pageState) {
	_, loaded, remaining := a.agentEntriesText(page, "memory", agentMemoryLimit, agentMemoryBytes)
	label := fmt.Sprintf("%d of %d memory entries loaded", loaded, agentMemoryLimit)
	if remaining > 0 {
		label += fmt.Sprintf(" · %d entries not loaded", remaining)
	}
	tsCaption.on(ui.Text(c, label)).SingleLine().Shrink(1).MinWidth(0).TextColor(a.th.text2)
}

func (a *app) readSharedAgentItems(expression string) (string, error) {
	query, parsed := parseSupertagQuery(expression)
	kind := agentItemTag(query.tag)
	if !parsed || !query.valid || kind.tag == "" || !strings.EqualFold(query.field, agentField) {
		return "", fmt.Errorf("Use /read #memories | Agent = @name :: your request.")
	}
	owner := a.queryAgent(query.value)
	if owner == nil {
		return "", fmt.Errorf("Choose a known agent note in the query's Agent field.")
	}
	id := agentNoteID(owner)
	if err := a.refreshAgentItemSources(owner, kind); err != nil {
		return "", err
	}
	if agentNoteID(owner) != id {
		return "", fmt.Errorf("The source agent note changed. Review it and try again.")
	}
	var lines []string
	for _, it := range a.agentItemsFromQuery(owner, kind, query) {
		if it.approved && it.title != "" {
			entry := strings.Join(append([]string{it.title}, it.lines...), "\n")
			data, _ := json.Marshal(memorySecretPattern.ReplaceAllString(entry, "«redacted»"))
			lines = append(lines, string(data))
		}
	}
	reference, count, _ := boundedAgentLines(lines, 20, 6000)
	if count == 0 {
		return "", fmt.Errorf("That query has no approved reference entries within the read limit.")
	}
	profile, _ := a.daily.agentProfileByID(id)
	return fmt.Sprintf("Reference collection %s from @%s\n%s", kind.tag, profile.Handle, reference), nil
}

func agentMemoryLeaf(b *core.Block) bool {
	field, _ := findSupertagField(b, agentField)
	return len(b.Children) == 0 || len(b.Children) == 1 && b.Children[0] == field && len(field.Children) == 0
}

func replaceAgentMemoryText(original, next string) string {
	supertagNames(original, func(name string) { next = addSupertag(next, name) })
	return next
}

func (a *app) canOpenAgentMemory(agent string, owner *pageState, entry *core.Block) bool {
	page, err := a.findAgentNote(agent)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(a.agentItems(page, agentKind("memory")), func(it agentItem) bool {
		return it.b == entry && it.p == owner
	})
}

func (a *app) addAgentItem(r row) bool {
	kind := a.ownedAgentQuery(r)
	if kind.tag == "" || r.p.doc.PathOf(r.b) == nil {
		return false
	}
	if a.editing != nil && a.editing != r.b {
		a.syncText(a.text)
		a.stopEditing()
	}
	var entry *core.Block
	if a.changeAgentPage(r.p, func() error {
		r.b.SetCollapsed(false)
		entry = core.AppendBlock(r.p.doc, r.b, "")
		return tagAgentItem(r.p.doc, entry, kind, r.p.name)
	}) {
		a.cur = r.p
		a.edit(entry, 0)
	}
	return true
}

// A queued or retried request can outlive a grant. Compare what would load
// now before starting a provider with the previously assembled request.
func (a *app) checkDailyAgentContext(record *dailyRecord) error {
	profile := a.daily.builtInAgent()
	run := record.Job.TaskAgent
	if record.Agent != nil {
		run = record.Job.Agent
		profile, _ = a.daily.agentProfileByID(record.Agent.ProfileID)
	}
	if record.Job.Grove != nil {
		run, profile = record.Job.Agent, groveAgent()
	}
	if run != nil && run.Project != "" {
		if err := a.checkProjectRun(run, record.Job, profile); err != nil {
			return err
		}
	}
	if run != nil && len(run.Images)+len(run.Files) != 0 {
		p, parent := a.g.block(record.Job.Parent)
		childPage, child := a.g.block(record.Job.Child)
		if p == nil || childPage != p || !immediateDailyChild(p, parent, child) {
			return fmt.Errorf("The attachment’s request moved. Review it and send a new mention.")
		}
		refs := a.mentionAttachments(row{p: p, b: child, parent: parent})
		if !slices.Equal(refs.images, run.Images) || !slices.Equal(refs.files, run.Files) {
			return fmt.Errorf("The attachments changed. Review them and send a new mention.")
		}
	}
	if run == nil || run.ContextVersion == "" {
		return nil
	}
	if profile.ID == "" || profile.Archived {
		return fmt.Errorf("This agent is unavailable.")
	}
	prompt := ""
	if run.Skill != "" {
		prompt = "/skill " + run.Skill
	}
	if run.ReadQuery != "" {
		prompt = "/read " + run.ReadQuery
	}
	current, _, err := a.agentContext(profile, prompt)
	if err != nil || current.Version != run.ContextVersion {
		return fmt.Errorf("Agent guidance or approval changed. Submit a new mention to use the current guidance.")
	}
	return nil
}
