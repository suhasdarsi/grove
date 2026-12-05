package core

import (
	"strings"
	"unicode"
)

// ScanTags visits the tags in a block's text, in order: #tag and
// #[[two words]], never inside `code`, a ((block ref)), a [[link]] or a
// fenced block, as the app draws them. The app's index and the grove
// command both read tags this way (app/tagscan_test.go holds it to the
// app's tokenizer).

// taskMarkers start a task; a tag scan starts after one.
var taskMarkers = []string{"TODO", "DOING", "DONE", "LATER", "NOW", "WAITING", "CANCELED"}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func ScanTags(s string, visit func(string)) {
	ScanTagsAt(s, func(name string, _, _ int) { visit(name) })
}

// ScanTagsAt is ScanTags with where each tag is in s: the runes
// [start, end) of its #tag or #[[name]].
func ScanTagsAt(s string, visit func(name string, start, end int)) {
	r := []rune(s)
	i := 0
	for _, m := range taskMarkers {
		if strings.HasPrefix(s, m) && (len(s) == len(m) || s[len(m)] == ' ' || s[len(m)] == '\n') {
			i = len(m)
			break
		}
	}
	fence := false
	for i <= len(r) {
		end := i
		for end < len(r) && r[end] != '\n' {
			end++
		}
		isFence := fenceLine(r[i:end])
		switch {
		case isFence || fence:
			if isFence {
				fence = !fence
			}
		default:
			scanTagRange(r, i, end, visit)
		}
		i = end + 1
	}
}

// fenceLine reports whether the line, past its leading spaces and tabs,
// starts ```.
func fenceLine(line []rune) bool {
	k := 0
	for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
		k++
	}
	return len(line)-k >= 3 && line[k] == '`' && line[k+1] == '`' && line[k+2] == '`'
}

func runesAt(r []rune, i, to int, p string) bool {
	k := 0
	for _, ch := range p {
		if i+k >= to || r[i+k] != ch {
			return false
		}
		k++
	}
	return true
}

func runesFind(r []rune, from, to int, p string) int {
	for j := from; j < to; j++ {
		if runesAt(r, j, to, p) {
			return j
		}
	}
	return -1
}

// scanTagRange is tokRange for tags only: r[from:to], one line.
func scanTagRange(r []rune, from, to int, visit func(string, int, int)) {
	i := from
	for i < to {
		switch {
		case runesAt(r, i, to, "[#") && i+3 < to && strings.ContainsRune("ABC", r[i+2]) && r[i+3] == ']':
			i += 4
			continue
		case r[i] == '`':
			if j := runesFind(r, i+1, to, "`"); j > i+1 {
				i = j + 1
				continue
			}
		case runesAt(r, i, to, "**"):
			if j := runesFind(r, i+2, to, "**"); j > i+2 {
				scanTagRange(r, i+2, j, visit)
				i = j + 2
				continue
			}
		case runesAt(r, i, to, "~~"):
			if j := runesFind(r, i+2, to, "~~"); j > i+2 {
				scanTagRange(r, i+2, j, visit)
				i = j + 2
				continue
			}
		case runesAt(r, i, to, "^^"):
			if j := runesFind(r, i+2, to, "^^"); j > i+2 {
				scanTagRange(r, i+2, j, visit)
				i = j + 2
				continue
			}
		case runesAt(r, i, to, "=="):
			if j := runesFind(r, i+2, to, "=="); j > i+2 {
				scanTagRange(r, i+2, j, visit)
				i = j + 2
				continue
			}
		case runesAt(r, i, to, "(("):
			if j := runesFind(r, i+2, to, "))"); j > i+2 {
				i = j + 2
				continue
			}
		case runesAt(r, i, to, "#[["):
			if j := runesFind(r, i+3, to, "]]"); j > i+3 {
				if target := strings.TrimSpace(string(r[i+3 : j])); target != "" {
					visit(target, i, j+2)
				}
				i = j + 2
				continue
			}
		case runesAt(r, i, to, "[["):
			if j := runesFind(r, i+2, to, "]]"); j > i+2 {
				i = j + 2
				continue
			}
		case r[i] == '#' && (i == 0 || unicode.IsSpace(r[i-1]) || r[i-1] == '(' || r[i-1] == '*' || r[i-1] == '_'):
			j := i + 1
			for j < to && isTagRune(r[j]) {
				j++
			}
			if j > i+1 {
				visit(string(r[i+1:j]), i, j)
				i = j
				continue
			}
		case (r[i] == '*' || r[i] == '_') && (i == 0 || !isWordRune(r[i-1])) && i+1 < to && !unicode.IsSpace(r[i+1]):
			d := string(r[i])
			if j := runesFind(r, i+1, to, d); j > i+1 && !unicode.IsSpace(r[j-1]) && (j+1 >= to || !isWordRune(r[j+1])) {
				scanTagRange(r, i+1, j, visit)
				i = j + 1
				continue
			}
		}
		i++
	}
}
