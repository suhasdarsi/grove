package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

const (
	fileProperty       = "grove-file"
	fileFolder         = "assets/grove-files"
	maxAttachments     = 4
	maxAttachmentBytes = 16 << 20
)

var storedFileName = regexp.MustCompile(`^[a-f0-9]{64}(\.[a-z0-9]{1,12})?$`)
var safeFileExt = regexp.MustCompile(`^\.[a-z0-9]{1,12}$`)
var errRegularFile = errors.New("Choose a regular file.")
var errAttachmentCount = errors.New("Choose up to four attachments at a time.")

type fileReference struct {
	Asset string
	Name  string
}

type attachedFile struct {
	name, asset, property string
	data                  []byte
	thumb                 *ui.Bitmap
}

type attachmentSelection struct {
	page  *pageState
	block *core.Block
	done  chan attachmentResult
}

type attachmentResult struct {
	files []attachedFile
	err   error
}

func readRegularFile(root *os.Root, path string, limit int) ([]byte, error) {
	stat, open := os.Stat, os.Open
	if root != nil {
		stat, open = root.Stat, root.Open
	}
	info, err := stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errRegularFile
	}
	if info.Size() > int64(limit) {
		return nil, errors.New("The file exceeds the attachment size limit.")
	}
	f, err := open(path)
	if err != nil {
		return nil, errors.New("Could not open the attached file.")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil || len(data) > limit {
		return nil, errors.New("Could not read the file within the attachment size limit.")
	}
	return data, nil
}

func isImageFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return true
	}
	return false
}

func selectImage(name string, data []byte) (attachedFile, error) {
	data, asset, err := imageData(data)
	if err != nil {
		return attachedFile{}, err
	}
	thumb, err := ui.DecodeBitmapScaled(data, 480)
	if err != nil {
		return attachedFile{}, errors.New("Could not decode the selected image.")
	}
	return attachedFile{name: name, asset: asset, property: imageProperty, data: data, thumb: thumb}, nil
}

func selectAttachment(path string) (attachedFile, error) {
	data, err := readRegularFile(nil, path, maxAttachmentBytes)
	if err != nil {
		return attachedFile{}, err
	}
	name := strings.Join(strings.Fields(filepath.Base(path)), " ")
	if isImageFile(path) {
		return selectImage(name, data)
	}
	ext := strings.ToLower(filepath.Ext(name))
	if !safeFileExt.MatchString(ext) {
		ext = ""
	}
	return attachedFile{name: name, asset: fmt.Sprintf("%x%s", sha256.Sum256(data), ext), property: fileProperty, data: data}, nil
}

func readAttachedFile(root *os.Root, asset string) ([]byte, error) {
	if !storedFileName.MatchString(asset) {
		return nil, errors.New("A file reference is invalid.")
	}
	data, err := readRegularFile(root, filepath.Join(fileFolder, asset), maxAttachmentBytes)
	if err != nil || fmt.Sprintf("%x%s", sha256.Sum256(data), filepath.Ext(asset)) != asset {
		return nil, errors.New("An attached file is missing or changed. Attach it again before sending.")
	}
	return data, nil
}

func saveAttachment(root *os.Root, entry attachedFile) error {
	folder := pick(entry.property == imageProperty, imageFolder, fileFolder)
	if err := root.MkdirAll(folder, 0700); err != nil {
		return err
	}
	path := filepath.Join(folder, entry.asset)
	f, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		if entry.property == imageProperty {
			_, err = readImageAsset(root, entry.asset)
		} else {
			_, err = readAttachedFile(root, entry.asset)
		}
		return err
	}
	if err != nil {
		return err
	}
	_, err = f.Write(entry.data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = root.Remove(path)
	}
	return err
}

func (a *app) attachFiles(r row, choose func() []string) {
	if a.attachmentSelection != nil || choose == nil || r.p.doc.PathOf(r.b) == nil {
		return
	}
	done := make(chan attachmentResult, 1)
	a.attachmentSelection = &attachmentSelection{page: r.p, block: r.b, done: done}
	go func() { done <- selectAttachments(choose()) }()
}

