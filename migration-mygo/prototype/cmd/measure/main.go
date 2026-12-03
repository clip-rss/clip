// measure records backend timings against an explicitly isolated database.
// These numbers do not measure GUI startup, layout, rendering, or process RSS.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"sort"
	"time"

	"github.com/clip-rss/clip/internal/store"
)

func main() {
	path := flag.String("db", "", "explicit isolated database copy")
	flag.Parse()
	if *path == "" {
		log.Fatal("-db is required; use a fixture copy")
	}
	if _, err := os.Stat(*path); err != nil {
		log.Fatal(err)
	}
	start := time.Now()
	db, err := store.NewWithPath(*path)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	openMS := float64(time.Since(start).Microseconds()) / 1000
	var listTimes, itemTimes []float64
	rows := 0
	for n := 0; n < 11; n++ {
		start = time.Now()
		items, err := db.ListAllItemsLight(2000, 0)
		if err != nil {
			log.Fatal(err)
		}
		listTimes = append(listTimes, float64(time.Since(start).Microseconds())/1000)
		rows = len(items)
		if rows == 0 {
			log.Fatal("fixture has no articles")
		}
		start = time.Now()
		if _, err := db.GetItem(items[0].ID); err != nil {
			log.Fatal(err)
		}
		itemTimes = append(itemTimes, float64(time.Since(start).Microseconds())/1000)
	}
	firstList, firstItem := listTimes[0], itemTimes[0]
	listTimes, itemTimes = listTimes[1:], itemTimes[1:]
	sort.Float64s(listTimes)
	sort.Float64s(itemTimes)
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	data, err := json.MarshalIndent(map[string]any{
		"go": runtime.Version(), "platform": runtime.GOOS + "/" + runtime.GOARCH,
		"databaseOpenMS": openMS, "listLimit": 2000, "listRows": rows, "warmSamples": len(listTimes),
		"firstListMS": firstList, "warmListMedianMS": (listTimes[4] + listTimes[5]) / 2,
		"firstItemMS": firstItem, "warmItemMedianMS": (itemTimes[4] + itemTimes[5]) / 2,
		"goHeapAllocBytes": memory.Alloc, "goRuntimeSysBytes": memory.Sys,
		"scope": "backend only; scrubbed short synthetic bodies; not GUI or process RSS",
	}, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(data))
}
