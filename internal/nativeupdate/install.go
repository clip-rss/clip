package nativeupdate

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// InstallPlan replaces only the current native executable, or the enclosing
// macOS bundle. Its staged source and backup must be in one owned sibling dir.
type InstallPlan struct {
	Target, Source, Stage, Backup string
	ParentPID                     int
	RestartArgs                   []string
}

func (p InstallPlan) Validate() error {
	for _, path := range []string{p.Target, p.Source, p.Stage, p.Backup} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return fmt.Errorf("invalid update path")
		}
	}
	if !strings.HasPrefix(filepath.Base(p.Stage), ".clip-install-") || filepath.Dir(p.Stage) != filepath.Dir(p.Target) || filepath.Dir(p.Backup) != p.Stage || p.Source == p.Backup || p.Target == p.Source || p.ParentPID <= 0 {
		return fmt.Errorf("invalid update staging layout")
	}
	rel, err := filepath.Rel(p.Stage, p.Source)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("update source is outside staging")
	}
	if strings.ToLower(filepath.Ext(p.Target)) != ".exe" && strings.ToLower(filepath.Ext(p.Target)) != ".app" {
		return fmt.Errorf("unsupported update target")
	}
	return nil
}

// ResolveTarget returns the absolute application that an update replaces: the
// executable itself, or the enclosing macOS bundle.
func ResolveTarget(executable string) (string, error) {
	target, err := filepath.Abs(executable)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}
	for parent := filepath.Dir(target); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
		if strings.HasSuffix(strings.ToLower(parent), ".app") {
			return parent, nil
		}
	}
	return target, nil
}

// CleanupStages removes staging directories left next to the application by a
// completed or interrupted update. It reports whether every stage is gone; a
// helper that ran from its stage can keep it locked until the helper exits, so
// callers retry rather than treating the first failure as permanent.
func CleanupStages(executable string) bool {
	target, err := ResolveTarget(executable)
	if err != nil {
		return true
	}
	directory := filepath.Dir(target)
	entries, err := os.ReadDir(directory)
	if err != nil {
		return true
	}
	clean := true
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), ".clip-install-") {
			continue
		}
		if err := os.RemoveAll(filepath.Join(directory, entry.Name())); err != nil {
			clean = false
		}
	}
	return clean
}

func PrepareInstall(archive string, release *Release, executable string, args []string) (InstallPlan, error) {
	var plan InstallPlan
	if release == nil || !safeName(release.Asset.Name) {
		return plan, ErrAsset
	}
	file, err := os.Open(archive)
	if err != nil {
		return plan, err
	}
	hash := sha256.New()
	_, err = io.Copy(hash, file)
	file.Close()
	if err != nil {
		return plan, err
	}
	if hex.EncodeToString(hash.Sum(nil)) != release.SHA256 {
		return plan, ErrChecksum
	}
	target, err := ResolveTarget(executable)
	if err != nil {
		return plan, err
	}
	stage, err := os.MkdirTemp(filepath.Dir(target), ".clip-install-")
	if err != nil {
		return plan, err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(stage)
		}
	}()
	payload := filepath.Join(stage, "payload")
	if err = os.Mkdir(payload, 0700); err != nil {
		return plan, err
	}
	name := strings.ToLower(release.Asset.Name)
	switch {
	case strings.HasSuffix(name, ".zip"):
		err = extractZip(archive, payload)
	case strings.HasSuffix(name, ".tar.gz"):
		err = extractTar(archive, payload)
	case strings.HasSuffix(name, ".exe") && !strings.Contains(name, "installer") && !strings.Contains(name, "setup"):
		err = copyFile(archive, filepath.Join(payload, "clip.exe"), 0755)
	default:
		err = fmt.Errorf("this update asset requires its system installer")
	}
	if err != nil {
		return plan, err
	}
	var candidates []string
	err = filepath.WalkDir(payload, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 && !strings.HasSuffix(strings.ToLower(target), ".app") {
			return fmt.Errorf("portable Windows update contains a symbolic link")
		}
		if strings.HasSuffix(strings.ToLower(target), ".app") {
			if entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".app") {
				candidates = append(candidates, path)
				return filepath.SkipDir
			}
		} else if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".exe") {
			candidates = append(candidates, path)
		}
		return nil
	})
	if err != nil {
		return plan, err
	}
	if len(candidates) != 1 {
		err = fmt.Errorf("update must contain exactly one application")
		return plan, err
	}
	if strings.HasSuffix(strings.ToLower(target), ".exe") {
		// Clip's native Windows payload is self-contained. Refuse an archive
		// with companion binaries rather than applying only part of a package.
		if err = filepath.WalkDir(payload, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if !entry.IsDir() && strings.EqualFold(filepath.Ext(path), ".dll") {
				return fmt.Errorf("update requires a system installer for companion files")
			}
			return nil
		}); err != nil {
			return plan, err
		}
		binary, openErr := os.Open(candidates[0])
		if openErr != nil {
			err = openErr
			return plan, err
		}
		var magic [2]byte
		_, err = io.ReadFull(binary, magic[:])
		binary.Close()
		if err != nil || string(magic[:]) != "MZ" {
			err = fmt.Errorf("update executable is invalid")
			return plan, err
		}
	}
	plan = InstallPlan{Target: target, Source: candidates[0], Stage: stage, Backup: filepath.Join(stage, "previous"+filepath.Ext(target)), ParentPID: os.Getpid(), RestartArgs: args}
	err = plan.Validate()
	return plan, err
}

