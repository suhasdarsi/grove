package core

// Fence follows a text's code fences line by line, as Markdown readers
// do: a line that starts (past spaces and tabs) with ``` or ~~~ opens
// one, and only a line of the same kind closes it; inside, a line of the
// other kind is code like any other. Every reader of fences in Grove
// (the parser, the serializer, tags, references, renames, the app's
// drawing and previews) goes through it, so a fence's lines are never
// read as blocks, fields, properties, tags or queries.
type Fence struct{ open byte }

// fenceKind is the fence a line would open or close: '`', '~' or 0.
func fenceKind(line string) byte {
	k := 0
	for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
		k++
	}
	if len(line)-k >= 3 && (line[k] == '`' || line[k] == '~') && line[k+1] == line[k] && line[k+2] == line[k] {
		return line[k]
	}
	return 0
}

// fenceKindRunes is fenceKind for a line as runes.
func fenceKindRunes(line []rune) byte {
	k := 0
	for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
		k++
	}
	if len(line)-k >= 3 && (line[k] == '`' || line[k] == '~') && line[k+1] == line[k] && line[k+2] == line[k] {
		return byte(line[k])
	}
	return 0
}

// Line reads one line, saying whether it opens or closes a fence.
func (f *Fence) Line(line string) bool { return f.step(fenceKind(line)) }

// LineRunes is Line for a line as runes.
func (f *Fence) LineRunes(line []rune) bool { return f.step(fenceKindRunes(line)) }

func (f *Fence) step(k byte) bool {
	switch {
	case k == 0:
		return false
	case f.open == 0:
		f.open = k
		return true
	case f.open == k:
		f.open = 0
		return true
	}
	return false // the other kind, inside: code
}

// In is whether the lines read so far leave a fence open.
func (f *Fence) In() bool { return f.open != 0 }

// IsFenceLine is whether a line could open or close a fence.
func IsFenceLine(line string) bool { return fenceKind(line) != 0 }
