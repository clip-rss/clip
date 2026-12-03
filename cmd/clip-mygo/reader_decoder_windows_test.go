//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/readermedia"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestReaderNativeVideoAudioSeekFailureAndRelease(t *testing.T) {
	if os.Getenv("CLIP_NATIVE_DECODER") != "1" {
		t.Skip("set CLIP_NATIVE_DECODER=1 for Media Foundation integration")
	}
	data, err := os.ReadFile("../../migration-mygo/prototype/samples/native-player-test.mp4")
	if err != nil {
		t.Fatal(err)
	}
	var wav bytes.Buffer
	wav.WriteString("RIFF")
	_ = binary.Write(&wav, binary.LittleEndian, uint32(36+80000))
	wav.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
		_ = binary.Write(&wav, binary.LittleEndian, v)
	}
	wav.WriteString("data")
	_ = binary.Write(&wav, binary.LittleEndian, uint32(80000))
	wav.Write(make([]byte, 80000))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, contentType := data, "video/mp4"
		if r.URL.Path == "/audio" {
			body, contentType = wav.Bytes(), "audio/wav"
		}
		if r.URL.Path == "/broken" {
			body = []byte("unsupported codec fixture")
		}
		w.Header().Set("Content-Type", contentType)
		http.ServeContent(w, r, "media", time.Time{}, bytes.NewReader(body))
	}))
	defer server.Close()
	relay, err := readermedia.New(fetcher.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	for _, kind := range []string{"video", "audio", "broken"} {
		t.Run(kind, func(t *testing.T) {
			tag := kind
			if tag == "broken" {
				tag = "video"
			}
			v := &runtimeView{settings: store.DefaultSettings(), mediaRelay: relay, selected: &store.Item{ID: 1, URL: server.URL + "/article", Title: kind, Content: "<" + tag + " src=\"/" + kind + "\"></" + tag + ">"}}
			v.settings.Language = "en"
			tt := ui.NewTester(v.readerPane, 800, 600)
			defer func() {
				if v.media != nil {
					v.media.close()
				}
			}()
			if err := tt.Click(v.text("native.mediaLoad")); err != nil {
				t.Fatal(err)
			}
			e := v.media.entries["body/0"]
			if e.player == nil {
				t.Fatalf("system decoder not created: %s", e.err)
			}
			p := e.player
			p.SetMuted(true)
			p.Pause()
			deadline := time.Now().Add(10 * time.Second)
			for time.Now().Before(deadline) && e.player != nil && p.Duration() <= 0 && p.Err() == nil {
				time.Sleep(20 * time.Millisecond)
				tt.Frame()
			}
			if kind == "broken" {
				tt.Frame()
				if e.err == "" || e.player != nil || !tt.HasText(v.text("native.mediaFailed")+" · "+e.err) {
					t.Fatalf("codec failure hidden: %+v", e)
				}
				return
			}
			if p.Err() != nil || p.Duration() <= 0 {
				t.Fatalf("decoder duration=%s err=%v", p.Duration(), p.Err())
			}
			tt.Frame()
			slider, ok := tt.Find(v.text("native.mediaSeek"))
			if !ok {
				t.Fatal("seek slider missing")
			}
			tt.Press(slider.X+slider.W/2, slider.Y+slider.H/2)
			tt.Move(slider.X+slider.W*0.65, slider.Y+slider.H/2)
			tt.Release(slider.X+slider.W*0.65, slider.Y+slider.H/2)
			target := time.Duration(float64(p.Duration()) * 0.65)
			deadline = time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) && (p.Position() < target-500*time.Millisecond || p.Position() > target+500*time.Millisecond) {
				time.Sleep(20 * time.Millisecond)
				tt.Frame()
			}
			if p.Position() < target-500*time.Millisecond || p.Position() > target+500*time.Millisecond {
				t.Fatalf("seek=%s target=%s", p.Position(), target)
			}
			lease := e.lease
			duration, position := p.Duration(), p.Position()
			v.clearArticle()
			resp, err := http.Get(lease)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != 404 || e.player != nil {
				t.Fatal("cleared article retained player or lease")
			}
			t.Logf("%s duration=%s position=%s; canceled and released", kind, duration, position)
		})
	}
}
