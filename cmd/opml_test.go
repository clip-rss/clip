package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/egoist/mygo/ui"
)

func TestNativeOPMLImportKeepsHierarchyDeduplicatesAndExports(t *testing.T) {
	root := t.TempDir()
	var exported string
	platform := &nativePlatform{ctx: context.Background()}
	services, err := clipruntime.OpenServicesWithOptions(clipruntime.Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")}, clipruntime.ServiceOptions{Platforms: platform.platforms()})
	if err != nil {
		t.Fatal(err)
	}
	defer services.Close(context.Background())
	view, err := newRuntimeView(services)
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "input.opml")
	content := `<opml version="2.0"><body><outline text="Parent"><outline text="Child"><outline text="Feed" type="rss" xmlUrl="https://example.test/rss"/></outline></outline></body></opml>`
	if err := os.WriteFile(source, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	view.importSource = func(string) (string, error) { return source, nil }
	queue := make(chan func(), 4)
	view.requests = clipruntime.NewReaderRequests(context.Background(), services, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, fn func()) error { queue <- fn; return nil }})
	defer view.requests.Close()
	tt := ui.NewTester(func(c *ui.Context) {
		view.shell(c, func() {})
	}, 1200, 800)
	if tt.HasText(view.text("settings.data.title")) {
		t.Fatal("data management remains in sidebar")
	}
	if err := tt.Click(view.text("toolbar.settings")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(150 * time.Millisecond)
	if err := tt.Click(view.text("settings.data.title")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	for i := 0; i < 2; i++ {
		if err := tt.Click(view.text("settings.data.import")); err != nil {
			t.Fatal(err)
		}
		if !view.importing {
			t.Fatal("import did not enter busy state")
		}
		select {
		case apply := <-queue:
			apply()
		case <-time.After(5 * time.Second):
			t.Fatal("import timed out")
		}
		tt.Frame()
		if view.importing || len(view.feeds) != 1 {
			t.Fatalf("import failed: %s", view.status)
		}
	}
	categories, err := services.Business.Categories.ListCategories()
	if err != nil || len(categories) != 2 || categories[1].ParentID == nil {
		t.Fatalf("hierarchy lost: %+v %v", categories, err)
	}
	exported, err = services.Business.OPML.BuildOPML()
	if err != nil {
		t.Fatal(err)
	}
	if exported == "" {
		t.Fatal("imported profile could not be exported")
	}
	view.importSource = func(string) (string, error) { return "", nil }
	view.importOPML()
	if view.importing {
		t.Fatal("canceled picker started an import")
	}
}
