package lookup

import (
	"encoding/xml"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

// marcRecord is a minimal MARC 21 record shared by BN (JSON) and DNB (MARCXML).
type marcRecord struct {
	Control map[string]string
	Fields  []marcField
}

type marcField struct {
	Tag  string
	Ind2 string
	Subs [][2]string // code, value
}

func (f marcField) sub(code string) string {
	for _, s := range f.Subs {
		if s[0] == code {
			return s[1]
		}
	}
	return ""
}

func (f marcField) subs(codes string) []string {
	var out []string
	for _, s := range f.Subs {
		if strings.Contains(codes, s[0]) {
			out = append(out, s[1])
		}
	}
	return out
}

func (r marcRecord) fields(tag string) []marcField {
	var out []marcField
	for _, f := range r.Fields {
		if f.Tag == tag {
			out = append(out, f)
		}
	}
	return out
}

func (r marcRecord) first(tag string) (marcField, bool) {
	fs := r.fields(tag)
	if len(fs) == 0 {
		return marcField{}, false
	}
	return fs[0], true
}

// marcRoles maps relator terms and codes to SynLibris roles.
func marcRole(f marcField) string {
	e := strings.ToLower(f.sub("e") + " " + f.sub("4"))
	switch {
	case strings.Contains(e, "wydaw") || strings.Contains(e, "pbl") || strings.Contains(e, "publisher") || strings.Contains(e, "verlag"):
		return "publisher" // the publisher as a corporate entry, not a person
	case strings.Contains(e, "wstęp") || strings.Contains(e, "aui") || strings.Contains(e, "introduction") || strings.Contains(e, "vorwort") || strings.Contains(e, "einleitung") || strings.Contains(e, "préf"):
		return "introduction"
	case strings.Contains(e, "tł") || strings.Contains(e, "trl") || strings.Contains(e, "übers") || strings.Contains(e, "transl") || strings.Contains(e, "trad"):
		return "translator"
	case strings.Contains(e, "il") && !strings.Contains(e, "film"):
		return "illustrator"
	case strings.Contains(e, "red") || strings.Contains(e, "edt") || strings.Contains(e, "hrsg") || strings.Contains(e, "edit"):
		return "editor"
	case strings.Contains(e, "prf") || strings.Contains(e, "wyk"):
		return "performer"
	case strings.Contains(e, "drt") || strings.Contains(e, "reż"):
		return "director"
	}
	return "author"
}

// toRecord extracts the fields SynLibris uses from a MARC 21 record.
func (r marcRecord) toRecord(source string) Record {
	rec := Record{Source: source, Identifiers: map[string]string{}}
	rec.MediaType = r.mediaType()
	if f, ok := r.first("245"); ok {
		parts := []string{trimPunct(f.sub("a"))}
		for _, p := range f.subs("np") {
			if p = trimPunct(strings.Trim(trimPunct(p), "()")); p != "" {
				parts = append(parts, p)
			}
		}
		rec.Title = nonSorting(strings.Join(parts, ". "))
		rec.Subtitle = nonSorting(trimPunct(f.sub("b")))
	}
	for _, tag := range []string{"100", "110", "700", "710"} {
		for _, f := range r.fields(tag) {
			if f.sub("t") != "" { // analytic entry (a work inside the book)
				continue
			}
			n := personName(f.sub("a"))
			if n == "" {
				continue
			}
			p := Person{Name: n, Role: marcRole(f)}
			if p.Role == "publisher" {
				continue
			}
			dup := false
			for _, q := range rec.People {
				if q.Name == p.Name {
					dup = true
				}
			}
			if !dup {
				rec.People = append(rec.People, p)
			}
		}
	}
	for _, tag := range []string{"264", "260"} {
		for _, f := range r.fields(tag) {
			if tag == "264" && f.Ind2 != "1" {
				continue
			}
			if rec.Publisher == "" {
				rec.Publisher = trimPunct(f.sub("b"))
				rec.Place = trimPunct(strings.Trim(f.sub("a"), "[]"))
			}
			if rec.Year == 0 {
				rec.Year = firstYear(f.sub("c"))
			}
		}
	}
	if rec.Year == 0 {
		if d := r.Control["008"]; len(d) >= 11 {
			rec.Year = firstYear(d[7:11])
		}
	}
	if d := r.Control["008"]; len(d) >= 38 {
		rec.Language = normLang(d[35:38])
	}
	if d := r.Control["008"]; len(d) >= 18 && rec.Country == "" {
		rec.Country = marcCountry(d[15:18])
	}
	if f, ok := r.first("041"); ok && rec.Language == "" {
		rec.Language = normLang(f.sub("a"))
	}
	if f, ok := r.first("250"); ok {
		rec.Edition = trimPunct(f.sub("a"))
	}
	if f, ok := r.first("300"); ok {
		rec.Pages = firstPages(f.sub("a"))
		rec.Dimensions = trimPunct(f.sub("c"))
		rec.Illustrations = trimPunct(f.sub("b"))
	}
	if f, ok := r.first("041"); ok && f.sub("h") != "" {
		rec.OriginalLanguage = normLang(f.sub("h"))
		if rec.OriginalLanguage == "" {
			rec.OriginalLanguage = f.sub("h")
		}
	}
	for tag, scheme := range map[string]string{"080": "UDC", "082": "DDC"} {
		for _, f := range r.fields(tag) {
			if a := trimPunct(f.sub("a")); a != "" {
				rec.Classification = append(rec.Classification, scheme+" "+a)
			}
		}
	}
	slices.Sort(rec.Classification)
	if f, ok := r.first("521"); ok {
		rec.Audience = trimPunct(f.sub("a"))
	}
	for _, tag := range []string{"500", "504"} {
		for _, f := range r.fields(tag) {
			if a := strings.TrimSpace(f.sub("a")); a != "" && len(rec.Notes) < 10 {
				rec.Notes = append(rec.Notes, a)
			}
		}
	}
	for _, f := range r.fields("505") {
		rec.Contents = append(rec.Contents, marcContents(f)...)
	}
	if len(rec.Contents) > 200 {
		rec.Contents = rec.Contents[:200]
	}
	for _, tag := range []string{"490", "830", "440"} {
		if f, ok := r.first(tag); ok && rec.Series == "" {
			rec.Series = trimPunct(f.sub("a"))
			rec.SeriesNumber = trimPunct(f.sub("v"))
		}
	}
	if f, ok := r.first("240"); ok {
		rec.OriginalTitle = trimPunct(f.sub("a"))
	}
	var bindings, prices []string
	for _, f := range r.fields("020") {
		if c := trimPunct(f.sub("c")); c != "" {
			prices = append(prices, c)
		}
		if c, ok := Normalize(f.sub("a")); ok && c.ISBN13 != "" {
			rec.Identifiers["isbn13"] = c.ISBN13
		}
		if b := marcBinding(f.sub("q")); b != "" {
			bindings = append(bindings, b)
		}
	}
	if len(bindings) == 1 { // several ISBNs with different bindings: unknown which copy
		rec.Binding = bindings[0]
	}
	if len(prices) == 1 {
		rec.Price = prices[0]
	}
	for _, f := range r.fields("650") {
		if s := trimPunct(f.sub("a")); s != "" && len(rec.Subjects) < 10 && !slices.Contains(rec.Subjects, s) {
			rec.Subjects = append(rec.Subjects, s)
		}
	}
	for _, f := range r.fields("655") {
		if s := trimPunct(f.sub("a")); s != "" && len(rec.Genres) < 10 && !slices.Contains(rec.Genres, s) && !carrierTerm(s) {
			rec.Genres = append(rec.Genres, s)
		}
	}
	if fam := rec.Family(); fam == mediatype.Music || fam == mediatype.Film {
		r.soundAndVideo(&rec)
	}
	return rec
}

// mediaType reads the type of material from the leader (06: a/t text, j/i
// sound recording, g video), the physical description (007) and the extent
// (300 $a, 338): "1 płyta CD", "1 CD", "1 disque compact", "1 płyta
// gramofonowa", "1 Schallplatte", "1 dysk optyczny (DVD)", "Blu-ray",
// "1 kaseta wideo (VHS)". "" when the record does not say.
func (r marcRecord) mediaType() string {
	leader := r.Control["leader"]
	kind := byte(0)
	if len(leader) > 6 {
		kind = leader[6]
	}
	phys := strings.ToLower(r.Control["007"])
	var ext []string
	for _, tag := range []string{"300", "338", "340", "347", "538"} {
		for _, f := range r.fields(tag) {
			ext = append(ext, strings.ToLower(strings.Join(f.subs("abc"), " ")))
		}
	}
	text := strings.Join(ext, " ")
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(text, w) {
				return true
			}
		}
		return false
	}
	switch {
	case kind == 'j' || kind == 'i' || strings.HasPrefix(phys, "s"):
		switch {
		case strings.HasPrefix(phys, "ss") || has("kaset", "cassette", "kassette", "musikkassette"):
			return "cassette"
		case has("gramofon", "winyl", "vinyl", "schallplatte", "microsillon", " lp", "33 obr", "33 rpm", "33 1/3", "45 obr", "45 rpm", "30 cm", "25 cm", "17 cm") && !has("cd", "compact"):
			return "vinyl"
		}
		return "cd"
	case kind == 'g' || strings.HasPrefix(phys, "v"):
		switch {
		case has("blu-ray", "blu ray", "bluray", "bd-"):
			return "bluray"
		case strings.HasPrefix(phys, "vf") || has("vhs", "kaseta wideo", "videokassette", "vidéocassette", "videocassette"):
			return "vhs"
		case has("vcd", "video cd", "videocd"):
			return "vcd"
		}
		return "dvd"
	case kind == 'a' || kind == 't':
		return "book"
	}
	return ""
}

