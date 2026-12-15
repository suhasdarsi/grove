package core

import (
	"math/rand/v2"
	"strings"
	"testing"
)

// A page's name survives its file: PageName(FileName(n)) == n, for names
// with %, /, _, spaces, non-ASCII, and whole, trailing or partial escapes.
func TestFileNameRoundTrips(t *testing.T) {
	for _, n := range []string{
		"Literal%2FTag", "Literal%20Tag", "A%2", "A%2g", "A%Q0", "100%", "%", "%%41", "A%2520B",
		"a___b", "a__b", "a_/b", "a/_b", "_/_", "____", "Sub/Page", "x.md", "Ünïcødé 日本 %E6", "trail%",
	} {
		if got := PageName(FileName(n)); got != n {
			t.Errorf("%q: file %q reads %q", n, FileName(n), got)
		}
	}
	// Names Logseq writes as they are stay as they are.
	for n, file := range map[string]string{"Project Work": "Project Work.md", "100%": "100%.md", "a__b": "a__b.md", "A/B": "A___B.md"} {
		if FileName(n) != file {
			t.Errorf("%q: %q", n, FileName(n))
		}
	}
	alphabet := []string{"%", "/", "_", " ", "a", "2", "F", "f", "g", "0", "é", "日", ".md"}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		n := ""
		for range rng.IntN(12) {
			n += alphabet[rng.IntN(len(alphabet))]
		}
		if got := PageName(FileName(n)); got != n {
			t.Fatalf("%q: file %q reads %q", n, FileName(n), got)
		}
	}
}

// A name starting with "." gets a file that is not hidden, and reads back.
func TestALeadingDotIsEscaped(t *testing.T) {
	for _, name := range []string{".NET", ".plan", ".", "..x"} {
		f := FileName(name)
		if strings.HasPrefix(f, ".") || PageName(f) != name {
			t.Errorf("%q -> %q -> %q", name, f, PageName(f))
		}
	}
	if FileName("a.b") != "a.b.md" {
		t.Error("a dot inside a name was escaped")
	}
}
