package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"grove/core"
)

//go:embed publish/page.html
var publishHTML string

//go:embed publish/site.css
var siteStyles string

//go:embed publish/paper-mono-reading.woff2
var readingFont []byte

//go:embed publish/OFL.txt
var readingLicense string

// Inline the licensed font so file:// previews and offline exports work.
var publishCSS = []byte("/* " + readingLicense + " */\n" + strings.Replace(siteStyles, "FONT_DATA", base64.StdEncoding.EncodeToString(readingFont), 1))

//go:embed publish/site.js
var publishJS []byte

var siteTemplate = template.Must(template.New("site").Parse(publishHTML))

type siteNote struct {
	Minutes int      `json:"-"`
	Summary string   `json:"-"`
	Links   []string `json:"links,omitempty"`
	Title   string   `json:"title"`
	Path    string   `json:"path"`
	Text    string   `json:"text"`
}

type siteSnapshot struct {
	files     map[string][]byte
	notes     []siteNote
	hidden    int
	published map[string]string // local relative path to public title, never serialized into the site
}

func noteURL(name string) string {
	title := strings.TrimSuffix(filepath.Base(name), ".md")
	slug := strings.Trim(regexpSlug.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if slug == "" {
		slug = "page"
	}
	sum := sha256.Sum256([]byte(name))
	return fmt.Sprintf("note-%s-%x.html", slug[:min(len(slug), 52)], sum[:6])
}

var regexpSlug = regexp.MustCompile("[^a-z0-9]+")

// Only explicit selections enter the renderer. In particular, backlinks,
// search and links never resolve through the graph's private index.
func (a *app) buildSite(title, introduction string, selected map[string]bool) (*siteSnapshot, error) {
	s := &siteSnapshot{files: map[string][]byte{"site.css": publishCSS, "site.js": publishJS}, published: map[string]string{}}
	var pages []*pageState
	links := map[string]string{}
	for _, p := range a.fileList() {
		if !selected[p.rel] || !p.exists {
			continue
		}
		if p.doc == nil || p.openErr != nil || p.st != nil && p.st.writeFailed() {
			return nil, fmt.Errorf("check the save error on %q before publishing", p.shownName())
		}
		if privateBlock(p.doc.Pre()) {
			return nil, fmt.Errorf("%q is marked private", p.shownName())
		}
		path := noteURL(p.rel)
		links[strings.ToLower(p.name)] = path
		s.published[p.rel] = p.shownName()
		pages = append(pages, p)
		s.notes = append(s.notes, siteNote{Title: p.shownName(), Path: path})
	}
	if len(pages) != len(selected) {
		return nil, fmt.Errorf("a selected page is missing. Refresh the selection and review again")
	}
	bodies := make([]template.HTML, len(pages))
	back := map[string][]siteNote{}
	for i, p := range pages {
		n := &s.notes[i]
		r := siteRenderer{links: links, targets: map[string]bool{}}
		for _, b := range p.doc.Blocks {
			if b.Pre {
				// Skip the header even if its tag definition is missing or changed.
				h := core.PreHeader(b, a.tagDefs)
				text := core.HeaderText(b, h)
				if len(h.Tags) > 0 {
					for text != "" {
						line, rest, _ := strings.Cut(text, "\n")
						if _, ok := core.ReadField(line); !ok {
							break
						}
						text = rest
					}
				}
				if text != "" {
					r.block(text)
				}
			} else {
				r.outline(b, 0)
			}
		}
		n.Summary = r.summary
		n.Text = strings.ToLower(n.Title + "\n" + r.text.String())
		n.Minutes = max(1, (len(strings.Fields(r.text.String()))+219)/220)
		bodies[i] = template.HTML(r.body.String()) // renderer escapes every user string
		s.hidden += r.hidden
		for path := range r.targets {
			if path != n.Path {
				n.Links = append(n.Links, path)
				back[path] = append(back[path], siteNote{Title: n.Title, Path: n.Path, Minutes: n.Minutes})
			}
		}
		slices.Sort(n.Links)
	}
	index, _ := json.Marshal(s.notes)
	if len(s.notes) == 0 {
		index = []byte("[]")
	}
	s.files["notes.js"] = append(append([]byte("const groveNotes = "), index...), ';')
	for i := -1; i < len(s.notes); i++ {
		data := struct {
			Site, Title, Introduction string
			Featured                  *siteNote
			Minutes                   int
			Notes, Back               []siteNote
			Body                      template.HTML
		}{Site: title}
		path := "index.html"
		if i < 0 {
			data.Notes = s.notes
			data.Introduction = strings.TrimSpace(introduction)
			best := -1
			for j, n := range s.notes {
				if degree := len(n.Links) + len(back[n.Path]); degree > best {
					best = degree
					data.Featured = &s.notes[j]
				}
			}
		} else {
			n := s.notes[i]
			path = n.Path
			data.Title = n.Title
			data.Minutes = n.Minutes
			data.Body = bodies[i]
			data.Back = back[path]
		}
		var out bytes.Buffer
		if err := siteTemplate.Execute(&out, data); err != nil {
			return nil, err
		}
		s.files[path] = out.Bytes()
	}
	return s, nil
}

func privateBlock(b *core.Block) bool {
	if b != nil {
		for _, kv := range b.Properties {
			if strings.EqualFold(kv[0], "private") && !strings.EqualFold(strings.TrimSpace(kv[1]), "false") {
				return true
			}
		}
	}
	return false
}

type siteRenderer struct {
	body, text strings.Builder
	summary    string
	links      map[string]string
	targets    map[string]bool
	hidden     int
}

func (r *siteRenderer) outline(b *core.Block, depth int) {
	if core.IsTemplate(b) || privateBlock(b) {
		return
	}
	if depth > 0 {
		r.body.WriteString("<li>")
	}
	r.block(b.Content)
	if len(b.Children) > 0 {
		r.body.WriteString("<ul>")
		for _, child := range b.Children {
			r.outline(child, depth+1)
		}
		r.body.WriteString("</ul>")
	}
	if depth > 0 {
		r.body.WriteString("</li>")
	}
}

func (r *siteRenderer) block(text string) {
	var fence core.Fence
	var lines, code []string
	diagram := false
	flush := func() {
		for _, para := range strings.Split(strings.Join(lines, "\n"), "\n\n") {
			para = strings.Trim(para, "\n")
			if strings.TrimSpace(para) == "" {
				continue
			}
			tag := "p"
			if lv, from, to := headingAt(para); lv > 0 {
				tag = fmt.Sprintf("h%d", min(lv+1, 6))
				para = para[:from] + para[to:]
			} else if strings.HasPrefix(para, "> ") {
				tag = "blockquote"
				para = para[2:]
			}
			r.body.WriteString("<" + tag + ">")
			start := r.text.Len()
			r.inline(para)
			// Summarize only public prose, never a diagram or code fence.
			if tag == "p" && r.summary == "" {
				chars := []rune(strings.TrimSpace(r.text.String()[start:]))
				if len(chars) > 140 {
					r.summary = strings.TrimSpace(string(chars[:139])) + "…"
				} else if len(chars) > 24 {
					r.summary = string(chars)
				}
			}
			r.body.WriteString("</" + tag + ">\n")
			r.text.WriteByte('\n')
		}
		lines = nil
	}
	flushCode := func() {
		src := strings.Join(code, "\n")
		code = nil
		r.text.WriteString(src + "\n")
		if diagram && len(src) <= mermaidSourceLimit {
			if svg := diagramSVG(mermaidKey{source: src, size: 15}); len(svg) > 0 {
				r.body.WriteString(`<figure><img alt="Mermaid diagram" src="data:image/svg+xml;base64,` + base64.StdEncoding.EncodeToString(svg) + `"></figure>`)
				return
			}
		}
		r.body.WriteString("<pre><code>" + html.EscapeString(src) + "</code></pre>")
	}
	runes := []rune(text)
	for i := 0; i <= len(runes); {
		end := i
		for end < len(runes) && runes[end] != '\n' {
			end++
		}
		line := string(runes[i:end])
		in := fence.In()
		if fence.LineRunes(runes[i:end], core.RuneLines(runes, end+1)) {
			if in {
				flushCode()
			} else {
				flush()
				diagram = mermaidFence(line)
			}
		} else if in {
			code = append(code, line)
		} else {
			lines = append(lines, line)
		}
		i = end + 1
	}
	if fence.In() {
		flushCode()
	}
	flush()
}

var publicLink = regexp.MustCompile(`!?\[([^\]\n]*)\]\(([^)\n]*)\)`)

func publicPlain(s string) (string, string) {
	var out, text strings.Builder
	start := 0
	for _, m := range publicLink.FindAllStringSubmatchIndex(s, -1) {
		out.WriteString(html.EscapeString(s[start:m[0]]))
		text.WriteString(s[start:m[0]] + s[m[2]:m[3]])
		label, target := html.EscapeString(s[m[2]:m[3]]), s[m[4]:m[5]]
		u, err := url.Parse(target)
		if s[m[0]] != '!' && err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil {
			label = `<a rel="noreferrer" href="` + html.EscapeString(target) + `">` + label + "</a>"
		}
		out.WriteString(label)
		start = m[1]
	}
	return out.String() + html.EscapeString(s[start:]), text.String() + s[start:]
}

func (r *siteRenderer) inline(s string) {
	chars := []rune(s)
	for _, t := range tokenize(s) {
		value := string(chars[t.start:t.end])
		rendered := html.EscapeString(value)
		switch t.kind {
		case tokPunct:
			continue
		case tokPlain:
			rendered, value = publicPlain(value)
		case tokCode:
			rendered = "<code>" + rendered + "</code>"
		case tokMarker:
			rendered = `<span class="task">` + rendered + "</span>"
		case tokLink, tokTag, tokBlockRef:
			path := r.links[strings.ToLower(t.target)]
			if t.kind == tokBlockRef || path == "" {
				r.hidden++
				value = ""
				rendered = `<span class="private">Private note</span>`
			} else {
				r.targets[path] = true
				rendered = `<a href="` + path + `">` + rendered + "</a>"
			}
		}
		for _, style := range []struct {
			bit uint8
			tag string
		}{{styleBold, "strong"}, {styleItalic, "em"}, {styleStrike, "s"}, {styleHighlight, "mark"}} {
			if t.style&style.bit != 0 {
				rendered = "<" + style.tag + ">" + rendered + "</" + style.tag + ">"
			}
		}
		r.body.WriteString(rendered)
		r.text.WriteString(value)
	}
}

// A new directory per snapshot prevents stale files from surviving a removal.
func (s *siteSnapshot) write(dir string) (string, error) {
	root, err := os.MkdirTemp(dir, "Grove-site-")
	if err != nil {
		return "", err
	}
	// An exported site is for others to read: a web server it is copied
	// to serves it. A preview (dir "", the temporary folder) stays private.
	mode := os.FileMode(0o600)
	if dir != "" {
		mode = 0o644
		if err := os.Chmod(root, 0o755); err != nil {
			os.RemoveAll(root)
			return "", err
		}
	}
	for name, data := range s.files {
		if err := os.WriteFile(filepath.Join(root, name), data, mode); err != nil {
			os.RemoveAll(root)
			return "", err
		}
	}
	return filepath.Join(root, "index.html"), nil
}
