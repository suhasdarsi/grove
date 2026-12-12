package core

import (
	"fmt"
	"strings"
)

// LinkSpec lives under a definition row. Inverse fields are projections
// assembled by the reader, never duplicated on the target notes.
type LinkSpec struct {
	Target      string `json:"target,omitempty"`
	Single      bool   `json:"single,omitempty"`
	Reverse     string `json:"reverse,omitempty"`
	Via         string `json:"via,omitempty"`
	Property    string `json:"property,omitempty"`
	Calculation string `json:"calculation,omitempty"`
}

func readLinkSpec(row *Block) (s LinkSpec) {
	for _, b := range row.Children {
		k, v, ok := strings.Cut(firstLineOf(b.Content), ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "relation-tag":
			s.Target = v
		case "relation-limit":
			s.Single = v == "one"
		case "relation-reverse":
			s.Reverse = v
		case "rollup-via":
			s.Via = v
		case "rollup-property":
			s.Property = v
		case "rollup-calculate":
			s.Calculation = v
		}
	}
	return
}

func SetLinkSpec(doc *Document, template *Block, field string, s LinkSpec) error {
	row := definitionRow(template, field)
	if row == nil {
		return fmt.Errorf("missing field %q", field)
	}
	typ, _ := readFieldType(row)
	if typ != TypeRelation && typ != TypeRollup {
		return fmt.Errorf("%s is not a relation or rollup", field)
	}
	lines := [][2]string{{"relation-tag", s.Target}, {"relation-limit", pick(s.Single, "one", "")}, {"relation-reverse", s.Reverse}}
	if typ == TypeRollup {
		lines = [][2]string{{"rollup-via", s.Via}, {"rollup-property", s.Property}, {"rollup-calculate", s.Calculation}}
	}
	for _, pair := range lines {
		if strings.ContainsAny(pair[1], "\r\n") {
			return fmt.Errorf("invalid %s", pair[0])
		}
		if err := setLine(doc, row, pair[0], pair[1]); err != nil {
			return err
		}
	}
	return nil
}

// RelationLinks splits only between complete references. A page name
// may itself contain commas. Mixed prose stays available as raw text.
func RelationLinks(value string) ([]string, bool) {
	var out []string
	s := strings.TrimSpace(value)
	for s != "" {
		end := "]]"
		switch {
		case strings.HasPrefix(s, "[["):
		case strings.HasPrefix(s, "(("):
			end = "))"
		default:
			return nil, false
		}
		name, rest, ok := strings.Cut(s[2:], end)
		if !ok || strings.TrimSpace(name) == "" || strings.ContainsAny(name, "\r\n[]") {
			return nil, false
		}
		out = append(out, s[:len(s)-len(rest)])
		s = strings.TrimSpace(rest)
		if s == "" {
			break
		}
		if strings.HasPrefix(s, ",") {
			s = strings.TrimSpace(s[1:])
			if s == "" {
				return nil, false
			}
		}
	}
	return out, true
}
