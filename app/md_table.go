package main

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Markdown tables (GFM): a header row, a delimiter row (|---|), then body
// rows. A block whose text holds one draws it as a quiet table at rest
// and edits as its raw Markdown. A run of sibling blocks that are one
// table row each, as agent replies were once saved, draws as one table
// too, without rewriting the file.

// tableCell is one cell's text and where it starts in its block's
// content, in runes, as a caret is.
type tableCell struct {
	text string
	at   int
}

// mdTable is one table in a block's content: the bytes it spans and its
// rows, the header first, the delimiter row left out.
type mdTable struct {
	from, to int
	rows     [][]tableCell
}

// rowCells splits one table line into its cells, with each cell's byte
// offset in the line. A pipe escaped with \ or inside a `code` span
// stays in its cell. ok is false for a line with no cell divider.
func rowCells(line string) (cells []string, offs []int, ok bool) {
	start := 0
	for start < len(line) && (line[start] == ' ' || line[start] == '\t') {
		start++
	}
	end := len(line)
	for end > start && (line[end-1] == ' ' || line[end-1] == '\t' || line[end-1] == '\r') {
		end--
	}
	var bars []int // the unescaped pipes outside code
	code := false
	for i := start; i < end; i++ {
		switch line[i] {
		case '\\':
			i++
		case '`':
			code = !code
		case '|':
			if !code {
				bars = append(bars, i)
			}
		}
	}
	if len(bars) == 0 {
		return nil, nil, false
	}
	lo, hi := start, end
	if bars[0] == start {
		lo, bars = start+1, bars[1:]
	}
	if len(bars) > 0 && bars[len(bars)-1] == end-1 {
		hi, bars = end-1, bars[:len(bars)-1]
	}
	if hi < lo {
		return nil, nil, false
	}
	add := func(a, b int) {
		for a < b && (line[a] == ' ' || line[a] == '\t') {
			a++
		}
		for b > a && (line[b-1] == ' ' || line[b-1] == '\t') {
			b--
		}
		cells, offs = append(cells, line[a:b]), append(offs, a)
	}
	from := lo
	for _, bar := range bars {
		add(from, bar)
		from = bar + 1
	}
	add(from, hi)
	return cells, offs, true
}

// delimiterRow: every cell is dashes, with an optional colon either side.
func delimiterRow(cells []string) bool {
	for _, c := range cells {
		c = strings.TrimSuffix(strings.TrimPrefix(c, ":"), ":")
		if c == "" || strings.Trim(c, "-") != "" {
			return false
		}
	}
	return len(cells) > 0
}

// tableAt is how many of lines, from i, make one table: a header row and
// a delimiter row with as many cells, then the rows with a divider up to
// a blank line. 0 when no table starts at i.
func tableAt(lines []string, i int) int {
	if i+1 >= len(lines) {
		return 0
	}
	head, _, ok := rowCells(lines[i])
	if !ok {
		return 0
	}
	delim, _, ok := rowCells(lines[i+1])
	if !ok || len(delim) != len(head) || !delimiterRow(delim) {
		return 0
	}
	n := 2
	for i+n < len(lines) && strings.TrimSpace(lines[i+n]) != "" {
		if _, _, ok := rowCells(lines[i+n]); !ok {
			break
		}
		n++
	}
	return n
}

// parseTables finds the tables in a block's content.
func parseTables(content string) []mdTable {
	if !strings.Contains(content, "|") || !strings.Contains(content, "\n") {
		return nil
	}
	lines := strings.Split(content, "\n")
	starts := make([]int, len(lines)) // each line's byte offset
	for i, off := 0, 0; i < len(lines); i++ {
		starts[i] = off
		off += len(lines[i]) + 1
	}
	var out []mdTable
	for i := 0; i < len(lines); i++ {
		n := tableAt(lines, i)
		if n == 0 {
			continue
		}
		t := mdTable{from: starts[i], to: starts[i+n-1] + len(lines[i+n-1])}
		width := 0
		for k := i; k < i+n; k++ {
			if k == i+1 {
				continue // the delimiter
			}
			cells, offs, _ := rowCells(lines[k])
			if k == i {
				width = len(cells)
			}
			row := make([]tableCell, width)
			for j := range row {
				if j < len(cells) {
					row[j] = tableCell{text: cells[j], at: utf8.RuneCountInString(content[:starts[k]+offs[j]])}
				} else {
					row[j].at = utf8.RuneCountInString(content[:starts[k]+len(lines[k])])
				}
			}
			t.rows = append(t.rows, row)
		}
		out = append(out, t)
		i += n - 1
	}
	return out
}

