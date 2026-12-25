package core

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// OptionColors keeps overrides on the definition, never on individual notes.
// Query escaping keeps punctuation, tags and wiki links out of the note index.
type OptionColors map[string]string

func workflowColor(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "idea", "backlog":
		return "purple"
	case "research", "in progress", "writing":
		return "blue"
	case "open", "draft", "drafting", "pending":
		return "yellow"
	case "review", "in review", "on hold":
		return "orange"
	case "published", "done", "complete", "completed", "approved", "live":
		return "green"
	case "blocked", "rejected", "cancelled", "canceled":
		return "red"
	case "scheduled", "ready":
		return "teal"
	case "archived":
		return NoColor
	}
	return ""
}

// Allocate unused hues before recycling them. Sorting keeps option order
// changes from changing the palette. Workflow labels get first choice.
func automaticColors(options []string) OptionColors {
	if len(options) == 0 {
		return nil
	}
	colors := OptionColors{}
	counts := map[string]int{}
	var other []string
	for _, o := range options {
		k := strings.ToLower(o)
		if c := workflowColor(k); c != "" {
			colors[k] = c
			counts[c]++
		} else {
			other = append(other, k)
		}
	}
	slices.Sort(other)
	for _, k := range other {
		c := DefaultTagColor(k)
		for _, next := range TagColors {
			if counts[next] < counts[c] {
				c = next
			}
		}
		colors[k] = c
		counts[c]++
	}
	return colors
}

func (f Field) AutomaticColor(value string) string {
	k := strings.ToLower(strings.TrimSpace(value))
	if c := f.automatic[k]; c != "" {
		return c
	}
	if col := workflowColor(k); col != "" {
		return col
	}
	return DefaultTagColor(k)
}

func (f Field) OptionColor(value string) string {
	key := strings.ToLower(strings.TrimSpace(value))
	if f.automatic[key] == "" && optionIndex(f.Options, value) < 0 {
		return NoColor
	}
	if col := f.Colors[key]; ValidTagColor(col) {
		return col
	}
	return f.AutomaticColor(value)
}

const optionColorKey = "option-colors"

func readOptionColors(row *Block) (OptionColors, error) {
	for _, b := range row.Children {
		k, v, ok := strings.Cut(firstLineOf(b.Content), ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), optionColorKey) {
			continue
		}
		values, err := url.ParseQuery(strings.TrimSpace(v))
		bad := fmt.Errorf("invalid option-colors on %q", firstLineOf(row.Content))
		if err != nil {
			return nil, bad
		}
		colors := OptionColors{}
		for key, list := range values {
			key = strings.ToLower(key)
			if len(list) != 1 || !ValidTagColor(list[0]) || colors[key] != "" {
				return nil, bad
			}
			colors[key] = list[0]
		}
		return colors, nil
	}
	return nil, nil
}

func writeOptionColors(doc *Document, row *Block, colors OptionColors) error {
	v := url.Values{}
	for k, col := range colors {
		v.Set(k, col)
	}
	return setLine(doc, row, optionColorKey, v.Encode())
}

// SetOptionColor clears the override when color is empty.
func SetOptionColor(doc *Document, template *Block, field, option, color string) error {
	row := definitionRow(template, field)
	if row == nil {
		return fmt.Errorf("missing field %q", field)
	}
	typ, opts, _ := readFieldType(row)
	i := optionIndex(opts, option)
	if !HasOptions(typ) || i < 0 {
		return fmt.Errorf("missing option %q", option)
	}
	if color != "" && !ValidTagColor(color) {
		return fmt.Errorf("unknown color %q", color)
	}
	colors, err := readOptionColors(row)
	if err != nil {
		return err
	}
	if colors == nil {
		colors = OptionColors{}
	}
	key := strings.ToLower(opts[i])
	if color == "" {
		delete(colors, key)
	} else {
		colors[key] = color
	}
	return writeOptionColors(doc, row, colors)
}

// RenameFieldOption preserves both explicit and automatically assigned hues.
func RenameFieldOption(doc *Document, template *Block, field, from, to string) error {
	row := definitionRow(template, field)
	if row == nil {
		return fmt.Errorf("missing field %q", field)
	}
	_, opts, _ := readFieldType(row)
	i := optionIndex(opts, from)
	if i < 0 {
		return fmt.Errorf("missing option %q", from)
	}
	colors, err := readOptionColors(row)
	if err != nil {
		return err
	}
	col := colors[strings.ToLower(opts[i])]
	old := automaticColors(opts)[strings.ToLower(opts[i])]
	opts[i] = strings.TrimSpace(to)
	if col == "" && old != automaticColors(opts)[strings.ToLower(opts[i])] {
		col = old
	}
	if err := SetFieldOptions(doc, template, field, opts); err != nil {
		return err
	}
	if col != "" {
		return SetOptionColor(doc, template, field, to, col)
	}
	return nil
}
