package main

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
)

func TestWideTableStaysWithinNarrowReader(t *testing.T) {
	var source strings.Builder
	source.WriteString(`<table><tr><th colspan="6">Wide heading</th></tr><tr>`)
	for i := range 6 {
		fmt.Fprintf(&source, `<td>column%d long words 中文正文</td>`, i)
	}
	source.WriteString(`</tr></table>`)
	for _, width := range []float32{360, 600, 900} {
		s := newReaderState()
		s.blocks = parseReader(source.String())
		s.blockHandles = make([]ui.Handle, len(s.blocks))
		tt := ui.NewTester(func(c *ui.Context) { s.tableView(c, s.blocks[0].Table).Width(width) }, int(width)+40, 900)
		for i := range 6 {
			box, ok := tt.Find(fmt.Sprintf("column%d long words 中文正文", i))
			if !ok || box.W <= 0 || box.H <= 0 || box.X < 0 || box.X+box.W > width+1 {
				t.Fatalf("width=%v column=%d box=%+v found=%t", width, i, box, ok)
			}
		}
	}
}

func TestTableSpansBeyondOneHundredPreserveOccupancy(t *testing.T) {
	var source strings.Builder
	source.WriteString(`<table><tr><td colspan="150">Wide</td><td>After wide</td></tr><tr><td rowspan="150">Tall</td><td>Neighbor</td></tr>`)
	for range 149 {
		source.WriteString(`<tr><td>Following</td></tr>`)
	}
	source.WriteString(`</table>`)
	blocks := parseReader(source.String())
	cells, columns := tableLayout(blocks, blocks[0].Table)
	if columns != 151 || cells[0].columns != 150 || cells[1].column != 151 || cells[2].rows != 150 || cells[len(cells)-1].column != 2 {
		t.Fatalf("large spans lost: columns=%d first=%+v tall=%+v last=%+v", columns, cells[0], cells[2], cells[len(cells)-1])
	}
}

func TestTableColumnSpanUsesHTMLMaximum(t *testing.T) {
	blocks := parseReader(`<table><tr><td colspan="1001">A</td><td>B</td></tr></table>`)
	cells, columns := tableLayout(blocks, blocks[0].Table)
	if cells[0].columns != 1000 || cells[1].column != 1001 || columns != 1001 {
		t.Fatalf("HTML span boundary: %d %+v", columns, cells)
	}
}

