package site

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/hotspots"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/storage"
)

// loseTrack prepares a contract's first track, fights it with the command's Koshi destroyed and completes it with the OpFor succeeding,
// which salvages the Koshi.
func loseTrack(t *testing.T, fake *fakeMekBay, send func(string, url.Values) (int, string), srv string, cookie *http.Cookie, aiko, kind string, counters map[string]string) {
	t.Helper()
	const opforID = "2c7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59"
	fake.forces[opforID] = forceOf(mekbay.HangarForce{Name: "Militia", Units: []mekbay.HangarUnit{{ID: "o1", Unit: "BMLoki_Prime", Group: "OpFor", Gunnery: 4, Piloting: 5}}})
	if code, msg := send("/api/hotspots/track/plan", url.Values{"kind": {kind}, "scale": {"1"}, "roll_you": {"4"}, "opfor": {"https://mekbay.com/?instance=" + opforID}}); code != http.StatusOK {
		t.Fatalf("plan: %d %q", code, msg)
	}
	start := url.Values{"campaign": {"hotspots"}, "scenario": {"track-1-1"}, "players": {"1"}, "p1_units": {"k1"}, "p1_assign_unit": {"k1"}, "p1_assign_pilot": {aiko}}
	readBattle(t, post(t, &httptest.Server{URL: srv}, "/api/battle/start", start, cookie, srv))
	ours := mekbay.HangarForce{Name: "Player 1", Units: []mekbay.HangarUnit{{ID: "k1", Unit: "BMKoshi_E", Group: "Player 1", Pilot: aiko, Gunnery: 4, Piloting: 5, Destroyed: true,
		Locations: map[string]mekbay.LocationLoss{"LA": {Armor: 4}}}}}
	var m map[string]any
	if err := json.Unmarshal(forceOf(ours), &m); err != nil {
		t.Fatal(err)
	}
	fake.battleUnits = mekbay.ForceUnits(m, "p1")
	fake.status = mekbay.BattleStatus{Forces: []mekbay.BattleForce{{InstanceID: "p1", Alignment: "friendly", Force: ours}}}
	code, msg := send("/api/hotspots/track/report", url.Values{"track": {"track-1-1"}})
	var rep trackReport
	if err := json.Unmarshal([]byte(msg), &rep); code != http.StatusOK || err != nil {
		t.Fatalf("report: %d %q", code, msg)
	}
	if len(rep.Ours) != 1 || rep.Ours[0].Condition != string(mekbay.CondDestroyed) || !rep.Ours[0].Salvage {
		t.Fatalf("the Koshi should be destroyed: %+v", rep.Ours)
	}
	form := url.Values{"track": {"track-1-1"}, "result": {hotspots.TrackUnsuccessful}, "opfor_won": {"1"}, "mvp": {rep.Pilots[0].ID}}
	for k, v := range counters {
		form.Set("counter_"+k, v)
	}
	if code, msg := send("/api/hotspots/track/complete", form); code != http.StatusNoContent {
		t.Fatalf("complete: %d %q", code, msg)
	}
}

// ransomHangar is a command's hangar as its pages read it.
func ransomHangar(t *testing.T, store *storage.Store, pt string) []hangarUnitView {
	t.Helper()
	data, err := store.Hangar(context.Background(), pt, "hotspots")
	if err != nil {
		t.Fatal(err)
	}
	h, err := mekbay.ParseForce(data)
	if err != nil {
		t.Fatal(err)
	}
	return hangarViews(h)
}

