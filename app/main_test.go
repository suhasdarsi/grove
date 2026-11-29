package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// value reads what assistive technology sees of the row whose block id is
// id: a TextArea's live text is not "drawn text" a tester finds by content
// (only a Label or a plain ui.Text is), so a row's bound value is read back
// through its accessible Value instead, which also proves the edit reached
// the accessibility tree, not just the Go struct.
func value(t *testing.T, tt *ui.Tester, id string) string {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTextField, id)
	if !ok {
		t.Fatalf("no text field labeled %q", id)
	}
	return info.Value
}

// TestOutlineTypingAndEnter proves the M0 approach: the view runs without a
// window, typing changes a row's block, and Enter inserts a new block.
func TestOutlineTypingAndEnter(t *testing.T) {
	a := &app{roots: []*block{
		{id: "a", content: "block one"},
		{id: "b", content: "block two", children: []*block{
			{id: "b1", content: "child of two"},
		}},
		{id: "c", content: "block three"},
	}, nextID: 100}

	tt := ui.NewTester(a.view, 640, 420)

	if value(t, tt, "a") != "block one" || value(t, tt, "b1") != "child of two" || value(t, tt, "c") != "block three" {
		t.Fatalf("initial rows missing their content")
	}

	if err := tt.Click("a"); err != nil {
		t.Fatal(err)
	}
	tt.Type(" edited")
	if a.roots[0].content != "block one edited" {
		t.Errorf("typing did not reach the block: got %q", a.roots[0].content)
	}
	if value(t, tt, "a") != "block one edited" {
		t.Errorf("the edit did not reach the accessibility tree, got %q", value(t, tt, "a"))
	}

	tt.Key(0, ui.KeyEnter)
	if len(a.roots) != 4 {
		t.Fatalf("Enter did not add a sibling block: roots are %d long", len(a.roots))
	}
	if a.roots[1].content != "" {
		t.Errorf("the new block should start empty, got %q", a.roots[1].content)
	}
	// The new, empty block should now have the focus: typing lands in it,
	// not back in the row Enter was pressed on.
	tt.Type("new block")
	if a.roots[1].content != "new block" {
		t.Errorf("typing after Enter should land in the new block, got root[1]=%q root[0]=%q",
			a.roots[1].content, a.roots[0].content)
	}
	if value(t, tt, a.roots[1].id) != "new block" {
		t.Errorf("new block's content did not reach the accessibility tree, got %q", value(t, tt, a.roots[1].id))
	}
}

// TestArrowKeysMoveBetweenRows proves the caret moves between rows.
func TestArrowKeysMoveBetweenRows(t *testing.T) {
	a := &app{roots: []*block{
		{id: "a", content: "row a"},
		{id: "b", content: "row b"},
		{id: "c", content: "row c"},
	}, nextID: 100}
	tt := ui.NewTester(a.view, 640, 420)

	if err := tt.Click("a"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDown)
	tt.Type("X")
	if a.roots[1].content != "row bX" {
		t.Errorf("Down should move the caret to row b, got roots=%q", []string{a.roots[0].content, a.roots[1].content, a.roots[2].content})
	}
	tt.Key(0, ui.KeyUp)
	tt.Type("Y")
	if a.roots[0].content != "row aY" {
		t.Errorf("Up should move the caret back to row a, got roots=%q", []string{a.roots[0].content, a.roots[1].content, a.roots[2].content})
	}
}
