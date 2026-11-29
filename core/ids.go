package core

import "fmt"

// EnsureID returns the id of the block at path, giving it one first, as
// an id:: property, when it has none: a ((reference)) to a block needs
// its id written in the block's file. newID makes the id (a UUID).
func EnsureID(doc *Document, at []int, newID func() string) (string, error) {
	b, _, _, _, ok := locate(doc, at)
	if !ok {
		return "", fmt.Errorf("no block at %v", at)
	}
	if b.ID != "" {
		return b.ID, nil
	}
	id := newID()
	b.Properties = append(b.Properties, [2]string{"id", id})
	b.ID = id
	b.edited = true
	recomputeDerived(b)
	return id, nil
}
