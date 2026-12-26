package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	slashpath "path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grove/core"
)

const onIOS = runtime.GOOS == "ios"
const copyMarker = "Grove copy in progress"

// The Files picker grants access to the folder itself. The bookmark lives in
// device settings only. Never try a stale sandbox path on the next launch.
type folderGrant struct {
	Path     string
	Bookmark string
	Token    string
}

type folderResult struct {
	folderGrant
	err error
}

type driveState struct {
	pick    func(bookmark string) (folderGrant, error)
	pending chan folderResult
	copying bool
	confirm *folderGrant
	opening *folderGrant
	token   string
	issue   string
}

func drivePicker(bookmark string) (folderGrant, error) {
	if onIOS {
		var grant folderGrant
		method := "pick"
		if bookmark != "" {
			method = "restore"
		}
		err := mygo.Native("groveFolders").Call(context.Background(), method, map[string]string{"bookmark": bookmark}, &grant)
		return grant, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return folderGrant{}, err
	}
	start := filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs")
	if _, err := os.Stat(start); err != nil {
		start = home
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Choose a folder in iCloud Drive", Directory: true, DefaultPath: start, CreateDirectories: true})
	if err != nil || len(paths) == 0 {
		return folderGrant{}, err
	}
	return folderGrant{Path: paths[0]}, nil
}

func releaseGrant(token string) {
	if token != "" && onIOS {
		go mygo.Native("groveFolders").Call(context.Background(), "release", map[string]string{"token": token}, nil)
	}
}

func (a *app) requestDrive(copyNotes, restore bool) {
	d := &a.drive
	if d.pending != nil || d.pick == nil {
		return
	}
	a.notice = ""
	d.copying = copyNotes
	ch := make(chan folderResult, 1)
	d.pending = ch
	pick, saved := d.pick, a.prefs
	go func() {
		var r folderResult
		switch {
		case restore && !onIOS:
			r.Path = saved.Graph
		case restore && saved.Bookmark == "":
			r.err = errors.New("select your folder again in Files")
		case restore:
			r.folderGrant, r.err = pick(saved.Bookmark)
		default:
			r.folderGrant, r.err = pick("")
		}
		ch <- r
	}()
}

func (a *app) receiveDrive(c *ui.Context) {
	d := &a.drive
	if d.pending == nil {
		return
	}
	select {
	case r := <-d.pending:
		d.pending = nil
		switch {
		case r.err != nil:
			a.notice = "Could not access the folder. " + r.err.Error()
			releaseGrant(r.Token)
		case r.Path == "":
			releaseGrant(r.Token)
		case d.copying:
			d.confirm = &r.folderGrant
		default:
			d.opening = &r.folderGrant
			a.switchTo = r.Path
		}
		c.Invalidate()
	default:
		c.After(50 * time.Millisecond)
	}
}

// The provider transfers the files. Grove only reports what it can observe locally.
func (a *app) driveCard(c *ui.Context) {
	d := &a.drive
	a.card(c, "iCloud Drive", func(row settingRow) {
		switch {
		case d.confirm != nil:
			row("confirm copy", "Copy notes to "+folderLabel(d.confirm.Path)+"?", "Copies pages, journals, assets and graph settings into an empty folder. Grove will switch to the copy. The original, backups and Trash stay here.", nil)
			ui.Row(c).Gap(8).Padding(0, 14, 12, 14).Children(func() {
				if a.button(c, "cancel copy", "Cancel", false).Clicked() {
					releaseGrant(d.confirm.Token)
					d.confirm = nil
					c.Invalidate()
					return
				}
				if a.button(c, "confirm drive", "Copy and switch", true).Clicked() {
					d.opening = d.confirm
					d.confirm = nil
					a.switchTo = d.opening.Path
					c.Invalidate()
				}
			})
		case d.pending != nil:
			row("waiting", "Waiting for folder…", "", nil)
		default:
			label, detail := "Use one folder on your devices", "Choose an existing Grove folder in iCloud Drive, or copy these notes to an empty folder there. Keep it downloaded on each device."
			if a.prefs.Shared {
				label = "Shared folder · " + filepath.Base(a.dir)
				detail = "Open this same folder on your other devices. Check transfer progress in Files or Finder. Let changes arrive before editing on another device."
				if d.issue != "" {
					detail = d.issue
				}
			}
			row("drive", label, detail, nil)
			ui.Row(c).Wrap().Gap(8).Padding(0, 14, 12, 14).Children(func() {
				if a.button(c, "open drive", "Open shared folder…", true).Clicked() {
					a.requestDrive(false, false)
					c.Invalidate()
				}
				if !a.prefs.Shared && a.button(c, "copy drive", "Copy to iCloud…", false).Clicked() {
					a.requestDrive(true, false)
					c.Invalidate()
				}
			})
		}
	})
}

func (a *app) driveScreen(c *ui.Context, copying bool) {
	useType(a.prefs)
	a.th = themeFor(a.dark(c.Theme().Dark))
	th := a.th
	typed(ui.Column(c).Fill().Center().Background(th.surface).Padding(20)).Children(func() {
		ui.Column(c).Width(420).MaxWidthPercent(100).Gap(14).Children(func() {
			title := "Opening your folder…"
			if copying {
				title = "Copying your notes…"
			} else if a.drive.pending == nil {
				title = "Reconnect your folder"
			}
			tsH1.on(ui.Text(c, title)).TextColor(th.text)
			if a.notice != "" {
				tsUI.on(ui.Text(c, a.notice)).TextColor(th.text2)
			}
			if !copying && a.drive.pending == nil {
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if a.button(c, "reconnect", "Choose folder…", true).Clicked() {
						a.requestDrive(false, false)
						c.Invalidate()
					}
					if a.button(c, "retry", "Try again", false).Clicked() {
						a.requestDrive(false, true)
						c.Invalidate()
					}
				})
			}
		})
	})
}

