package main

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"time"

	"grove/core"
)

const dayLayout = "2006-01-02"

const (
	taskCaptured = "Captured: "
	taskDue      = "Due: "
)

// dailyState is what Today carries: the open tasks from other pages that
// are due, or were captured, on the current day.
type dailyState struct {
	today string
	gen   int
	items []carriedTask
}

type carriedTask struct {
	p *pageState
	b *core.Block
}

func (a *app) startDailyFeature() {
	a.daily = &dailyState{gen: -1}
}

func (a *app) dailyTick() {
	if a.daily != nil {
		a.refreshDaily(a.clock().Format(dayLayout))
	}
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

// importedID is the stable id of a block Grove writes, such as Today's
// [[Action Item]] parent, so an edited one is still found.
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

// refreshDaily finds the tasks Today carries, without copying them: they
// stay on their own pages and show as projected rows.
func (a *app) refreshDaily(day string) {
	s := a.daily
	if s.gen == a.g.gen && s.today == day {
		return
	}
	s.today = day
	s.items = s.items[:0]
	today := a.g.page(a.g.dayName(day))
	type ranked struct {
		carriedTask
		due, urgency string
	}
	var tasks []ranked
	seen := map[*core.Block]bool{}
	for _, p := range a.fileList() {
		if p == today {
			continue // Tasks written in Today stay in place.
		}
		walk(p.doc.Blocks, func(b *core.Block) {
			if seen[b] || !taskEligible(p, b, day) {
				return
			}
			seen[b] = true
			tasks = append(tasks, ranked{carriedTask{p, b}, taskField(b, taskDue, "due"), b.Priority})
		})
	}
	slices.SortStableFunc(tasks, func(x, y ranked) int {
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
		if n := cmp.Compare(priority(x.urgency), priority(y.urgency)); n != 0 {
			return n
		}
		return cmp.Compare(due(x.due), due(y.due))
	})
	for _, t := range tasks {
		s.items = append(s.items, t.carriedTask)
	}
	if len(s.items) != 0 && dailyParent(today) == nil {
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
