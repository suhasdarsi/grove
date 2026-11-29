package core

import (
	"reflect"
	"testing"
)

const sampleConfig = `{:meta/version 1
 ;; :favorites ["commented out"]
 :default-templates {:journals ""}
 :hidden ["a [x]" "b"]
 :favorites ["Project Alpha" "say \"hi\"" ; a comment
             "two words"]
 :ui/show-brackets? true}
`

func TestFavoritesReadsTheVector(t *testing.T) {
	got := Favorites(sampleConfig)
	want := []string{"Project Alpha", `say "hi"`, "two words"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
	if Favorites(`{:hidden ["x"]}`) != nil || Favorites("") != nil {
		t.Fatal("favorites from a config without them")
	}
}

func TestSetFavoritesChangesOnlyTheVector(t *testing.T) {
	got := SetFavorites(sampleConfig, []string{"Project Alpha", "new"})
	want := `{:meta/version 1
 ;; :favorites ["commented out"]
 :default-templates {:journals ""}
 :hidden ["a [x]" "b"]
 :favorites ["Project Alpha" "new"]
 :ui/show-brackets? true}
`
	if got != want {
		t.Fatalf("got\n%s", got)
	}
	if !reflect.DeepEqual(Favorites(got), []string{"Project Alpha", "new"}) {
		t.Fatal("does not read back")
	}
}

func TestSetFavoritesAddsTheKey(t *testing.T) {
	cases := map[string]string{
		"":                              "{:favorites [\"a\\\\b\"]}\n",
		"{}\n":                          "{:favorites [\"a\\\\b\"]}\n",
		"{:meta/version 1\n :x true}\n": "{:meta/version 1\n :x true\n :favorites [\"a\\\\b\"]}\n",
		";; top\n{:x {:y 1}\n}\n":       ";; top\n{:x {:y 1}\n :favorites [\"a\\\\b\"]\n}\n",
	}
	for in, want := range cases {
		got := SetFavorites(in, []string{`a\b`})
		if got != want {
			t.Errorf("%q:\ngot  %q\nwant %q", in, got, want)
		}
		if f := Favorites(got); len(f) != 1 || f[0] != `a\b` {
			t.Errorf("%q: reads back %q", in, f)
		}
	}
}
