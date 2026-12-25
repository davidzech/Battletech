package site

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
)

const (
	cacheForGood = "public, max-age=31536000, immutable" // for a URL that carries its content's hash
	cacheMonth   = "public, max-age=2592000"
	cacheDay     = "public, max-age=86400"
)

// staticURL is the URL of a static image, with its content's hash so browsers may keep it for good. Templates call it as asset.
func staticURL(name string) string {
	if tag := staticETags[name]; tag != "" {
		return "/static/" + name + "?v=" + strings.Trim(tag, `"`)
	}
	return "/static/" + name
}

// hasVersion reports whether a request's URL carries this version (?v=). Any other version (a page from before or after a deploy) must not be kept for good.
func hasVersion(r *http.Request, version string) bool {
	return version != "" && r.URL.Query().Get("v") == version
}

// serveEmbeddedPNG serves an embedded icon or portrait, whose URL carries no hash: kept for a month, then revalidated with its ETag.
func serveEmbeddedPNG(w http.ResponseWriter, r *http.Request, b []byte) {
	sum := sha256.Sum256(b)
	h := w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("Cache-Control", cacheMonth)
	h.Set("ETag", `"`+hex.EncodeToString(sum[:8])+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
}
