package core

import "strings"

// Favorites reads the :favorites vector of a Logseq config.edn: the
// favorite pages' names, in order. A config without one has none.
func Favorites(config string) []string {
	start, end, ok := favoritesVector(config)
	if !ok {
		return nil
	}
	var names []string
	s := config[start+1 : end]
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ';':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case '"':
			var sb strings.Builder
			for i++; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' && i+1 < len(s) {
					i++
					switch s[i] {
					case 'n':
						sb.WriteByte('\n')
					case 't':
						sb.WriteByte('\t')
					default:
						sb.WriteByte(s[i])
					}
					continue
				}
				sb.WriteByte(s[i])
			}
			names = append(names, sb.String())
		}
	}
	return names
}

// SetFavorites returns config with its :favorites vector holding names,
// and every other byte as it was. A config without the key gets it as the
// map's last entry; an empty config becomes a map holding only it.
func SetFavorites(config string, names []string) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, n := range names {
		if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(ednString(n))
	}
	sb.WriteByte(']')
	vec := sb.String()
	if start, end, ok := favoritesVector(config); ok {
		return config[:start] + vec + config[end+1:]
	}
	close := topClose(config)
	if close < 0 {
		return "{:favorites " + vec + "}\n"
	}
	before := strings.TrimRight(config[:close], " \t\r\n")
	sep := "\n :favorites "
	if strings.HasSuffix(before, "{") {
		sep = ":favorites "
	}
	return before + sep + vec + config[len(before):close] + config[close:]
}

func ednString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}

// favoritesVector finds the top map's :favorites vector: the offsets of
// its [ and ].
func favoritesVector(s string) (start, end int, ok bool) {
	depth := 0
	afterKey := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == ';':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '"':
			i = skipString(s, i)
			afterKey = false
		case c == '{' || c == '[' || c == '(':
			if c == '[' && afterKey && depth == 1 {
				if e := matching(s, i); e >= 0 {
					return i, e, true
				}
				return 0, 0, false
			}
			depth++
			afterKey = false
		case c == '}' || c == ']' || c == ')':
			depth--
			afterKey = false
		case c == ':' && depth == 1:
			j := i + 1
			for j < len(s) && !strings.ContainsRune(" \t\r\n,{}[]()\";", rune(s[j])) {
				j++
			}
			afterKey = s[i:j] == ":favorites"
			i = j - 1
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == ',':
		default:
			afterKey = false
		}
	}
	return 0, 0, false
}

// skipString returns the offset of the " closing the string opened at i.
func skipString(s string, i int) int {
	for i++; i < len(s); i++ {
		if s[i] == '\\' {
			i++
		} else if s[i] == '"' {
			return i
		}
	}
	return len(s)
}

// matching returns the offset of the bracket closing the one at i, or -1.
func matching(s string, i int) int {
	depth := 0
	for ; i < len(s); i++ {
		switch s[i] {
		case ';':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case '"':
			i = skipString(s, i)
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// topClose is the offset of the } closing the top map, or -1.
func topClose(s string) int {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ';':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case '{':
			return matching(s, i)
		}
	}
	return -1
}
