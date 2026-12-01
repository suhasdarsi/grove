package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"grove/core"
)

func existingImagePath(path string) bool {
	if !filepath.IsAbs(path) || !isImageFile(path) {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func existingImagePaths(paths []string) bool {
	for _, path := range paths {
		if !existingImagePath(path) {
			return false
		}
	}
	return len(paths) != 0
}

func textImagePath(path string) string {
	if strings.HasPrefix(strings.ToLower(path), "file://") {
		if strings.ContainsAny(path, "?#") {
			return ""
		}
		data := transfer.New(transfer.NewItem(transfer.Bytes(transfer.FileList, []byte(path))))
		files, err := data.Files()
		if err != nil || len(files) != 1 {
			return ""
		}
		path = files[0]
	}
	if existingImagePath(path) {
		return path
	}
	return ""
}

// A whole line can be a filename with spaces or a list of whitespace-free
// paths. Treat it as an attachment paste only if every entry is an image.
func textImagePaths(text string) []string {
	var paths []string
	for _, line := range strings.FieldsFunc(text, func(r rune) bool {
		return r == '\n' || r == '\r'
	}) {
		if path := textImagePath(strings.TrimSpace(line)); path != "" {
			paths = append(paths, path)
			continue
		}
		for _, entry := range strings.Fields(line) {
			path := textImagePath(entry)
			if path == "" {
				return nil
			}
			paths = append(paths, path)
		}
	}
	return paths
}

func (a *app) pasteImages(p *pageState, parent *core.Block, text string, clipboard ui.Services) bool {
	paths, _ := clipboard.ReadClipboardData(transfer.FileList, transfer.URIList).Files()
	if !existingImagePaths(paths) {
		paths = textImagePaths(text)
	}
	if len(paths) != 0 {
		// Copy before returning so the source can disappear immediately and
		// a subsequent Enter can send the attachment with the request.
		a.addAttachments(p, parent, selectAttachments(paths))
		return true
	}
	if strings.TrimSpace(text) != "" {
		return false
	}
	images := clipboard.ReadClipboardData(transfer.PNG).Items()
	if len(images) == 0 {
		return false
	}
	if len(images) > maxAttachments {
		a.addAttachments(p, parent, attachmentResult{err: errAttachmentCount})
		return true
	}
	result := attachmentResult{}
	for _, item := range images {
		data, err := item.Read(transfer.PNG)
		if err != nil {
			a.notice = "Could not read the clipboard image."
			return true
		}
		file, err := selectImage("Clipboard.png", data)
		if err != nil {
			a.notice = err.Error()
			return true
		}
		result.files = append(result.files, file)
	}
	a.addAttachments(p, parent, result)
	return true
}
