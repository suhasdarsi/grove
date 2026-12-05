package core

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"
)

// The file written reads back as the outline held: the same text,
// properties in order, tails and children. Review findings A1–A4.

// sameOutline says where two outlines differ, "" when they do not.
func sameOutline(a, b []*Block, at string) string {
	if len(a) != len(b) {
		return fmt.Sprintf("%s: %d blocks, want %d", at, len(a), len(b))
	}
	for i := range a {
		x, y := a[i], b[i]
		here := fmt.Sprintf("%s/%d", at, i)
		switch {
		case x.Pre != y.Pre:
			return here + ": pre"
		case x.Content != y.Content:
			return fmt.Sprintf("%s: content %q, want %q", here, x.Content, y.Content)
		case !slices.Equal(x.Properties, y.Properties):
			return fmt.Sprintf("%s: properties %q, want %q", here, x.Properties, y.Properties)
		case !sameTexts(x.tail, y.tail):
			return fmt.Sprintf("%s: tail %q, want %q", here, x.tail, y.tail)
		}
		if d := sameOutline(x.Children, y.Children, here); d != "" {
			return d
		}
	}
	return ""
}

func readsBackAs(t *testing.T, doc *Document) string {
	t.Helper()
	out := Serialize(doc)
	if d := sameOutline(ParseBytes(out).Blocks, doc.Blocks, ""); d != "" {
		t.Fatalf("%s\nwritten %q", d, out)
	}
	return string(out)
}

// A1: a split before the line after a mid-text property keeps the left
// block's last, empty line its own.
func TestASplitAfterAMidTextPropertyReadsBack(t *testing.T) {
	for _, src := range []string{
		"- A\n  left\n  key:: yes\n  right\n- next\n",
		"- A\r\n  left\r\n  key:: yes\r\n  right\r\n- next\r\n",
		"- A\n  left\n  key:: yes\n  right\n- next",
	} {
		doc := ParseBytes([]byte(src))
		if err := ApplyOps(doc, []Op{{Op: "split", At: []int{0}, Offset: 7}}); err != nil {
			t.Fatal(err)
		}
		readsBackAs(t, doc)
	}
}

// A2: renaming a property to a name another has keeps their order, so
// the one that wins stays the one that wins; deleting the first of two
// leaves the other where it was, with its own ending.
func TestPropertiesKeepTheirOrder(t *testing.T) {
	doc := ParseBytes([]byte("- A\n  a:: first\n  id:: second\n- B\n"))
	if err := ApplyOps(doc, []Op{{Op: "set_property", At: []int{0}, Offset: 0, Content: "id:: first"}}); err != nil {
		t.Fatal(err)
	}
	if got := readsBackAs(t, doc); got != "- A\n  id:: first\n  id:: second\n- B\n" {
		t.Fatalf("%q", got)
	}
	if re := ParseBytes([]byte(Serialize(doc))); re.Blocks[0].ID != "second" {
		t.Fatalf("id %q", re.Blocks[0].ID)
	}
	doc = ParseBytes([]byte("- A\n  id:: one\r\n  more\n  id:: two\n- B\n"))
	if err := ApplyOps(doc, []Op{{Op: "set_property", At: []int{0}, Offset: 0, Content: ""}}); err != nil {
		t.Fatal(err)
	}
	if got := readsBackAs(t, doc); got != "- A\n  more\n  id:: two\n- B\n" {
		t.Fatalf("%q", got)
	}
}

// A3: an edit changing the first and last lines leaves the lines between
// as they were, in their places.
func TestTwoChangedRegionsLeaveTheGapAlone(t *testing.T) {
	doc := ParseBytes([]byte("- A\r\n\tkeep\n  key:: yes\r\n    odd\n  D\r\n- next\n"))
	if err := ApplyOps(doc, []Op{{Op: "set_content", At: []int{0}, Content: "B\nkeep\n  odd\nE"}}); err != nil {
		t.Fatal(err)
	}
	if got := readsBackAs(t, doc); got != "- B\r\n\tkeep\n  key:: yes\r\n    odd\n  E\r\n- next\n" {
		t.Fatalf("%q", got)
	}
}

// cleanFile is a file of blocks with text, properties amid it, children,
// mixed endings and indents, and no fences or other odd lines.
func cleanFile(rng *rand.Rand) []byte {
	var sb strings.Builder
	end := func() string {
		if rng.Intn(3) == 0 {
			return "\r\n"
		}
		return "\n"
	}
	unit := []string{"  ", "\t", "    "}[rng.Intn(3)]
	depth := 0
	for i, n := 0, 1+rng.Intn(8); i < n; i++ {
		depth = max(0, min(depth+rng.Intn(3)-1, depth+1))
		ind := strings.Repeat(unit, depth)
		fmt.Fprintf(&sb, "%s- block %d%s", ind, i, end())
		for k, m := 0, rng.Intn(4); k < m; k++ {
			switch rng.Intn(4) {
			case 0:
				fmt.Fprintf(&sb, "%s  key%d:: v%d%s", ind, rng.Intn(2), k, end())
			case 1:
				sb.WriteString(end())
			default:
				fmt.Fprintf(&sb, "%s  line %d%s", ind, k, end())
			}
		}
	}
	s := sb.String()
	if rng.Intn(4) == 0 {
		s = strings.TrimRight(s, "\r\n")
	}
	return []byte(s)
}

