package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// codeOf reads text's lines as a block's text: 'm' a fence line, 'c'
// inside one, '.' text.
func codeOf(text string) string {
	lines := strings.Split(text, "\n")
	var f Fence
	var out []byte
	for i, line := range lines {
		in := f.In()
		switch {
		case f.Line(line, SliceLines(lines, i+1)):
			out = append(out, 'm')
		case in:
			out = append(out, 'c')
		default:
			out = append(out, '.')
		}
	}
	return string(out)
}

// One rule for both kinds: an opener of 3 or more, a closer of the same
// character at least as long with nothing after it; a tilde fence needs
// its closer (not indented more than its opener); an unclosed backtick
// fence runs to the text's end, as 0.17.0 read it.
func TestFenceRule(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"~~~~markdown\n~~~\n- Status: x\n~~~~\nafter", "mccm."},
		{"~~~markdown\n~~~ info\n- Status: x\n~~~", "mccm"},
		{"```js\n``` not a close\n````\nafter", "mcm."},
		{"````\n```\n````", "mcm"},
		{"```\n~~~\nx\n```", "mccm"},
		{"~~~\n```\nx\n~~~", "mccm"},
		{"~~~\n- child #Live", ".."},
		{"~~~literal~~~ with #Other\n- child", ".."},
		{"~~~literal~~~\nx\n~~~", "mcm"}, // a tilde info string may hold tildes: closed, it is a fence
		{"```\n- child\nmore", "mcc"},    // unclosed backtick: code to the end, as 0.17.0
		{"```js`\nx\n```", "..m"},        // a backtick info string has no backtick: text; the last opens (unclosed) a fence
		{"~~~ \nx\n~~~  \t", "mcm"},
		{"  ~~~\nx\n    ~~~\n  ~~~", "mccm"}, // a closer indented more than the opener is code
		{"~~\nx\n~~", "..."},
	} {
		if got := codeOf(c.text); got != c.want {
			t.Errorf("%q: %s, want %s", c.text, got, c.want)
		}
	}
}

// A fence decides structure wherever it opens (a block's text, its
// bullet's line, the page's text before the first bullet), for both
// kinds; an unclosed ~~~ and ~~~literal~~~ are text, and the bullets
// after them stay children; an unclosed ``` keeps 0.17.0's reading.
func TestFencesShapeTheOutline(t *testing.T) {
	kids := func(text string) (int, []string) {
		doc := ParseBytes([]byte(text))
		var tags []string
		var walk func([]*Block)
		walk = func(bs []*Block) {
			for _, b := range bs {
				ScanTags(b.Content, func(n string) { tags = append(tags, n) })
				walk(b.Children)
			}
		}
		walk(doc.Blocks)
		n := 0
		for _, b := range doc.Blocks {
			if !b.Pre {
				n += len(b.Children) + 1
			}
		}
		return n, tags
	}
	for _, c := range []struct {
		text   string
		blocks int
		tags   []string
	}{
		{"- Label\n  ~~~\n  - child #Live\n- Sibling\n", 3, []string{"Live"}},
		{"- Label\n  ~~~literal~~~ with #Other\n  - child #Live\n", 2, []string{"Other", "Live"}},
		{"- ~~~markdown\n  - Subject #Post\n    - Status: documentation\n  ~~~\n", 1, nil},
		{"- ```markdown\n  - Subject #Post\n  ```\n- next #T\n", 2, []string{"T"}},
		{"~~~markdown\n- Subject #Post\n  - Status: documentation\n~~~\n- real #T\n", 1, []string{"T"}},
		{"```\n- Subject #Post\n```\n", 0, nil},
		{"~~~\n- a #A\n- b #B\n", 2, []string{"A", "B"}},     // an unclosed separator before the first bullet
		{"  ```\n- a\n  ```\n", 1, nil},                      // indented before the first bullet: text, as 0.17.0 (the block's own ``` is its code)
		{"- ```\n  - child #C\n", 2, []string{"C"}},          // unclosed on the bullet's line: a child, as 0.17.0
		{"- a\n  ```\n  - code #C\n- b\n", 2, nil},           // unclosed in the text: code to the block's end, as 0.17.0
		{"- ```\n  c\n  - child\n    ```\n", 2, nil},         // a child's own ``` does not close its parent's
		{"- ~~~\n  - child #C\n    ~~~\n", 2, []string{"C"}}, // nor its ~~~
		{"- Examples #P\n  ~~~~markdown\n  ~~~\n  - Status: doc\n  ~~~~\n", 1, []string{"P"}},
	} {
		n, tags := kids(c.text)
		if n != c.blocks || !slices.Equal(tags, c.tags) {
			t.Errorf("%q: %d blocks %q, want %d %q", c.text, n, tags, c.blocks, c.tags)
		}
	}
	doc := ParseBytes([]byte("- ~~~\n  key:: v\n  ~~~\n- ```\n  key:: v\n"))
	if len(doc.Blocks[0].Properties) != 0 || len(doc.Blocks[1].Properties) != 1 {
		t.Fatalf("a fence on the bullet's line holds no properties; an unclosed one does not hide them: %+v %+v", doc.Blocks[0].Properties, doc.Blocks[1].Properties)
	}
}

