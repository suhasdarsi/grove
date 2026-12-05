package main

import (
	"testing"
)

// A ~~~ fence is code as a ``` fence is: drawn as code, no tag or link in
// it, a ``` line inside it is code too, and a card reads its lines as
// written.
func TestTildeFencesAreCode(t *testing.T) {
	s := "before #a\n~~~\n#b [[c]]\n```\n~~~\nafter #d"
	var kinds []tokKind
	var tags []string
	for _, tk := range tokenize(s) {
		if tk.kind == tokTag {
			tags = append(tags, string([]rune(s)[tk.start:tk.end]))
		}
		kinds = append(kinds, tk.kind)
	}
	if len(tags) != 2 || tags[0] != "#a" || tags[1] != "#d" {
		t.Fatalf("tags %q", tags)
	}
	marks := 0
	for _, k := range kinds {
		if k == tokFenceMark {
			marks++
		}
	}
	if marks != 2 {
		t.Fatalf("fence marks %d in %v", marks, kinds)
	}
	var names []string
	scanTags(s, func(n string) { names = append(names, n) })
	if len(names) != 2 {
		t.Fatalf("scanTags %q", names)
	}
	tilde := readText("~~~\n**not bold** [[x]]\n~~~", cardTextMax, "", nil, nil)
	if backtick := readText("```\n**not bold** [[x]]\n```", cardTextMax, "", nil, nil); tilde != backtick || tilde == "" {
		t.Fatalf("card %q, as ``` %q", tilde, backtick)
	}
}
