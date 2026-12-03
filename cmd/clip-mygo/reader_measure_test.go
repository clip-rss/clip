package main

import (
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestReaderMatchedScreenshots(t *testing.T) {
	dir := os.Getenv("CLIP_READER_MATCHED_IMAGES")
	if dir == "" {
		t.Skip("set CLIP_READER_MATCHED_IMAGES for matched legacy/native review")
	}
	data, err := os.ReadFile("../../migration-mygo/reader-comparison.json")
	if err != nil {
		t.Fatal(err)
	}
	var item store.Item
	if err := json.Unmarshal(data, &item); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"light", "dark"} {
		for _, size := range [][2]int{{800, 600}, {1200, 800}, {1600, 900}} {
			v := &runtimeView{settings: store.DefaultSettings(), selected: &item, feeds: []store.Feed{{ID: 1, Title: "Clip · 设计与技术"}}}
			v.settings.Theme, v.settings.Language = theme, "zh"
			tt := ui.NewTester(func(c *ui.Context) { th := shellTheme(theme, false); c.SetTheme(&th); v.readerPane(c) }, size[0], size[1])
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("native-%s-%dx%d.png", theme, size[0], size[1])))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			closeErr := f.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("encode=%v close=%v", err, closeErr)
			}
		}
	}
}

// An opt-in measurement complements ownership assertions. It measures the Go
// heap only: system decoder/GPU allocations need a real desktop profiler.
func TestReaderMediaReleaseMeasurement(t *testing.T) {
	if os.Getenv("CLIP_READER_MEASURE") == "" {
		t.Skip("set CLIP_READER_MEASURE for heap measurement")
	}
	data := readerTestPNG(t)
	cycle := func() {
		m := newReaderMedia(nil)
		e := &readerMediaEntry{}
		if err := decodeReaderImage(data, e); err != nil {
			t.Fatal(err)
		}
		m.entries["image"] = e
		m.close()
		if e.image != nil || e.player != nil || m.entries != nil {
			t.Fatal("media retained after close")
		}
	}
	for range 5 {
		cycle()
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range 100 {
		cycle()
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("100 PNG decode/release cycles: Go live heap before=%d after=%d delta=%d bytes", before.HeapAlloc, after.HeapAlloc, int64(after.HeapAlloc)-int64(before.HeapAlloc))
}

func BenchmarkReaderFrame(b *testing.B) {
	for _, paragraphs := range []int{200, 2000} {
		b.Run(fmt.Sprintf("paragraphs-%d", paragraphs), func(b *testing.B) {
			v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Title: "Reader performance", Content: strings.Repeat("<p>正文性能与位置恢复。A representative paragraph with <strong>formatting</strong> and <a href='https://example.test/'>a link</a>.</p>", paragraphs)}}
			tt := ui.NewTester(v.readerPane, 800, 600)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				tt.Frame()
			}
		})
	}
}