// carrierTerm: genre/form headings that name the carrier, not a genre
// (DNB's "CD" in 655 with gnd-carrier).
func carrierTerm(s string) bool {
	switch strings.ToLower(s) {
	case "cd", "dvd", "blu-ray", "blu-ray-disc", "schallplatte", "lp", "vhs", "videokassette", "tonträger", "bildtonträger":
		return true
	}
	return false
}

var (
	reMinutes = regexp.MustCompile(`(?i)\(?(?:ca\.?\s*)?(\d{1,3})\s*(?:min|minut)`)
	reHMS     = regexp.MustCompile(`\b(\d{1,2}):(\d{2}):(\d{2})\b`)
)

// soundAndVideo reads what records and films add: the publisher's
// catalogue number (028 $a; BN stores it instead of the barcode), the
// carrier as described (300 $a), the playing time (300 $a "(62 min)", 306,
// 008/18-20 for video), the languages of the sound track (041 $a) and the
// subtitles (041 $j), and the language note (546).
func (r marcRecord) soundAndVideo(rec *Record) {
	if f, ok := r.first("028"); ok {
		if a := strings.TrimSpace(f.sub("a")); a != "" {
			rec.Identifiers["catalogue_no"] = a
		}
		if rec.Publisher == "" {
			rec.Publisher = trimPunct(f.sub("b"))
		}
	}
	if f, ok := r.first("300"); ok {
		a := trimPunct(f.sub("a"))
		rec.Format = a
		rec.Pages = 0
		if m := reMinutes.FindStringSubmatch(a); m != nil {
			rec.Runtime, _ = strconv.Atoi(m[1])
		}
	}
	if f, ok := r.first("306"); ok && rec.Runtime == 0 {
		if m := reHMS.FindStringSubmatch(f.sub("a")); m != nil {
			h, _ := strconv.Atoi(m[1])
			mi, _ := strconv.Atoi(m[2])
			rec.Runtime = h*60 + mi
		} else if a := f.sub("a"); len(a) == 6 && allDigits(a) {
			h, _ := strconv.Atoi(a[:2])
			mi, _ := strconv.Atoi(a[2:4])
			rec.Runtime = h*60 + mi
		}
	}
	if d := r.Control["008"]; rec.Runtime == 0 && rec.MediaType != "" && rec.Family() == mediatype.Film && len(d) >= 21 && allDigits(d[18:21]) {
		rec.Runtime, _ = strconv.Atoi(d[18:21])
	}
	if f, ok := r.first("041"); ok && rec.Family() == mediatype.Film {
		for _, sf := range f.Subs {
			l := normLang(sf[1])
			if l == "" {
				continue
			}
			switch sf[0] {
			case "a", "d":
				if !slices.Contains(rec.AudioLanguages, l) {
					rec.AudioLanguages = append(rec.AudioLanguages, l)
				}
			case "j":
				if !slices.Contains(rec.SubtitleLanguages, l) {
					rec.SubtitleLanguages = append(rec.SubtitleLanguages, l)
				}
			}
		}
	}
	for _, f := range r.fields("546") {
		if a := strings.TrimSpace(f.sub("a")); a != "" && len(rec.Notes) < 10 {
			rec.Notes = append(rec.Notes, a)
		}
	}
}