// The reviewer's cases: a field rename writes nothing inside a fence,
// however it opens.
func TestRenameFieldLeavesEveryFence(t *testing.T) {
	for i, note := range []string{
		"- Examples #Post\n  ~~~~markdown\n  ~~~\n  - Status: documentation\n  ~~~~\n",
		"- Examples #Post\n  ~~~markdown\n  ~~~ info\n  - Status: documentation\n  ~~~\n",
		"- ~~~markdown\n  - Subject #Post\n    - Status: documentation\n  ~~~\n",
		"~~~markdown\n- Subject #Post\n  - Status: documentation\n~~~\n",
		"- ```markdown\n  - Subject #Post\n    - Status: documentation\n  ```\n",
		"```markdown\n- Subject #Post\n  - Status: documentation\n```\n",
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			dir := writeGraph(t, map[string]string{
				"pages/Post.md": "- Fields\n  supertag-template:: true\n  - Status:\n",
				"pages/Note.md": note,
			})
			plan, err := PlanFieldRename(dir, "Post", "Status", "State")
			if err != nil || plan.Notes() != 0 {
				t.Fatalf("%v %+v", err, plan)
			}
			if _, err := ApplyFieldRename(plan, time.Now()); err != nil {
				t.Fatal(err)
			}
			if got := readAll(t, dir, map[string]string{"pages/Note.md": ""})["pages/Note.md"]; got != note {
				t.Fatalf("%q", got)
			}
		})
	}
}

// A page's rename leaves references in a fence on a bullet's line or
// before the first bullet, as in any fence.
func TestPageRenameLeavesEveryFence(t *testing.T) {
	text := "~~~\n- [[Old]]\n~~~\n- ```\n  [[Old]]\n  ```\n- [[Old]] ~~~\n  - [[Old]]\n"
	want := "~~~\n- [[Old]]\n~~~\n- ```\n  [[Old]]\n  ```\n- [[New]] ~~~\n  - [[New]]\n"
	if got := rewriteText(text, "Old", "New"); got != want {
		t.Fatalf("%q", got)
	}
}

// Files with fences read back byte for byte, and one small edit changes
// only that edit's line.
func TestFencedFilesKeepTheirBytes(t *testing.T) {
	for _, text := range []string{
		"- ~~~markdown\n  - inner #T\n  ~~~\n- Edit me\n",                              // opener on the bullet's line
		"~~~markdown\n- inner #T\n~~~\n- Edit me\n",                                    // a fence before the first bullet
		"- a\n  ~~~~\n  ~~~\n  - inner\n  ~~~~\n- Edit me\n",                           // a longer opener, a shorter run inside
		"- a\n  ~~~\n  ~~~ info\n  - inner\n  ~~~\n- Edit me\n",                        // an inner line with an info string
		"- a\n  ~~~\n  - child #T\n- Edit me\n",                                        // an unclosed ~~~
		"- ~~~\r\n  - inner\r\n  ~~~\r\n- Edit me\r\n",                                 // CRLF
		"- a\n  ~~~\n  - inner\n  ~~~\n- Edit me",                                      // no final newline
		"- ```js\n  - inner\n  ```\n- Edit me\n",                                       // backticks on the bullet's line
		"```\n- inner\n```\n- Edit me\n",                                               // backticks before the first bullet
		"- a\n  ```\n  - code\n  ```\n  - child\n- Edit me\n",                          // as 0.17.0
		"- a\n\t~~~\n\t- inner\n\t~~~\n\t- child #T\n- Edit me\n",                      // tabs
		"title:: x\n\n~~~\n- inner\n~~~\n- Edit me\n  key:: v\n  ~~~\n  - in\n  ~~~\n", // properties and fences around
	} {
		doc := ParseBytes([]byte(text))
		if got := string(Serialize(doc)); got != text {
			t.Fatalf("round trip %q: %q", text, got)
		}
		last := doc.Blocks[len(doc.Blocks)-1]
		if !strings.HasPrefix(last.Content, "Edit me") {
			t.Fatalf("%q: the last block is %q", text, last.Content)
		}
		if err := ApplyOps(doc, []Op{{Op: "set_content", At: doc.PathOf(last), Content: strings.Replace(last.Content, "Edit me", "Edited", 1)}}); err != nil {
			t.Fatal(err)
		}
		if got, want := string(Serialize(doc)), strings.Replace(text, "- Edit me", "- Edited", 1); got != want {
			t.Fatalf("edit %q:\n%q\nwant\n%q", text, got, want)
		}
	}
}