// draftParts splits an agent's draft into the blocks it is saved as: one
// per non-blank line, except that each Markdown table stays whole, one
// block of its lines.
func draftParts(text string) []string {
	lines := strings.Split(text, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		if n := tableAt(lines, i); n > 0 {
			rows := make([]string, n)
			for k := range rows {
				rows[k] = strings.TrimSpace(lines[i+k])
			}
			out = append(out, strings.Join(rows, "\n"))
			i += n - 1
			continue
		}
		if strings.TrimSpace(lines[i]) != "" {
			out = append(out, lines[i])
		}
	}
	return out
}

// tableRowBlock is a block that is one table line and nothing else: a
// single line with a leading pipe, no children and no shown properties.
func tableRowBlock(b *core.Block) ([]string, bool) {
	if b.Pre || len(b.Children) > 0 || len(shownProps(b)) > 0 || strings.Contains(b.Content, "\n") ||
		!strings.HasPrefix(strings.TrimSpace(b.Content), "|") {
		return nil, false
	}
	cells, _, ok := rowCells(b.Content)
	return cells, ok
}

// siblingTable is how many of bs, from i, are one table saved a row per
// block: a header block, a delimiter block with as many cells, then body
// blocks. 0 when none starts at i.
func siblingTable(bs []*core.Block, i int) int {
	if i+1 >= len(bs) {
		return 0
	}
	head, ok := tableRowBlock(bs[i])
	if !ok {
		return 0
	}
	delim, ok := tableRowBlock(bs[i+1])
	if !ok || len(delim) != len(head) || !delimiterRow(delim) {
		return 0
	}
	n := 2
	for i+n < len(bs) {
		if _, ok := tableRowBlock(bs[i+n]); !ok {
			break
		}
		n++
	}
	return n
}

// blocksTable is a sibling table's rows, each cell at its place in its
// own block, with the block it is in.
func blocksTable(members []*core.Block) (rows [][]tableCell, of []*core.Block) {
	width := 0
	for k, b := range members {
		if k == 1 {
			continue
		}
		cells, offs, _ := rowCells(b.Content)
		if k == 0 {
			width = len(cells)
		}
		row := make([]tableCell, width)
		for j := range row {
			if j < len(cells) {
				row[j] = tableCell{text: cells[j], at: utf8.RuneCountInString(b.Content[:offs[j]])}
			} else {
				row[j].at = runeLen(b.Content)
			}
		}
		rows, of = append(rows, row), append(of, b)
	}
	return rows, of
}

// Table spacing: a cell's room above and below its text, and the gap
// between columns. The first column starts on the text's edge.
const (
	tableCellY   = 5
	tableColGap  = 20
	tableMinCol  = 56
	tableWrapGap = 8 // room kept from the right edge of the text column
)

// fitColumns sizes the columns to their content within width: those that
// fit their fair share keep their natural width, the wider ones share
// what is left in proportion to theirs.
func fitColumns(natural []float32, width float32) []float32 {
	out := append([]float32(nil), natural...)
	total := float32(0)
	for _, w := range natural {
		total += w
	}
	if total <= width || len(natural) == 0 {
		return out
	}
	fixed := make([]bool, len(natural))
	room := width
	for changed := true; changed; {
		changed = false
		left, wide := 0, float32(0)
		for i, f := range fixed {
			if !f {
				left++
				wide += natural[i]
			}
		}
		if left == 0 {
			break
		}
		share := room / float32(left)
		for i, f := range fixed {
			if !f && natural[i] <= share {
				fixed[i], room, changed = true, room-natural[i], true
			}
		}
		if !changed {
			for i, f := range fixed {
				if !f {
					out[i] = max(tableMinCol, room*natural[i]/wide)
				}
			}
		}
	}
	return out
}

