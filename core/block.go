// Package core is Grove's outline engine: parsing and serializing the
// Logseq file format, the structural operations, the graph index, search
// and undo. It imports nothing from MyGo and is plain, testable Go.
package core

import "encoding/json"

// Block is one outline node: a bullet and everything under it.
type Block struct {
	// Content is what the person edits: the marker and text, further
	// lines joined with "\n", without the property lines.
	Content string
	// head and tail are the raw lines this block owns, exactly as read
	// (see Document): head is its bullet line and the lines indented
	// under it, tail the lines after those up to the next bullet that are
	// not part of it. indent is the bullet line's indentation as read and
	// depth the depth it was read at. Serialize writes head and tail
	// verbatim while the block is neither edited nor moved.
	head   []rawLine
	tail   []rawLine
	indent string
	depth  int

	Properties [][2]string
	Marker     *string
	Priority   string
	Collapsed  bool
	// edited marks a block whose Content or Properties changed since it
	// was parsed (or that was created by an operation): Serialize
	// regenerates its head from them instead of reusing what was read.
	// (Here, beside Collapsed, so the struct packs into fewer bytes.)
	edited bool
	// openFence is the run of the code fence a block's lines as read
	// leave open (0: none): a deeper bullet after them reads as its text,
	// not a child. Only a backtick fence is left open (Fence).
	openFence int32
	ID        string
	Pre       bool
	PageRefs  []string
	BlockRefs []string
	Children  []*Block
}

func newBlock() *Block {
	return &Block{
		Properties: [][2]string{},
		PageRefs:   []string{},
		BlockRefs:  []string{},
		Children:   []*Block{},
	}
}

func (b *Block) clone() *Block {
	nb := *b
	nb.head = append([]rawLine(nil), b.head...)
	nb.tail = append([]rawLine(nil), b.tail...)
	nb.Properties = make([][2]string, len(b.Properties))
	copy(nb.Properties, b.Properties)
	nb.PageRefs = append([]string(nil), b.PageRefs...)
	nb.BlockRefs = append([]string(nil), b.BlockRefs...)
	if b.Marker != nil {
		m := *b.Marker
		nb.Marker = &m
	}
	nb.Children = make([]*Block, len(b.Children))
	for i, c := range b.Children {
		nb.Children[i] = c.clone()
	}
	return &nb
}

// blockJSON is the wire shape from SPEC.md's CLI contract.
type blockJSON struct {
	Content    string       `json:"content"`
	Properties [][2]string  `json:"properties"`
	Marker     *string      `json:"marker"`
	Priority   string       `json:"priority"`
	Collapsed  bool         `json:"collapsed"`
	ID         string       `json:"id"`
	Pre        bool         `json:"pre"`
	PageRefs   []string     `json:"page_refs"`
	BlockRefs  []string     `json:"block_refs"`
	Children   []*blockJSON `json:"children"`
}

func toBlockJSON(b *Block) *blockJSON {
	children := make([]*blockJSON, len(b.Children))
	for i, c := range b.Children {
		children[i] = toBlockJSON(c)
	}
	props := b.Properties
	if props == nil {
		props = [][2]string{}
	}
	refs := b.PageRefs
	if refs == nil {
		refs = []string{}
	}
	brefs := b.BlockRefs
	if brefs == nil {
		brefs = []string{}
	}
	return &blockJSON{
		Content:    b.Content,
		Properties: props,
		Marker:     b.Marker,
		Priority:   b.Priority,
		Collapsed:  b.Collapsed,
		ID:         b.ID,
		Pre:        b.Pre,
		PageRefs:   refs,
		BlockRefs:  brefs,
		Children:   children,
	}
}

// MarshalJSON renders b following the CLI contract's Block shape.
func (b *Block) MarshalJSON() ([]byte, error) {
	return json.Marshal(toBlockJSON(b))
}
