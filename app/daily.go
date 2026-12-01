package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"grove/core"
)

const dayLayout = "2006-01-02"

const (
	taskCaptured = "Captured: "
	taskDue      = "Due: "
	taskSource   = "Source: "
)

type feedItem struct {
	ID       string
	Title    string
	Captured string
	Due      string
	URL      string
	Status   string
}

type dailyTask struct {
	ID, Title, Due, Urgency string
	Imported, Planned       bool
	Group, Plan             string
	Hash                    string
}

type dailyRecord struct {
	Hash, Dismissed, Started, Thread string
	SuggestionText                   string
	Replies                          map[string]bool
	Submitted                        map[string]bool
	Plans                            map[string]dailyPlan
	Job                              *dailyJob
}

type dailyJob struct {
	Delivered, Acknowledged                      bool
	ID, Parent, Child, Input, State, Text, Error string
	Planning, ReviewRequired                     bool
}

type dailyDisk struct {
	Feed        string
	PlanPending *planBatch
	Imported    map[string]bool
	Records     map[string]*dailyRecord
}

type dailyState struct {
	action  func()
	picking chan string
	login   chan error
	recover bool
	dailyDisk
	path           string
	today          string
	gen            int
	force          bool
	items          []dailyTask
	loadedFeed     string
	feedStamp      stamp
	feedError      string
	feedReadError  string
	feedItems      []feedItem
	active         string
	cancel         context.CancelFunc
	finished       chan codexResult
	buildBridge    func() (*codexBridge, error)
	planning       chan codexResult
	cancelPlanning context.CancelFunc
	input          dailyInput
	queue          []dailySubmission
}

func newDaily(dir string) *dailyState {
	s := &dailyState{gen: -1}
	if settings := settingsPath(); settings != "" {
		root := filepath.Join(filepath.Dir(settings), "daily")
		if canonical, err := filepath.EvalSymlinks(dir); err == nil {
			dir = canonical
		}
		k := sha256.Sum256([]byte(dir))
		s.path = filepath.Join(root, fmt.Sprintf("%x", k), "actions.json")
		if raw, err := os.ReadFile(s.path); err == nil {
			if err := json.Unmarshal(raw, &s.dailyDisk); err != nil {
				// Leave the original record intact and fail closed.
				s.dailyDisk = dailyDisk{}
				s.path = ""
			}
		} else if !os.IsNotExist(err) {
			s.path = ""
		}
	}
	if s.Imported == nil {
		s.Imported = map[string]bool{}
	}
	if s.Records == nil {
		s.Records = map[string]*dailyRecord{}
	}
	s.buildBridge = func() (*codexBridge, error) {
		return localCodex(filepath.Join(filepath.Dir(settingsPath()), "codex"))
	}
	return s
}

func (s *dailyState) persist() error {
	if s.path == "" {
		return errors.New("Daily action storage is unavailable")
	}
	return writeDailyJSON(s.path, s.dailyDisk)
}

func writeDailyJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(data, '\n'))
}

func property(b *core.Block, key string) string {
	for _, kv := range b.Properties {
		if kv[0] == key {
			return kv[1]
		}
	}
	return ""
}

func taskField(b *core.Block, prefix, legacyKey string) string {
	for _, child := range b.Children {
		if field, ok := readSupertagField(firstLine(child.Content)); ok && strings.EqualFold(field.name, strings.TrimSuffix(prefix, ": ")) {
			return field.value
		}
	}
	return property(b, legacyKey)
}

// Convert only tasks marked by the old importer. Other block properties are user data.
func convertImportedTaskFields(doc *core.Document, b *core.Block) bool {
	if property(b, "grove-source-id") == "" {
		return false
	}
	var ops []core.Op
	var lines []string
	if marker(b.Content) != "" {
		if tagged := addActionSupertag(b.Content); tagged != b.Content {
			ops = append(ops, core.Op{Op: "set_content", Content: tagged})
		}
	}
	for i, kv := range b.Properties {
		var prefix string
		switch kv[0] {
		case "captured":
			prefix = taskCaptured
		case "due":
			prefix = taskDue
		case "source":
			prefix = taskSource
		default:
			continue
		}
		line := prefix + kv[1]
		if !slices.Contains(lines, line) && !slices.ContainsFunc(b.Children, func(child *core.Block) bool { return child.Content == line }) {
			lines = append(lines, line)
		}
		ops = append(ops, core.Op{Op: "set_property", Offset: i})
	}
	if len(ops) == 0 {
		return false
	}
	path := doc.PathOf(b)
	for i := range ops {
		ops[i].At = path
	}
	slices.Reverse(ops)
	if err := core.ApplyOps(doc, ops); err != nil {
		return false
	}
	for _, line := range lines {
		core.AppendBlock(doc, b, line)
	}
	return true
}