// parseMARCXML reads MARC 21 XML records (DNB SRU).
func parseMARCXML(b []byte) ([]marcRecord, error) {
	type sub struct {
		Code  string `xml:"code,attr"`
		Value string `xml:",chardata"`
	}
	type df struct {
		Tag  string `xml:"tag,attr"`
		Ind2 string `xml:"ind2,attr"`
		Subs []sub  `xml:"subfield"`
	}
	type cf struct {
		Tag   string `xml:"tag,attr"`
		Value string `xml:",chardata"`
	}
	type rec struct {
		Leader  string `xml:"leader"`
		Control []cf   `xml:"controlfield"`
		Data    []df   `xml:"datafield"`
	}
	dec := xml.NewDecoder(strings.NewReader(string(b)))
	dec.Strict = false
	var out []marcRecord
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "record" || (se.Name.Space != "http://www.loc.gov/MARC21/slim" && se.Name.Space != "") {
			continue
		}
		var r rec
		if err := dec.DecodeElement(&r, &se); err != nil {
			return nil, err
		}
		if len(r.Data) == 0 {
			continue
		}
		m := marcRecord{Control: map[string]string{"leader": r.Leader}}
		for _, c := range r.Control {
			m.Control[c.Tag] = c.Value
		}
		for _, d := range r.Data {
			f := marcField{Tag: d.Tag, Ind2: d.Ind2}
			for _, s := range d.Subs {
				f.Subs = append(f.Subs, [2]string{s.Code, s.Value})
			}
			m.Fields = append(m.Fields, f)
		}
		out = append(out, m)
	}
	return out, nil
}

