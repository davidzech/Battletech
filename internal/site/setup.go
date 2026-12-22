package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/davidzech/Battletech/internal/content"
	"github.com/davidzech/Battletech/internal/format"
	"github.com/davidzech/Battletech/internal/mekbay"
	"github.com/davidzech/Battletech/internal/pilot"
	"github.com/davidzech/Battletech/internal/storage"
)

// parseAccountName validates the account's name: whatever the player likes to call their account.
func parseAccountName(raw string) (string, error) { return pilot.ParseName(raw, "account") }

// setAccount saves the account's name for the visitor's playthrough.
func (s *Server) setAccount(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	seed := currentSeed(r)
	if seed == "" {
		http.Error(w, "Choose a seed first.", http.StatusBadRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	name, err := parseAccountName(r.PostFormValue("account"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id := playthroughID(seed)
	// Naming the account makes it, when it is new: the same check as choosing the seed (a cookie set by hand must not get round it).
	_, found, err := s.store.Playthrough(r.Context(), id)
	if err != nil {
		http.Error(w, "could not load playthrough", http.StatusInternalServerError)
		return
	}
	if msg := newSeedProblem(seed); !found && msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	if _, err := s.store.EnsurePlaythrough(r.Context(), id); err != nil {
		http.Error(w, "could not save account", http.StatusInternalServerError)
		return
	}
	if err := s.store.SetAccountName(r.Context(), id, name); err != nil {
		http.Error(w, "could not save account", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// startCampaign starts one of the campaigns for the visitor's playthrough, with that campaign's own hangar (kept in the database) and
// its starting named pilots (see parseStartingPilots), all together. Posting again for a campaign that is already
// started is refused with 409.
func (s *Server) startCampaign(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	seed := currentSeed(r)
	if seed == "" {
		http.Error(w, "Choose a seed first.", http.StatusBadRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	c, ok := s.lib.Campaign(r.PostFormValue("campaign"))
	if !ok {
		http.Error(w, "unknown campaign", http.StatusNotFound)
		return
	}
	id := playthroughID(seed)
	pt, found, err := s.store.Playthrough(r.Context(), id)
	if err != nil {
		http.Error(w, "could not load playthrough", http.StatusInternalServerError)
		return
	}
	if !found || !pt.Configured() {
		http.Error(w, "Name your account first.", http.StatusBadRequest)
		return
	}
	// The starting hangar is either built from mechs picked on the site (repeated `unit` fields) or copied from a MekBay link (`hangar`).
	units, err := parseStartingUnits(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var source mekbay.Hangar
	if units == nil {
		if source, err = mekbay.ParseHangarLink(r.PostFormValue("hangar")); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	// A new force of the campaign: the player's first takes the campaign's slug as its key, another slug~<id> (Store.NewRunKey).
	key, err := s.store.NewRunKey(r.Context(), id, c.Slug)
	if err != nil {
		http.Error(w, "could not load campaign", http.StatusInternalServerError)
		return
	}
	c = c.ForRun(key, "")
	forceName, err := content.ParseForceName(r.PostFormValue("force_name"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	players, err := parseStartingPlayers(r.PostFormValue("players"), c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// A Hot Spots command starts as the book's standard command or as a Veteran Command (content.Campaign.ForStart), in a region, of a faction.
	collection := ""
	start := storage.RunStart{Players: players, ForceName: forceName}
	if c.HotSpots() {
		if c, err = hotSpotsStart(r, c, &start.Standing); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := hotSpotsStartSystem(r, c, &start.Standing); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		start.Reputation = c.StartingReputation
		if c.IsImport {
			if c, err = importStart(r, c, &start); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		// The collection of miniatures it plays with, a MekBay tag (optional): checked before anything is made.
		if collection, err = s.collectionSource(r.Context(), r.PostFormValue("collection")); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	pilots, err := parseStartingPilots(r, c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// The hangar must meet the campaign's starting conditions (enough mechs, within the starting BV).
	var hangar []byte
	if units != nil {
		if check := checkStartingHangar(mekbay.DraftHangar(units), c); !check.OK {
			http.Error(w, strings.Join(check.Problems, " "), http.StatusBadRequest)
			return
		}
		if hangar, err = buildHangar(forceName, units); err != nil {
			log.Printf("build the starting hangar for %s: %v", c.Key, err)
			http.Error(w, "could not build the starting hangar", http.StatusInternalServerError)
			return
		}
	} else {
		data, h, err := s.readLinkData(r.Context(), source)
		if err != nil && source.Units != "" {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		} else if err != nil {
			log.Printf("read hangar to start %s: %v", c.Key, err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if check := checkStartingHangar(h, c); !check.OK {
			http.Error(w, strings.Join(check.Problems, " "), http.StatusBadRequest)
			return
		}
		if hangar, err = importHangar(data); err != nil {
			log.Printf("import the hangar to start %s: %v", c.Key, err)
			http.Error(w, "could not read the hangar from that link", http.StatusBadGateway)
			return
		}
	}
	start.Hangar, start.Pilots, start.Warchest = hangar, pilots, c.StartingWarchest
	err = s.store.StartRunWith(r.Context(), id, c.Key, start)
	if errors.Is(err, storage.ErrAlreadyStarted) { // another start took the same key meanwhile: this force takes the next
		if key, err = s.store.NewRunKey(r.Context(), id, c.Slug); err == nil {
			c = c.ForRun(key, "")
			err = s.store.StartRunWith(r.Context(), id, c.Key, start)
		}
	}
	if err != nil {
		http.Error(w, "could not start the campaign", http.StatusInternalServerError)
		return
	}
	if collection != "" {
		if err := s.store.SetCollection(r.Context(), id, c.Key, collection, 0, 0); err != nil {
			log.Printf("keep the collection of %s: %v", c.Key, err)
		}
	}
	// Logged before the starting checkpoint is recorded, so rolling back to it keeps this line.
	names := make([]string, 0, len(pilots))
	for _, p := range pilots {
		names = append(names, p.Name)
	}
	line := fmt.Sprintf("Started the campaign as %s, with the named pilots %s and a warchest of %s SP.", forceName, strings.Join(names, " and "), format.Commas(c.StartingWarchest))
	if c.HotSpots() {
		as := "the command"
		if c.IsVeteran {
			as = "the Veteran Command"
		}
		when := ""
		if start.Month > 0 {
			when = " in " + content.MonthLabel(start.Month) + ","
		}
		at := ""
		if start.System != "" {
			at = " at " + c.SystemLabel(start.System)
		}
		crew := "" // an imported command may have no named pilots
		if len(names) > 0 {
			crew = "the named pilots " + joinNames(names) + " and "
		}
		verb := "Started"
		if c.IsImport {
			verb = "Imported"
		}
		line = fmt.Sprintf("%s %s %s (%s)%s in the %s%s at Scale %d, Reputation %d, with %sa warchest of %s SP.", verb, as, forceName, content.FactionLabel(start.Faction), at, start.Location, when, start.Scale, start.Reputation, crew, format.Commas(c.StartingWarchest))
		if len(start.Contracts) > 0 {
			var done []string
			for _, ct := range start.Contracts {
				done = append(done, ct.Name)
			}
			line += " Hot spots already done: " + joinNames(done) + "."
		}
		if !start.MechCommander {
			line += " It plays with Battlefield Support Points, converted to BV."
		}
		if start.Handicap {
			line += " It plays with the handicap rule."
		}
		if start.TrackingJumps {
			line += " It tracks jumps."
		}
		if collection != "" {
			line += " It plays with its own miniatures: " + collectionName(collection) + "."
		}
	}
	s.logHistory(r, id, c.Key, storage.HistoryCampaign, c.StartingWarchest, line)
	// The first checkpoint: the campaign as it starts, which aborting the first mission rolls back to.
	s.recordCheckpoint(r.Context(), id, c.Key, startCheckpointLabel)
	// The new force's page, which the start wizard goes to.
	if run, ok, err := s.store.Run(r.Context(), id, c.Key); err == nil && ok {
		w.Header().Set("Location", c.Home()+run.RunID+"/")
	}
	w.WriteHeader(http.StatusNoContent)
}

// parseStartingPlayers reads how many players the campaign is played with: a whole number within the campaign's range (a campaign that allows only one
// count needs none sent). The count is only the Deploy wizard's default, which can be changed for each deploy.
func parseStartingPlayers(raw string, c *content.Campaign) (int, error) {
	lo, hi := playerRange(c)
	if lo == hi {
		return lo, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("Choose how many players, from %d to %d.", lo, hi)
	}
	return n, nil
}

// hotSpotsStart reads how a Hot Spots command starts: as which kind of command (content.StartStandard, StartVeteran or StartImport, `command`), in which region and of
// which faction, filling in its standing (Scale, region, faction and the campaign's start month). It answers the campaign as that command starts it: its
// starting figures the kind's, its purchases its faction's (content.Campaign.ForFaction).
func hotSpotsStart(r *http.Request, c *content.Campaign, st *storage.Standing) (*content.Campaign, error) {
	c, ok := c.ForStart(r.FormValue("command"))
	if !ok {
		return nil, errors.New("Choose a new command, a Veteran Command or an existing force to import.")
	}
	region := r.FormValue("region")
	if len(c.StartRegions) == 1 && region == "" {
		region = c.StartRegions[0]
	}
	if st.Location, ok = c.StartRegion(region); !ok {
		return nil, errors.New("Choose where the command starts: " + strings.Join(c.StartRegions, " or ") + ".")
	}
	// Its faction, whose units its purchases offer: any of the campaign's (the wizard offers the starting region's first), or Custom (every unit of the era).
	if st.Faction, ok = parseFaction(r.FormValue("faction"), c); !ok {
		return nil, errors.New("Choose your command's faction, or Custom.")
	}
	st.Scale, st.Month = c.StartingScale, c.StartMonth
	// The optional handicap rule, when the campaign offers it.
	if on := r.FormValue("handicap") == "1"; on && !c.HandicapOption {
		return nil, errors.New("This campaign has no handicap rule.")
	} else {
		st.Handicap = on
	}
	// 'Mech Commander unless it opts into Battlefield Support Points (bsp=1), when the campaign offers it.
	st.MechCommander = true
	if r.FormValue("bsp") == "1" {
		if !c.BSPOption {
			return nil, errors.New("This campaign plays 'Mech Commander only.")
		}
		st.MechCommander, c = false, c.WithBSP()
	}
	return c.ForFaction(st.Faction).WithMechCommander(st.MechCommander), nil
}

// hotSpotsStartSystem reads where a Hot Spots command starts (after hotSpotsStart, which set its region): the hiring hall, one of its region's start systems
// sent as its star map name, and the optional Tracking Jumps rule. The start wizard's unit check doesn't need it.
func hotSpotsStartSystem(r *http.Request, c *content.Campaign, st *storage.Standing) error {
	// The hiring hall it starts at, one of its region's start systems (sent as its star map name), and the optional Tracking Jumps rule.
	if c.TrackingJumps() {
		sys, ok := c.StartSystem(st.Location, r.FormValue("system"))
		if !ok {
			return errors.New("Choose the hiring hall your command starts at.")
		}
		st.System, st.TrackingJumps = sys.System, r.FormValue("jumps") == "1"
	} else if r.FormValue("jumps") == "1" {
		return errors.New("This campaign doesn't track jumps.")
	}
	return nil
}

// joinNames lists names as prose: "A", "A and B", "A, B and C".
func joinNames(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// readLinkData reads the force a MekBay hangar link points at, once: its saved data, and the hangar it reads as.
func (s *Server) readLinkData(ctx context.Context, link mekbay.Hangar) (json.RawMessage, mekbay.HangarForce, error) {
	var data json.RawMessage
	var err error
	if link.Units != "" { // a shared link: the force is in it, nothing to read from MekBay
		data, err = mekbay.ForceFromUnits(link.Units, link.Name, time.Now())
	} else {
		data, err = s.mekbay.ReadForce(ctx, link.Instance)
	}
	if err != nil {
		return nil, mekbay.HangarForce{}, err
	}
	h, err := mekbay.ParseForce(data)
	return data, h, err
}

// readLink reads the force a MekBay hangar link points at as a hangar, for the start wizard's check.
func (s *Server) readLink(ctx context.Context, link mekbay.Hangar) (mekbay.HangarForce, error) {
	_, h, err := s.readLinkData(ctx, link)
	return h, err
}

// importHangar makes the campaign's hangar from a force read from a link: a clean copy of it (mekbay.CleanForce), every unit pristine with an unnamed 4/5 crew,
// under an ID of its own. The player's force in MekBay is never written to.
func importHangar(data []byte) ([]byte, error) {
	var force map[string]any
	if err := json.Unmarshal(data, &force); err != nil {
		return nil, err
	}
	clean, err := mekbay.CleanForce(force, mekbay.NewID(), time.Now())
	if err != nil {
		return nil, err
	}
	return json.Marshal(clean)
}

// setSeed validates a chosen seed and stores it in a cookie. The reply says whether that seed's
// account is already named, so the page knows whether to ask for its name. Nothing is recorded
// until it is (setAccount): a seed alone is not worth a row.
func (s *Server) setSeed(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	seed := r.PostFormValue("seed")
	if !validSeed(seed) {
		http.Error(w, "A seed is 8 to 32 lowercase letters and digits.", http.StatusBadRequest)
		return
	}
	if !s.limitSeeds(w, r, seed) {
		return
	}
	pt, found, err := s.store.Playthrough(r.Context(), playthroughID(seed))
	if err != nil {
		http.Error(w, "could not load playthrough", http.StatusInternalServerError)
		return
	}
	// A seed no account has yet would start a new one: it must be long enough not to be guessed. An existing account's shorter seed still signs in.
	if msg := newSeedProblem(seed); !found && msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	// Adding an account keeps the one in use, and its Discord link. Changing the seed replaces it: a seed linked to Discord changed for another, so the link
	// follows (unless another Discord user has that seed) and the old one is forgotten.
	if old := currentSeed(r); old != "" && old != seed && r.PostFormValue("add") == "" {
		if _, err := s.store.MoveDiscordLink(r.Context(), old, seed); err != nil {
			log.Printf("move the Discord link: %v", err)
		}
		setSeeds(w, r, seed, nil, []string{old})
	} else {
		setSeedCookie(w, r, seed)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"configured": pt.Configured()})
}
