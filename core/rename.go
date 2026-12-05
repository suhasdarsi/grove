package core

import "strings"

// rewriteText rewrites every reference to oldName as newName across a whole
// file's text, leaving everything else — including code spans, fenced code,
// and plain prose that merely mentions the name — untouched.
func rewriteText(text, oldName, newName string) string {
	code := codeLines([]byte(text)) // as the parser reads the file: blocks' fences, a bullet's, the text's before the first bullet
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if i < len(code) && code[i] {
			continue
		}
		lines[i] = rewriteLine(line, oldName, newName)
	}
	return strings.Join(lines, "\n")
}

func rewriteLine(line, oldName, newName string) string {
	oldLower := strings.ToLower(oldName)
	newHasSpace := strings.Contains(newName, " ")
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
				name := string(r[i+3 : close])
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
				if newHasSpace {
					out.WriteString("#[[" + newName + "]]")
				} else {
					out.WriteString("#" + newName)
				}
			} else {
				out.WriteString(string(r[i:j]))
			}
			i = j
		case i+1 < n && r[i] == '[' && r[i+1] == '[':
			if close := indexOf(r, i+2, "]]"); close >= 0 {
				name := string(r[i+2 : close])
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
