package nativeupdate

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeZip(t *testing.T, root string, files map[string]string) (string, *Release) {
	t.Helper()
	path := filepath.Join(root, "clip-windows-amd64.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(file)
	for name, data := range files {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = entry.Write([]byte(data))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	data, _ := os.ReadFile(path)
	return path, &Release{Asset: Asset{Name: filepath.Base(path)}, SHA256: digest(data)}
}

func TestPrepareAndApplyUpdateWithRollback(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "rollback"}[fail], func(t *testing.T) {
			root := t.TempDir()
			target := filepath.Join(root, "clip.exe")
			_ = os.WriteFile(target, []byte("MZ previous"), 0755)
			archive, release := writeZip(t, root, map[string]string{"clip.exe": "MZ replacement"})
			plan, err := PrepareInstall(archive, release, target, []string{"-data-dir", root})
			if err != nil {
				t.Fatal(err)
			}
			if err := PrepareHelper(plan, target); err != nil {
				t.Fatal(err)
			}
			launches := 0
			want := errors.New("launch failed")
			err = Apply(context.Background(), plan, func(int) (bool, error) { return true, nil }, func(path string, args []string) error {
				launches++
				if path != target || len(args) != 2 {
					t.Fatal("restart contract changed")
				}
				if fail && launches == 1 {
					return want
				}
				return nil
			})
			data, _ := os.ReadFile(target)
			expected := "MZ replacement"
			if fail {
				expected = "MZ previous"
				if !errors.Is(err, want) || launches != 2 {
					t.Fatalf("rollback %d/%v", launches, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if string(data) != expected {
				t.Fatalf("target: %s", data)
			}
		})
	}
}

func TestCleanupStagesRemovesOnlyUpdateStaging(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "clip.exe")
	_ = os.WriteFile(target, []byte("MZ"), 0755)
	for _, name := range []string{".clip-install-one", ".clip-install-two"} {
		stage := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Join(stage, "payload"), 0755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(stage, "payload", "clip.exe"), []byte("MZ"), 0755)
	}
	keep := filepath.Join(root, "user-data")
	if err := os.MkdirAll(keep, 0755); err != nil {
		t.Fatal(err)
	}
	if !CleanupStages(target) {
		t.Fatal("cleanup reported a locked stage")
	}
	for _, name := range []string{".clip-install-one", ".clip-install-two"} {
		if _, err := os.Stat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("staging directory %s survived cleanup", name)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("cleanup removed unrelated directory")
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal("cleanup removed the installed application")
	}
}

func TestResolveTargetUsesEnclosingBundle(t *testing.T) {
	root := t.TempDir()
	bundle := filepath.Join(root, "Clip.app")
	macos := filepath.Join(bundle, "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0755); err != nil {
		t.Fatal(err)
	}
	target, err := ResolveTarget(filepath.Join(macos, "Clip"))
	if err != nil {
		t.Fatal(err)
	}
	if target != bundle {
		t.Fatalf("resolved %s, want %s", target, bundle)
	}
}

func TestPrepareRejectsTraversalMutationAndAmbiguousPayload(t *testing.T) {
	for _, tc := range []struct {
		name   string
		files  map[string]string
		mutate bool
	}{{"traversal", map[string]string{"../escape.exe": "MZ"}, false}, {"ambiguous", map[string]string{"a.exe": "MZ", "b.exe": "MZ"}, false}, {"not executable", map[string]string{"clip.exe": "html error"}, false}, {"mutated", map[string]string{"clip.exe": "MZ"}, true}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			target := filepath.Join(root, "clip.exe")
			_ = os.WriteFile(target, []byte("MZ old"), 0755)
			archive, release := writeZip(t, root, tc.files)
			if tc.mutate {
				_ = os.WriteFile(archive, []byte("changed"), 0600)
			}
			_, err := PrepareInstall(archive, release, target, nil)
			if err == nil {
				t.Fatal("accepted unsafe payload")
			}
			stages, _ := filepath.Glob(filepath.Join(root, ".clip-install-*"))
			if len(stages) != 0 {
				t.Fatal("rejected payload left stage")
			}
			data, _ := os.ReadFile(target)
			if string(data) != "MZ old" {
				t.Fatal("preparation changed running executable")
			}
		})
	}
}

func TestApplyCancellationAndMissingSourcePreserveOriginal(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "clip.exe")
	_ = os.WriteFile(target, []byte("MZ old"), 0755)
	stage, err := os.MkdirTemp(root, ".clip-install-")
	if err != nil {
		t.Fatal(err)
	}
	plan := InstallPlan{Target: target, Stage: stage, Source: filepath.Join(stage, "missing.exe"), Backup: filepath.Join(stage, "previous.exe"), ParentPID: 1}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Apply(ctx, plan, func(int) (bool, error) { return false, nil }, func(string, []string) error { t.Fatal("launched canceled update"); return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if err := Apply(context.Background(), plan, func(int) (bool, error) { return true, nil }, func(string, []string) error { return nil }); err == nil {
		t.Fatal("accepted missing source")
	}
	data, _ := os.ReadFile(target)
	if string(data) != "MZ old" {
		t.Fatal("swap failure lost original")
	}
}
