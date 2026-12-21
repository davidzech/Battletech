package site

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/mekbay"
)

// Prepare track rolls the Command Complications: Alta Vista's Meeting Engagement is rolled by the Escobar side only (the OpFor makes none), and the rolls
// are checked and stored with the track, shown on its page and in the History.
func TestPrepareTrackComplications(t *testing.T) {
	const seed = "escobarswarehouse1"
	fake, srvURL, cookie, send, store, _ := briefCommand(t, seed, 3)
	ctx := context.Background()
	pt := playthroughID(seed)
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET star_system = 'Alta Vista'`); err != nil {
		t.Fatal(err)
	}
	const opforID = "3c7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59"
	fake.forces[opforID] = forceOf(mekbay.HangarForce{Name: "Ravens", Units: []mekbay.HangarUnit{{ID: "o1", Unit: "BMLoki_Prime", Group: "OpFor", Gunnery: 4, Piloting: 5}}})
	if code, msg := send("/api/hotspots/contract/sign", contractForm("565634A", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("next month: %d %q", code, msg)
	}
	c, _ := content.Library{Root: "../../campaigns"}.Campaign("hotspots")
	c.Key = "hotspots"
	st, _ := store.HotSpots(ctx, pt, "hotspots")
	g, ok := guideFor(pt, c, st.Contracts[0], st.Tracks)
	if !ok || g.Next == nil || g.Next.Type != "Meeting Engagement" || !g.Now || g.Complications == nil || g.Complications.You != 1 || g.Complications.OpFor != 0 || g.Complications.Dice != "1D6" {
		t.Fatalf("the guide: %+v %+v", g, g.Complications)
	}
	plan := func(rolls ...string) (int, string) {
		v := url.Values{"scale": {"1"}, "opfor": {"https://mekbay.com/?instance=" + opforID}}
		for _, r := range rolls {
			v.Add("roll_you", r)
		}
		return send("/api/hotspots/track/plan", v)
	}
	if code, msg := plan(); code != http.StatusBadRequest || !strings.Contains(msg, "Roll the Command Complications first: 1 roll") {
		t.Errorf("no roll: %d %q", code, msg)
	}
	if code, msg := plan("7"); code != http.StatusBadRequest || !strings.Contains(msg, "1D6 roll is 1 to 6") {
		t.Errorf("a roll off the die: %d %q", code, msg)
	}
	if code, msg := plan("2", "3"); code != http.StatusBadRequest {
		t.Errorf("two rolls for one: %d %q", code, msg)
	}
	if code, msg := plan("5"); code != http.StatusOK {
		t.Fatalf("plan: %d %q", code, msg)
	}
	if page := getText(t, srvURL+"/classic/hotspots/1/track-1-1/", cookie); !strings.Contains(page, `id="track-rolled"`) || !strings.Contains(page, "you rolled 5") {
		t.Error("the track page lacks the rolls")
	}
	if tr, _, _ := store.TrackByID(ctx, pt, "hotspots", "track-1-1"); !strings.Contains(tr.Complications, `"you":[5]`) || strings.Contains(tr.Complications, `"opfor"`) {
		t.Errorf("stored: %q", tr.Complications)
	}
	hist, _ := store.History(ctx, pt, "hotspots")
	if last := hist[len(hist)-1]; !strings.Contains(last.Text, "Complications: you rolled 5.") {
		t.Errorf("the History: %q", last.Text)
	}
}

// A random contract's rolls are made by both sides, the OpFor's by the site, the same every time for the track.
func TestComplicationsFor(t *testing.T) {
	c, _ := content.Library{Root: "../../campaigns"}.Campaign("hotspots")
	c.Key = "hotspots"
	if got := content.RandomRolls("House"); got.Dice != "2D6" || got.Modifier != 1 || got.You != 1 || got.OpFor != 1 {
		t.Errorf("a random contract's rolls: %+v", got)
	}
	for _, h := range c.HotSpotList {
		if h.ID != "alta_vista" {
			continue
		}
		if r, ok := h.Rolls("House", "Meeting Engagement"); !ok || r.You != 2 || r.OpFor != 0 {
			t.Errorf("Alta Vista with House command: %+v %v", r, ok)
		}
		if r, ok := h.Rolls("Integrated", "Meeting Engagement"); !ok || r.You != 3 {
			t.Errorf("Alta Vista with Integrated command: %+v %v", r, ok)
		}
		if _, ok := h.Rolls("Liaison", "Extraction"); ok {
			t.Error("an Extraction rolls no complications")
		}
	}
}
