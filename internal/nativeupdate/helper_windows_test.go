//go:build windows

package nativeupdate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProductionHelperWaitsSwapsAndRestarts(t *testing.T) {
	executable := os.Getenv("CLIP_NATIVE_UPDATE_EXE")
	if executable == "" {
		t.Skip("set CLIP_NATIVE_UPDATE_EXE to a production native review build")
	}
	executable, err := filepath.Abs(executable)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	target := filepath.Join(root, "clip.exe")
	if err := copyFile(executable, target, 0755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	release := &Release{Asset: Asset{Name: "clip-windows-amd64.exe"}, SHA256: digest(data)}
	plan, err := PrepareInstall(executable, release, target, []string{"-check"})
	if err != nil {
		t.Fatal(err)
	}
	parent := exec.Command("powershell", "-NoProfile", "-Command", "Start-Sleep -Milliseconds 800")
	hideHelper(parent)
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	defer parent.Wait()
	plan.ParentPID = parent.Process.Pid
	if err := PrepareHelper(plan, executable); err != nil {
		t.Fatal(err)
	}
	if err := LaunchHelper(plan, executable); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	var result []byte
	for time.Now().Before(deadline) {
		result, _ = os.ReadFile(filepath.Join(plan.Stage, "result.log"))
		if len(result) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if string(result) != "update installed" {
		t.Fatalf("helper result: %s", result)
	}
	installed, err := os.ReadFile(target)
	if err != nil || digest(installed) != release.SHA256 {
		t.Fatal("installed bytes differ")
	}
	previous, err := os.ReadFile(plan.Backup)
	if err != nil || digest(previous) != release.SHA256 {
		t.Fatal("previous executable backup missing")
	}
	if strings.Contains(string(result), "failed") {
		t.Fatal(string(result))
	}
}
