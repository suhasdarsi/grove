package core

import "testing"

func TestEnsureIDWritesAnIDOnce(t *testing.T) {
	doc := ParseBytes([]byte("- one\n- two\n  - child\n"))
	n := 0
	mk := func() string { n++; return "6513e7c4-0000-4000-8000-00000000000" + string(rune('0'+n)) }
	id, err := EnsureID(doc, []int{1}, mk)
	if err != nil || id != "6513e7c4-0000-4000-8000-000000000001" {
		t.Fatalf("id %q, %v", id, err)
	}
	again, _ := EnsureID(doc, []int{1}, mk)
	if again != id || n != 1 {
		t.Fatalf("second id %q, made %d", again, n)
	}
	want := "- one\n- two\n  id:: 6513e7c4-0000-4000-8000-000000000001\n  - child\n"
	if got := string(Serialize(doc)); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	re := ParseBytes(Serialize(doc))
	if re.Blocks[1].ID != id || re.Blocks[1].Content != "two" {
		t.Fatalf("reparsed %q %q", re.Blocks[1].ID, re.Blocks[1].Content)
	}
	if _, err := EnsureID(doc, []int{5}, mk); err == nil {
		t.Fatal("no error for a missing block")
	}
}

func TestEnsureIDKeepsAnExistingID(t *testing.T) {
	src := "- one\n  id:: 6513e7c4-0000-4000-8000-000000000009\n"
	doc := ParseBytes([]byte(src))
	id, _ := EnsureID(doc, []int{0}, func() string { t.Fatal("made an id"); return "" })
	if id != "6513e7c4-0000-4000-8000-000000000009" || string(Serialize(doc)) != src {
		t.Fatalf("id %q, file %q", id, Serialize(doc))
	}
}