// tableView draws rows (the header first) as a quiet table: the header
// at 600, 1px divider rules between rows, no fills; cells wrap. width is
// the room there is. open is called with the cell clicked and where in
// its text, unless the click followed a link.
func (a *app) tableView(c *ui.Context, id any, rows [][]tableCell, fs, lh, width float32, open func(row, col, src int)) {
	th := a.th
	if len(rows) == 0 {
		return
	}
	cols := len(rows[0])
	runs := make([][][]run, len(rows))
	natural := make([]float32, cols)
	for i, row := range rows {
		runs[i] = make([][]run, cols)
		for j, cell := range row {
			rs := restRuns(cell.text, th, a.g.resolve, a.g.supertagChip)
			if i == 0 {
				for k := range rs {
					rs[k].span.Weight = max(rs[k].span.Weight, 600)
				}
			}
			runs[i][j] = rs
			spans := spansOf(append([]run(nil), rs...))
			for k := range spans {
				if spans[k].Font == "" {
					spans[k].Font = fontText
				}
				if spans[k].Size == 0 {
					spans[k].Size = fs
				}
			}
			w, _ := c.MeasureText(0, spans...)
			natural[j] = max(natural[j], w+1)
		}
	}
	gaps := float32(tableColGap * (cols - 1))
	widths := fitColumns(natural, max(width-gaps-tableWrapGap, float32(cols)*tableMinCol))
	ui.Column(c.Key(id)).Role(ui.RoleGroup).Label("Table").Children(func() {
		for i, row := range rows {
			line := ui.Row(c.Key(i)).AlignItems(ui.Start).Gap(tableColGap).Padding(pick(i == 0, float32(0), tableCellY), 0, tableCellY, 0) // the header sits on its bullet
			if i < len(rows)-1 {
				line.Draw(func(p *ui.Painter, rc ui.Rect) {
					p.Fill(ui.Rect{X: rc.X, Y: rc.Y + rc.H - 1, W: rc.W, H: 1}, th.divider, 0)
				})
			}
			line.Children(func() {
				for j := range row {
					ui.Column(c.Key(j)).Width(widths[j]).Shrink(0).Children(func() {
						text, at, clicked := a.linkText(c, "cell", [3]any{id, i, j}, runs[i][j], fs, lh/fs)
						text.Grow(1)
						if clicked {
							open(i, j, at)
						}
					})
				}
			})
		}
	})
}

// tableWidthOf is the room a table had when last drawn, or a guess from
// the row's depth before it has been.
func (a *app) tableWidthOf(key any, r row) float32 {
	if w := a.tableWidths[key]; w > 0 {
		return w
	}
	return colMax - float32(24*r.depth) - arrowW - bulletW - bulletGap
}

// tableBox holds a table and keeps the room it was laid out in.
func (a *app) tableBox(c *ui.Context, key any, r row, body func(width float32)) {
	if a.tableWidths == nil {
		a.tableWidths = map[any]float32{}
	}
	box := ui.Column(c.Key("table box")).Grow(1).MinWidth(0)
	if w := box.Bounds().W; w > 0 && w != a.tableWidths[key] {
		a.tableWidths[key] = w
		c.Invalidate()
	}
	width := a.tableWidthOf(key, r)
	box.Children(func() { body(width) })
}

// tableText draws a block whose content holds tables: its prose and each
// table, in order. A click on either edits the block at that place.
func (a *app) tableText(c *ui.Context, r row, tables []mdTable, fs, lh float32, activate func(int)) {
	b := r.b
	content := b.Content
	key := occurrence(b, r.projected)
	a.tableBox(c, key, r, func(width float32) {
		ui.Column(c.Key("parts")).Gap(4).Children(func() {
			prose := func(k, from, to int) {
				part := strings.Trim(content[from:to], "\n")
				if strings.TrimSpace(part) == "" {
					return
				}
				from += strings.Index(content[from:to], part)
				shift := utf8.RuneCountInString(content[:from])
				text, at, clicked := a.linkText(c, [2]any{"prose", k}, occurrence(segID{b, -1 - k}, r.projected),
					restRuns(part, a.th, a.g.resolve, a.g.supertagChip), fs, lh/fs)
				text.Grow(1)
				if clicked {
					activate(shift + at)
				}
			}
			pos := 0
			for k, t := range tables {
				prose(k, pos, t.from)
				a.tableView(c, occurrence(segID{b, 1000 + k}, r.projected), t.rows, fs, lh, width, func(i, j, src int) {
					activate(t.rows[i][j].at + src)
				})
				pos = t.to
			}
			prose(len(tables), pos, len(content))
		})
	})
}

// siblingTableText draws a table saved a row per block, on its header
// row. A click edits the block of the row clicked, which then shows the
// rows as they are saved until editing moves on.
func (a *app) siblingTableText(c *ui.Context, r row, fs, lh float32) {
	rows, of := blocksTable(r.table)
	key := occurrence(r.b, r.projected)
	a.tableBox(c, key, r, func(width float32) {
		a.tableView(c, occurrence(segID{r.b, 2000}, r.projected), rows, fs, lh, width, func(i, j, src int) {
			if r.projected {
				a.openOutlineSource(c, r)
				return
			}
			a.edit(of[i], rows[i][j].at+src)
			c.Invalidate()
		})
	})
}
