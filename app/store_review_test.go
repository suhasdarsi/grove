package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The saver never writes over a version of the file it did not read or
// write without keeping it first.

// An outside edit landing while the saver keeps another one is kept too.
func TestSaveKeepsAnEditLandingDuringItsBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.md")
	os.WriteFile(path, []byte("- v0\n"), 0o644)
	st, _, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.close()
	var kept []string
	st.keep = func(theirs []byte) (string, error) {
		kept = append(kept, string(theirs))
		if len(kept) == 1 { // lands while the first is being kept
			os.WriteFile(path, []byte("- v2, written meanwhile\n"), 0o644)
		}
		return "bak", nil
	}
	os.WriteFile(path, []byte("- v1 outside\n"), 0o644)
	st.save([]byte("- mine\n"))
	st.flush()
	if got, _ := os.ReadFile(path); string(got) != "- mine\n" {
		t.Fatalf("file %q", got)
	}
	if len(kept) != 2 || kept[1] != "- v2, written meanwhile\n" {
		t.Fatalf("kept %q", kept)
	}
}

// A version that could not be kept is never written over: not by this
// save, nor by the next after the disk check saw it.
func TestAFailedBackupStopsTheNextSaveToo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.md")
	os.WriteFile(path, []byte("- v0\n"), 0o644)
	st, _, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.close()
	st.keep = func([]byte) (string, error) { return "", errors.New("disk full") }
	os.WriteFile(path, []byte("- theirs, a lot longer\n"), 0o644)
	st.save([]byte("- mine\n"))
	st.flush()
	if !st.writeFailed() {
		t.Fatal("the save did not fail")
	}
	st.changedOnDisk() // the watcher looks, and the page keeps its edits
	st.save([]byte("- mine, typed on\n"))
	st.flush()
	if got, _ := os.ReadFile(path); string(got) != "- theirs, a lot longer\n" || !st.writeFailed() {
		t.Fatalf("written over: %q", got)
	}
	// Kept now: the save goes through.
	st.keep = func([]byte) (string, error) { return "bak", nil }
	st.save([]byte("- mine, typed on\n"))
	st.flush()
	if got, _ := os.ReadFile(path); string(got) != "- mine, typed on\n" {
		t.Fatalf("not saved once kept: %q", got)
	}
}
