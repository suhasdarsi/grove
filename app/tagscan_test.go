package main

import (
	"math/rand"
	"slices"
	"testing"
)

func tokenizedTags(s string) []string {
	var out []string
	for _, t := range tokenize(s) {
		if t.kind == tokTag && t.target != "" {
			out = append(out, t.target)
		}
	}
	return out
}

func scannedTags(s string) []string {
	var out []string
	scanTags(s, func(name string) { out = append(out, name) })
	return out
}

// scanTags finds exactly the tags tokenize does, on hand-picked cases and
// on a million random strings of the characters that steer the tokenizer.
func TestScanTagsMatchesTokenize(t *testing.T) {
	cases := []string{
		"", "#", "#a", "a#b", " #a #b", "TODO #a", "TODO#a", "#[[two words]]", "#[[ ]]", "#[[a]] x",
		"`#a` #b", "**#a**", "*#a*", "_#a_", "(#a)", "[[#a]]", "((#a))", "[#A] #b", "~~#a~~", "^^#a^^", "==#a==",
		"```\n#a\n```\n#b", "  ```go\n#a", "line\n#a\n#b-c/d_e", "#ünïcode #日本", "**a #b** #c", "*a #b*c",
	}
	for _, s := range cases {
		if got, want := scannedTags(s), tokenizedTags(s); !slices.Equal(got, want) {
			t.Fatalf("%q: scanTags %q, tokenize %q", s, got, want)
		}
	}
	alphabet := []rune("#[]()*_`~^=\n \tab1-/AéTODO")
	rng := rand.New(rand.NewSource(1))
	buf := make([]rune, 0, 40)
	for n := 0; n < 1_000_000; n++ {
		buf = buf[:0]
		for k := rng.Intn(40); k > 0; k-- {
			buf = append(buf, alphabet[rng.Intn(len(alphabet))])
		}
		s := string(buf)
		if rng.Intn(8) == 0 {
			s = "TODO " + s
		}
		if got, want := scannedTags(s), tokenizedTags(s); !slices.Equal(got, want) {
			t.Fatalf("%q: scanTags %q, tokenize %q", s, got, want)
		}
	}
}

// Reading a block's tags allocates only for the tags it finds.
func TestScanTagsAllocatesLittle(t *testing.T) {
	s := "- block number 12 of page 7, see [[page 00042]] and [[page 00077]] #tag3 and **bold** text"
	allocs := testing.AllocsPerRun(100, func() { scanTags(s, func(string) {}) })
	if allocs > 2 { // the rune slice and the one tag; tokenize made about 20
		t.Fatalf("scanTags made %.0f allocations", allocs)
	}
}
