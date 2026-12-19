//go:build ignore

// gen_starmap builds starmap.json from the Sarna Unified Cartography Kit (SUCKit), the spreadsheet of BattleTech's star systems, their coordinates and
// who held them in each of its eras, that sarna-maps ships (https://github.com/sarna-net/sarna-maps, data/). Run it with go generate ./internal/starmap
// (it downloads the kit) or go run gen_starmap.go -src <the .xlsx>.
//
// The output keeps, for each system, its name, other names, coordinates, Sarna article, its size if it is a cluster, and its owner only in the eras where
// it changes: [era index, owner, region], and a fourth element, the key of the era it was last charted in, for an owner carried forward over the kit's empty
// cells (see build). An owner is a faction's ID from the Factions sheet, two IDs joined by "/" for a disputed system, or "" where the
// kit has nothing (or the system is undiscovered or uninhabited, "U", or apocryphal, "X": from the HBS game): the map leaves those out. The kit's markers are tidied: a hidden world ("CS(H)") is
// its faction's, and a disputed one written "D(DC|WB)" or with its parenthesis unclosed reads as "D(DC/WB)".
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const kitURL = "https://github.com/sarna-net/sarna-maps/raw/main/data/Sarna%20Unified%20Cartography%20Kit%20(Official).xlsx"

