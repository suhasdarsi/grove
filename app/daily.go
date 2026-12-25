package main

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"grove/core"
)

const dayLayout = "2006-01-02"

const (
	taskCaptured = "Captured: "
	taskDue      = "Due: "
)

// dailyState is what Today carries: the open tasks from other pages that
// are due, or were captured, on the current day. Showing them writes
// nothing: they stay on their own pages.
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
	if a.daily != nil && !a.prefs.NoCarry {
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
	if child, value := findSupertagField(b, strings.TrimSuffix(prefix, ": ")); child != nil {
		return value
	}
	return property(b, legacyKey)
}

func taskOpen(b *core.Block) bool {
	switch marker(b.Content) {
	case "TODO", "DOING", "NOW", "LATER", "WAITING":
		return true
	}
	return false
}

// dueDay is the day a task's Due names, as a date field reads one:
// 2026-12-05 or a journal link such as [[Dec 5th, 2026]]; "" for none.
func dueDay(b *core.Block, format string) string {
	day, ok := core.DateOf(taskField(b, taskDue, "due"), format)
	if !ok {
		return ""
	}
	return day
}

func taskEligible(p *pageState, b *core.Block, day, format string) bool {
	if !taskOpen(b) {
		return false
	}
	capture := taskField(b, taskCaptured, "captured")
	if capture == "" {
		capture = p.date()
	}
	due := dueDay(b, format)
	return capture == day || due != "" && due <= day
}

// importedID is the stable id of a block Grove once wrote, such as Today's
// [[Action Item]] parent, so one edited since is still found.
func importedID(id string) string {
	b := sha256.Sum256([]byte("grove-feed-v1\x00" + id))
	b[6] = b[6]&15 | 0x80
	b[8] = b[8]&63 | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:16])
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
	today := a.g.find(a.g.dayName(day))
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
			if seen[b] || !taskEligible(p, b, day, a.g.dateFmt) {
				return
			}
			seen[b] = true
			tasks = append(tasks, ranked{carriedTask{p, b}, dueDay(b, a.g.dateFmt), b.Priority})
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
			if day == "" {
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
	s.gen = a.g.gen
	a.version++
}
