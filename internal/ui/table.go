package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// column describes one table column.
type column struct {
	title string
	width int
	right bool
	flex  bool // takes the remaining width
	min   int  // minimum width when shrinking
}

// cellStyler returns an optional style for a non-selected cell.
type cellStyler func(row, col int) (lipgloss.Style, bool)

// table is a minimal scrolling table with a cursor. Unlike bubbles/table it
// exposes its offset so mouse clicks can be mapped to rows.
type table struct {
	cursor, offset, height int
}

// flexMin is the default narrowest width of a flex column.
const flexMin = 12

// layoutColumns distributes width across columns: shrink non-flex columns
// (right to left, down to their min) until the flex column gets at least its
// min (flexMin if unset), then give the flex column whatever is left.
func layoutColumns(cols []column, width int) []column {
	out := append([]column(nil), cols...)
	fixed := len(out) - 1 // separators
	for _, c := range out {
		if !c.flex {
			fixed += c.width
		}
	}
	reserve := 0
	for _, c := range out {
		if c.flex {
			reserve = flexReserve(c)
		}
	}
	over := fixed + reserve - width
	for i := len(out) - 1; i >= 0 && over > 0; i-- {
		c := &out[i]
		if c.flex || c.min == 0 || c.width <= c.min {
			continue
		}
		cut := min(over, c.width-c.min)
		c.width -= cut
		fixed -= cut
		over -= cut
	}
	for i := range out {
		if out[i].flex {
			out[i].width = max(flexReserve(out[i]), width-fixed)
		}
	}
	return out
}

func flexReserve(c column) int {
	if c.min > 0 {
		return c.min
	}
	return flexMin
}

// clamp keeps cursor in range and the cursor row visible.
func (t *table) clamp(n int) {
	t.cursor = max(0, min(t.cursor, n-1))
	if t.height <= 0 {
		return
	}
	if t.cursor < t.offset {
		t.offset = t.cursor
	}
	if t.cursor >= t.offset+t.height {
		t.offset = t.cursor - t.height + 1
	}
	t.offset = max(0, min(t.offset, max(0, n-t.height)))
}

func (t *table) move(delta, n int) {
	t.cursor += delta
	t.clamp(n)
}

// rowAt maps a y offset inside the body to a row index, or -1.
func (t table) rowAt(y, n int) int {
	i := t.offset + y
	if y < 0 || y >= t.height || i >= n {
		return -1
	}
	return i
}

// render draws header + visible rows.
func (t table) render(cols []column, rows [][]string, styler cellStyler) string {
	var b strings.Builder
	head := make([]string, len(cols))
	for i, c := range cols {
		head[i] = fit(c.title, c.width, c.right)
	}
	b.WriteString(styleHeader.Render(strings.Join(head, " ")))

	end := min(len(rows), t.offset+t.height)
	for r := t.offset; r < end; r++ {
		b.WriteByte('\n')
		cells := make([]string, len(cols))
		for c, col := range cols {
			text := ""
			if c < len(rows[r]) {
				text = rows[r][c]
			}
			cells[c] = fit(text, col.width, col.right)
			if r != t.cursor && styler != nil {
				if st, ok := styler(r, c); ok {
					cells[c] = st.Render(cells[c])
				}
			}
		}
		line := strings.Join(cells, " ")
		if r == t.cursor {
			line = styleSelected.Render(line)
		}
		b.WriteString(line)
	}
	for r := end - t.offset; r < t.height; r++ {
		b.WriteByte('\n')
	}
	return b.String()
}