func main() {
	src := flag.String("src", "", "the SUCKit .xlsx (downloaded from sarna-maps when empty)")
	out := flag.String("out", "starmap.json", "the file to write")
	flag.Parse()
	data, err := readKit(*src)
	if err != nil {
		log.Fatal(err)
	}
	book, err := openBook(data)
	if err != nil {
		log.Fatal(err)
	}
	m, err := build(book)
	if err != nil {
		log.Fatal(err)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, buf.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("%s: SUCKit %s, %d eras, %d factions, %d systems, %d bytes", *out, m.Version, len(m.Eras), len(m.Factions), len(m.Systems), buf.Len())
}

func readKit(src string) ([]byte, error) {
	if src != "" {
		return os.ReadFile(src)
	}
	resp, err := http.Get(kitURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", kitURL, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// The output, as starmap.go reads it.
type starMap struct {
	Version  string    `json:"version"`
	Eras     []era     `json:"eras"`
	Factions []faction `json:"factions"`
	Systems  []system  `json:"systems"`
}

type era struct {
	Key  string `json:"key"`
	Year int    `json:"year"`
	Name string `json:"name"`
}

type faction struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Link  string `json:"link,omitempty"`
}

type system struct {
	Name   string    `json:"n"`
	Alt    string    `json:"a,omitempty"`
	X      float64   `json:"x"`
	Y      float64   `json:"y"`
	Link   string    `json:"l,omitempty"`
	Size   []float64 `json:"s,omitempty"`
	Owners [][]any   `json:"o"`
}

const sarnaWiki = "https://www.sarna.net/wiki/"

func build(b *workbook) (*starMap, error) {
	about, err := b.sheet("About")
	if err != nil {
		return nil, err
	}
	m := &starMap{}
	version := regexp.MustCompile(`^\d{4}\.\d{2}\.\d{2}$`)
	for _, r := range about {
		if len(r) > 0 && version.MatchString(strings.TrimSpace(r[0])) {
			m.Version = strings.TrimSpace(r[0]) // the changelog's newest line comes first
			break
		}
	}

	// Eras: the Systems sheet's era columns (from column I), named from the column descriptions' sheet.
	desc, err := b.sheet("Systems Sheet Description")
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, r := range desc { // a year in some column, then its name in the next filled one
		for i, c := range r {
			if k := eraKey(c); k != "" {
				for _, n := range r[i+1:] {
					if n = strings.TrimSpace(n); n != "" {
						names[k] = n
						break
					}
				}
				break
			}
		}
	}
	rows, err := b.sheet("Systems")
	if err != nil {
		return nil, err
	}
	head := -1
	for i, r := range rows {
		if len(r) > 1 && r[0] == "systemID" {
			head = i
			break
		}
	}
	if head < 0 {
		return nil, fmt.Errorf("Systems: no header row")
	}
	const firstEra = 8
	for _, c := range rows[head][firstEra:] {
		k := eraKey(c)
		if k == "" {
			break
		}
		y, err := strconv.Atoi(strings.TrimRight(k, "abcdefgh"))
		if err != nil {
			return nil, fmt.Errorf("Systems: era column %q", c)
		}
		m.Eras = append(m.Eras, era{Key: k, Year: y, Name: names[k]})
	}

	frows, err := b.sheet("Factions")
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	ends := map[string]int{} // a faction's last year, when the kit gives one
	for _, r := range frows {
		if len(r) < 3 || r[0] == "factionID" || strings.TrimSpace(r[0]) == "" {
			continue
		}
		f := faction{ID: strings.TrimSpace(r[0]), Name: strings.TrimSpace(r[1]), Color: strings.ToUpper(strings.TrimSpace(r[2]))}
		if len(r) > 5 {
			f.Link = strings.TrimPrefix(strings.TrimSpace(r[5]), sarnaWiki)
		}
		if f.ID == apocryphal {
			continue
		}
		if f.Color == "" {
			f.Color = noColor // the kit gives a few short-lived factions none
		}
		if !regexp.MustCompile(`^#[0-9A-F]{6}$`).MatchString(f.Color) {
			return nil, fmt.Errorf("faction %s: colour %q", f.ID, f.Color)
		}
		known[f.ID] = true
		if len(r) > 4 {
			if end, err := strconv.ParseFloat(strings.TrimSpace(r[4]), 64); err == nil {
				ends[f.ID] = int(end)
			}
		}
		m.Factions = append(m.Factions, f)
	}

	unknown := map[string]int{}
	for _, r := range rows[head+1:] {
		if len(r) < firstEra || strings.TrimSpace(r[1]) == "" {
			continue
		}
		x, errX := strconv.ParseFloat(strings.TrimSpace(r[3]), 64)
		y, errY := strconv.ParseFloat(strings.TrimSpace(r[4]), 64)
		if errX != nil || errY != nil {
			return nil, fmt.Errorf("system %s: coordinates %q, %q", r[1], r[3], r[4])
		}
		s := system{Name: strings.TrimSpace(r[1]), Alt: strings.TrimSpace(r[2]), X: round2(x), Y: round2(y), Link: strings.TrimPrefix(strings.TrimSpace(r[6]), sarnaWiki)}
		if size := strings.Split(strings.TrimSpace(r[5]), "|"); len(size) == 3 && strings.TrimSpace(r[5]) != "1|1|0" {
			for _, v := range size {
				f, err := strconv.ParseFloat(v, 64)
				if err != nil {
					return nil, fmt.Errorf("system %s: size %q", s.Name, r[5])
				}
				s.Size = append(s.Size, round2(f))
			}
		}
		prev := "\x00"
		last, lastRegion, lastEra := "", "", -1 // the last owner the kit charted, while it may be carried forward
		for i := range m.Eras {
			raw := ""
			if firstEra+i < len(r) {
				raw = strings.TrimSpace(r[firstEra+i])
			}
			owner, region := parseOwner(raw)
			for id := range strings.SplitSeq(owner, "/") {
				if id != "" && !known[id] {
					unknown[id]++
					owner = ""
				}
			}
			// An empty cell after a charted owner keeps that owner, marked with the era it was last charted in (the kit has no later maps of the Clan
			// homeworlds or the deep Periphery; MekHQ's data and other maps hold the last known state the same way), but not past the faction's end.
			// "U" and "X" are the kit's own word, not a gap: they stop the carrying.
			charted := ""
			switch {
			case raw == "" && last != "" && alive(last, m.Eras[i].Year, ends):
				owner, region, charted = last, lastRegion, m.Eras[lastEra].Key
			case owner != "":
				last, lastRegion, lastEra = owner, region, i
			default:
				last = ""
			}
			if key := owner + "|" + region + "|" + charted; key != prev {
				o := []any{i, owner, region}
				if charted != "" {
					o = append(o, charted)
				}
				s.Owners = append(s.Owners, o)
				prev = key
			}
		}
		m.Systems = append(m.Systems, s)
	}
	if len(unknown) > 0 {
		log.Printf("owners not in the Factions sheet, left out: %v", unknown)
	}
	return m, nil
}

// eraKey is an era column's key: "3025.0" is "3025", "3050a" stays.
func eraKey(c string) string {
	c = strings.TrimSpace(c)
	if !regexp.MustCompile(`^\d{4}(\.0)?[a-h]?$`).MatchString(c) {
		return ""
	}
	return strings.Replace(c, ".0", "", 1)
}

// alive says whether every faction of an owner ("DC" or "DC/FS") still exists in a year.
func alive(owner string, year int, ends map[string]int) bool {
	for id := range strings.SplitSeq(owner, "/") {
		if end := ends[id]; end != 0 && year > end {
			return false
		}
	}
	return true
}

// apocryphal marks the systems of the HBS BattleTech game, which the kit's own export leaves off the map; so does this one.
const apocryphal = "X"

// noColor is the colour of a faction the kit gives none.
const noColor = "#9A978B"

var disputed = regexp.MustCompile(`^D\(([^)]*)\)?$`)

// parseOwner reads one cell of the Systems sheet: "LC|Tamar Pact|Tamar Domains" is LC, region "Tamar Pact|Tamar Domains"; "D(DC/FS)" is "DC/FS"; "U"
// (undiscovered or uninhabited), X (apocryphal) and an empty cell are "".
func parseOwner(raw string) (owner, region string) {
	if raw == "" {
		return "", ""
	}
	if m := disputed.FindStringSubmatch(raw); m != nil {
		ids := strings.FieldsFunc(m[1], func(r rune) bool { return r == '/' || r == '|' })
		for i := range ids {
			ids[i] = strings.TrimSpace(ids[i])
		}
		return strings.Join(ids, "/"), ""
	}
	parts := strings.Split(raw, "|")
	owner = strings.TrimSpace(parts[0])
	if i := strings.Index(owner, "("); i > 0 { // CS(H): a hidden world; I(X): an apocryphal one
		if owner[i:] == "("+apocryphal+")" {
			return "", ""
		}
		owner = owner[:i]
	}
	if owner == "U" || owner == apocryphal {
		return "", ""
	}
	var rest []string
	for _, p := range parts[1:] {
		if p = strings.TrimSpace(p); p != "" {
			rest = append(rest, p)
		}
	}
	return owner, strings.Join(rest, "|")
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// A workbook: an .xlsx read with the standard library, its sheets by name.
type workbook struct {
	files   map[string]*zip.File
	strings []string
	sheets  map[string]string // name → part path
}

func openBook(data []byte) (*workbook, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	b := &workbook{files: map[string]*zip.File{}, sheets: map[string]string{}}
	for _, f := range z.File {
		b.files[f.Name] = f
	}
	if _, ok := b.files["xl/sharedStrings.xml"]; ok {
		var sst struct {
			SI []struct {
				Inner []byte `xml:",innerxml"`
			} `xml:"si"`
		}
		if err := b.decode("xl/sharedStrings.xml", &sst); err != nil {
			return nil, err
		}
		for _, si := range sst.SI {
			b.strings = append(b.strings, texts(si.Inner))
		}
	}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := b.decode("xl/workbook.xml", &wb); err != nil {
		return nil, err
	}
	var rels struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := b.decode("xl/_rels/workbook.xml.rels", &rels); err != nil {
		return nil, err
	}
	targets := map[string]string{}
	for _, r := range rels.Rel {
		t := strings.TrimPrefix(r.Target, "/")
		if !strings.HasPrefix(t, "xl/") {
			t = "xl/" + t
		}
		targets[r.ID] = t
	}
	for _, s := range wb.Sheets {
		b.sheets[s.Name] = targets[s.ID]
	}
	return b, nil
}

func (b *workbook) decode(name string, v any) error {
	f, ok := b.files[name]
	if !ok {
		return fmt.Errorf("%s: not in the workbook", name)
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	return xml.NewDecoder(r).Decode(v)
}

// texts joins the text of every <t> in a shared or inline string (rich text splits it into runs).
func texts(inner []byte) string {
	d := xml.NewDecoder(bytes.NewReader(inner))
	var sb strings.Builder
	in := false
	for {
		tok, err := d.Token()
		if err != nil {
			return sb.String()
		}
		switch t := tok.(type) {
		case xml.StartElement:
			in = t.Name.Local == "t"
		case xml.EndElement:
			in = false
		case xml.CharData:
			if in {
				sb.Write(t)
			}
		}
	}
}

// sheet returns a sheet's rows, each cell's text at its column's index (missing cells empty).
func (b *workbook) sheet(name string) ([][]string, error) {
	part, ok := b.sheets[name]
	if !ok {
		return nil, fmt.Errorf("no sheet %q", name)
	}
	var ws struct {
		Rows []struct {
			Cells []struct {
				Ref    string `xml:"r,attr"`
				Type   string `xml:"t,attr"`
				Value  string `xml:"v"`
				Inline struct {
					Inner []byte `xml:",innerxml"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := b.decode(part, &ws); err != nil {
		return nil, err
	}
	var out [][]string
	for _, row := range ws.Rows {
		var cells []string
		for _, c := range row.Cells {
			col := column(c.Ref)
			for len(cells) <= col {
				cells = append(cells, "")
			}
			switch c.Type {
			case "s":
				i, err := strconv.Atoi(c.Value)
				if err == nil && i < len(b.strings) {
					cells[col] = b.strings[i]
				}
			case "inlineStr":
				cells[col] = texts(c.Inline.Inner)
			default:
				cells[col] = c.Value
			}
		}
		out = append(out, cells)
	}
	return out, nil
}

// column is a cell reference's 0-based column: "C12" is 2.
func column(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		n = n*26 + int(r-'A'+1)
	}
	return n - 1
}
