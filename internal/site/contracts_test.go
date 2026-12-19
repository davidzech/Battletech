package site

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/davidzech/Battletech/internal/storage"
)

// contractForm is Sign contract's form: a 3-month Raid at a Scale, offered the book's simple contract (100% Base Pay, Independent, 50% salvage,
// Straight/100% support, 100% transport), agreed as offered but for the changes given (term → step).
func contractForm(scale string, agreed map[string]string) url.Values {
	v := url.Values{"campaign": {"hotspots"}, "name": {"Operation Sundown"}, "employer": {"Federated Suns"}, "kind": {"Raid"}, "months": {"3"}, "scale": {scale}}
	for k, step := range map[string]string{"base_pay": "7", "command": "11", "salvage": "8", "support": "8", "transport": "9"} {
		v.Set("offered_"+k, step)
		v.Set("agreed_"+k, step)
	}
	for k, step := range agreed {
		v.Set("agreed_"+k, step)
	}
	return v
}

// A Hot Spots command's contract life cycle: it signs a negotiated contract (the month it signs in is its first: transport, that month's maintenance and Base
// Pay), moves on month by month (maintenance, Base Pay), can't move past the contract's last month until it ends it, and ends it in victory (+1 Reputation).
// Between contracts it still pays maintenance. Negotiation beyond the rules is refused; each step is in the History with a rollback point.
func TestHotSpotsContractLifeCycle(t *testing.T) {
	srv, store := newTestServer(t)
	ctx := context.Background()
	const seed = "henshintigers2026"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	pt := playthroughID(seed)
	send := func(path string, v url.Values) (int, string) {
		t.Helper()
		if v == nil {
			v = url.Values{"campaign": {"hotspots"}}
		}
		res := post(t, srv, path, v, cookie, srv.URL)
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, strings.TrimSpace(string(b))
	}
	runNow := func() storage.CampaignRun {
		t.Helper()
		run, _, err := store.Run(ctx, pt, "hotspots")
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	if run := runNow(); run.Warchest != 3000 || run.Scale != 1 || run.Reputation != 1 {
		t.Fatalf("the command as started: %+v", run)
	}
	page := body(t, srv, "/classic/hotspots/1/", cookie)
	if !strings.Contains(page, `id="hotspots-contract"`) || !strings.Contains(page, "/static/contracts.js") || !strings.Contains(page, `&#34;month&#34;:&#34;April 3151&#34;`) {
		t.Fatalf("the force page's contract section:\n%s", page)
	}

	// Refused: two steps up at Scale 1 (one per Scale), Base Pay 110% and salvage 60% with Reputation 1, a dash, a missing name.
	for _, tc := range []struct {
		name string
		form url.Values
		want string
	}{
		{"over the cap", contractForm("1", map[string]string{"base_pay": "9"}), "at most 1 step above its offer"},
		{"Reputation", contractForm("1", map[string]string{"base_pay": "8", "salvage": "9"}), "need 2 Reputation"},
		{"a dash", contractForm("1", map[string]string{"command": "9"}), "Command has no step 9"},
		{"no name", func() url.Values { v := contractForm("1", nil); v.Set("name", " "); return v }(), "Give the contract's name."},
		{"Scale", contractForm("4", nil), "The Contract Scale is 1 to 3."},
	} {
		if code, msg := send("/api/hotspots/contract/sign", tc.form); code != http.StatusBadRequest || !strings.Contains(msg, tc.want) {
			t.Errorf("%s: %d %q", tc.name, code, msg)
		}
	}
	// Scale 2, Base Pay 110% with Reputation, and a sacrifice: Support down 2 steps (Straight/80%) for Salvage up 1 (60%). Transport is covered in full;
	// April's maintenance (1,000 SP) and Base Pay (1,100 SP) are paid.
	if code, msg := send("/api/hotspots/contract/sign", contractForm("2", map[string]string{"base_pay": "8", "support": "6", "salvage": "9"})); code != http.StatusNoContent {
		t.Fatalf("sign: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != 3100 || run.Scale != 2 {
		t.Errorf("after signing: %+v", run)
	}
	if code, msg := send("/api/hotspots/contract/sign", contractForm("1", nil)); code != http.StatusConflict || !strings.Contains(msg, "already under contract") {
		t.Errorf("a second contract: %d %q", code, msg)
	}
	// May and June: +100 each.
	for range 2 {
		if code, msg := send("/api/hotspots/month/next", nil); code != http.StatusNoContent {
			t.Fatalf("next month: %d %q", code, msg)
		}
	}
	if run := runNow(); run.Warchest != 3300 || run.Month != 3151*12+5 {
		t.Errorf("in June: %+v", run)
	}
	if code, msg := send("/api/hotspots/month/next", nil); code != http.StatusConflict || !strings.Contains(msg, "Operation Sundown's 3 months are over") {
		t.Errorf("past the contract's months: %d %q", code, msg)
	}
	if code, _ := send("/api/hotspots/contract/end", url.Values{"campaign": {"hotspots"}, "outcome": {"maybe"}}); code != http.StatusBadRequest {
		t.Errorf("an unknown outcome: %d", code)
	}
	if code, msg := send("/api/hotspots/contract/end", url.Values{"campaign": {"hotspots"}, "outcome": {"victory"}}); code != http.StatusNoContent {
		t.Fatalf("end: %d %q", code, msg)
	}
	if run := runNow(); run.Reputation != 2 {
		t.Errorf("a victory: Reputation %d", run.Reputation)
	}
	if code, _ := send("/api/hotspots/contract/end", url.Values{"campaign": {"hotspots"}, "outcome": {"victory"}}); code != http.StatusConflict {
		t.Errorf("ending with no contract: %d", code)
	}
	// Between contracts: July's maintenance at the last Contract Scale (1,000 SP), no Base Pay.
	if code, msg := send("/api/hotspots/month/next", nil); code != http.StatusNoContent {
		t.Fatalf("waiting a month: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != 2300 || run.Month != 3151*12+6 {
		t.Errorf("in July: %+v", run)
	}
	// A second contract, broken under the escape clause: −1 Reputation.
	if code, msg := send("/api/hotspots/contract/sign", contractForm("1", nil)); code != http.StatusNoContent {
		t.Fatalf("sign again: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != 2800 || run.Scale != 1 { // July's maintenance is paid: only its Base Pay (500 SP)
		t.Errorf("signing in a month already paid: %+v", run)
	}
	if code, msg := send("/api/hotspots/contract/end", url.Values{"campaign": {"hotspots"}, "outcome": {"broken"}, "escape": {"1"}}); code != http.StatusNoContent {
		t.Fatalf("break: %d %q", code, msg)
	}
	if run := runNow(); run.Reputation != 1 {
		t.Errorf("broken under the escape clause: Reputation %d", run.Reputation)
	}
	st, _ := store.HotSpots(ctx, pt, "hotspots")
	if len(st.Contracts) != 2 || st.Contracts[0].Outcome != storage.ContractBroken || st.Contracts[1].Outcome != storage.ContractVictory || st.Contracts[1].MonthsPaid != 3 ||
		st.Contracts[1].ReputationUsed != 1 || st.Contracts[1].Terms.Salvage != 9 {
		t.Errorf("the contracts: %+v", st.Contracts)
	}

	// The History has a Contract filter and the lines, the first contract's signing a rollback point.
	manage := html.UnescapeString(body(t, srv, "/classic/hotspots/1/manage/", cookie)) // the history is JSON in an attribute, its + escaped
	for _, want := range []string{
		`data-kind="contract"`,
		"Signed Operation Sundown with Federated Suns (Raid, 3 months, Scale 2): Base Pay 110%, Command Independent, Salvage 60%, Support Straight/80%, Transportation 100%. Negotiated 2 steps up: 1 with Reputation, 1 by sacrificing 2.",
		"April 3151: Base Pay +1,100 SP (Operation Sundown, month 1 of 3), maintenance −1,000 SP.",
		"May 3151: Base Pay +1,100 SP (Operation Sundown, month 2 of 3), maintenance −1,000 SP.",
		"Ended Operation Sundown in victory: Reputation +1 (now 2).",
		"July 3151: maintenance −1,000 SP, no contract.",
		"Broke Operation Sundown under the escape clause: Reputation −1 (now 1).",
	} {
		if !strings.Contains(manage, want) {
			t.Errorf("the history lacks %q", want)
		}
	}
	if strings.Contains(manage, `data-kind="keywords"`) {
		t.Error("a Hot Spots command has no Keywords filter")
	}
	if rw := body(t, srv, "/classic/refusalwar/", cookie); strings.Contains(rw, "hotspots-contract") {
		t.Error("a narrative campaign has no contracts")
	}
	// Rolling back to the first signing puts it back in force with April paid.
	cps, _ := store.Checkpoints(ctx, pt, "hotspots")
	var signed int
	for _, cp := range cps {
		if cp.Label == "Signed Operation Sundown" && (signed == 0 || cp.Seq < signed) {
			signed = cp.Seq
		}
	}
	if code, msg := send("/api/campaign/rollback", url.Values{"campaign": {"hotspots"}, "checkpoint": {strconv.Itoa(signed)}}); code != http.StatusNoContent {
		t.Fatalf("rollback: %d %q", code, msg)
	}
	if run := runNow(); run.Warchest != 3100 || run.Reputation != 1 || run.Month != 3151*12+3 {
		t.Errorf("rolled back: %+v", run)
	}
	if st, _ := store.HotSpots(ctx, pt, "hotspots"); len(st.Contracts) != 1 || st.Active() == nil || st.Active().MonthsPaid != 1 {
		t.Errorf("rolled back: %+v", st)
	}
	// A narrative campaign takes no contracts.
	post(t, srv, "/api/campaign/start", startWithUnits([]string{"BMKoshi_E"}, "Aiko", "Damon"), cookie, srv.URL)
	if code, _ := send("/api/hotspots/month/next", url.Values{"campaign": {"refusalwar"}}); code != http.StatusBadRequest {
		t.Errorf("a narrative campaign's month: %d", code)
	}
}

// Next month pays one month, the one it moves into: a new command that lets its first month pass without a contract pays only the next one's maintenance.
func TestNextMonthPaysOneMonth(t *testing.T) {
	srv, store := newTestServer(t)
	const seed = "henshintigers2027"
	cookie := post(t, srv, "/api/seed", url.Values{"seed": {seed}}, nil, "").Cookies()[0]
	post(t, srv, "/api/account", url.Values{"account": {"Arthur"}}, cookie, srv.URL)
	if r := post(t, srv, "/api/campaign/start", startCommand("standard", "Draconis Reach", "BMKoshi_E"), cookie, srv.URL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("start: %d", r.StatusCode)
	}
	for i, want := range []int{2500, 2000} {
		if r := post(t, srv, "/api/hotspots/month/next", url.Values{"campaign": {"hotspots"}}, cookie, srv.URL); r.StatusCode != http.StatusNoContent {
			t.Fatalf("next month: %d", r.StatusCode)
		}
		run, _, _ := store.Run(context.Background(), playthroughID(seed), "hotspots")
		if run.Warchest != want || run.Month != 3151*12+4+i {
			t.Errorf("month %d: %+v, want %d SP", i+1, run, want)
		}
	}
	if h := html.UnescapeString(body(t, srv, "/classic/hotspots/1/manage/", cookie)); strings.Contains(h, "April 3151: maintenance") || !strings.Contains(h, "May 3151: maintenance −500 SP, no contract.") {
		t.Error("only May's maintenance is paid")
	}
}