// A unit the other side salvaged is bought back as the contract ends, at half its BV and as damaged as it was lost: refused beyond the warchest or in
// Warchest Debt (and the contract then stays in force), undone with the contract's end by a rollback, and offered no more once the contract is over.
func TestHotSpotsRansom(t *testing.T) {
	const seed = "ransomedkoshis2024"
	fake, srv, cookie, send, store, aiko := briefCommand(t, seed, 5)
	ctx := context.Background()
	pt := playthroughID(seed)
	if code, msg := send("/api/hotspots/contract/sign", contractForm("GW-TybaltA", "1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	loseTrack(t, fake, send, srv, cookie, aiko, "Duel", map[string]string{"vp": "0", "class": "1"})
	if u := ransomHangar(t, store, pt); len(u) != 0 {
		t.Fatalf("the salvaged Koshi is still in the hangar: %+v", u)
	}
	foughtTracks(t, store, pt, 1, "unsuccessful", "unsuccessful")
	paidUp(t, store, pt, 1)

	st, _ := store.HotSpots(ctx, pt, "hotspots")
	c, _ := content.Library{Root: "../../campaigns"}.Campaign("hotspots")
	offered := ransomable(c, st.Contracts[0], st.Tracks)
	if len(offered) != 1 || offered[0].Key != "1:k1" || offered[0].Value != offered[0].BV/2 || offered[0].Value == 0 {
		t.Fatalf("offered: %+v", offered)
	}
	price := offered[0].Value
	complete := func(ransom ...string) (int, string) {
		return send("/api/hotspots/contract/complete", url.Values{"ransom": ransom})
	}
	set := func(warchest, debt int) {
		t.Helper()
		if _, err := store.DB().ExecContext(ctx, `UPDATE campaign_runs SET warchest = ?, debt = ?, debt_since = CASE WHEN ? > 0 THEN month ELSE 0 END`, warchest, debt, debt); err != nil {
			t.Fatal(err)
		}
	}
	if code, msg := complete("1:k9"); code != http.StatusBadRequest {
		t.Errorf("a unit that wasn't salvaged: %d %q", code, msg)
	}
	set(price-1, 0)
	if code, msg := complete("1:k1"); code != http.StatusConflict || !strings.Contains(msg, "ransom costs") {
		t.Errorf("beyond the warchest: %d %q", code, msg)
	}
	set(50000, 100)
	if code, msg := complete("1:k1"); code != http.StatusConflict || !strings.Contains(msg, "Warchest Debt") {
		t.Errorf("in debt: %d %q", code, msg)
	}
	if st, _ := store.HotSpots(ctx, pt, "hotspots"); st.Active() == nil || len(ransomHangar(t, store, pt)) != 0 {
		t.Fatal("a refused ransom ended the contract or gave the unit back")
	}
	// A battle in progress locks the hangar, so it refuses the ransom as it does any other change to it.
	if err := store.SaveMekBayOperation(ctx, pt, "hotspots", "track-1-2", storage.MekBayOperation{OperationID: "op-lock"}); err != nil {
		t.Fatal(err)
	}
	set(price, 0)
	if code, msg := complete("1:k1"); code != http.StatusConflict || !strings.Contains(msg, "in progress") {
		t.Errorf("a battle in progress: %d %q", code, msg)
	}
	if st, _ := store.HotSpots(ctx, pt, "hotspots"); st.Active() == nil || len(ransomHangar(t, store, pt)) != 0 {
		t.Fatal("a ransom refused by the battle lock ended the contract or gave the unit back")
	}
	if _, err := store.DeleteMekBayOperation(ctx, pt, "hotspots", "track-1-2"); err != nil {
		t.Fatal(err)
	}
	set(price, 0)
	if code, msg := complete("1:k1"); code != http.StatusNoContent {
		t.Fatalf("ransom: %d %q", code, msg)
	}
	run, _, _ := store.Run(ctx, pt, "hotspots")
	units := ransomHangar(t, store, pt)
	if run.Warchest != 0 || len(units) != 1 || units[0].Name != "Mist Lynx" || units[0].Condition != string(mekbay.CondDestroyed) {
		t.Errorf("after the ransom: warchest %d, hangar %+v", run.Warchest, units)
	}
	lines, err := store.History(ctx, pt, "hotspots")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(lines, func(h storage.HistoryEntry) bool {
		return strings.HasPrefix(h.Text, "Ransomed after ") && strings.Contains(h.Text, "Mist Lynx") && h.SP == -price
	}) {
		t.Errorf("no history line for the ransom: %+v", lines)
	}
	if code, _ := complete("1:k1"); code != http.StatusConflict {
		t.Errorf("a second ransom after the contract: %d", code)
	}
	cps, err := store.Checkpoints(ctx, pt, "hotspots")
	if err != nil || len(cps) < 2 {
		t.Fatalf("checkpoints: %v, %+v", err, cps)
	}
	slices.SortFunc(cps, func(a, b storage.Checkpoint) int { return a.Seq - b.Seq })
	rollback := func(cp storage.Checkpoint) {
		t.Helper()
		if code, msg := send("/api/campaign/rollback", url.Values{"checkpoint": {strconv.Itoa(cp.Seq)}}); code != http.StatusNoContent {
			t.Fatalf("rollback to %q: %d %q", cp.Label, code, msg)
		}
	}
	rollback(cps[len(cps)-1]) // the contract's end holds the ransom
	if u := ransomHangar(t, store, pt); len(u) != 1 {
		t.Errorf("the contract's checkpoint lost the ransomed unit: %+v", u)
	}
	rollback(cps[len(cps)-2])
	if st, _ := store.HotSpots(ctx, pt, "hotspots"); st.Active() == nil || len(ransomHangar(t, store, pt)) != 0 {
		t.Error("rolling back before the contract's end undoes the ransom with it")
	}
}

// Nothing is ransomed unless asked for, a broken contract offers it too, and Act of Piracy's pirates are offered none.
func TestHotSpotsRansomEndings(t *testing.T) {
	t.Run("broken", func(t *testing.T) {
		const seed = "brokenransoms2024"
		fake, srv, cookie, send, store, aiko := briefCommand(t, seed, 5)
		if code, msg := send("/api/hotspots/contract/sign", contractForm("GW-TybaltA", "1", nil)); code != http.StatusNoContent {
			t.Fatalf("sign: %d %q", code, msg)
		}
		loseTrack(t, fake, send, srv, cookie, aiko, "Duel", map[string]string{"vp": "0", "class": "1"})
		if code, msg := send("/api/hotspots/contract/end", url.Values{"outcome": {"broken"}, "ransom": {"1:k1"}}); code != http.StatusNoContent {
			t.Fatalf("break: %d %q", code, msg)
		}
		if u := ransomHangar(t, store, playthroughID(seed)); len(u) != 1 {
			t.Errorf("hangar: %+v", u)
		}
	})
	t.Run("pirates", func(t *testing.T) {
		const seed = "piratesransom2024"
		fake, srv, cookie, send, store, aiko := briefCommand(t, seed, 3)
		pt := playthroughID(seed)
		if code, msg := send("/api/hotspots/contract/sign", contractForm("0000015A", "1", nil)); code != http.StatusNoContent {
			t.Fatalf("sign: %d %q", code, msg)
		}
		if code, msg := send("/api/hotspots/month/next", url.Values{}); code != http.StatusNoContent {
			t.Fatalf("next month: %d %q", code, msg)
		}
		loseTrack(t, fake, send, srv, cookie, aiko, "Objective Raid", map[string]string{"components": "0"})
		if code, msg := send("/api/hotspots/contract/complete", url.Values{"ransom": {"1:k1"}}); code != http.StatusBadRequest {
			t.Errorf("a pirate's ransom: %d %q", code, msg)
		}
		if code, msg := send("/api/hotspots/contract/complete", url.Values{}); code != http.StatusNoContent {
			t.Fatalf("complete: %d %q", code, msg)
		}
		if u := ransomHangar(t, store, pt); len(u) != 0 {
			t.Errorf("hangar: %+v", u)
		}
	})
}
