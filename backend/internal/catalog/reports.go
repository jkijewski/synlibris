package catalog

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

// What the reports need of the library (SRCH-060, SRCH-090): one row per
// item with the copies a status filter picks. The reports package adds up
// these rows; the catalogue keeps its tables to itself (ADR 0005).

// ReportItem is one item for the reports.
type ReportItem struct {
	ID       string
	Media    string
	Title    string
	Year     int
	Language string
	Genres   []string
	Makers   []string
	HasCover bool
	HasCode  bool // an ISBN, ISSN, EAN or UPC
	AddedAt  string
	Copies   []ReportCopy
}

// ReportCopy is one copy of a report item.
type ReportCopy struct {
	Status     string
	LocationID string
	Location   string
	Value      *float64
}

// main roles name an item's makers (author, artist, director …)
var makerRoles = map[string]bool{"author": true, "artist": true, "director": true, "composer": true, "creator": true}

// codeKinds are the identifiers a "missing ISBN/EAN" report looks for.
var codeKinds = map[string]bool{"isbn13": true, "isbn10": true, "issn": true, "ean": true, "upc": true}

// ReportItems lists the live items that have a copy matching the status
// filter (as the library list: "" = owned, current, in_library … all), with
// only those copies, in title order. media is a type, "family:<name>" or "".
func (s *Service) ReportItems(ctx context.Context, a identity.Actor, status, media string) ([]ReportItem, error) {
	return s.reportItems(ctx, status, media, false)
}

func (s *Service) reportItems(ctx context.Context, status, media string, anyCopy bool) ([]ReportItem, error) {
	cond, cargs, err := statusCond(status)
	if err != nil {
		return nil, err
	}
	if anyCopy {
		cond, cargs = "c.deleted_at IS NULL", nil
	}
	// copies first: they decide which items are in
	rows, err := s.DB.R.QueryContext(ctx, `SELECT c.item_id, c.status, COALESCE(c.location_id,''), COALESCE(l.name,''), c.current_value
		FROM catalog_copy c LEFT JOIN catalog_location l ON l.id=c.location_id WHERE `+cond+` ORDER BY c.created_at, c.id`, cargs...)
	if err != nil {
		return nil, err
	}
	copies := map[string][]ReportCopy{}
	for rows.Next() {
		var id string
		var c ReportCopy
		if err := rows.Scan(&id, &c.Status, &c.LocationID, &c.Location, &c.Value); err != nil {
			rows.Close()
			return nil, err
		}
		copies[id] = append(copies[id], c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	types := mediaTypes(media)
	rows, err = s.DB.R.QueryContext(ctx, `SELECT id, media_type, title, COALESCE(published_year,0), COALESCE(TRIM(language),''), cover_path IS NOT NULL, extra, created_at
		FROM catalog_item WHERE deleted_at IS NULL ORDER BY title_sort, id`)
	if err != nil {
		return nil, err
	}
	var out []ReportItem
	pos := map[string]int{}
	for rows.Next() {
		var it ReportItem
		var extra string
		if err := rows.Scan(&it.ID, &it.Media, &it.Title, &it.Year, &it.Language, &it.HasCover, &extra, &it.AddedAt); err != nil {
			rows.Close()
			return nil, err
		}
		cs, ok := copies[it.ID]
		if !ok && !(anyCopy && status == "all") {
			continue
		}
		if types != nil && !types[it.Media] {
			continue
		}
		it.Copies = cs
		var ex struct {
			Genres []string `json:"genres"`
		}
		_ = json.Unmarshal([]byte(extra), &ex)
		for _, g := range ex.Genres {
			if g = strings.Join(strings.Fields(g), " "); g != "" {
				it.Genres = append(it.Genres, g)
			}
		}
		pos[it.ID] = len(out)
		out = append(out, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.DB.R.QueryContext(ctx, `SELECT item_id, kind FROM catalog_identifier`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, kind string
		if err := rows.Scan(&id, &kind); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := pos[id]; ok && codeKinds[kind] {
			out[i].HasCode = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.DB.R.QueryContext(ctx, `SELECT c.item_id, c.role, p.name FROM catalog_contributor c JOIN catalog_person p ON p.id=c.person_id ORDER BY c.item_id, c.position`)
	if err != nil {
		return nil, err
	}
	first := map[string]string{}
	for rows.Next() {
		var id, role, name string
		if err := rows.Scan(&id, &role, &name); err != nil {
			rows.Close()
			return nil, err
		}
		i, ok := pos[id]
		if !ok {
			continue
		}
		if makerRoles[role] {
			out[i].Makers = append(out[i].Makers, name)
		} else if _, seen := first[id]; !seen {
			first[id] = name
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for id, name := range first { // nobody in a main role: the first person
		if i := pos[id]; len(out[i].Makers) == 0 {
			out[i].Makers = []string{name}
		}
	}
	return out, nil
}

// mediaTypes is the set of types a media filter means; nil = every type.
func mediaTypes(media string) map[string]bool {
	if media == "" {
		return nil
	}
	set := map[string]bool{}
	if fam, ok := strings.CutPrefix(media, "family:"); ok {
		for _, t := range mediatype.Of(mediatype.Family(fam)) {
			set[t] = true
		}
		return set
	}
	set[media] = true
	return set
}

// Missing lists what a report item lacks: cover, code, year, genre.
func (it ReportItem) Missing() []string {
	var m []string
	if !it.HasCover {
		m = append(m, "cover")
	}
	if !it.HasCode {
		m = append(m, "code")
	}
	if it.Year == 0 {
		m = append(m, "year")
	}
	if len(it.Genres) == 0 {
		m = append(m, "genre")
	}
	return m
}

// GenreKey and PersonKey group spellings that differ only in case, accents
// and spaces, as the series do.
func GenreKey(s string) string  { return foldLabel(s) }
func PersonKey(s string) string { return foldLabel(s) }

// reportMatches lists the items a report link (genre, person, missing)
// points at, whatever their copies; the list's own filters do the rest.
func (s *Service) reportMatches(ctx context.Context, q ListQuery) ([]string, error) {
	all, err := s.reportItems(ctx, "all", "", true)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, it := range all {
		if q.Genre != "" {
			if q.Genre == "none" {
				if len(it.Genres) > 0 {
					continue
				}
			} else if !containsKey(it.Genres, GenreKey(q.Genre), GenreKey) {
				continue
			}
		}
		if q.Person != "" && !containsKey(it.Makers, PersonKey(q.Person), PersonKey) {
			continue
		}
		if q.Missing != "" && !containsKey(it.Missing(), q.Missing, func(s string) string { return s }) {
			continue
		}
		ids = append(ids, it.ID)
	}
	sort.Strings(ids)
	return ids, nil
}

func containsKey(vals []string, key string, f func(string) string) bool {
	for _, v := range vals {
		if f(v) == key {
			return true
		}
	}
	return false
}

// MediaOf returns the media type of each of the items (deleted ones too).
func (s *Service) MediaOf(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	ph, args := placeholders(ids)
	rows, err := s.DB.R.QueryContext(ctx, `SELECT id, media_type FROM catalog_item WHERE id IN (`+ph+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, m string
		if err := rows.Scan(&id, &m); err != nil {
			return nil, err
		}
		out[id] = m
	}
	return out, rows.Err()
}