// A shared library must already be a graph. In particular a provider
// temporarily showing an empty directory is never a new library.
func checkShared(dir string) error {
	missing := map[string]bool{}
	if err := inspectShared(dir, missing); err != nil {
		return err
	}
	if len(missing) == 0 {
		return nil
	}
	// Every file still in the cloud, named at once (the first few): not
	// one a time, a download and another try each.
	var names []string
	for rel := range missing {
		if rel == core.ConfigFile {
			names = append(names, "the graph settings")
		} else {
			names = append(names, rel) // pages/x.md and journals/x.md told apart
		}
	}
	slices.Sort(names)
	if len(names) == 1 {
		return fmt.Errorf("download %s in Files or Finder first", names[0])
	}
	shown := names
	if len(shown) > 10 {
		shown = append(shown[:10:10], fmt.Sprintf("%d more", len(names)-10))
	}
	return fmt.Errorf("download %d files in Files or Finder first: %s", len(names), andList(shown))
}

// Opening or copying requires every note. A running library can keep the
// cached documents for evicted files and still refresh downloaded ones.
func inspectShared(dir string, unavailable map[string]bool) error {
	if dir == "" {
		return errors.New("choose the folder containing pages and journals")
	}
	if _, err := os.Stat(filepath.Join(dir, copyMarker)); !os.IsNotExist(err) || core.CloudPlaceholder(filepath.Join(dir, copyMarker)) {
		return errors.New("the copy has not finished")
	}
	for _, sub := range []string{"pages", "journals"} {
		if core.Dataless(filepath.Join(dir, sub)) {
			return fmt.Errorf("download the %s folder first", sub)
		}
		entries, err := os.ReadDir(filepath.Join(dir, sub))
		if err != nil {
			return fmt.Errorf("choose the downloaded Grove folder containing pages and journals (%w)", err)
		}
		listed := core.Listed(filepath.Join(dir, sub))
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "._") { // macOS's, beside a file on exFAT or FAT32
				continue
			}
			if strings.HasSuffix(e.Name(), ".icloud") || core.Dataless(filepath.Join(dir, sub, e.Name())) {
				name := e.Name()
				if strings.HasSuffix(name, ".icloud") {
					name = strings.TrimSuffix(strings.TrimPrefix(name, "."), ".icloud")
				}
				if unavailable == nil {
					return fmt.Errorf("download %s in Files or Finder first", name)
				}
				unavailable[sub+"/"+listed(name)] = true
			}
		}
	}
	if core.CloudPlaceholder(configPath(dir)) {
		if unavailable == nil {
			return errors.New("download the graph settings first")
		}
		unavailable[core.ConfigFile] = true
	}
	return nil
}

