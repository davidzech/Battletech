package mekbay

import (
	"encoding/json"
	"testing"
)

func TestParseTagRef(t *testing.T) {
	const id = "e7aadf81-ca10-4108-a8d7-b71118e6558d"
	for _, in := range []string{
		"https://mekbay.com/?filters=_tags%3AOwned+Units&pt=" + id + "%3AOwned+Units&gs=cbt",
		"  " + id + ":Owned Units ",
		"pt=" + id + "%3AOwned+Units",
	} {
		r, err := ParseTagRef(in)
		if err != nil || r.PublicID != id || r.Name != "Owned Units" {
			t.Errorf("%q: %+v %v", in, r, err)
		}
	}
	r, err := ParseTagRef("https://mekbay.com/?filters=_tags%3AMine&pt=" + id + "%3AOther," + id + "%3AMine")
	if err != nil || r.Name != "Mine" {
		t.Errorf("filters pick the tag: %+v %v", r, err)
	}
	for _, in := range []string{"", "https://mekbay.com/?gs=cbt", "nonsense", "bad-id:Tag"} {
		if _, err := ParseTagRef(in); err == nil {
			t.Errorf("%q should be refused", in)
		}
	}
}

func TestParsePublicTags(t *testing.T) {
	raw := json.RawMessage(`{"action":"getPublicTagsResult","found":true,"tagNames":["Owned Units"],"timestamp":5,"tags":{"owned units":{"label":"Owned Units","units":{"u-1":{}},"chassis":{"Timber Wolf|BM|O":{"q":2},"Atlas|BM":{}}}}}`)
	l, ok, err := parsePublicTags(raw, TagRef{PublicID: "x", Name: "owned units"})
	if err != nil || !ok || l.Name != "Owned Units" || l.Chassis["Timber Wolf|BM|O"] != 2 || l.Chassis["Atlas|BM"] != 1 || l.Units["u-1"] != 1 {
		t.Errorf("%+v %v %v", l, ok, err)
	}
	if _, ok, _ := parsePublicTags(json.RawMessage(`{"found":false}`), TagRef{Name: "x"}); ok {
		t.Error("not found")
	}
}
