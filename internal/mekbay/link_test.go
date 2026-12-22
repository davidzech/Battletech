package mekbay

import (
	"strings"
	"testing"
	"time"
)

func TestParseHangar(t *testing.T) {
	// A pasted link is reduced to the hangar: https://mekbay.com/?instance=<id>.
	for name, in := range map[string]string{
		"the link as MekBay gives it":    goodHangar,
		"surrounding space and capitals": "  " + strings.ToUpper(goodHangar[:8]) + goodHangar[8:] + " ",
		"no unit selection":              "https://mekbay.com/?instance=" + goodInstance,
		"a garbled unit selection":       "https://mekbay.com/?instance=" + goodInstance + "&sel=nope",
		"tracking and other parameters":  "https://mekbay.com/?utm_source=x&instance=" + goodInstance + "&operation=abc&tab=Sheet",
		"a fragment":                     "https://mekbay.com/?instance=" + goodInstance + "#top",
		"the www host":                   "https://www.mekbay.com/?instance=" + goodInstance,
		"MekBay's next release":          "https://next.mekbay.com/?instance=" + goodInstance,
		"a path":                         "https://mekbay.com/units/?instance=" + goodInstance,
		"friendly and enemy forces":      "https://mekbay.com/?instance=" + goodInstance + ",enemy:01a12f98-8a21-7d12-b43d-52bb70872376&sel=" + goodSel,
		"the enemy listed first":         "https://mekbay.com/?instance=enemy:01a12f98-8a21-7d12-b43d-52bb70872376," + goodInstance,
		"several enemies around ours":    "https://mekbay.com/?instance=enemy:01a12f98-8a21-7d12-b43d-52bb70872376, " + goodInstance + ",enemy:01a12f98-8a21-7d12-b43d-52bb70872377",
	} {
		h, err := ParseHangarLink(in)
		if err != nil || h.Instance != goodInstance || h.URL != goodHangarURL {
			t.Errorf("%s: parseHangar(%q) = %+v, %v; want %s", name, in, h, err, goodHangarURL)
		}
	}
	for name, bad := range map[string]string{
		"nothing":                  "",
		"not a url":                "not a url",
		"not https":                "http://mekbay.com/?instance=" + goodInstance,
		"another site":             "https://evil.example/?instance=" + goodInstance,
		"a lookalike host":         "https://mekbay.com.evil.example/?instance=" + goodInstance,
		"a user in the link":       "https://user@mekbay.com/?instance=" + goodInstance,
		"a port":                   "https://mekbay.com:8443/?instance=" + goodInstance,
		"no instance":              "https://mekbay.com/",
		"a bad instance":           "https://mekbay.com/?instance=nope",
		"only enemy forces":        "https://mekbay.com/?instance=enemy:" + goodInstance,
		"a bad first friendly one": "https://mekbay.com/?instance=nope," + goodInstance,
		"an operation link":        "https://mekbay.com/?operation=01a1e329-5a80-76bb-8f8c-5443d79bcd02",
	} {
		if h, err := ParseHangarLink(bad); err == nil {
			t.Errorf("%s: parseHangar(%q) should fail, got %+v", name, bad, h)
		}
	}
	if _, err := ParseHangarLink("https://mekbay.com/?operation=01a1e329-5a80-76bb-8f8c-5443d79bcd02"); err == nil || !strings.Contains(err.Error(), "operation link") {
		t.Errorf("an operation link should say so, got %v", err)
	}
}

// A link from MekBay's Share button carries the force itself: its units by catalog UUID, in groups, with any skills that aren't 4/5.
func TestSharedForceLink(t *testing.T) {
	const shared = "https://mekbay.com/?gs=cbt&units=%3Branger-lance%7E019f583e-e260-75d2-84ad-b6927336283b%2C019f583e-e423-78b0-b01b-732eb7b73965%2C019f583e-d318-7706-b844-36b049d5fc37&name=Enigma+Riptides&factionId=34"
	h, err := ParseHangarLink(shared)
	if err != nil || h.Instance != "" || h.Name != "Enigma Riptides" || !strings.HasPrefix(h.Units, ";ranger-lance~019f583e-e260") {
		t.Fatalf("the shared link: %+v %v", h, err)
	}
	data, err := ForceFromUnits(h.Units, h.Name, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	f, err := ParseForce(data)
	if err != nil || f.Name != "Enigma Riptides" || len(f.Units) != 3 {
		t.Fatalf("the force: %+v %v", f, err)
	}
	// Two groups, skills and a unit by name; an Alpha Strike force and an unknown unit are refused.
	data, err = ForceFromUnits("Alpha~019f583e-e260-75d2-84ad-b6927336283b:3:4|Bravo;x~BMGrizzly", "Two", time.Now())
	if f, _ = ParseForce(data); err != nil || len(f.Units) != 2 {
		t.Fatalf("two groups: %+v %v", f, err)
	}
	if _, err := ParseHangarLink("https://mekbay.com/?gs=as&units=BMGrizzly"); err == nil || !strings.Contains(err.Error(), "Alpha Strike") {
		t.Errorf("an Alpha Strike force: %v", err)
	}
	if _, err := ForceFromUnits("nope-nope", "", time.Now()); err == nil {
		t.Error("an unknown unit should be refused")
	}
}
