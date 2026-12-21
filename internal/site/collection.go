package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/davidzech/Battletech/internal/catalog"
	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/owned"
	"github.com/davidzech/Battletech/internal/storage"
)

// A Hot Spots command can play with the miniatures it owns: a shared MekBay tag (mekbay.ParseTagRef) is its collection, and a unit one of the random
// tables rolls that isn't in it is replaced by one that is (owned.Collection.Replace). The list is read fresh from MekBay (kept a few minutes), falling back
// on the last one read when MekBay can't be reached; a replacement is stored the first time it is made, so a month's market doesn't change when the
// collection does. A change to the tag made in the game takes effect the next month.

// collectionTTL is how long a list read from MekBay is used before it is read again.
const collectionTTL = 5 * time.Minute

type collectionCache struct {
	mu   sync.Mutex
	list map[string]cachedList
}

type cachedList struct {
	at   time.Time
	list mekbay.TagList
}

// readCollection reads a tag's list: from MekBay when what is kept is older than collectionTTL, the copy stored for the command when MekBay can't be
// reached. ok is false when there is no list to use.
func (s *Server) readCollection(ctx context.Context, playthroughID, campaign string, row storage.Collection, source string) (mekbay.TagList, bool) {
	if source == "" {
		return mekbay.TagList{}, false
	}
	s.collections.mu.Lock()
	if c, ok := s.collections.list[source]; ok && time.Since(c.at) < collectionTTL {
		s.collections.mu.Unlock()
		return c.list, true
	}
	s.collections.mu.Unlock()
	ref, err := mekbay.ParseTagRef(source)
	if err == nil {
		var list mekbay.TagList
		var found bool
		if list, found, err = s.mekbay.ReadPublicTag(ctx, ref); err == nil && found {
			s.collections.mu.Lock()
			if s.collections.list == nil {
				s.collections.list = map[string]cachedList{}
			}
			s.collections.list[source] = cachedList{at: time.Now(), list: list}
			s.collections.mu.Unlock()
			if b, merr := json.Marshal(list); merr == nil && (row.CacheSource != source || row.Cache != string(b)) {
				if serr := s.store.SaveCollectionCache(ctx, playthroughID, campaign, source, string(b)); serr != nil {
					log.Printf("keep the collection: %v", serr)
				}
			}
			return list, true
		}
		if err == nil {
			err = errors.New("the tag is gone")
		}
	}
	log.Printf("read the collection %s: %v", source, err)
	if row.CacheSource == source && row.Cache != "" {
		var list mekbay.TagList
		if json.Unmarshal([]byte(row.Cache), &list) == nil {
			return list, true
		}
	}
	return mekbay.TagList{}, false
}

// swapper makes a command's replacements for a month, remembering them.
type swapper struct {
	owned   *owned.Collection
	pref    owned.Preference
	seed    string
	stored  map[string]string
	fresh   []storage.Swap
	missing bool // a collection is set, but couldn't be read and nothing was stored for what was asked
}

// Swap answers the unit to offer in place of what a table rolled, and the unit it replaces ("" when it is offered as rolled).
func (w *swapper) Swap(place string, offer int, original string) (unit, replaces string) {
	if w == nil {
		return original, ""
	}
	key := storage.SwapKey(place, offer, original)
	if u, ok := w.stored[key]; ok {
		if u == original {
			return original, ""
		}
		return u, original
	}
	if w.owned.Empty() {
		w.missing = w.missing || w.owned == nil
		return original, ""
	}
	orig, ok := catalog.ByName(original)
	if !ok {
		return original, ""
	}
	m, ok := w.owned.Replace(orig, w.pref, hashSeed(w.seed, key))
	if !ok {
		return original, ""
	}
	w.stored[key] = m.Unit.Name
	w.fresh = append(w.fresh, storage.Swap{Place: place, Offer: offer, Original: original, Unit: m.Unit.Name})
	if m.Unit.Name == original {
		return original, ""
	}
	return m.Unit.Name, original
}

// scrapOwnPlace is where a Scrapyard wreck drawn from the collection is kept (a book's roll replaced is kept under "scrap").
const scrapOwnPlace = "scrap-own"

// Scrap answers the unit of the month's Scrapyard wreck. A command with a collection flips a coin (50/50, seeded): heads the book's table as it rolled it,
// replaced like any other roll if it isn't owned; tails a unit drawn at random from the collection in the weight class the book's 2D6 gave (owned.Draw: only
// units that fight). own says it was drawn from the collection, and replaces the book's unit it stands in for, if it was replaced.
func (w *swapper) Scrap(book, class string, seed uint64) (unit, replaces string, own bool) {
	if w == nil {
		return book, "", false
	}
	if u, ok := w.stored[storage.SwapKey(scrapOwnPlace, 0, book)]; ok {
		return u, "", true
	}
	if _, ok := w.stored[storage.SwapKey("scrap", 0, book)]; !ok && !w.owned.Empty() && hashSeed(w.seed, "scrap-coin")&1 == 1 {
		if u, ok := w.owned.Draw(class, w.pref, seed); ok {
			key := storage.SwapKey(scrapOwnPlace, 0, book)
			w.stored[key] = u.Name
			w.fresh = append(w.fresh, storage.Swap{Place: scrapOwnPlace, Offer: 0, Original: book, Unit: u.Name})
			return u.Name, "", true
		}
	}
	unit, replaces = w.Swap("scrap", 0, book)
	return unit, replaces, false
}