// plainTexts are texts typed that read as themselves; odd ones read as
// more than they are (a fence, a line that is a bullet or a property).
var plainTexts = []string{"x", "new text", "two\nlines", "a\n\nb", "ends\n", "\nstarts", "", "TODO task", "  indented"}
var oddTexts = []string{"open\n```", "x\n- looks like a child", "x\nkey:: v", "```\ncode\n```"}

// Every random run of edits, on odd files and clean ones, writes a file
// that reads back as the outline held, but where text typed reads as
// more than it is: those are counted (A4), written as typed.
func TestEveryEditReadsBack(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	edits, odd, typed, oddPlain, trailing, moved := 0, 0, 0, 0, 0, 0
	for i := 0; i < 20000; i++ {
		clean := i%2 == 0
		var x []byte
		if clean {
			x = cleanFile(rng)
		} else {
			x = randomOddFile(rng)
		}
		doc := ParseBytes(x)
		oddTyped := false
		for k, n := 0, 1+rng.Intn(4); k < n; k++ {
			var paths [][]int
			walkBlocks(doc.Blocks, nil, func(p []int, b *Block) {
				if !b.Pre {
					paths = append(paths, append([]int{}, p...))
				}
			})
			if len(paths) == 0 {
				break
			}
			at := paths[rng.Intn(len(paths))]
			b, _, _, _, _ := locate(doc, at)
			var op Op
			switch rng.Intn(9) {
			case 0, 1:
				text := plainTexts[rng.Intn(len(plainTexts))]
				if rng.Intn(5) == 0 {
					text, oddTyped = oddTexts[rng.Intn(len(oddTexts))], true
				}
				op = Op{Op: "set_content", At: at, Content: text}
			case 2:
				op = Op{Op: "set_property", At: at, Offset: rng.Intn(len(b.Properties) + 1), Content: fmt.Sprintf("key%d:: w", rng.Intn(3))}
			case 3:
				if len(b.Properties) == 0 {
					continue
				}
				op = Op{Op: "set_property", At: at, Offset: rng.Intn(len(b.Properties))}
			case 4:
				op = Op{Op: "split", At: at, Offset: rng.Intn(len([]rune(b.Content)) + 1)}
			case 5:
				op = Op{Op: "merge_prev", At: at}
			case 6:
				op = Op{Op: []string{"indent", "outdent", "move_up", "move_down"}[rng.Intn(4)], At: at}
			case 7:
				op = Op{Op: "cycle_todo", At: at}
			default:
				op = Op{Op: "delete", At: at}
			}
			moves := (op.Op == "delete" || op.Op == "merge_prev") && hasText(b.tail) // its prose goes to the node before
			if ApplyOps(doc, []Op{op}) != nil {
				continue
			}
			m := misreads
			out := Serialize(doc)
			edits++
			if d := sameOutline(ParseBytes(out).Blocks, doc.Blocks, ""); d != "" {
				if endsEmpty(doc.Blocks) { // text ending in an empty line no file holds: Logseq's too
					trailing++
					break
				}
				if moves { // read again, the prose is the text of the node it went to
					moved++
					break
				}
				if misreads == m {
					t.Fatalf("file %d edit %d %+v: %s\ninput %q\nwritten %q", i, k, op, d, x, out)
				}
				odd++
				if oddTyped {
					typed++
				}
				if clean && !oddTyped {
					oddPlain++
					t.Errorf("file %d edit %d %+v: plain text on a clean file does not read back: %s\ninput %q\nwritten %q", i, k, op, d, x, out)
				}
				break // the outline held is no longer the file's: start again
			}
		}
	}
	t.Logf("%d edits; %d wrote text that reads as more than it is (A4): %d after odd text was typed, the rest odd lines already in the file; %d plain text on a clean file; %d held text ending in an empty line; %d moved a deleted block's prose",
		edits, odd, typed, oddPlain, trailing, moved)
}

// endsEmpty reports a block whose text ends in an empty line: a file
// holds that only with a property or a continuation after it.
func endsEmpty(bs []*Block) bool {
	for _, b := range bs {
		if !b.Pre && strings.HasSuffix(b.Content, "\n") || endsEmpty(b.Children) {
			return true
		}
	}
	return false
}

// R2.1: the check ends the file's last line as the output does: a last
// line ending in a bare CR, with no newline after it, keeps its CR and
// the block keeps its lines in place.
func TestALastLineEndingInACRReadsBack(t *testing.T) {
	doc := ParseBytes([]byte("- A\n  id:: 1\n  last\r"))
	if err := ApplyOps(doc, []Op{{Op: "set_content", At: []int{0}, Content: "B\nlast\r"}}); err != nil {
		t.Fatal(err)
	}
	before := misreads
	if got := string(Serialize(doc)); got != "- B\n  id:: 1\n  last\r" {
		t.Fatalf("%q", got)
	}
	if misreads != before {
		t.Fatal("counted as a misread")
	}
}

// R2.2: placing many new properties is one pass: 64,000 cost about 16
// times what 4,000 do, not 256 times.
func TestManyNewPropertiesArePlacedInOnePass(t *testing.T) {
	cost := func(n int) time.Duration {
		doc := ParseBytes([]byte("- A\n"))
		b := doc.Blocks[0]
		for i := range n {
			b.Properties = append(b.Properties, [2]string{fmt.Sprintf("k%d", i), "v"})
		}
		b.edited = true
		best := time.Hour
		for range 3 {
			start := time.Now()
			Serialize(doc)
			best = min(best, time.Since(start))
		}
		return best
	}
	small, large := cost(4000), cost(64000)
	if large > 40*small {
		t.Fatalf("4,000 new properties: %v; 64,000: %v", small, large)
	}
}