// marcBinding reads the binding from an ISBN qualifier (020 $q), e.g. BN's
// "(oprawa twarda)", DNB's "(Pb.)", BnF's "(br.)".
func marcBinding(q string) string {
	q = strings.ToLower(q)
	switch {
	case q == "":
		return ""
	case strings.Contains(q, "twarda") || strings.Contains(q, "hardback") || strings.Contains(q, "hardcover") || strings.Contains(q, "gb.") || strings.Contains(q, "geb.") || strings.Contains(q, "rel."):
		return "hardback"
	case strings.Contains(q, "miękka") || strings.Contains(q, "broszura") || strings.Contains(q, "paperback") || strings.Contains(q, "pbk") || strings.Contains(q, "kart.") || strings.Contains(q, "br."):
		return "paperback"
	case strings.Contains(q, "spiral"):
		return "spiral"
	}
	return ""
}

// marcContents reads a contents note (505): either one $a ("A -- B -- C")
// or $t titles with their $r statements of responsibility.
func marcContents(f marcField) []string {
	var out []string
	if a := f.sub("a"); a != "" {
		for p := range strings.SplitSeq(a, " -- ") {
			if p = trimPunct(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	for _, s := range f.Subs {
		switch s[0] {
		case "t":
			if t := trimPunct(s[1]); t != "" {
				out = append(out, t)
			}
		case "r":
			if r := trimPunct(s[1]); r != "" && len(out) > 0 {
				out[len(out)-1] += " / " + r
			}
		}
	}
	return out
}

// nonSorting removes non-sorting marks: "<<Der>> Vorleser" (Alma, Aleph) and
// the C1 control characters U+0098/U+009C -> "Der Vorleser".
func nonSorting(s string) string {
	return strings.NewReplacer("<<", "", ">>", "", "\u0098", "", "\u009c", "").Replace(s)
}