func hashSeed(parts ...string) uint64 {
	var h uint64 = 14695981039346656037
	for _, p := range parts {
		for i := 0; i < len(p); i++ {
			h = (h ^ uint64(p[i])) * 1099511628211
		}
		h = (h ^ 0xff) * 1099511628211
	}
	return h
}

// marketSwapper is the swapper for a command's month: the replacements already made, and the collection to make the rest from (nil when the command has
// none, so nothing is replaced). Call saveSwaps once the market has been built with it.
func (s *Server) marketSwapper(ctx context.Context, playthroughID string, c *content.Campaign, run storage.CampaignRun, month int) *swapper {
	row, err := s.store.Collection(ctx, playthroughID, c.Key)
	if err != nil {
		log.Printf("read the collection setting: %v", err)
		return nil
	}
	source := row.For(month)
	if source == "" {
		return nil
	}
	stored, err := s.store.Swaps(ctx, playthroughID, c.Key, month)
	if err != nil {
		log.Printf("read the replacements: %v", err)
		return nil
	}
	w := &swapper{stored: stored, seed: fmt.Sprintf("%s/%s/%d", playthroughID, c.Key, month)}
	if list, ok := s.readCollection(ctx, playthroughID, c.Key, row, source); ok {
		w.owned = owned.FromTag(list)
		w.pref = owned.Preference{Available: catalog.Available(run.Faction, c.AvailabilityEra)}
	}
	return w
}

// saveSwaps stores the replacements a swapper made.
func (s *Server) saveSwaps(ctx context.Context, playthroughID string, c *content.Campaign, month int, w *swapper) {
	if w == nil || len(w.fresh) == 0 {
		return
	}
	if err := s.store.SaveSwaps(ctx, playthroughID, c.Key, month, w.fresh); err != nil {
		log.Printf("keep the replacements: %v", err)
	}
	w.fresh = nil
}

// collectionView is a command's collection as its pages show it.
type collectionView struct {
	Link   string `json:"link"`            // the tag as it is in force this month ("" for none)
	Name   string `json:"name,omitempty"`  // its name
	Count  int    `json:"count,omitempty"` // miniatures in it
	Next   string `json:"next,omitempty"`  // the tag from next month, when a change is waiting
	Change bool   `json:"change,omitempty"`
}

// setCollection is POST /api/hotspots/collection: the command's collection (link: a MekBay link or "publicId:tag"; empty for none), from next month.
func (s *Server) setCollection(w http.ResponseWriter, r *http.Request) {
	pt, c, run, ok := s.hotSpotsRequest(w, r)
	if !ok {
		return
	}
	source, err := s.collectionSource(r.Context(), r.PostFormValue("link"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	month := run.Month
	if month == 0 {
		month = c.StartMonth
	}
	if err := s.store.SetCollection(r.Context(), pt.ID, c.Key, source, month+1, month); err != nil {
		http.Error(w, "could not save the collection", http.StatusInternalServerError)
		return
	}
	line := "Cleared the collection of miniatures; it applies from " + content.MonthLabel(month+1) + "."
	if source != "" {
		line = "Set the collection of miniatures to " + collectionName(source) + "; it applies from " + content.MonthLabel(month+1) + "."
	}
	s.logHistory(r, pt.ID, c.Key, storage.HistoryCorrections, 0, line)
	w.WriteHeader(http.StatusNoContent)
}

// collectionSource checks a pasted link: it must be a MekBay tag that exists and holds something. It answers the tag as it is stored ("" for none).
func (s *Server) collectionSource(ctx context.Context, link string) (string, error) {
	if strings.TrimSpace(link) == "" {
		return "", nil
	}
	ref, err := mekbay.ParseTagRef(link)
	if err != nil {
		return "", err
	}
	list, found, err := s.mekbay.ReadPublicTag(ctx, ref)
	switch {
	case err != nil:
		return "", errors.New("Could not reach MekBay to read the tag. Try again in a moment.")
	case !found:
		return "", errors.New("MekBay has no shared tag by that name for that player. Share the tag from MekBay's tag menu, then paste the page's link.")
	case len(list.Chassis)+len(list.Units) == 0:
		return "", errors.New("That tag holds no units yet.")
	}
	return ref.String(), nil
}

func collectionName(source string) string {
	if _, name, ok := strings.Cut(source, ":"); ok {
		return "“" + name + "”"
	}
	return source
}

// CollectionJSON is the command's collection for its pages' scripts ("" when it has none to show).
func (p Page) CollectionJSON() string {
	if p.Campaign == nil || !p.Campaign.HotSpots() || p.CollectionState == nil {
		return ""
	}
	month := p.Run.Month
	if month == 0 {
		month = p.Campaign.StartMonth
	}
	row := *p.CollectionState
	v := collectionView{Link: row.For(month)}
	if v.Link != "" {
		_, v.Name, _ = strings.Cut(v.Link, ":")
	}
	if row.Since > month && row.Source != row.Prev {
		v.Next, v.Change = row.Source, true
	}
	b, _ := json.Marshal(v)
	return string(b)
}
