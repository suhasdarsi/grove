package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreateNewSharedPage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "First.md")
	if err := ReplaceFile(path, nil, false, []byte("- first\n")); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "- first\n" {
		t.Fatalf("content %q, error %v", b, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(noSidecars(files)) != 1 {
		t.Fatalf("left temporary files %v, error %v", files, err)
	}
}
