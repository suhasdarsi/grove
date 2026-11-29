package core

import "strings"

// Serialize renders doc back to the bytes of a Logseq markdown file.
func Serialize(doc *Document) []byte {
	var out []string
	if doc.Pre != nil {
		out = append(out, doc.Pre.Lines...)
		out = append(out, "")
	}
	for _, b := range doc.Blocks {
		out = emitBlock(out, b, doc.IndentUnit, 0)
	}
	text := strings.Join(out, "\n")
	if doc.TrailingNewline {
		text += "\n"
	}
	return []byte(text)
}

func emitBlock(out []string, b *Block, unit string, depth int) []string {
	regenerateLines(b)
	prefix := strings.Repeat(unit, depth)
	for _, line := range b.Lines {
		out = append(out, prefix+line)
	}
	for _, c := range b.Children {
		out = emitBlock(out, c, unit, depth+1)
	}
	return out
}

// regenerateLines rebuilds a block's raw Lines from its Content and
// Properties when it was created or changed by an operation. Blocks parsed
// from a file and never touched keep the exact lines they were read from,
// which is what makes an untouched file's format byte for byte identical.
func regenerateLines(b *Block) {
	if !b.edited {
		return
	}
	contentLines := strings.Split(b.Content, "\n")
	lines := make([]string, 0, len(contentLines)+len(b.Properties))
	lines = append(lines, "- "+contentLines[0])
	for _, l := range contentLines[1:] {
		lines = append(lines, "  "+l)
	}
	for _, kv := range b.Properties {
		lines = append(lines, "  "+kv[0]+":: "+kv[1])
	}
	b.Lines = lines
	b.edited = false
}
