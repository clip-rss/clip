package main

import (
	"fmt"
	"strings"

	"github.com/clip-rss/clip/internal/reading"
	"github.com/egoist/mygo/ui"
)

// Parsed content is immutable. Handles and navigation live only in this view.
type readerDocument struct {
	id           int64
	source, base string
	blocks       []reading.Block
	handles      map[string]*ui.Handle
	anchors      map[string]string
	pending      string
	pendingY     float32
	returns      []float32
	order        []string
	summary      bool
}

type readerLocation struct {
	id      int64
	summary bool
}

func (v *runtimeView) rememberReaderPosition() {
	if v.reader.id == 0 {
		return
	}
	if v.readerPositions == nil {
		v.readerPositions = map[readerLocation]float32{}
	}
	v.readerPositions[readerLocation{v.reader.id, v.reader.summary}] = v.readerScroll.Y
}

func (v *runtimeView) preserveReaderPosition(c *ui.Context) {
	if v.readerScroll.Y <= 0 || v.reader.pending != "" {
		return
	}
	viewport := v.readerScroll.Bounds(c)
	top := viewport.Y + readerToolbarHeight
	for _, key := range v.reader.order {
		r := v.reader.handles[key].Bounds(c)
		if r.H > 0 && r.Y+r.H > top {
			v.reader.pending = key
			v.reader.pendingY = r.Y - viewport.Y
			break
		}
	}
	v.reader.returns = nil
}

func (v *runtimeView) prepareReader() {
	if v.selected == nil {
		return
	}
	source := reading.Body(v.selected.Content, v.selected.FullContent, v.showSummary)
	base := reading.BaseURL(v.selected.URL)
	if v.reader.handles != nil && v.reader.id == v.selected.ID && v.reader.source == source && v.reader.base == base {
		return
	}
	v.rememberReaderPosition()
	v.releaseReaderMedia()
	v.reader = readerDocument{id: v.selected.ID, source: source, base: base, summary: v.showSummary,
		blocks: reading.Parse(source, base), handles: map[string]*ui.Handle{}, anchors: map[string]string{}}
	v.readerScroll.X, v.readerScroll.Y = 0, v.readerPositions[readerLocation{v.selected.ID, v.showSummary}]
	var index func([]reading.Block, string, string)
	index = func(blocks []reading.Block, path, outerRow string) {
		for i, b := range blocks {
			key := fmt.Sprintf("%s/%d", path, i)
			v.reader.handles[key] = &ui.Handle{}
			v.reader.order = append(v.reader.order, key)
			for _, anchor := range b.Anchors {
				if previous, exists := v.reader.anchors[anchor]; !exists || previous == outerRow {
					v.reader.anchors[anchor] = key
				}
			}
			for j, cell := range b.Cells {
				index(cell.Blocks, fmt.Sprintf("%s/cell%d", key, j), key)
			}
		}
	}
	index(v.reader.blocks, "body", "")
}

func (v *runtimeView) readerBlocks(c *ui.Context, blocks []reading.Block, path string) {
	seen := map[int]bool{}
	for i, b := range blocks {
		key := fmt.Sprintf("%s/%d", path, i)
		if b.Table > 0 {
			if !seen[b.Table] {
				v.readerTable(c.Key(key), blocks, path, b.Table)
				seen[b.Table] = true
			}
			continue
		}
		if b.Kind == "anchor" {
			v.bindReaderBlock(c, ui.Box(c).Height(0), key)
			continue
		}
		if b.Kind == "hr" {
			v.bindReaderBlock(c, ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border), key)
			continue
		}
		size, _, _, _ := v.readerTypography()
		if len(b.Kind) == 2 && b.Kind[0] == 'h' && b.Kind[1] >= '1' && b.Kind[1] <= '6' {
			size *= [...]float32{1.8, 1.55, 1.35, 1.2, 1.1, 1}[b.Kind[1]-'1']
		}
		if b.Kind == "img" || b.Kind == "video" || b.Kind == "audio" || b.Kind == "iframe" || b.Kind == "embed" || b.Kind == "object" {
			e := v.readerMediaBlock(c, b, key)
			v.bindReaderBlock(c, e, key)
			continue
		}
		wrapper := ui.Column(c.Key(key)).FillWidth().MinWidth(0)
		heading := strings.HasPrefix(b.Kind, "h") && len(b.Kind) == 2
		if heading {
			wrapper.Margin(8, 0, 0)
		}
		wrapper.Children(func() {
			e := v.readerSpans(c, b).FillWidth().Wrap().FontSize(size).PaddingStart(float32(b.Depth) * 16)
			if heading {
				e.Bold().LineHeight(1.3)
			}
			if b.QuoteDepth > 0 {
				e.BorderWidth(0, 0, 0, float32(b.QuoteDepth)*3).BorderColor(c.Theme().Border).PaddingStart(16 + float32(b.Depth)*8).TextColor(c.Theme().TextMuted)
			}
			if b.Kind == "pre" {
				e.Font("Consolas").FontSize(size*0.9).LineHeight(1.5).Padding(12, 14).Background(c.Theme().Surface).Radius(6)
			}
		})
		v.bindReaderBlock(c, wrapper, key)
	}
}

