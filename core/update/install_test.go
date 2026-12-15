package update

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeApp makes a small Grove.app at dir/Grove.app whose executable says
// version, with a framework-style symlink; never outside a temp folder.
func fakeApp(t *testing.T, dir, version string) string {
	t.Helper()
	app := filepath.Join(dir, "Grove.app")
	for rel, body := range map[string]string{
		"Contents/Info.plist":                 "<plist><string>" + version + "</string></plist>",
		"Contents/MacOS/grove":                "#!/bin/sh\necho " + version + "\n",
		"Contents/Resources/fonts/Paper.ttf":  "font " + version,
		"Contents/Frameworks/A.framework/v/A": "lib " + version,
	} {
		p := filepath.Join(app, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.Chmod(filepath.Join(app, "Contents/MacOS/grove"), 0o755)
	if err := os.Symlink("v/A", filepath.Join(app, "Contents/Frameworks/A.framework/A")); err != nil {
		t.Fatal(err)
	}
	return app
}

// versionAt is the version of the whole app at app, failing the test if
// any part of it is missing or from another version.
func versionAt(t *testing.T, app string) string {
	t.Helper()
	exe, err := os.ReadFile(filepath.Join(app, "Contents/MacOS/grove"))
	if err != nil {
		t.Fatalf("no whole app at %s: %v", app, err)
	}
	v := strings.TrimSpace(strings.TrimPrefix(strings.Split(string(exe), "\n")[1], "echo "))
	for rel, want := range map[string]string{
		"Contents/Info.plist":                "<plist><string>" + v + "</string></plist>",
		"Contents/Resources/fonts/Paper.ttf": "font " + v,
		"Contents/Frameworks/A.framework/A":  "lib " + v, // through the symlink
	} {
		if b, err := os.ReadFile(filepath.Join(app, rel)); err != nil || string(b) != want {
			t.Fatalf("%s at %s: %q %v, want %q", rel, app, b, err, want)
		}
	}
	if fi, _ := os.Stat(filepath.Join(app, "Contents/MacOS/grove")); fi.Mode().Perm()&0o100 == 0 {
		t.Fatal("the executable lost its mode")
	}
	return v
}

// leftovers are the staging folders beside the app.
func leftovers(dir string) []string {
	ms, _ := filepath.Glob(filepath.Join(dir, stagePrefix+"*"))
	return ms
}

func TestSwapPutsTheNewAppInPlace(t *testing.T) {
	inst, dl := t.TempDir(), t.TempDir()
	bundle := fakeApp(t, inst, "0.2.0")
	src := fakeApp(t, dl, "0.3.0")
	old, err := Swap(src, bundle)
	if err != nil {
		t.Fatal(err)
	}
	if v := versionAt(t, bundle); v != "0.3.0" {
		t.Fatalf("installed %s", v)
	}
	if v := versionAt(t, old); v != "0.2.0" {
		t.Fatalf("old copy %s", v)
	}
	if filepath.Dir(filepath.Dir(old)) != inst {
		t.Fatalf("the copy %s is not beside the app", old)
	}
	Cleanup(bundle)
	if l := leftovers(inst); len(l) != 0 {
		t.Fatalf("left %v", l)
	}
	versionAt(t, src) // the source is read, never moved
}

// An update interrupted at any step leaves a whole app at the path: the
// old one, and nothing beside it.
func TestAnInterruptedSwapLeavesAWholeApp(t *testing.T) {
	for _, at := range []string{"copied", "swapped"} {
		t.Run(at, func(t *testing.T) {
			inst, dl := t.TempDir(), t.TempDir()
			bundle := fakeApp(t, inst, "0.2.0")
			src := fakeApp(t, dl, "0.3.0")
			hook = func(s string) error {
				if s == at {
					return errors.New("interrupted")
				}
				return nil
			}
			defer func() { hook = nil }()
			if _, err := Swap(src, bundle); err == nil {
				t.Fatal("no error")
			}
			if v := versionAt(t, bundle); v != "0.2.0" {
				t.Fatalf("after an interruption at %s: %s", at, v)
			}
			if l := leftovers(inst); len(l) != 0 {
				t.Fatalf("left %v", l)
			}
		})
	}
}

// A copy that fails part way (an incomplete new app) never reaches the path.
func TestAnIncompleteAppIsRefused(t *testing.T) {
	inst, dl := t.TempDir(), t.TempDir()
	bundle := fakeApp(t, inst, "0.2.0")
	src := fakeApp(t, dl, "0.3.0")
	os.Remove(filepath.Join(src, "Contents/Info.plist"))
	if _, err := Swap(src, bundle); err == nil {
		t.Fatal("an app without its Info.plist was installed")
	}
	if v := versionAt(t, bundle); v != "0.2.0" || len(leftovers(inst)) != 0 {
		t.Fatalf("%s, left %v", v, leftovers(inst))
	}
}

func TestTheTwoRenameSwapRestoresOnFailure(t *testing.T) {
	inst, dl := t.TempDir(), t.TempDir()
	bundle := fakeApp(t, inst, "0.2.0")
	src := fakeApp(t, dl, "0.3.0")
	if err := exchangeTwoRenames(src, bundle); err != nil {
		t.Fatal(err)
	}
	if versionAt(t, bundle) != "0.3.0" || versionAt(t, src) != "0.2.0" {
		t.Fatal("not swapped")
	}
	// the second rename fails (no source): the app is put back
	if err := exchangeTwoRenames(filepath.Join(dl, "missing.app"), bundle); err == nil {
		t.Fatal("no error")
	}
	if versionAt(t, bundle) != "0.3.0" {
		t.Fatal("not restored")
	}
}

func TestAReadOnlyPlaceIsRefused(t *testing.T) {
	for _, p := range []string{
		"/private/var/folders/x/AppTranslocation/1234/d/Grove.app",
		"/Volumes/Grove/Grove.app",
	} {
		if err := Writable(p); !errors.Is(err, ErrReadOnly) {
			t.Errorf("%s: %v", p, err)
		}
	}
	inst := t.TempDir()
	bundle := fakeApp(t, inst, "0.2.0")
	if err := Writable(bundle); err != nil {
		t.Fatalf("a writable folder: %v", err)
	}
	if os.Getuid() == 0 {
		t.Skip("root writes anywhere")
	}
	os.Chmod(inst, 0o555)
	defer os.Chmod(inst, 0o755)
	if err := Writable(bundle); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("a read-only folder: %v", err)
	}
	if _, err := Install(filepath.Join(t.TempDir(), "none.dmg"), bundle); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("install into a read-only folder: %v", err)
	}
	if versionAt(t, bundle) != "0.2.0" {
		t.Fatal("touched")
	}
}

