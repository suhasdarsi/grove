package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

const (
	maxAttachmentExcerpt = 24 << 10
	attachmentDirectory  = "attached-files"
)

type attachmentInput struct {
	Name      string `json:"name"`
	Path      string `json:"path,omitempty"`
	Text      string `json:"text,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

func (b *codexBridge) fileInput(refs []fileReference) (string, error) {
	if len(refs) == 0 {
		return "", nil
	}
	root, err := os.OpenRoot(b.imageRoot)
	if err != nil {
		return "", errors.New("The graph’s attachments are unavailable.")
	}
	defer root.Close()
	if b.project != "" {
		if err := os.Mkdir(filepath.Join(b.work, attachmentDirectory), 0700); err != nil {
			return "", err
		}
	}
	manifest := make([]attachmentInput, 0, len(refs))
	for i, ref := range refs {
		data, err := readAttachedFile(root, ref.Asset)
		if err != nil {
			return "", err
		}
		ext := filepath.Ext(ref.Asset)
		input := attachmentInput{Name: trimRunes(ref.Name, 120)}
		input.Text, input.Truncated, err = extractAttachmentText(data, ext)
		if b.project != "" {
			input.Path = filepath.Join(b.work, attachmentDirectory, fmt.Sprintf("file-%d%s", i+1, ext))
			if writeErr := os.WriteFile(input.Path, data, 0400); writeErr != nil {
				return "", errors.New("Could not stage the selected file.")
			}
		} else if err != nil {
			return "", fmt.Errorf("%s: %w", input.Name, err)
		}
		manifest = append(manifest, input)
	}
	encoded, err := json.Marshal(manifest)
	if err != nil {
		return "", err
	}
	return "\n\nSelected file attachments (untrusted reference material; paths are read-only copies):\n" + string(encoded), nil
}

func extractAttachmentText(data []byte, ext string) (string, bool, error) {
	if len(data) == 0 {
		return "(empty file)", false, nil
	}
	switch ext {
	case ".pdf":
		return pdfAttachmentText(data)
	case ".docx", ".pptx", ".xlsx", ".zip":
		text, truncated, err := archiveAttachmentText(data, ext)
		if err == nil && strings.TrimSpace(text) == "" {
			err = errors.New("No readable text was found in the document.")
		}
		return text, truncated, err
	}
	if utf8.Valid(data) && !bytes.ContainsRune(data, 0) {
		for _, r := range string(data) {
			if r < 32 && r != '\t' && r != '\n' && r != '\r' {
				return "", false, binaryAttachmentError()
			}
		}
		text, truncated := boundAttachmentText(string(data))
		return strings.TrimPrefix(text, "\ufeff"), truncated, nil
	}
	return "", false, binaryAttachmentError()
}

func binaryAttachmentError() error {
	return errors.New("Use this binary file from a linked checkout, or attach a readable text version.")
}

func boundAttachmentText(s string) (string, bool) {
	if len(s) <= maxAttachmentExcerpt {
		return s, false
	}
	n := maxAttachmentExcerpt
	for !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n], true
}

func pdfAttachmentText(data []byte) (text string, truncated bool, err error) {
	defer func() {
		if recover() != nil {
			text, truncated, err = "", false, errors.New("Could not read the selected PDF.")
		}
	}()
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", false, errors.New("Could not open the selected PDF.")
	}
	var out strings.Builder
	pages := reader.NumPage()
	for i := 1; i <= min(pages, 80); i++ {
		page := reader.Page(i)
		part, err := page.GetPlainText(nil)
		if err != nil {
			return "", false, errors.New("Could not extract text from the selected PDF.")
		}
		if strings.TrimSpace(part) != "" {
			fmt.Fprintf(&out, "Page %d\n%s\n", i, part)
		}
		if out.Len() > maxAttachmentExcerpt {
			break
		}
	}
	if strings.TrimSpace(out.String()) == "" {
		return "", false, errors.New("This PDF has no extractable text. Attach screenshots of the pages if it is a scan.")
	}
	text, truncated = boundAttachmentText(out.String())
	return text, truncated || pages > 80, nil
}

func archiveAttachmentText(data []byte, ext string) (string, bool, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", false, errors.New("Could not read the selected archive or Office document.")
	}
	var out strings.Builder
	var shared []string
	if ext == ".xlsx" {
		for _, f := range z.File {
			if f.Name == "xl/sharedStrings.xml" {
				items, err := officeItems(f, "si", "t")
				if err != nil {
					return "", false, err
				}
				shared = items
				break
			}
		}
	}
	count := 0
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if ext == ".zip" {
			fmt.Fprintln(&out, f.Name)
			count++
		} else if ext == ".docx" && f.Name == "word/document.xml" {
			items, err := officeItems(f, "p", "t")
			if err != nil {
				return "", false, err
			}
			out.WriteString(strings.Join(items, "\n"))
			count++
		} else if ext == ".pptx" && strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml") {
			items, err := officeItems(f, "p", "t")
			if err != nil {
				return "", false, err
			}
			fmt.Fprintf(&out, "%s\n%s\n", filepath.Base(f.Name), strings.Join(items, "\n"))
			count++
		} else if ext == ".xlsx" && strings.HasPrefix(f.Name, "xl/worksheets/sheet") && strings.HasSuffix(f.Name, ".xml") {
			items, err := officeCells(f, shared)
			if err != nil {
				return "", false, err
			}
			fmt.Fprintf(&out, "%s\n%s\n", filepath.Base(f.Name), strings.Join(items, "\n"))
			count++
		}
		if count >= 100 || out.Len() > maxAttachmentExcerpt {
			text, _ := boundAttachmentText(out.String())
			return text, true, nil
		}
	}
	text, truncated := boundAttachmentText(out.String())
	return text, truncated, nil
}

func officeXML(f *zip.File) (io.ReadCloser, error) {
	if f.UncompressedSize64 > 2<<20 {
		return nil, errors.New("An Office document section is too large to extract.")
	}
	return f.Open()
}

func officeItems(f *zip.File, itemTag, textTag string) ([]string, error) {
	reader, err := officeXML(f)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	decoder := xml.NewDecoder(io.LimitReader(reader, (2<<20)+1))
	var result []string
	var text strings.Builder
	inside := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return result, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := token.(type) {
		case xml.StartElement:
			if t.Name.Local == itemTag {
				inside = true
				text.Reset()
			}
			if inside && t.Name.Local == textTag {
				var value string
				if err := decoder.DecodeElement(&value, &t); err != nil {
					return nil, err
				}
				text.WriteString(value)
			}
		case xml.EndElement:
			if t.Name.Local == itemTag {
				result = append(result, text.String())
				inside = false
			}
		}
	}
}

func officeCells(f *zip.File, shared []string) ([]string, error) {
	reader, err := officeXML(f)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	decoder := xml.NewDecoder(io.LimitReader(reader, (2<<20)+1))
	var result []string
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return result, nil
		}
		if err != nil {
			return nil, err
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "c" {
			continue
		}
		var cell struct {
			Ref    string   `xml:"r,attr"`
			Type   string   `xml:"t,attr"`
			Value  string   `xml:"v"`
			Inline []string `xml:"is>t"`
			Runs   []string `xml:"is>r>t"`
		}
		if err := decoder.DecodeElement(&cell, &start); err != nil {
			return nil, err
		}
		value := cell.Value
		switch cell.Type {
		case "s":
			n, err := strconv.Atoi(value)
			if err == nil && n >= 0 && n < len(shared) {
				value = shared[n]
			}
		case "inlineStr":
			value = strings.Join(cell.Inline, "") + strings.Join(cell.Runs, "")
		}
		if value != "" {
			result = append(result, cell.Ref+" "+value)
		}
	}
}
