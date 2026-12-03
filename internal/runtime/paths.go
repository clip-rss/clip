package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Paths is the stable on-disk contract shared by all application entry points.
type Paths struct {
	Root, Database, SyncKey, Fonts, Logs string
}

// IsolatedPaths resolves directory aliases before any migration data is written.
// Individual assets are checked too: an otherwise isolated directory may contain
// a link to the production database, key, fonts, or logs.
func IsolatedPaths(root string, production Paths) (Paths, error) {
	if strings.TrimSpace(root) == "" {
		return Paths{}, fmt.Errorf("an isolated data directory is required")
	}
	resolved, err := canonicalPath(root)
	if err != nil {
		return Paths{}, err
	}
	p := Paths{Root: resolved, Database: filepath.Join(resolved, "clip.db"), SyncKey: filepath.Join(resolved, ".synckey"), Fonts: filepath.Join(resolved, "fonts"), Logs: filepath.Join(resolved, "logs")}
	for _, pair := range [][2]string{{p.Root, production.Root}, {p.Database, production.Database}, {p.SyncKey, production.SyncKey}, {p.Fonts, production.Fonts}, {p.Logs, production.Logs}} {
		a, err := canonicalPath(pair[0])
		if err != nil {
			return Paths{}, err
		}
		b, err := canonicalPath(pair[1])
		if err != nil {
			return Paths{}, err
		}
		same := a == b || (runtime.GOOS == "windows" && strings.EqualFold(a, b))
		if ai, err := os.Stat(a); err == nil {
			if bi, err := os.Stat(b); err == nil {
				same = same || os.SameFile(ai, bi)
			}
		}
		if same {
			return Paths{}, fmt.Errorf("native migration data must be isolated from production: %s", pair[0])
		}
	}
	return p, nil
}

// canonicalPath handles not-yet-created directories by resolving the nearest
// existing ancestor and appending only the missing path components.
func canonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(abs)
		if err == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return filepath.Clean(resolved), nil
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("resolve data path %s: %w", path, err)
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return "", fmt.Errorf("resolve data path %s: %w", path, err)
		}
		missing = append(missing, filepath.Base(abs))
		abs = parent
	}
}

func ResolvePaths() (Paths, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, fmt.Errorf("resolve user config dir: %w", err)
	}
	root := filepath.Join(base, "clip")
	return Paths{Root: root, Database: filepath.Join(root, "clip.db"), SyncKey: filepath.Join(root, ".synckey"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")}, nil
}

func (p Paths) Ensure() error {
	for _, dir := range []string{p.Root, p.Fonts, p.Logs} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}
	return nil
}