// Only copy Grove content, never unrelated files next to a user's notes.
// An interrupted copy stays marked and cannot be opened as a complete library.
func copyGraph(src, dst string) error {
	if err := checkShared(src); err != nil {
		return err
	}
	from, err := filepath.EvalSymlinks(src)
	if err != nil {
		return err
	}
	to, err := filepath.EvalSymlinks(dst)
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(from, to); err == nil && filepath.IsLocal(rel) {
		return errors.New("choose a folder outside your current library")
	}
	entries, err := os.ReadDir(to)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() != ".DS_Store" && e.Name() != "._.DS_Store" {
			return errors.New("choose an empty destination folder to keep existing files safe")
		}
	}
	root, err := os.OpenRoot(from)
	if err != nil {
		return err
	}
	defer root.Close()
	dest, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	defer dest.Close()
	var files []copyFile
	// A folder's path in the copy, and how to read the names in it (a
	// drive that gives them decomposed gets them composed again).
	into := map[string]string{}
	listed := map[string]func(string) string{}
	for _, name := range []string{"pages", "journals", "assets", core.ConfigFile} {
		if _, err := root.Lstat(name); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		err = fs.WalkDir(root.FS(), name, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if strings.HasSuffix(path, ".icloud") || core.Dataless(filepath.Join(from, path)) {
				return fmt.Errorf("download %s first", path)
			}
			parent := slashpath.Dir(path)
			if listed[parent] == nil {
				listed[parent] = core.Listed(filepath.Join(from, parent))
			}
			folder := parent
			if to, ok := into[parent]; ok {
				folder = to
			}
			as := slashpath.Join(folder, listed[parent](d.Name()))
			if d.IsDir() {
				into[path] = as
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("cannot copy a link or special file: %s", path)
			}
			// "._x" beside x is what macOS keeps there on exFAT and FAT32, and
			// makes again beside the copy. With no x it is the user's file.
			if of, ok := strings.CutPrefix(d.Name(), "._"); ok {
				if _, err := root.Lstat(slashpath.Join(parent, of)); err == nil {
					return nil
				}
			}
			if d.Name() != ".DS_Store" {
				files = append(files, copyFile{path, as})
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	marker, err := dest.OpenFile(copyMarker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if err := marker.Close(); err != nil {
		return err
	}
	var made []madeFile
	for _, sub := range []string{"pages", "journals"} {
		if err := dest.Mkdir(sub, 0755); err != nil {
			undoCopy(dest, made, false)
			return err
		}
	}
	for _, f := range files {
		info, err := copyGraphFile(root, dest, f.from, f.to)
		if info != nil {
			made = append(made, madeFile{f.to, info})
		}
		if err != nil {
			undoCopy(dest, made, errors.Is(err, errUntracked))
			return fmt.Errorf("%s: %w", f.from, err)
		}
	}
	return dest.Remove(copyMarker)
}

// copyFile is a file to copy: its path in the source, and in the copy.
type copyFile struct{ from, to string }

// madeFile is a file a copy created: its path, and the file as it was
// once written.
type madeFile struct {
	path string
	info fs.FileInfo
}

// undoCopy takes a failed copy back out of its destination (dest), which
// was empty: the files it created (the last perhaps in part), then the
// folders, emptied. Each file is first moved, in one rename, into a
// folder of the rollback's own (made new, so nothing there is written
// over), and removed only if it is the file the copy wrote: one put in
// its place meanwhile (by iCloud or anyone) is linked back, never over a
// file there now, or left in that folder. Folders are removed only empty,
// only as folders, and only inside dest. The marker goes last, and only
// when every file was taken back: otherwise the copy stays marked, never
// read as a library.
// untracked: a file was created that can't be told apart from another,
// so it is left, and so is the marker.
func undoCopy(dest *os.Root, made []madeFile, untracked bool) {
	dirs := map[string]bool{"pages": true, "journals": true}
	whole := !untracked
	aside := ""
	for i := 0; i < 100 && aside == ""; i++ {
		name := fmt.Sprintf(".grove-undo-%d-%d", os.Getpid(), i)
		if err := dest.Mkdir(name, 0o700); err == nil {
			aside = name
		}
	}
	if aside == "" {
		return // nothing taken back: the copy stays marked
	}
	for i, f := range made {
		for d := filepath.Dir(f.path); d != "."; d = filepath.Dir(d) {
			dirs[d] = true
		}
		moved := fmt.Sprintf("%s/%d", aside, i)
		if !plainDirs(dest, filepath.Dir(f.path)) || dest.Rename(f.path, moved) != nil {
			whole = false // gone (a sync app may have renamed it) or behind a link: what's left can't be proved empty
			continue
		}
		now, err := dest.Lstat(moved)
		// exFAT and FAT32 give an empty file a new identity when it moves;
		// an empty file holds nothing to lose.
		empty := err == nil && now.Mode().IsRegular() && now.Size() == 0 && f.info.Size() == 0
		if empty || err == nil && os.SameFile(now, f.info) && now.Size() == f.info.Size() && now.ModTime().Equal(f.info.ModTime()) {
			if dest.Remove(moved) != nil {
				whole = false
			}
			continue
		}
		whole = false // not the copy's file: linked back where it was (never over another), then let go of here
		linkBack(dest, moved, f.path)
	}
	if whole {
		_ = rmdirIn(dest, aside)
	}
	sorted := slices.Collect(maps.Keys(dirs))
	slices.SortFunc(sorted, func(a, b string) int {
		return strings.Count(b, string(filepath.Separator)) - strings.Count(a, string(filepath.Separator))
	})
	for _, d := range sorted { // deepest first; only an empty folder, never a file, never through a link
		if plainDirs(dest, d) {
			_ = rmdirIn(dest, d)
		}
	}
	if whole {
		_ = dest.Remove(copyMarker)
	}
}

// linkBack moves the file at from to to, never over a file there. A disk
// without hard links claims the name with an empty file and moves onto it.
func linkBack(root *os.Root, from, to string) {
	if linkIn(root, from, to) == nil {
		_ = root.Remove(from)
		return
	}
	claim, err := root.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return
	}
	made, err := claim.Stat()
	claim.Close()
	if now, e := root.Lstat(to); err != nil || e != nil || now.Size() > 0 || !os.SameFile(now, made) {
		return
	}
	_ = root.Rename(from, to)
}

// linkIn is root.Link; tests have the disk refuse it.
var linkIn = (*os.Root).Link

// errUntracked: a file was created whose identity couldn't be read.
var errUntracked = errors.New("could not check the copied file")

func sumFile(root *os.Root, path string) ([]byte, error) {
	f, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return h.Sum(nil), err
}

// plainDirs reports whether every folder of rel under root is a real
// folder, not a link: os.Root follows links that stay inside it.
func plainDirs(root *os.Root, rel string) bool {
	for d := rel; d != "." && d != "/" && d != ""; d = filepath.Dir(d) {
		info, err := root.Lstat(d)
		if err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

// copyGraphFile copies one file into dst, created there new. It returns
// the created file as written, when it created one, even with an error.
func copyGraphFile(src, dst *os.Root, path, as string) (fs.FileInfo, error) {
	in, err := src.Open(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	before, err := in.Stat()
	if err != nil {
		return nil, err
	}
	if err := dst.MkdirAll(filepath.Dir(as), 0755); err != nil {
		return nil, err
	}
	out, err := dst.OpenFile(as, os.O_WRONLY|os.O_CREATE|os.O_EXCL, before.Mode().Perm()|0o600) // the note's own permissions
	if err != nil {
		return nil, err
	}
	wrote := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, wrote), in)
	made, serr := out.Stat() // the file written, whatever its name holds now
	if serr != nil {
		out.Close()
		return nil, fmt.Errorf("%w: %v", errUntracked, serr)
	}
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		return made, err
	}
	after, err := src.Stat(path)
	if err != nil {
		return made, err
	}
	// The bytes too: FAT32's times can't tell a save of the same length.
	again, err := sumFile(src, path)
	if err != nil {
		return made, err
	}
	if !os.SameFile(before, after) || n != before.Size() || n != after.Size() || !before.ModTime().Equal(after.ModTime()) || !bytes.Equal(again, wrote.Sum(nil)) {
		return made, errors.New("file changed while copying")
	}
	return made, nil
}

func folderLabel(path string) string {
	if onIOS {
		return filepath.Base(path)
	}
	return settingsPathSummary(path)
}