func (v *runtimeView) bindReaderBlock(c *ui.Context, e ui.Element, key string) {
	if handle := v.reader.handles[key]; handle != nil {
		e.Bind(handle)
	}
	if v.reader.pending == key {
		offset := v.reader.pendingY
		e.Children(func() {
			ui.Box(c.Key("reader-scroll-anchor")).Absolute().Top(-offset).Left(0).Size(1, 1).PassThrough().
				ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
		})
		v.reader.pending = ""
	}
}

func (v *runtimeView) readerSpans(c *ui.Context, b reading.Block) ui.Element {
	return ui.RichText(c).Children(func() {
		prefix := strings.TrimLeft(b.Prefix, "│ ")
		if prefix != "" {
			ui.Text(c, prefix)
		}
		if len(b.Spans) == 0 {
			ui.Text(c, b.Text)
		}
		for i, span := range b.Spans {
			if target := b.Links[i]; target != "" {
				anchor, local := reading.LocalAnchor(target, v.reader.base)
				url := target
				if local {
					url = ""
				}
				link := ui.Link(c, span.Text, url).Tooltip(target)
				if local {
					link.OnClick(func() { v.navigateReaderAnchor(anchor) })
				}
				if span.Weight >= 700 {
					link.Bold()
				}
				if span.Italic {
					link.Italic()
				}
				continue
			}
			s := ui.Span{Text: span.Text, Weight: span.Weight, Italic: span.Italic, Underline: span.Underline, Strikethrough: span.Strikethrough}
			if span.Code {
				s.Font = "Consolas"
				s.Background = c.Theme().Surface
			}
			ui.RichText(c, s)
		}
	})
}

func (v *runtimeView) readerTable(c *ui.Context, blocks []reading.Block, path string, table int) {
	cells, columns := reading.LayoutTable(blocks, table)
	ui.Grid(c).FillWidth().Columns(columns).Children(func() {
		bound := map[int]bool{}
		cellIndex := map[int]int{}
		for _, cell := range cells {
			key := fmt.Sprintf("%s/%d", path, cell.BlockIndex)
			inner := fmt.Sprintf("%s/cell%d", key, cellIndex[cell.BlockIndex])
			cellIndex[cell.BlockIndex]++
			e := ui.Column(c.Key(inner)).MinWidth(0).Gap(6).Padding(6).Border(1, c.Theme().Border).
				ColumnStart(cell.Column).RowStart(cell.Row).ColumnSpan(cell.Columns).RowSpan(cell.Rows)
			if cell.Block.Kind == "th" {
				e.Bold().Background(c.Theme().Surface)
			}
			e.Children(func() { v.readerBlocks(c, cell.Block.Blocks, inner) })
			if !bound[cell.BlockIndex] {
				v.bindReaderBlock(c, e, key)
				bound[cell.BlockIndex] = true
			}
		}
	})
}

func (v *runtimeView) navigateReaderAnchor(anchor string) {
	key, ok := v.reader.anchors[anchor]
	if anchor == "" && len(v.reader.blocks) > 0 {
		key, ok = "body/0", true
	}
	if !ok {
		return
	}
	v.reader.returns = append(v.reader.returns, v.readerScroll.Y)
	v.reader.pending, v.reader.pendingY = key, readerToolbarHeight
}

func (v *runtimeView) returnReaderPosition() {
	if n := len(v.reader.returns); n > 0 {
		v.readerScroll.Y = v.reader.returns[n-1]
		v.reader.returns = v.reader.returns[:n-1]
		v.reader.pending = ""
	}
}
