package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// "Action Item" is no longer built in: it is listed only when used, and a
// new use gets no field lines.
func TestActionItemIsNoLongerBuiltIn(t *testing.T) {
	h := links(t, "- New\n", nil)
	h.tt.Frame()
	for _, it := range h.a.sideItems() {
		if it.kind == sideTag {
			t.Fatalf("an unused tag is listed: %q", it.label)
		}
	}
	h.editAt("New", runeLen("New"))
	h.tt.Type(" #[[Action Item]]")
	h.key(0, ui.KeyEscape)
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.flushAll()
	h.wantFileOf("pages/p.md", "- New #[[Action Item]]\n")
}

// Tasks already tagged Action Item are carried as before: by Due, and by
// Captured; so is a plain TODO with a Due line.
func TestTasksTaggedActionItemAreStillCarried(t *testing.T) {
	const src = "- TODO Due one #[[Action Item]]\n  - Due: 2026-11-30\n" +
		"- TODO Captured one #[[Action Item]]\n  - Captured: 2026-12-01\n" +
		"- TODO Plain one\n  - Due: 2026-12-01\n" +
		"- TODO Later one #[[Action Item]]\n  - Due: 2026-12-09\n"
	h := dailyHarness(t, map[string]string{"pages/Tasks.md": src})
	h.a.show(place{journal: true})
	h.tt.SetSize(1100, 900)
	h.tt.Frame()
	carried := map[string]bool{}
	for _, it := range h.a.items {
		if it.kind == itemProjection {
			carried[firstLine(it.projection.b.Content)] = true
		}
	}
	for _, want := range []string{"TODO Due one #[[Action Item]]", "TODO Captured one #[[Action Item]]", "TODO Plain one"} {
		if !carried[want] {
			t.Fatalf("%q is not carried: %v", want, carried)
		}
	}
	if carried["TODO Later one #[[Action Item]]"] {
		t.Fatal("a task due later is carried")
	}
	h.flushAll()
	h.wantFileOf("pages/Tasks.md", src)
}
