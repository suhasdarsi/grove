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
	// Lines are the raw physical source lines of this block, each
	// without its leading per-depth indent: the first is "- "+text (or
	// just the pre-block's first property line when Pre), the rest are
	// either "  "+property or "  "+a continuation of Content. Format
	// reuses Lines verbatim (re-indented for the current depth) unless
	// the block was edited, so an untouched file serializes byte for
	// byte.
	Lines []string
	// edited marks a block whose Content or Properties changed since it
	// was parsed (or that was created by an operation): Format
	// regenerates Lines for it instead of reusing what was read.
	edited bool

	Properties [][2]string
	Marker     *string
	Priority   string
	Collapsed  bool
	ID         string
	Pre        bool
	PageRefs   []string
	BlockRefs  []string
	Children   []*Block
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
	nb.Lines = append([]string(nil), b.Lines...)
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
