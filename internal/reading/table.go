package reading

type Cell struct {
	Block                                  Block
	Row, Column, Rows, Columns, BlockIndex int
}

// Shared column tracks keep later rows aligned with cells occupied by rowspan.
func LayoutTable(blocks []Block, table int) ([]Cell, int) {
	var cells []Cell
	occupied := map[int]int{}
	groupRows := map[int]int{}
	for _, b := range blocks {
		if b.Table == table {
			groupRows[b.RowGroup]++
		}
	}
	row, columns := 0, 1
	for i, b := range blocks {
		if b.Table != table {
			continue
		}
		row++
		column := 1
		remaining := groupRows[b.RowGroup]
		for _, cell := range b.Cells {
			// HTML table spans: colspan <= 1000, rowspan <= 65534. Row
			// spans are further bounded by their actual row group below.
			cs, rs := max(1, min(cell.ColSpan, 1000)), max(1, min(cell.RowSpan, 65534))
			if cell.RowSpan == 0 {
				rs = remaining
			}
			rs = min(rs, max(1, remaining))
			for {
				free := true
				for c := column; c < column+cs; c++ {
					if occupied[c] >= row {
						column = c + 1
						free = false
						break
					}
				}
				if free {
					break
				}
			}
			cells = append(cells, Cell{cell, row, column, rs, cs, i})
			for c := column; c < column+cs; c++ {
				occupied[c] = row + rs - 1
			}
			columns = max(columns, column+cs-1)
			column += cs
		}
		groupRows[b.RowGroup]--
	}
	return cells, columns
}
