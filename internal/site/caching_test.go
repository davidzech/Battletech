package site

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/storage"
)

var versionParam = regexp.MustCompile(`\?v=[0-9a-f]{16}`)

// unversioned is a page without its images' hashes, for tests that look for an image by name.
func unversioned(page string) string { return versionParam.ReplaceAllString(page, "") }

// An image asked for by its current hash is kept for good; by another hash, or none, it isn't.
func TestImageCaching(t *testing.T) {
	store, err := storage.OpenSQLite(t.TempDir() + "/caching.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.DB().Close() })
	srv := newTestServerAt(t, "../../campaigns", store, &fakeMekBay{hangar: startingHangar()}) // the real campaigns: the tests' copy leaves the banners out
	c, _ := (content.Library{Root: "../../campaigns"}).Campaign("refusalwar")
	sc, _ := c.Scenario("scenario_001")
	const stale = "?v=0123456789abcdef"
	for url, want := range map[string]string{
		staticURL("emblem.png"):                 cacheForGood,
		"/static/emblem.png" + stale:            "",
		"/static/emblem.png":                    "",
		"/static/dom.js":                        "",
		"/static/weapon-energy.svg":             cacheDay,
		c.IconURL():                             cacheForGood,
		c.ScenarioImageURL(sc, "colmar.png"):    cacheForGood,
		unversioned(c.IconURL()) + stale:        "no-cache",
		"/icons/vulture.png":                    cacheMonth,
		"/portraits/commander_pilot.png":        cacheMonth,
		"/classic/refusalwar/images/x.png?v=":   "", // a missing file is a 404, never kept
		"/classic/refusalwar/images/x.png?v=ab": "",
	} {
		res := get(t, srv, url, nil)
		res.Body.Close()
		if got := res.Header.Get("Cache-Control"); res.StatusCode == http.StatusOK && got != want || res.StatusCode != http.StatusOK && strings.Contains(got, "max-age") {
			t.Errorf("%s: %d, Cache-Control %q, want %q", url, res.StatusCode, got, want)
		}
		if missing := strings.Contains(url, "/x.png"); missing != (res.StatusCode == http.StatusNotFound) {
			t.Errorf("%s: %d", url, res.StatusCode)
		}
	}
	for _, url := range []string{"/icons/vulture.png", "/portraits/commander_pilot.png"} {
		first := get(t, srv, url, nil)
		first.Body.Close()
		req, _ := http.NewRequest("GET", srv.URL+url, nil)
		req.Header.Set("If-None-Match", first.Header.Get("ETag"))
		again, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		again.Body.Close()
		if first.Header.Get("ETag") == "" || again.StatusCode != http.StatusNotModified {
			t.Errorf("%s: an unchanged image is a 304, got %d", url, again.StatusCode)
		}
	}
}
