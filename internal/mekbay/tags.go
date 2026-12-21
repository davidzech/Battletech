package mekbay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// A MekBay player's tags are lists of units (by catalog UUID) and chassis (by MekBay's variant-group key, "Timber Wolf|BM|O") they own or like, with a
// quantity for each; one can be shared by its owner's public ID and the tag's name (MekBay's `pt` link parameter: tags.service.ts, public-tags.service.ts).
// The Hot Spots campaign reads one as the command's collection of miniatures.

// TagList is one public tag: its name as its owner wrote it, and the quantities of what it holds, by chassis key and by unit UUID.
type TagList struct {
	Name    string         `json:"name"`
	Chassis map[string]int `json:"chassis"`
	Units   map[string]int `json:"units"`
}

// TagRef names a public tag: its owner's public ID and its name.
type TagRef struct {
	PublicID string `json:"publicId"`
	Name     string `json:"name"`
}

// String is the tag as MekBay's pt parameter writes it, publicId:name.
func (r TagRef) String() string { return r.PublicID + ":" + r.Name }

var publicIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ParseTagRef reads a pasted MekBay link (its pt parameter, publicId:tag name, with the filters parameter naming the tag when pt holds several) or a bare
// "publicId:tag name".
func ParseTagRef(text string) (TagRef, error) {
	text = strings.TrimSpace(text)
	bad := errors.New("That isn't a MekBay link to a tag. In MekBay, filter by your tag, then copy the page's link.")
	if text == "" {
		return TagRef{}, bad
	}
	pt, filters := text, ""
	if strings.Contains(text, "?") || strings.Contains(text, "pt=") {
		q := text
		if i := strings.Index(q, "?"); i >= 0 {
			q = q[i+1:]
		}
		if i := strings.Index(q, "#"); i >= 0 {
			q = q[:i]
		}
		v, err := url.ParseQuery(q)
		if err != nil || v.Get("pt") == "" {
			return TagRef{}, bad
		}
		pt, filters = v.Get("pt"), v.Get("filters")
	}
	var refs []TagRef
	for _, part := range strings.Split(pt, ",") {
		id, name, ok := strings.Cut(part, ":")
		id, name = strings.TrimSpace(id), strings.TrimSpace(name)
		if ok && publicIDPattern.MatchString(id) && name != "" {
			refs = append(refs, TagRef{PublicID: strings.ToLower(id), Name: name})
		}
	}
	if len(refs) == 0 {
		return TagRef{}, bad
	}
	for _, r := range refs {
		if strings.Contains(strings.ToLower(filters), strings.ToLower(r.Name)) {
			return r, nil
		}
	}
	return refs[0], nil
}

// ReadPublicTag reads a public tag anonymously. ok is false when its owner has no such tag.
func (c *Client) ReadPublicTag(ctx context.Context, ref TagRef) (TagList, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	s, err := Dial(ctx, c.url(), NewID())
	if err != nil {
		return TagList{}, false, err
	}
	defer s.Close()
	raw, err := s.Call(ctx, map[string]any{"action": "getPublicTags", "uuid": s.uuid, "publicId": ref.PublicID, "tagNames": []string{ref.Name}})
	if err != nil {
		return TagList{}, false, err
	}
	return parsePublicTags(raw, ref)
}

// parsePublicTags reads getPublicTags' reply: found, the tag names as their owner wrote them, and tags by lowercase name.
func parsePublicTags(raw json.RawMessage, ref TagRef) (TagList, bool, error) {
	var reply struct {
		Found    bool     `json:"found"`
		TagNames []string `json:"tagNames"`
		Tags     map[string]struct {
			Label string                    `json:"label"`
			Units map[string]map[string]int `json:"units"`
			// Chassis is read the same way as Units.
			Chassis map[string]map[string]int `json:"chassis"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return TagList{}, false, fmt.Errorf("could not read MekBay's reply: %w", err)
	}
	if !reply.Found {
		return TagList{}, false, nil
	}
	entry, ok := reply.Tags[strings.ToLower(ref.Name)]
	if !ok {
		return TagList{}, false, nil
	}
	out := TagList{Name: entry.Label, Chassis: map[string]int{}, Units: map[string]int{}}
	if out.Name == "" {
		out.Name = ref.Name
	}
	qty := func(m map[string]int) int {
		if m["q"] > 1 {
			return m["q"]
		}
		return 1
	}
	for k, v := range entry.Units {
		out.Units[k] = qty(v)
	}
	for k, v := range entry.Chassis {
		out.Chassis[k] = qty(v)
	}
	return out, true, nil
}