func TestBundleOf(t *testing.T) {
	if b, err := BundleOf("/Applications/Grove.app/Contents/MacOS/grove"); err != nil || b != "/Applications/Grove.app" {
		t.Fatal(b, err)
	}
	if _, err := BundleOf("/Users/me/go/bin/grove"); !errors.Is(err, ErrReadOnly) {
		t.Fatal(err)
	}
}

// A real disk image: made with hdiutil in a temp folder from a fake app,
// mounted read-only (no Finder window: -nobrowse), its app swapped in.
func TestInstallFromARealDiskImage(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("hdiutil is macOS's")
	}
	if _, err := exec.LookPath("hdiutil"); err != nil {
		t.Skip("no hdiutil")
	}
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	fakeApp(t, src, "0.3.0")
	os.Symlink("/Applications", filepath.Join(src, "Applications")) // as a release dmg has
	dmg := filepath.Join(tmp, DMGName("0.3.0"))
	if out, err := exec.Command("hdiutil", "create", "-quiet", "-fs", "HFS+", "-format", "UDZO", "-volname", "Grove",
		"-srcfolder", src, dmg).CombinedOutput(); err != nil {
		t.Skipf("hdiutil create: %v %s", err, out)
	}
	inst := filepath.Join(tmp, "Applications")
	os.Mkdir(inst, 0o755)
	bundle := fakeApp(t, inst, "0.2.0")
	old, err := Install(dmg, bundle)
	if err != nil {
		t.Fatal(err)
	}
	if v := versionAt(t, bundle); v != "0.3.0" {
		t.Fatalf("installed %s", v)
	}
	if versionAt(t, old) != "0.2.0" {
		t.Fatal("the old copy")
	}
	Cleanup(bundle)
	if l := leftovers(inst); len(l) != 0 {
		t.Fatalf("left %v", l)
	}
	if out, _ := exec.Command("hdiutil", "info").Output(); strings.Contains(string(out), "grove-update-mnt-") {
		t.Fatalf("the image is still mounted:\n%s", out)
	}
}

// Cleanup leaves a stage another Grove is installing into (its lock
// held) and removes one left behind.
func TestCleanupLeavesAnotherGrovesStage(t *testing.T) {
	inst := t.TempDir()
	bundle := filepath.Join(inst, "Grove.app")
	busy := filepath.Join(inst, stagePrefix+"busy")
	left := filepath.Join(inst, stagePrefix+"left")
	os.Mkdir(busy, 0o755)
	os.Mkdir(left, 0o755)
	os.WriteFile(stageLock(left), nil, 0o600)
	release, ok := tryLock(stageLock(busy), true)
	if !ok {
		t.Fatal("no lock")
	}
	Cleanup(bundle)
	if _, err := os.Stat(busy); err != nil {
		t.Fatal("removed a stage in use")
	}
	if _, err := os.Stat(left); !os.IsNotExist(err) {
		t.Fatal("kept a stage left behind")
	}
	release()
	Cleanup(bundle)
	if _, err := os.Stat(busy); !os.IsNotExist(err) {
		t.Fatal("kept a stage once released")
	}
}