func TestTableCellAnchorScrollsToInnerParagraph(t *testing.T) {
	var source strings.Builder
	source.WriteString(`<p>See <a href="#deep">Jump to inner paragraph</a></p><table><tr><td>`)
	for range 50 {
		source.WriteString(`<p>Earlier cell paragraph</p>`)
	}
	source.WriteString(`<p id="deep"><a name="alias"></a>Deep cell target</p>`)
	for range 30 {
		source.WriteString(`<p>Later cell paragraph</p>`)
	}
	source.WriteString(`<p id="deep">Duplicate target</p></td></tr></table><p>Tail</p>`)
	s := newReaderState()
	s.names = append(s.names, "cell-anchor.html")
	s.articles = append(s.articles, readerInput{Content: source.String(), ArticleURL: sampleBaseURL})
	s.selectArticle(len(s.articles) - 1)
	tt := ui.NewTester(s.view, 1200, 800)
	if s.cellAnchorHandles["deep"] == nil || s.cellAnchorHandles["deep"] != s.cellAnchorHandles["alias"] {
		t.Fatal("same-paragraph anchors do not share target")
	}
	if err := tt.Click("Jump to inner paragraph"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	box, ok := tt.Find("Deep cell target")
	if !ok || box.Y < 0 || box.Y+box.H > 800 || s.readerScroll.Y <= 0 || s.pendingCellAnchor != "" {
		t.Fatalf("inner anchor not visible: %+v scroll=%v pending=%q", box, s.readerScroll.Y, s.pendingCellAnchor)
	}
	if err := tt.Click("返回跳转前位置"); err != nil {
		t.Fatal(err)
	}
	if s.readerScroll.Y != 0 {
		t.Fatalf("return position=%v", s.readerScroll.Y)
	}
}

func TestTableGridOccupancy(t *testing.T) {
	blocks := parseReader(`<table><tr><th colspan="2">Heading</th></tr><tr><td rowspan="2">A</td><td>B</td></tr><tr><td>C</td></tr></table><table><tr><td>Separate</td></tr></table>`)
	cells, columns := tableLayout(blocks, blocks[0].Table)
	if columns != 2 || len(cells) != 4 {
		t.Fatalf("grid: %d %+v", columns, cells)
	}
	for i, want := range [][4]int{{1, 1, 1, 2}, {2, 1, 2, 1}, {2, 2, 1, 1}, {3, 2, 1, 1}} {
		c := cells[i]
		if got := [4]int{c.row, c.column, c.rows, c.columns}; got != want {
			t.Errorf("cell %d: %v, want %v", i, got, want)
		}
	}
	if blocks[3].Table == blocks[0].Table {
		t.Fatal("independent tables merged")
	}
}

func TestTableRenderedGrid(t *testing.T) {
	s := newReaderState()
	s.blocks = parseReader(`<table><tr><th colspan="2">Heading</th></tr><tr><td rowspan="2">A</td><td>B</td></tr><tr><td>C</td></tr></table>`)
	s.blockHandles = make([]ui.Handle, len(s.blocks))
	tt := ui.NewTester(func(c *ui.Context) { s.tableView(c, s.blocks[0].Table).Width(600) }, 640, 400)
	a, oka := tt.Find("A")
	b, okb := tt.Find("B")
	d, okc := tt.Find("C")
	if !oka || !okb || !okc || a.W <= 0 || a.H <= 0 || b.W <= 0 || d.H <= 0 {
		t.Fatalf("missing visible cells: A=%+v B=%+v C=%+v", a, b, d)
	}
	if b.X != d.X || b.X <= a.X || d.Y <= b.Y {
		t.Fatalf("misaligned cells: A=%+v B=%+v C=%+v", a, b, d)
	}
}

func TestZeroRowSpanStopsAtRowGroup(t *testing.T) {
	blocks := parseReader(`<table><tbody><tr><td rowspan="0">A</td><td>B</td></tr><tr><td>C</td></tr></tbody><tbody><tr><td>D</td><td>E</td></tr></tbody></table>`)
	cells, columns := tableLayout(blocks, blocks[0].Table)
	if columns != 2 || cells[0].rows != 2 || cells[2].column != 2 || cells[3].column != 1 {
		t.Fatalf("row group span: columns=%d cells=%+v", columns, cells)
	}
}

func TestTableCellPreservesNestedStructure(t *testing.T) {
	s := newReaderState()
	s.blocks = parseReader(`<table><tr><td><p>Intro</p><ol start="4"><li>Outer<ul><li>Inner</li></ul></li></ol><blockquote><p>Quote</p></blockquote><table><tr><td>Nested A</td><td>Nested B</td></tr></table><p>After</p></td></tr></table>`)
	s.blockHandles = make([]ui.Handle, len(s.blocks))
	cell := s.blocks[0].Cells[0]
	if len(cell.Blocks) != 6 || cell.Blocks[1].Prefix != "4. " || cell.Blocks[2].Depth != 2 || cell.Blocks[3].QuoteDepth != 1 {
		t.Fatalf("cell structure lost: %+v", cell.Blocks)
	}
	tt := ui.NewTester(func(c *ui.Context) { s.tableView(c, s.blocks[0].Table).Width(600).Selectable() }, 640, 600)
	a, oka := tt.Find("Nested A")
	b, okb := tt.Find("Nested B")
	if !oka || !okb || b.X <= a.X || b.Y != a.Y {
		t.Fatalf("nested grid: %+v %+v", a, b)
	}
	if !tt.HasText("After") {
		t.Fatal("text after nested table lost")
	}
	if err := tt.Click("Intro"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	for _, want := range []string{"Intro", "Outer", "Inner", "Quote", "Nested A", "Nested B", "After"} {
		if !strings.Contains(tt.Clipboard(), want) {
			t.Errorf("copy lost %q: %q", want, tt.Clipboard())
		}
	}
}
