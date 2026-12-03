package main

import "github.com/egoist/mygo/ui"

type tableCell struct {
	block                                  readerBlock
	row, column, rows, columns, blockIndex int
}

// Shared column tracks keep later rows aligned with cells occupied by rowspan.
func tableLayout(blocks []readerBlock, table int) ([]tableCell, int) {
	var cells []tableCell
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
			cells = append(cells, tableCell{cell, row, column, rs, cs, i})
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

func (s *readerState) tableView(c *ui.Context, table int) ui.Element {
	return s.tableViewFor(c, s.blocks, table, true)
}

func (s *readerState) tableViewFor(c *ui.Context, blocks []readerBlock, table int, bind bool) ui.Element {
	cells, columns := tableLayout(blocks, table)
	return ui.Grid(c).FillWidth().Columns(columns).Children(func() {
		bound := map[int]bool{}
		for _, cell := range cells {
			e := s.tableCellView(c, cell.block).Padding(6).
				ColumnStart(cell.column).RowStart(cell.row).ColumnSpan(cell.columns).RowSpan(cell.rows).
				Border(1, ui.RGBA(180, 180, 190, 0.45))
			if cell.block.Kind == "th" {
				e.Bold()
			}
			if bind && !bound[cell.blockIndex] {
				e.Bind(&s.blockHandles[cell.blockIndex])
				bound[cell.blockIndex] = true
			}
			if bind && s.pendingAnchor == cell.blockIndex && s.pendingCellAnchor == "" {
				e.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
				s.pendingAnchor = -1
			}
		}
	})
}

func (s *readerState) tableCellView(c *ui.Context, cell readerBlock) ui.Element {
	if len(cell.Blocks) == 0 {
		return renderReaderSpans(c, cell, s.navigateAnchor).Wrap()
	}
	return ui.Column(c).Gap(6).Children(func() {
		seen := map[int]bool{}
		for i := range cell.Blocks {
			block := &cell.Blocks[i]
			if block.Table > 0 {
				if !seen[block.Table] {
					s.tableViewFor(c, cell.Blocks, block.Table, false)
					seen[block.Table] = true
				}
				continue
			}
			e := renderReaderSpans(c, *block, s.navigateAnchor).FontSize(readerBlockFontSize(block.Kind, s.fontSize)).Wrap().PaddingStart(float32(block.Depth) * 16)
			var anchorHandle *ui.Handle
			if len(block.Anchors) > 0 {
				if s.cellBlockHandles == nil {
					s.cellBlockHandles = make(map[*readerBlock]*ui.Handle)
				}
				anchorHandle = s.cellBlockHandles[block]
				if anchorHandle == nil {
					anchorHandle = &ui.Handle{}
					s.cellBlockHandles[block] = anchorHandle
				}
			}
			for _, anchor := range block.Anchors {
				if s.cellAnchorHandles == nil {
					s.cellAnchorHandles = make(map[string]*ui.Handle)
				}
				if s.cellAnchorHandles[anchor] == nil {
					s.cellAnchorHandles[anchor] = anchorHandle
				}
			}
			if anchorHandle != nil {
				e.Bind(anchorHandle)
			}
			if len(block.Kind) == 2 && block.Kind[0] == 'h' {
				e.Bold()
			}
			if block.URL != "" {
				ui.Link(c, "打开资源 / 原文", block.URL)
			}
			if block.Kind == "img" {
				s.imageBlockControls(c, block)
			}
			if block.Kind == "video" {
				if block.Player != nil {
					ui.Video(c, block.Player).Width(480).MaxWidthPercent(100).AspectRatio(16.0 / 9)
					s.playerControls(c, block.Player)
				} else if block.URL != "" && ui.Button(c, "播放文章视频").Clicked() {
					s.playVideoBlock(block, block.URL, s.articleURL, false)
				}
			}
		}
	})
}

func walkReaderBlocks(blocks []readerBlock, visit func(*readerBlock)) {
	for i := range blocks {
		b := &blocks[i]
		visit(b)
		walkReaderBlocks(b.Cells, visit)
		walkReaderBlocks(b.Blocks, visit)
	}
}
