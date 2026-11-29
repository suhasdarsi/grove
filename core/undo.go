package core

// History is an undo stack of whole-document snapshots. Operations are
// mutated in place by ApplyOps, so undo works by restoring a deep clone of
// the document taken just before the operation ran, rather than by inverting
// each operation.
type History struct {
	stack []*Document
}

// Push snapshots doc as it is now, before an operation is applied to it.
func (h *History) Push(doc *Document) {
	h.stack = append(h.stack, cloneDocument(doc))
}

// Undo pops the most recent snapshot, or returns nil if there is none.
func (h *History) Undo() *Document {
	if len(h.stack) == 0 {
		return nil
	}
	doc := h.stack[len(h.stack)-1]
	h.stack = h.stack[:len(h.stack)-1]
	return doc
}

func cloneDocument(doc *Document) *Document {
	nd := *doc
	if doc.Pre != nil {
		nd.Pre = doc.Pre.clone()
	}
	nd.Blocks = make([]*Block, len(doc.Blocks))
	for i, b := range doc.Blocks {
		nd.Blocks[i] = b.clone()
	}
	return &nd
}
