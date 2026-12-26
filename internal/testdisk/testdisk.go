// Package testdisk gives tests a small volume of a file system without
// APFS's atomic steps, and runs a test binary again on it.
package testdisk

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// Volumes are the file systems tests make images of, as hdiutil names them.
var Volumes = []string{"ExFAT", "MS-DOS FAT32"}

// Env marks a test binary run again by Rerun: "" in the first run,
// "mounted" on a volume, or what the caller gave.
const Env = "GROVE_TEST_DISK"

// Mount makes a 48 MB image of kind in a temporary folder, attaches it
// there without showing it, and returns where. It is detached and deleted
// with the test. It skips where hdiutil can't do that.
func Mount(t *testing.T, kind string) string {
	t.Helper()
	if runtime.GOOS != "darwin" || testing.Short() {
		t.Skip("needs hdiutil")
	}
	if _, err := exec.LookPath("hdiutil"); err != nil {
		t.Skip("needs hdiutil")
	}
	dir := t.TempDir()
	image, at := filepath.Join(dir, "disk.dmg"), filepath.Join(dir, "mnt")
	if err := os.Mkdir(at, 0o700); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		if out, err := exec.Command("hdiutil", args...).CombinedOutput(); err != nil {
			t.Skipf("hdiutil %s: %v: %s", args[0], err, out)
		}
	}
	run("create", "-size", "48m", "-fs", kind, "-volname", "GROVETEST", "-layout", "NONE", image)
	run("attach", "-nobrowse", "-mountpoint", at, image)
	t.Cleanup(func() { // before the temporary folder is removed
		if out, err := exec.Command("hdiutil", "detach", at).CombinedOutput(); err != nil {
			if out, err = exec.Command("hdiutil", "detach", "-force", at).CombinedOutput(); err != nil {
				t.Errorf("could not detach %s: %v: %s", at, err, out)
			}
		}
	})
	return at
}

// Rerun runs this test binary again with Env set to mode, its temporary
// folders in tmp when given, over the tests run matches and skip does
// not. It fails the test with the output when they fail.
func Rerun(t *testing.T, mode, tmp, run, skip string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run", run, "-test.skip", skip, "-test.timeout", "5m")
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		// GOTMPDIR, when set, is where t.TempDir goes instead of TMPDIR.
		return tmp != "" && (strings.HasPrefix(kv, "TMPDIR=") || strings.HasPrefix(kv, "GOTMPDIR="))
	})
	cmd.Env = append(cmd.Env, Env+"="+mode)
	if tmp != "" {
		cmd.Env = append(cmd.Env, "TMPDIR="+tmp)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		if len(out) > 8000 {
			out = out[len(out)-8000:]
		}
		t.Fatalf("%v\n%s", err, out)
	}
}
