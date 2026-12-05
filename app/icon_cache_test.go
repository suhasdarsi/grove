package main

import (
	"testing"

	"grove/reicon"
)

// Known limit 10: the parsed icons kept are bounded; the ones drawn
// lately stay.
func TestTheParsedIconsKeptAreBounded(t *testing.T) {
	names := reicon.Names()
	if len(names) <= svgKeep {
		t.Skip("fewer icons than kept")
	}
	for _, n := range names { // the whole picker, scrolled through
		if reiconSVG(n) == nil {
			t.Fatalf("no icon %q", n)
		}
		reiconSVG("star") // drawn in the sidebar every frame meanwhile
	}
	if n := svgsKept(); n > svgKeep {
		t.Fatalf("%d of %d icons kept", n, len(names))
	}
	star := reiconSVG("star")
	for _, n := range names[:100] {
		reiconSVG(n)
	}
	if reiconSVG("star") != star {
		t.Fatal("an icon drawn lately was parsed again")
	}
}
