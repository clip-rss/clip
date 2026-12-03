// Package nativeactivation routes desktop notification clicks to one isolated
// profile, including when that profile's application is not running.
package nativeactivation

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type Identity struct{ Key, Scheme, AppID, GUID string }

func ForProfile(root string) Identity {
	root = filepath.Clean(root)
	if runtime.GOOS == "windows" {
		root = strings.ToLower(root)
	}
	sum := sha256.Sum256([]byte(root))
	hexID := hex.EncodeToString(sum[:16])
	return Identity{Key: hexID, Scheme: "clip-native-" + hexID, AppID: "Clip.Native." + hexID,
		GUID: fmt.Sprintf("{%s-%s-%s-%s-%s}", hexID[:8], hexID[8:12], hexID[12:16], hexID[16:20], hexID[20:])}
}

func (i Identity) URL(articleID int64) string {
	return i.Scheme + "://article/" + strconv.FormatInt(articleID, 10)
}

func (i Identity) Parse(raw string) (int64, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != i.Scheme || u.Host != "article" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(raw) > 128 {
		return 0, fmt.Errorf("invalid notification activation")
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(u.Path, "/"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid notification article")
	}
	return id, nil
}
