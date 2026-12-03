//go:build windows

package main

import (
	"crypto/sha256"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

func TestRealWindowsDecoderThroughClipBridge(t *testing.T) {
	if os.Getenv("CLIP_REAL_DECODER") != "1" {
		t.Skip("explicit CLIP_REAL_DECODER=1 required")
	}
	raw, article := os.Getenv("CLIP_REAL_VIDEO"), os.Getenv("CLIP_REAL_VIDEO_ARTICLE")
	if raw == "" || article == "" {
		t.Fatal("explicit video and article URLs required")
	}
	bridge, err := newMediaBridge()
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.close()
	lease, err := bridge.register(raw, article)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.revoke(lease)
	player, err := video.OpenURL(lease)
	if err != nil {
		t.Fatal(err)
	}
	defer player.Close()
	player.Pause()
	deadline := time.Now().Add(20 * time.Second)
	for player.Duration() <= 0 && time.Now().Before(deadline) {
		if err := player.Err(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	duration := player.Duration()
	if duration <= 0 {
		t.Fatal("decoder did not report duration")
	}
	target := duration / 2
	player.Seek(target)
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if err := player.Err(); err != nil {
			t.Fatal(err)
		}
		position := player.Position()
		if position >= target-500*time.Millisecond && position <= target+500*time.Millisecond {
			t.Logf("system decoder duration=%s seek target=%s position=%s", duration, target, position)
			verifyRealVideoFrames(t, player)
			verifyRealVideoSlider(t, player)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("seek not confirmed: target=%s position=%s", target, player.Position())
}

func verifyRealVideoSlider(t *testing.T, player *ui.VideoPlayer) {
	t.Helper()
	player.Pause()
	s := newReaderState()
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Width(480).Children(func() { s.playerControls(c, player) }) }, 500, 180)
	box, ok := tt.Find("视频播放进度")
	if !ok || box.W <= 0 {
		t.Fatal("video progress slider absent")
	}
	for _, fraction := range []float32{0.2, 0.8, 0.4} {
		x, y := box.X+box.W*fraction, box.Y+box.H/2
		tt.Press(box.X+box.W/2, y)
		tt.Move(x, y)
		tt.Release(x, y)
		target := time.Duration(float64(player.Duration()) * float64(fraction))
		tolerance := player.Duration() / 12
		deadline := time.Now().Add(10 * time.Second)
		matched := false
		for time.Now().Before(deadline) {
			if err := player.Err(); err != nil {
				t.Fatal(err)
			}
			position := player.Position()
			if position >= target-tolerance && position <= target+tolerance {
				matched = true
				break
			}
			time.Sleep(20 * time.Millisecond)
			tt.Frame()
		}
		if !matched {
			t.Fatalf("slider seek fraction=%v target=%v position=%v", fraction, target, player.Position())
		}
		t.Logf("UI slider fraction=%.1f position=%s", fraction, player.Position())
	}
}

func verifyRealVideoFrames(t *testing.T, player *ui.VideoPlayer) {
	t.Helper()
	player.Play()
	tt := ui.NewTester(func(c *ui.Context) { ui.Video(c, player).Size(320, 180).Label("external video") }, 340, 200)
	box, ok := tt.Find("external video")
	if !ok || box.W <= 0 || box.H <= 0 {
		t.Fatalf("video not laid out: %+v", box)
	}
	var first [32]byte
	found := false
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(40 * time.Millisecond)
		tt.Frame()
		if err := player.Err(); err != nil {
			t.Fatal(err)
		}
		frame := tt.Image()
		colored := 0
		var pixels []byte
		for y := int(box.Y) + 5; y < int(box.Y+box.H)-5; y += 8 {
			for x := int(box.X) + 5; x < int(box.X+box.W)-5; x += 8 {
				p := frame.RGBAAt(x, y)
				pixels = append(pixels, p.R, p.G, p.B)
				if p.R != p.G || p.G != p.B {
					colored++
				}
			}
		}
		if colored < 10 {
			continue
		}
		hash := sha256.Sum256(pixels)
		if !found {
			first = hash
			found = true
			continue
		}
		if hash != first {
			t.Log("system decoded frames rendered and changed in native UI tester")
			player.Pause()
			return
		}
	}
	t.Fatalf("no changing decoded frame observed; first colored frame=%t", found)
}