func archivePath(root, name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("invalid archive path")
	}
	path := filepath.Join(root, filepath.FromSlash(name))
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("archive path escapes staging")
	}
	return path, nil
}

func extractZip(archive, root string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	remaining := int64(2 << 30)
	var links []archiveLink
	for _, entry := range reader.File {
		path, err := archivePath(root, entry.Name)
		if err != nil {
			return err
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			input, err := entry.Open()
			if err != nil {
				return err
			}
			data, err := io.ReadAll(io.LimitReader(input, 4097))
			input.Close()
			if err != nil || len(data) > 4096 {
				return fmt.Errorf("invalid archive link")
			}
			links = append(links, archiveLink{path: path, target: string(data)})
			continue
		}
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}
			continue
		}
		if entry.UncompressedSize64 > uint64(remaining) {
			return fmt.Errorf("update archive is too large")
		}
		input, err := entry.Open()
		if err != nil {
			return err
		}
		n, err := writeArchiveFile(path, input, remaining, entry.Mode())
		input.Close()
		remaining -= n
		if err != nil {
			return err
		}
	}
	return createArchiveLinks(root, links)
}

func extractTar(archive, root string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gz.Close()
	reader, remaining := tar.NewReader(gz), int64(2<<30)
	var links []archiveLink
	for {
		entry, err := reader.Next()
		if err == io.EOF {
			return createArchiveLinks(root, links)
		}
		if err != nil {
			return err
		}
		path, err := archivePath(root, entry.Name)
		if err != nil {
			return err
		}
		switch entry.Typeflag {
		case tar.TypeSymlink:
			links = append(links, archiveLink{path: path, target: entry.Linkname})
		case tar.TypeDir:
			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if entry.Size < 0 || entry.Size > remaining {
				return fmt.Errorf("update archive is too large")
			}
			n, err := writeArchiveFile(path, reader, remaining, os.FileMode(entry.Mode))
			remaining -= n
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("update archive contains unsupported links or entries")
		}
	}
}

type archiveLink struct{ path, target string }

// Delay links until regular entries have been extracted so no archive write
// can follow a link. Relative links inside macOS bundles are kept, and their
// final resolved targets must exist inside the extracted payload.
func createArchiveLinks(root string, links []archiveLink) error {
	for _, link := range links {
		if link.target == "" || len(link.target) > 4096 || strings.ContainsAny(link.target, "\\:\x00") || strings.HasPrefix(link.target, "/") {
			return fmt.Errorf("invalid archive link")
		}
		target := filepath.Join(filepath.Dir(link.path), filepath.FromSlash(link.target))
		rel, err := filepath.Rel(root, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("archive link escapes staging")
		}
		if err := os.MkdirAll(filepath.Dir(link.path), 0755); err != nil {
			return err
		}
		parent, err := filepath.EvalSymlinks(filepath.Dir(link.path))
		if err != nil || parent != filepath.Clean(filepath.Dir(link.path)) {
			return fmt.Errorf("archive link has a linked parent")
		}
		if err := os.Symlink(filepath.FromSlash(link.target), link.path); err != nil {
			return err
		}
	}
	for _, link := range links {
		resolved, err := filepath.EvalSymlinks(link.path)
		if err != nil {
			return fmt.Errorf("invalid archive link: %w", err)
		}
		rel, err := filepath.Rel(root, resolved)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("archive link escapes staging")
		}
	}
	return nil
}