func validDate(day string) bool {
	_, err := time.Parse(dayLayout, day)
	return err == nil
}

func taskOpen(b *core.Block) bool {
	switch marker(b.Content) {
	case "TODO", "DOING", "NOW", "LATER", "WAITING":
		return true
	}
	return false
}

func taskEligible(p *pageState, b *core.Block, day string) bool {
	if !taskOpen(b) {
		return false
	}
	due, capture := taskField(b, taskDue, "due"), taskField(b, taskCaptured, "captured")
	if capture == "" {
		capture = p.date()
	}
	return capture == day || validDate(due) && due <= day
}

func taskTitle(b *core.Block) string {
	title := strings.TrimSpace(strings.TrimPrefix(firstLine(b.Content), marker(b.Content)))
	title = strings.TrimSpace(strings.TrimSuffix(title, actionTagSuffix))
	if b.Priority != "" && strings.HasPrefix(title, "[#") {
		_, rest, ok := strings.Cut(title, "]")
		if ok {
			title = strings.TrimSpace(rest)
		}
	}
	return title
}

func actionNeedsReview(text string) bool {
	lower := strings.ToLower(text)
	for _, word := range []string{"send ", "publish ", "post ", "delete ", "deploy ", "buy ", "pay ", "exploit ", "attack ", "intrusion", "malware", "pathogen", "weapon"} {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

func classifyTask(title string, imported bool) (group, plan string) {
	lower := strings.ToLower(title)
	if actionNeedsReview(title) {
		return "review", "Confirm the proposed action and its destination. Grove can prepare a draft for you to review."
	}

	if imported {
		return "review", "Review the imported task and add a nested instruction if you want a draft or summary."
	}
	for _, word := range []string{"figure out ", "decide ", "something", "?"} {
		if strings.Contains(lower, word) {
			return "review", "What decision or deliverable is needed? Add it as a nested instruction."
		}
	}
	for _, step := range []struct{ prefix, result string }{
		{"draft ", "Prepare a draft from the task notes for you to edit."},
		{"summarize ", "Summarize the supplied material and list the main points."},
		{"compare ", "Compare the options in the task notes and summarize the trade-offs."},
		{"research ", "Review the supplied material and list findings and open questions."},
	} {
		if strings.HasPrefix(lower, step.prefix) && len(lower) > len(step.prefix) {
			return "agent", step.result
		}
	}
	return "review", "What outcome should this task produce? Add the deliverable or decision in a nested instruction."
}

func taskContext(b *core.Block) string {
	var out strings.Builder
	var add func(*core.Block, int)
	add = func(b *core.Block, depth int) {
		if out.Len() >= 16000 || depth > 12 || strings.HasPrefix(b.Content, "Grove suggestion: ") || strings.HasPrefix(b.Content, "Codex: ") || strings.HasPrefix(b.Content, "Grove status: ") {
			return
		}
		fmt.Fprintf(&out, "%s- %s\n", strings.Repeat("  ", depth), b.Content)
		for _, kv := range b.Properties {
			if kv[0] != "id" && kv[0] != "collapsed" && kv[0] != "grove-source-id" {
				fmt.Fprintf(&out, "  %s:: %s\n", kv[0], kv[1])
			}
		}
		for _, child := range b.Children {
			add(child, depth+1)
		}
	}
	add(b, 0)
	return trimRunes(out.String(), 16000)
}

func (s *dailyState) feed() []feedItem {
	if s.Feed == "" {
		return nil
	}
	st, err := stampOf(s.Feed)
	if err == nil && s.loadedFeed == s.Feed && s.feedStamp == st {
		if s.feedReadError != "" {
			s.feedError = s.feedReadError
		}
		return s.feedItems
	}
	s.loadedFeed, s.feedStamp, s.feedItems = s.Feed, st, nil
	s.feedError, s.feedReadError = "", ""
	if err == nil {
		s.feedItems, err = readTaskFeed(s.Feed)
	}
	if err != nil {
		s.feedError = "Could not read the task feed. Check its path and version 1 JSON."
		s.feedReadError = s.feedError
	}
	return s.feedItems
}

func readTaskFeed(path string) ([]feedItem, error) {
	stat, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !stat.Mode().IsRegular() {
		return nil, errors.New("expected a regular JSON file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	var feed struct {
		Version int
		Items   []feedItem
	}
	if len(raw) > limit || json.Unmarshal(raw, &feed) != nil || feed.Version != 1 {
		return nil, errors.New("expected a version 1 task feed under 1 MiB")
	}
	seen := map[string]bool{}
	for _, it := range feed.Items {
		if it.ID == "" || strings.TrimSpace(it.Title) == "" || !validDate(it.Captured) || it.Due != "" && !validDate(it.Due) || it.Status != "open" && it.Status != "done" || seen[it.ID] {
			return nil, errors.New("invalid or duplicate task item")
		}
		seen[it.ID] = true
		if it.URL != "" {
			u, err := url.Parse(it.URL)
			if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(it.URL, "\r\n") {
				return nil, errors.New("invalid source URL")
			}
		}
	}
	return feed.Items, nil
}

func importedID(id string) string {
	b := sha256.Sum256([]byte("grove-feed-v1\x00" + id))
	b[6] = b[6]&15 | 0x80
	b[8] = b[8]&63 | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (a *app) dailyEdit(p *pageState) {
	a.version++
	a.g.reindex(p)
	a.markDirty(p)
}

func (a *app) dailySave(p *pageState) error {
	if err := a.open(p); err != nil {
		return err
	}
	a.save(p)
	p.st.flush()
	if err := p.st.lastWriteError(); err != nil {
		a.markDirty(p)
		return err
	}
	return nil
}

func (a *app) importDaily(day string, items []feedItem) {
	s := a.daily
	for _, it := range items {
		id := importedID(it.ID)
		if s.Imported[id] || it.Status != "open" || it.Captured > day {
			continue
		}
		if p, b := a.g.block(id); b != nil {
			if err := a.dailySave(p); err != nil {
				s.feedError = "Could not save imported tasks."
				continue
			}
			s.Imported[id] = true
			if err := s.persist(); err != nil {
				s.feedError = err.Error()
			}
			continue
		}
		// Keep first capture on its own local day, even after a closed-app gap.
		p := a.g.page(a.g.dayName(it.Captured))
		if err := a.open(p); err != nil {
			s.feedError = "Could not open the capture journal."
			continue
		}
		if !p.exists && len(p.doc.Blocks) == 1 && p.doc.Blocks[0].Content == "" && len(p.doc.Blocks[0].Properties) == 0 && len(p.doc.Blocks[0].Children) == 0 {
			// This is the empty, unwritten placeholder created by graph.page.
			_ = core.ApplyOps(p.doc, []core.Op{{Op: "delete", At: []int{0}}})
		}
		b := core.AppendBlock(p.doc, nil, addActionSupertag("TODO "+strings.Join(strings.Fields(it.Title), " ")), [2]string{"id", id}, [2]string{"grove-source-id", id})
		core.AppendBlock(p.doc, b, taskCaptured+it.Captured)
		if it.Due != "" {
			core.AppendBlock(p.doc, b, taskDue+it.Due)
		}
		if it.URL != "" {
			core.AppendBlock(p.doc, b, taskSource+it.URL)
		}
		a.dailyEdit(p)
		if err := a.dailySave(p); err != nil {
			s.feedError = "Could not save imported tasks."
			continue
		}
		s.Imported[id] = true
		if err := s.persist(); err != nil {
			s.feedError = err.Error()
		}
	}
}

// refreshDaily projects the current journal's action section without copying
// source blocks. Generated suggestions are ordinary children of the sources.
func (a *app) refreshDaily(day string, checkFeed bool) {
	s := a.daily
	if s == nil || s.path == "" {
		return
	}
	if checkFeed || day != s.today || s.force {
		last := s.feedError
		s.feedError = ""
		a.importDaily(day, s.feed())
		if last != s.feedError {
			a.version++
		}
	}
	if s.gen == a.g.gen && s.today == day && !s.force {
		return
	}
	s.force, s.today = false, day
	s.items = s.items[:0]
	pages := a.fileList()
	today := a.g.page(a.g.dayName(day))
	if !today.exists {
		pages = append(append([]*pageState(nil), pages...), today)
	}
	seen := map[string]bool{}
	for _, p := range pages {
		changed := false
		walk(p.doc.Blocks, func(b *core.Block) {
			if convertImportedTaskFields(p.doc, b) {
				changed = true
			}
			if !taskEligible(p, b, day) {
				return
			}
			if b.ID == "" {
				if _, err := core.EnsureID(p.doc, p.doc.PathOf(b), newUUID); err != nil {
					return
				}
				changed = true
			}
			id := b.ID
			if seen[id] {
				return
			}
			seen[id] = true
			title := taskTitle(b)
			imported := s.Imported[id] || property(b, "grove-source-id") != ""
			group, plan := classifyTask(title, imported)
			hash := fmt.Sprintf("%x", sha256.Sum256([]byte(taskContext(b))))
			task := dailyTask{ID: id, Title: title, Due: taskField(b, taskDue, "due"), Urgency: b.Priority, Imported: imported, Group: group, Plan: plan, Hash: hash}
			s.applyPlan(&task)
			s.items = append(s.items, task)
		})
		if changed {
			a.dailyEdit(p)
		}
	}
	slices.SortStableFunc(s.items, func(x, y dailyTask) int {
		priority := func(key string) string {
			if key == "" {
				return "Z"
			}
			return key
		}
		due := func(day string) string {
			if !validDate(day) {
				return "9999-99-99"
			}
			return day
		}
		if n := cmp.Compare(priority(x.Urgency), priority(y.Urgency)); n != 0 {
			return n
		}
		return cmp.Compare(due(x.Due), due(y.Due))
	})
	changed := false
	for _, task := range s.suggestions() {
		r := s.record(task.ID)
		p, b := a.g.block(task.ID)
		if b == nil {
			continue
		}
		// A deterministic block ID covers a crash between writing Markdown
		// and recording the suggestion in local state.
		id := importedID("suggestion:" + task.ID + ":" + task.Hash)
		text := dailySuggestionText(task)
		if r.Hash != "" && r.Hash != task.Hash {
			a.removeDailySuggestion(task.ID, r.Hash, r.SuggestionText)
		}
		if owner, old := a.g.block(id); old == nil {
			core.AppendBlock(p.doc, b, text, [2]string{"id", id})
			a.dailyEdit(p)
		} else if owner == p && withinBlock(p, b, old) && strings.HasPrefix(old.Content, "Grove suggestion: ") && old.Content != text && task.Planned {
			_, fallback := classifyTask(taskTitle(b), task.Imported)
			if old.Content == "Grove suggestion: "+fallback || old.Content == "Grove suggestion: Local suggestion — "+fallback {
				if core.ApplyOps(p.doc, []core.Op{{Op: "set_content", At: p.doc.PathOf(old), Content: text}}) == nil {
					a.dailyEdit(p)
				}
			}
		}
		if r.Hash != task.Hash || r.SuggestionText != text {
			r.Hash, r.SuggestionText = task.Hash, text
			changed = true
		}
	}
	if changed {
		if err := s.persist(); err != nil {
			a.notice = err.Error()
		}
	}
	if len(a.dailyCarry(today)) != 0 && dailyParent(today) == nil {
		if err := a.open(today); err != nil {
			a.notice = "Could not open Today for carried tasks."
		} else if dailyParent(today) == nil {
			core.AppendBlock(today.doc, nil, dailyParentLink, [2]string{"id", importedID("action-item-parent:" + day)})
			a.dailyEdit(today)
		}
	}
	s.gen = a.g.gen
	a.version++
}

func (s *dailyState) record(id string) *dailyRecord {
	if s.Records[id] == nil {
		s.Records[id] = &dailyRecord{}
	}
	return s.Records[id]
}

func (s *dailyState) suggestions() []dailyTask {
	var out []dailyTask
	for _, task := range s.items {
		r := s.Records[task.ID]
		if r != nil && (r.Dismissed == task.Hash || r.Started == task.Hash || r.Job != nil && (r.Job.State == "Running" || r.Job.State == "Needs your review")) {
			continue
		}
		out = append(out, task)
		if len(out) == 3 {
			break
		}
	}
	return out
}

func dailySuggestionText(task dailyTask) string {
	label := "Local suggestion"
	if task.Planned {
		label = pick(task.Group == "agent", "Agent can handle", "Needs your review")
	}
	return "Grove suggestion: " + label + " — " + task.Plan
}

// Leave user edits or conversation under a generated child intact.
func (a *app) removeDailySuggestion(taskID, hash, text string) {
	p, b := a.g.block(taskID)
	owner, child := a.g.block(importedID("suggestion:" + taskID + ":" + hash))
	if p == nil || owner != p || child == nil || child.Content != text || a.editing == child || len(child.Children) > 0 || !immediateDailyChild(p, b, child) {
		return
	}
	if core.ApplyOps(p.doc, []core.Op{{Op: "delete", At: p.doc.PathOf(child)}}) == nil {
		a.dailyEdit(p)
	}
}

func (a *app) dismissDaily(task dailyTask) {
	s := a.daily
	r := s.record(task.ID)
	old := r.Dismissed
	r.Dismissed = task.Hash
	if err := s.persist(); err != nil {
		r.Dismissed = old
		a.notice = err.Error()
		return
	}
	a.removeDailySuggestion(task.ID, task.Hash, dailySuggestionText(task))
	s.force = true
}
