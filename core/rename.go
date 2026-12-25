package core

import "strings"

// rewriteText rewrites every reference to oldName as newName across a whole
// file's text, leaving everything else — including code spans, fenced code,
// and plain prose that merely mentions the name — untouched.
func rewriteText(text, oldName, newName string) string {
	code := codeLines([]byte(text)) // as the parser reads the file: blocks' fences, a bullet's, the text's before the first bullet
	lines := strings.Split(text, "\n")
	var types map[int]bool
	if low := strings.ToLower(text); strings.Contains(low, "from") || strings.Contains(low, "relation-tag") {
		types = typeLines(text)
	}
	for i, line := range lines {
		if i < len(code) && code[i] {
			continue
		}
		if types[i] {
			if renamed, ok := rewriteTypeLine(line, oldName, newName); ok {
				lines[i] = renamed
				continue
			}
		}
		lines[i] = rewriteLine(line, oldName, newName)
	}
	return strings.Join(lines, "\n")
}

// typeLines are the lines of text that name a reference field's type in a
// definition ("from:", or an old relation's "relation-tag:"), by index: as
// the parser reads the file, never a line of prose that looks like one.
// None when the lines cannot be told.
func typeLines(text string) map[int]bool {
	doc := ParseBytes([]byte(text))
	template := TemplateBlock(doc)
	if template == nil {
		return nil
	}
	want := map[*Block]bool{}
	for _, row := range template.Children {
		if _, ok := ReadField(firstLineOf(row.Content)); !ok { // a field's row, as the definition reads it
			continue
		}
		if typ, _, _ := readFieldType(row); typ != TypeRef {
			continue
		}
		for _, c := range row.Children {
			k, _, ok := strings.Cut(firstLineOf(c.Content), ":")
			k = strings.ToLower(strings.TrimSpace(k))
			if ok && (k == "from" || k == "relation-tag") && len(c.head) > 0 {
				want[c] = true // its first line, the bullet's: continuations stay
			}
		}
	}
	out := map[int]bool{}
	n := 0
	var walk func([]*Block)
	walk = func(bs []*Block) {
		for _, b := range bs {
			if want[b] {
				out[n] = true
			}
			n += len(b.head) + len(b.tail)
			walk(b.Children)
		}
	}
	walk(doc.Blocks)
	lines := strings.Count(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		lines++
	}
	if n != lines {
		return nil
	}
	return out
}

// rewriteTypeLine renames the type a "from: Name" line has, the name
// there being plain; every other byte stays. False when the line names
// another type, or writes it as a tag or link (renamed as any other).
func rewriteTypeLine(line, oldName, newName string) (string, bool) {
	k, v, ok := strings.Cut(line, ":")
	if !ok {
		return line, false
	}
	at := len(k) + 1
	if strings.HasPrefix(v, ":") {
		v, at = v[1:], at+1
	}
	name := strings.TrimSpace(strings.TrimSuffix(v, "\r"))
	if !strings.EqualFold(name, oldName) {
		return line, false
	}
	at += strings.Index(v, name)
	return line[:at] + newName + line[at+len(name):], true
}

func rewriteLine(line, oldName, newName string) string {
	oldLower := strings.ToLower(oldName)
	// A name a bare #tag cannot hold whole (a space, a dot, a comma, an
	// apostrophe…) is written #[[…]]: "#Node.js" would read as #Node.
	bare := newName != ""
	for _, c := range newName {
		if !isTagChar(c) {
			bare = false
			break
		}
	}
	r := []rune(line)
	n := len(r)
	var out strings.Builder
	i := 0
	for i < n {
		switch {
		case r[i] == '`':
			j := i + 1
			for j < n && r[j] != '`' {
				j++
			}
			if j < n {
				out.WriteString(string(r[i : j+1]))
				i = j + 1
			} else {
				out.WriteRune(r[i])
				i++
			}
		case r[i] == '#' && i+2 < n && r[i+1] == '[' && r[i+2] == '[':
			if close := indexOf(r, i+3, "]]"); close >= 0 {
				name := strings.TrimSpace(string(r[i+3 : close])) // "#[[ Foo ]]" is Foo's
				if strings.ToLower(name) == oldLower {
					out.WriteString("#[[" + newName + "]]")
				} else {
					out.WriteString(string(r[i : close+2]))
				}
				i = close + 2
			} else {
				out.WriteRune(r[i])
				i++
			}
		case r[i] == '#' && i > 0 && r[i-1] == '[' && i+2 < n && isPriorityLetter(r[i+1]) && r[i+2] == ']':
			out.WriteString("#" + string(r[i+1]))
			i += 2
		case r[i] == '#' && i+1 < n && isTagChar(r[i+1]):
			j := i + 1
			for j < n && isTagChar(r[j]) {
				j++
			}
			name := string(r[i+1 : j])
			if strings.ToLower(name) == oldLower {
				if bare {
					out.WriteString("#" + newName)
				} else {
					out.WriteString("#[[" + newName + "]]")
				}
			} else {
				out.WriteString(string(r[i:j]))
			}
			i = j
		case i+1 < n && r[i] == '[' && r[i+1] == '[':
			if close := indexOf(r, i+2, "]]"); close >= 0 {
				name := strings.TrimSpace(string(r[i+2 : close])) // "[[ Foo ]]" is Foo's
				if strings.ToLower(name) == oldLower {
					out.WriteString("[[" + newName + "]]")
				} else {
					out.WriteString(string(r[i : close+2]))
				}
				i = close + 2
			} else {
				out.WriteRune(r[i])
				i++
			}
		case i+1 < n && r[i] == '(' && r[i+1] == '(':
			if close := indexOf(r, i+2, "))"); close >= 0 {
				out.WriteString(string(r[i : close+2]))
				i = close + 2
			} else {
				out.WriteRune(r[i])
				i++
			}
		default:
			out.WriteRune(r[i])
			i++
		}
	}
	return out.String()
}