func writeArchiveFile(path string, input io.Reader, limit int64, mode os.FileMode) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return 0, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm()|0600)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(file, io.LimitReader(input, limit+1))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil && n > limit {
		err = fmt.Errorf("update archive is too large")
	}
	return n, err
}

func copyFile(source, target string, mode os.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	_, err = writeArchiveFile(target, input, 2<<30, mode)
	return err
}

func StartInstall(plan InstallPlan, helperExecutable string) error {
	if err := PrepareHelper(plan, helperExecutable); err != nil {
		return err
	}
	return LaunchHelper(plan, helperExecutable)
}

func PrepareHelper(plan InstallPlan, helperExecutable string) error {
	if err := plan.Validate(); err != nil {
		return err
	}
	helper := filepath.Join(plan.Stage, "clip-update-helper"+filepath.Ext(helperExecutable))
	if err := copyFile(helperExecutable, helper, 0755); err != nil {
		return err
	}
	data, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	path := filepath.Join(plan.Stage, "install.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	return nil
}

func LaunchHelper(plan InstallPlan, helperExecutable string) error {
	if err := plan.Validate(); err != nil {
		return err
	}
	helper := filepath.Join(plan.Stage, "clip-update-helper"+filepath.Ext(helperExecutable))
	cmd := exec.Command(helper, "-apply-native-update", filepath.Join(plan.Stage, "install.json"))
	hideHelper(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Apply waits until SQLite and the original process are closed, then swaps.
// On launch failure it restores the old application before returning an error.
func Apply(ctx context.Context, plan InstallPlan, exited func(int) (bool, error), launch func(string, []string) error) error {
	if err := plan.Validate(); err != nil {
		return err
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		gone, err := exited(plan.ParentPID)
		if err != nil {
			return err
		}
		if gone {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
	if err := os.Rename(plan.Target, plan.Backup); err != nil {
		return err
	}
	if err := os.Rename(plan.Source, plan.Target); err != nil {
		return errors.Join(err, os.Rename(plan.Backup, plan.Target))
	}
	if err := launch(plan.Target, plan.RestartArgs); err != nil {
		if moveErr := os.Rename(plan.Target, plan.Source); moveErr != nil {
			return fmt.Errorf("update launch failed: %v; rollback failed: %w", err, moveErr)
		}
		if restoreErr := os.Rename(plan.Backup, plan.Target); restoreErr != nil {
			return fmt.Errorf("update launch failed: %v; rollback failed: %w", err, restoreErr)
		}
		return errors.Join(err, launch(plan.Target, plan.RestartArgs))
	}
	return nil
}

func HandleHelper(args []string) (bool, error) {
	if len(args) < 2 || args[1] != "-apply-native-update" {
		return false, nil
	}
	if len(args) != 3 {
		return true, fmt.Errorf("invalid update helper arguments")
	}
	data, err := os.ReadFile(args[2])
	if err != nil {
		return true, err
	}
	var plan InstallPlan
	if err := json.Unmarshal(data, &plan); err != nil {
		return true, err
	}
	exe, err := os.Executable()
	if err != nil || filepath.Dir(exe) != plan.Stage || filepath.Clean(args[2]) != filepath.Join(plan.Stage, "install.json") {
		return true, fmt.Errorf("update helper is outside staging")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	err = Apply(ctx, plan, parentExited, launchApplication)
	status := "update installed"
	if err != nil {
		status = "update failed: " + err.Error()
	}
	_ = os.WriteFile(filepath.Join(plan.Stage, "result.log"), []byte(status), 0600)
	return true, err
}
