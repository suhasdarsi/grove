package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// grove purge: one deleted page, or --all, for good; --dry-run says what
// would go; nothing outside grove/.recycle; the guide says so.
func TestPurge(t *testing.T) {
	dir := graph(t, map[string]string{"pages/A.md": "- a\n", "pages/B.md": "- b\n", "pages/Keep.md": "- k\n"})
	grove(t, "", "delete", dir, "A")
	grove(t, "", "delete", dir, "B")
	var list []struct{ File, From, Page string }
	json.Unmarshal([]byte(grove(t, "", "recycled", dir)), &list)
	if len(list) != 2 || list[0].Page == "" {
		t.Fatalf("recycled: %+v", list)
	}
	type out struct {
		Purged []string `json:"purged"`
		DryRun bool     `json:"dry_run"`
	}
	var o out
	json.Unmarshal([]byte(grove(t, "", "purge", dir, "--all", "--dry-run")), &o)
	if len(o.Purged) != 2 || !o.DryRun {
		t.Fatalf("dry run: %+v", o)
	}
	json.Unmarshal([]byte(grove(t, "", "purge", dir, "grove/.recycle/pages_A.md")), &o)
	if len(o.Purged) != 1 || o.Purged[0] != "grove/.recycle/pages_A.md" || o.DryRun {
		t.Fatalf("one: %+v", o)
	}
	if _, err := os.Stat(filepath.Join(dir, "grove", ".recycle", "pages_A.md")); err == nil {
		t.Fatal("still there")
	}
	for _, args := range [][]string{
		{"purge", dir, "../pages/Keep.md"},
		{"purge", dir, "pages/Keep.md"},
		{"purge", dir},
		{"purge", dir, "pages_B.md", "--all"},
	} {
		if _, err := groveErr(t, args...); err == nil {
			t.Errorf("%v: no refusal", args[2:])
		}
	}
	if file(t, dir, "pages/Keep.md") != "- k\n" {
		t.Fatal("Keep.md changed")
	}
	json.Unmarshal([]byte(grove(t, "", "purge", dir, "--all")), &o)
	if len(o.Purged) != 1 {
		t.Fatalf("all: %+v", o)
	}
	guide, _ := os.ReadFile("guide.md")
	if !strings.Contains(string(guide), "grove purge $G <file>|--all [--dry-run]") {
		t.Fatal("the guide does not say purge")
	}
}
