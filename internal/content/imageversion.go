package content

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// imageVersions remembers each image's version by path, for as long as the file's size and modification time stay the same.
var imageVersions sync.Map

type imageVersion struct {
	size    int64
	mod     time.Time
	version string
}

// ImageVersion is a short hash of an image file's contents, for its URL (?v=): a replaced image gets a new URL, so browsers may keep the old one for good.
// "" when the file can't be read.
func ImageVersion(file string) string {
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	if v, ok := imageVersions.Load(file); ok {
		if v := v.(imageVersion); v.size == info.Size() && v.mod.Equal(info.ModTime()) {
			return v.version
		}
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	v := imageVersion{info.Size(), info.ModTime(), hex.EncodeToString(sum[:8])}
	imageVersions.Store(file, v)
	return v.version
}

// imageURL is where the site serves a file of an images/ folder: base is the URL of the folder that holds images/, dir that folder on disk.
func imageURL(base, dir, file string) string {
	u := base + "images/" + url.PathEscape(file)
	if v := ImageVersion(filepath.Join(dir, "images", file)); v != "" {
		u += "?v=" + v
	}
	return u
}

// ScenarioImageURL is where the site serves one of a scenario's images.
func (c *Campaign) ScenarioImageURL(sc *Scenario, file string) string {
	return imageURL(c.Home()+sc.Slug+"/", sc.Dir, filepath.Base(file))
}