func selectAttachments(paths []string) attachmentResult {
	if len(paths) > maxAttachments {
		return attachmentResult{err: errAttachmentCount}
	}
	files := make([]attachedFile, 0, len(paths))
	for _, path := range paths {
		file, err := selectAttachment(path)
		if err != nil {
			return attachmentResult{err: fmt.Errorf("Could not attach %q: %w", filepath.Base(path), err)}
		}
		files = append(files, file)
	}
	return attachmentResult{files: files}
}

func (a *app) attachmentTick(c *ui.Context) {
	selection := a.attachmentSelection
	if selection == nil {
		return
	}
	select {
	case result := <-selection.done:
		a.attachmentSelection = nil
		a.addAttachments(selection.page, selection.block, result)
	default:
		c.After(100 * time.Millisecond)
	}
}

func (a *app) addAttachments(p *pageState, parent *core.Block, result attachmentResult) {
	if result.err != nil {
		a.notice = result.err.Error()
		return
	}
	if len(result.files) == 0 {
		return
	}
	if p.doc.PathOf(parent) == nil {
		a.notice = "The target block changed. Attach the files again."
		return
	}
	root, err := os.OpenRoot(a.dir)
	if err != nil {
		a.notice = "Could not open the graph’s attachment folder."
		return
	}
	defer root.Close()
	for _, file := range result.files {
		if err := saveAttachment(root, file); err != nil {
			a.notice = "Could not save the selected attachments."
			return
		}
	}
	for _, file := range result.files {
		prefix := "File · "
		if file.property == imageProperty {
			a.cacheImage(file.asset, file.thumb)
			prefix = "Image · "
		}
		core.AppendBlock(p.doc, parent, prefix+trimRunes(file.name, 120), [2]string{file.property, file.asset})
	}
	a.dailyEdit(p)
	if err := a.dailySave(p); err != nil {
		a.notice = "Could not save the attachment blocks."
	}
}

type requestAttachments struct {
	images []string
	files  []fileReference
}

func (refs requestAttachments) count() int { return len(refs.images) + len(refs.files) }

func (refs requestAttachments) sendLabel(text string) string {
	if refs.count() == 0 {
		return text
	}
	label := "attachment"
	if len(refs.files) == 0 {
		label = "image"
	}
	if len(refs.images) == 0 {
		label = "file"
	}
	return text + " with " + plural(refs.count(), label)
}

// Shared attachments live directly on the objective. A handoff also picks
// up files attached to the specific request or reply that it continues.
func (a *app) mentionAttachments(r row) requestAttachments {
	var refs requestAttachments
	seen := map[*core.Block]bool{}
	add := func(parent *core.Block) {
		if parent == nil || seen[parent] {
			return
		}
		seen[parent] = true
		for _, child := range parent.Children {
			if name := property(child, imageProperty); name != "" && !slices.Contains(refs.images, name) {
				refs.images = append(refs.images, name)
			}
			if asset := property(child, fileProperty); asset != "" && !slices.ContainsFunc(refs.files, func(ref fileReference) bool { return ref.Asset == asset }) {
				refs.files = append(refs.files, fileReference{Asset: asset, Name: strings.TrimPrefix(child.Content, "File · ")})
			}
		}
	}
	add(r.b)
	add(r.parent)
	if r.parent != nil {
		if _, objective := a.enclosingObjective(r.p, r.parent); objective != nil {
			add(objective)
			_, archive := a.g.block(workRecordID(objective.ID))
			add(archive)
			path := r.p.doc.PathOf(r.parent)
			for depth := len(path) - 1; depth > 0; depth-- {
				ancestor := r.p.doc.At(path[:depth])
				if ancestor == objective || ancestor == archive {
					break
				}
				add(ancestor)
			}
		}
	}
	return refs
}

func attachmentTarget(r row) bool {
	return !r.projected && !r.b.Pre && property(r.b, imageProperty) == "" && property(r.b, fileProperty) == ""
}

func (a *app) attachmentDrop(el ui.Element, r row) {
	if a.daily != nil && a.daily.path != "" && attachmentTarget(r) {
		if paths := el.DroppedFiles(); len(paths) != 0 {
			a.attachFiles(r, func() []string { return paths })
		}
	}
}
