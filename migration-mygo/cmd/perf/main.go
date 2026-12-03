// Command perf measures the native service stack against an isolated copy of a
// Clip database. It reports backend timings and Go heap only; GUI frame times,
// GPU work, and system decoder memory still need a real desktop measurement.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/clip-rss/clip/internal/reading"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	_ "modernc.org/sqlite"
)

var retained any

func main() {
	source := flag.String("source", "", "legacy data directory copy holding clip.db")
	work := flag.String("work", "", "scratch directory for the isolated copy")
	flag.Parse()
	if *source == "" || *work == "" {
		fmt.Fprintln(os.Stderr, "-source and -work are required")
		os.Exit(2)
	}
	report, err := run(*source, *work)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	data, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(data))
}

type duration struct {
	Samples  int     `json:"samples"`
	MinMS    float64 `json:"minMs"`
	MedianMS float64 `json:"medianMs"`
	MaxMS    float64 `json:"maxMs"`
}

type report struct {
	GoVersion string            `json:"goVersion"`
	OS        string            `json:"os"`
	Arch      string            `json:"arch"`
	CPUs      int               `json:"cpus"`
	Processor string            `json:"processor,omitempty"`
	StartedAt string            `json:"startedAt"`
	Counts    map[string]int    `json:"dataCounts"`
	OpenMS    float64           `json:"servicesOpenMs"`
	FirstList float64           `json:"firstList2000Ms"`
	List      duration          `json:"list2000"`
	Search    duration          `json:"search"`
	GetItem   duration          `json:"getArticle"`
	Parse     duration          `json:"parseArticleDocument"`
	Switch    duration          `json:"switchArticleGetAndParse"`
	LongList  float64           `json:"list10000Ms"`
	LongParse float64           `json:"parse1200ParagraphsMs"`
	Heap      map[string]uint64 `json:"goHeap"`
	Notes     []string          `json:"notes"`
}

func run(source, work string) (*report, error) {
	source, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}
	work, err = filepath.Abs(work)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(work, 0755); err != nil {
		return nil, err
	}
	production, err := clipruntime.ResolvePaths()
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(filepath.Clean(work), filepath.Clean(production.Root)) {
		return nil, fmt.Errorf("refusing to measure the daily Clip data directory")
	}
	dbPath := filepath.Join(work, "clip.db")
	if err := vacuumInto(filepath.Join(source, "clip.db"), dbPath); err != nil {
		return nil, err
	}
	paths, err := clipruntime.IsolatedPaths(work, production)
	if err != nil {
		return nil, err
	}
	out := &report{GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU(), Processor: os.Getenv("PROCESSOR_IDENTIFIER"), StartedAt: time.Now().UTC().Format(time.RFC3339), Notes: []string{
		"Backend only: services open, SQLite queries, and article document parsing.",
		"GUI frame times, scrolling, media decoding, and GPU memory are not included.",
	}}
	out.Counts = map[string]int{}
	if db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?mode=ro"); err == nil {
		for _, table := range []string{"feeds", "feed_categories", "items"} {
			var n int
			if db.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&n) == nil {
				out.Counts[table] = n
			}
		}
		db.Close()
	}

	start := time.Now()
	services, err := clipruntime.OpenServices(paths)
	if err != nil {
		return nil, fmt.Errorf("open native services: %w", err)
	}
	out.OpenMS = ms(time.Since(start))

	var token string
	var items []int64
	var contents []string

	first := time.Now()
	light, err := services.Business.Items.ListItemsLight(0, 2000, 0)
	out.FirstList = ms(time.Since(first))
	if err != nil {
		services.Close(context.Background())
		return nil, err
	}
	var listTimes, searchTimes, getTimes, parseTimes, switchTimes []time.Duration
	for i := 0; i < 10; i++ {
		t := time.Now()
		_, err = services.Business.Items.ListItemsLight(0, 2000, 0)
		listTimes = append(listTimes, time.Since(t))
		if err != nil {
			break
		}
	}
	for _, item := range light {
		items = append(items, item.ID)
		if token == "" && len([]rune(item.Title)) >= 3 {
			token = string([]rune(item.Title)[:3])
		}
	}
	if token == "" {
		token = "the"
	}
	for i := 0; i < 10; i++ {
		t := time.Now()
		_, err = services.Business.Items.SearchItems(token, 50, 0)
		searchTimes = append(searchTimes, time.Since(t))
		if err != nil {
			break
		}
	}
	limit := min(len(items), 100)
	for _, id := range items[:limit] {
		t := time.Now()
		item, err := services.Business.Items.GetItem(id)
		getTimes = append(getTimes, time.Since(t))
		if err != nil || item == nil {
			continue
		}
		body := item.Content
		if body == "" {
			body = item.Summary
		}
		if body == "" {
			continue
		}
		contents = append(contents, body)
		parseStart := time.Now()
		_ = reading.Parse(body, item.URL)
		parseTimes = append(parseTimes, time.Since(parseStart))
		switchTimes = append(switchTimes, time.Since(t))
	}
	// The application intentionally caps the list at 2000 rows (need 25). The
	// larger query measures backend capacity only and is not a UI claim.
	longStart := time.Now()
	if _, err := services.Business.Items.ListItemsLight(0, 10000, 0); err == nil {
		out.LongList = ms(time.Since(longStart))
	}
	var builder strings.Builder
	builder.WriteString(`<article>`)
	for i := 0; i < 1200; i++ {
		fmt.Fprintf(&builder, `<h2 id="p%d">Section %d</h2><p>Paragraph %d with <strong>bold</strong>, <em>emphasis</em>, and a <a href="/p/%d">link</a>.</p><ul><li>First item</li><li>Second item with <code>inline code</code></li></ul>`, i, i, i, i)
	}
	builder.WriteString(`</article>`)
	longDocStart := time.Now()
	_ = reading.Parse(builder.String(), "https://example.test/long")
	out.LongParse = ms(time.Since(longDocStart))
	out.List = summarize(listTimes)
	out.Search = summarize(searchTimes)
	out.GetItem = summarize(getTimes)
	out.Parse = summarize(parseTimes)
	out.Switch = summarize(switchTimes)
	out.Heap = map[string]uint64{}
	runtime.GC()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	out.Heap["afterLoadAlloc"] = mem.HeapAlloc
	out.Heap["afterLoadSys"] = mem.Sys
	// Keep the loaded models alive past the retention reading so the number
	// reflects what the list and reader hold, not an empty process.
	retained = []any{light, contents}
	runtime.GC()
	runtime.ReadMemStats(&mem)
	out.Heap["retainedAlloc"] = mem.HeapAlloc
	retained = nil
	if err := services.Close(context.Background()); err != nil {
		return nil, err
	}
	runtime.GC()
	runtime.ReadMemStats(&mem)
	out.Heap["releasedAlloc"] = mem.HeapAlloc
	return out, nil
}

func summarize(samples []time.Duration) duration {
	if len(samples) == 0 {
		return duration{}
	}
	values := append([]time.Duration(nil), samples...)
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	return duration{Samples: len(values), MinMS: ms(values[0]), MedianMS: ms(values[len(values)/2]), MaxMS: ms(values[len(values)-1])}
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func vacuumInto(source, target string) error {
	_ = os.Remove(target)
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(source)+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(`VACUUM INTO '` + strings.ReplaceAll(filepath.ToSlash(target), "'", "''") + `'`)
	return err
}
