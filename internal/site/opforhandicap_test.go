package site

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/mekbay"
)

// A random OpFor's crews are lowered by the fielded pilots' handicap (Hot Spots p. 35): the Deploy wizard's review previews the OpFor as it will be fought,
// and an OpFor that was pasted, or a command without the handicap rule, is left alone.
func TestRandomOpForLoweredByHandicap(t *testing.T) {
	fake := &fakeMekBay{hangar: startingHangar(), forces: map[string][]byte{}}
	srv, store := newMekBayTestServer(t, fake)
	ctx := context.Background()
	const seed = "handicapopfor20345"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	setRunHangar(t, store, seed, "hotspots", mekbay.HangarForce{Name: "Tigers", Units: []mekbay.HangarUnit{{ID: "k1", Unit: "BMKoshi_E", Group: "Hangar", Gunnery: 4, Piloting: 5}}})
	for _, q := range []string{`UPDATE campaign_runs SET warchest = 50000, reputation = 3`, `UPDATE named_pilots SET sp_gunnery = 1000, sp_total = 1000`} { // handicap about 30 each
		if _, err := store.DB().ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	send := func(path string, v url.Values) (int, string) {
		t.Helper()
		v.Set("campaign", "hotspots")
		res := post(t, srv, path, v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	if code, msg := send("/api/hotspots/contract/sign", contractForm("124704A", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	for i := 0; i < 2; i++ {
		send("/api/hotspots/month/next", url.Values{})
	}
	const opforID = "2d7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59"
	fake.forces[opforID] = forceOf(mekbay.HangarForce{Name: "Raiders", Units: []mekbay.HangarUnit{{ID: "o1", Unit: "BMLoki_Prime", Group: "OpFor", Gunnery: 4, Piloting: 5}}})
	plan := url.Values{"kind": {"Objective Raid"}, "role": {"Defender"}, "scale": {"1"}, "roll_you": {"4"}, "random": {"1"}, "opfor": {"https://mekbay.com/?instance=" + opforID}}
	if code, msg := send("/api/hotspots/track/plan", plan); code != http.StatusOK {
		t.Fatalf("plan: %d %q", code, msg)
	}
	aiko, _ := store.Pilots(ctx, playthroughID(seed), "hotspots")
	form := func() url.Values {
		return url.Values{"scenario": {"track-1-1"}, "players": {"1"}, "p1_units": {"k1"}, "p1_assign_unit": {"k1"}, "p1_assign_pilot": {aiko[0].Name}}
	}
	preview := func() (int, int, []struct {
		Gunnery, Piloting int
	}) {
		t.Helper()
		code, msg := send("/api/battle/opfor", form())
		var v struct {
			Handicap int
			Units    []struct{ Gunnery, Piloting int }
		}
		if code != http.StatusOK || json.Unmarshal([]byte(msg), &v) != nil {
			t.Fatalf("preview: %d %q", code, msg)
		}
		return code, v.Handicap, v.Units
	}
	if _, h, units := preview(); h != 0 || len(units) != 0 {
		t.Errorf("without the handicap rule nothing changes: %d %+v", h, units)
	}
	if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET handicap = 1`); err != nil {
		t.Fatal(err)
	}
	if _, h, units := preview(); h < 25 || h >= 40 || len(units) != 1 || units[0].Gunnery != 3 || units[0].Piloting != 4 {
		t.Errorf("a handicap of about 30 makes the Loki 3/4: %d %+v", h, units)
	}
	// Start battle fights the lowered OpFor; the stored OpFor stays as it was rolled.
	if code, msg := send("/api/battle/start", form()); code != http.StatusOK {
		t.Fatalf("start battle: %d %q", code, msg)
	}
	if len(fake.battles) != 1 || fake.battles[0].OpFor.Copy == nil {
		t.Fatalf("the OpFor was not copied into the battle: %+v", fake.battles)
	}
	saved := fake.battles[0].OpFor.Copy
	if rows := mekbay.CrewRows(saved); rows[0].Gunnery != 3 || rows[0].Piloting != 4 {
		t.Errorf("the OpFor in the battle: %+v", rows)
	}
}
