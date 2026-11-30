package core

import "strings"

// AppendBlock appends a new outline block at the root when parent is nil,
// or below parent. Content is a single line so it cannot introduce new
// Markdown blocks or properties when the document is read back.
func AppendBlock(doc *Document, parent *Block, content string, properties ...[2]string) *Block {
	b := newEditedBlock(strings.Join(strings.Fields(content), " "))
	for _, kv := range properties {
		b.Properties = append(b.Properties, kv)
		if kv[0] == "id" {
			b.ID = kv[1]
		}
	}
	recomputeDerived(b)
	if parent == nil {
		doc.Blocks = append(doc.Blocks, b)
	} else {
		parent.Children = append(parent.Children, b)
	}
	return b
}
