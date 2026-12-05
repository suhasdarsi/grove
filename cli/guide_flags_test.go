package cli

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// R3.1: every flag the guide shows for a command is one that command
// takes, so a documented flag is never refused as unknown.
func TestEveryFlagTheGuideDocumentsIsKnown(t *testing.T) {
	command := regexp.MustCompile("grove ([a-z-]+)")
	flag := regexp.MustCompile(`(?:^|[\s\[\x60(])(--[a-z][a-z-]*)`)
	seen := 0
	for _, line := range strings.Split(Guide, "\n") {
		m := command.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		for _, f := range flag.FindAllStringSubmatch(line, -1) {
			seen++
			if !slices.Contains(commandFlags[m[1]], f[1]) {
				t.Errorf("the guide shows grove %s %s, which it refuses: %q", m[1], f[1], line)
			}
		}
	}
	// A flag named anywhere in the guide is some command's.
	for _, f := range flag.FindAllStringSubmatch(Guide, -1) {
		known := f[1] == "--help"
		for _, fs := range commandFlags {
			known = known || slices.Contains(fs, f[1])
		}
		if !known {
			t.Errorf("the guide names %s, which no command takes", f[1])
		}
	}
	if seen < 4 {
		t.Fatalf("read %d flags from the guide", seen)
	}
}

// R3.1: restore --as, as the guide writes it.
func TestRestoreAsRunsAsTheGuideWritesIt(t *testing.T) {
	dir := graph(t, map[string]string{"grove/.recycle/pages_Seed.md": "- seed\n", "pages/Seed.md": "- the new one\n"})
	out := grove(t, "", "restore", dir, "pages_Seed.md", "--as", "Recovered")
	if !strings.Contains(out, `"restored":"pages/Recovered.md"`) || !strings.Contains(out, `"page":"Recovered"`) {
		t.Fatalf("%s", out)
	}
}
