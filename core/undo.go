package core

// cloneDocument is the deep copy of a document that undo keeps (Clone).
func cloneDocument(doc *Document) *Document {
	nd := *doc
	nd.Blocks = make([]*Block, len(doc.Blocks))
	for i, b := range doc.Blocks {
		nd.Blocks[i] = b.clone()
	}
	return &nd
}
