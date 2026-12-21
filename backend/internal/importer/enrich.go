package importer

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/mediatype"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Enrich is the "import_enrich" job: one lookup per imported item, through
// the normal provider chain with its cache, rate limits and daily budgets
// (IMP-070). Missing fields and details are filled in; a value differing only
// in national letters takes the catalogue spelling (IMP-090); a cover is
// queued when the item has none. Other differences are left as imported.
func (s *Service) Enrich(ctx context.Context, payload json.RawMessage) error {
	var p struct {
		BatchID string `json:"batch_id"`
		ItemID  string `json:"item_id"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return nil
	}
	var state, owner string
	if err := s.DB.R.QueryRowContext(ctx, `SELECT state, created_by FROM import_batch WHERE id=?`, p.BatchID).Scan(&state, &owner); err != nil {
		return nil // batch gone
	}
	if state != "running" {
		return nil
	}
	a := identity.Actor{UserID: owner, Role: identity.RoleOwner, Name: "Import"}
	it, err := s.Catalog.Get(ctx, a, p.ItemID)
	if err != nil || it.DeletedAt != "" {
		return s.mark(ctx, p.BatchID, p.ItemID, "not_found", true)
	}
	code := ""
	for _, id := range it.Identifiers {
		if id.Kind == "isbn13" || id.Kind == "ean" || id.Kind == "issn" || id.Kind == "upc" {
			code = id.Value
			break
		}
	}
	if code == "" {
		// a bad ISBN from the file: look for the edition by title and author (IMP-080)
		ex := map[string]any{}
		_ = json.Unmarshal(it.Extra, &ex)
		prob, _ := ex["import_problem"].(string)
		raw, _ := ex["import_isbn"].(string)
		switch {
		case raw != "" && (prob == "mistyped" || prob == "unreadable"):
		case raw == "" && prob == "" && mediatype.FamilyOf(it.MediaType) == mediatype.Book && !hasCode(it):
			// no ISBN in the file at all (Lubimyczytać's exports often have
			// none): the edition by title and author (IMP-050, IMP-080)
			prob = "missing"
		default:
			return s.mark(ctx, p.BatchID, p.ItemID, "no_code", true)
		}
		r, err := s.repair(ctx, it, raw, prob)
		if errors.Is(err, postpone{}) {
			return s.mark(ctx, p.BatchID, p.ItemID, "postponed", false)
		}
		if err != nil {
			return err
		}
		if err := s.saveRepair(ctx, p.BatchID, p.ItemID, r); err != nil {
			return err
		}
		if r.Outcome != "repaired" {
			return s.mark(ctx, p.BatchID, p.ItemID, "bad_isbn", true)
		}
		if it, err = s.applyRepair(ctx, a, it, ex, r); err != nil {
			return err
		}
		code = r.ISBN
	}
	res, err := s.Lookup.Lookup(ctx, code)
	if err != nil {
		return err
	}
	if res.Candidate == nil {
		for _, at := range res.Attempts {
			switch at.Result {
			case "skipped_budget", "paused", "error", "timeout", "offline":
				// try again on Resume, when the source is back (cache keeps the rest)
				return s.mark(ctx, p.BatchID, p.ItemID, "postponed", false)
			}
		}
		// no catalogue knows this ISBN: perhaps it is a wrong one (IMP-080)
		if normISBN(code) != "" {
			r, err := s.repair(ctx, it, code, "unknown")
			if errors.Is(err, postpone{}) {
				return s.mark(ctx, p.BatchID, p.ItemID, "postponed", false)
			}
			if err != nil {
				return err
			}
			if r.Outcome == "proposed" || len(r.Candidates) > 0 {
				if err := s.saveRepair(ctx, p.BatchID, p.ItemID, r); err != nil {
					return err
				}
			}
		}
		return s.mark(ctx, p.BatchID, p.ItemID, "not_found", true)
	}
	if otherBook(it, res.Candidate.Record) {
		// the ISBN is another book's: fill nothing from it, report it (IMP-080)
		r, err := s.repair(ctx, it, code, "other_book")
		if errors.Is(err, postpone{}) {
			return s.mark(ctx, p.BatchID, p.ItemID, "postponed", false)
		}
		if err != nil {
			return err
		}
		r.CatalogueTitle = fullTitle(res.Candidate.Record)
		if who := peopleOf(res.Candidate.Record); who != "" {
			r.CatalogueTitle += " / " + who
		}
		if err := s.saveRepair(ctx, p.BatchID, p.ItemID, r); err != nil {
			return err
		}
		return s.mark(ctx, p.BatchID, p.ItemID, "bad_isbn", true)
	}
	c := res.Candidate
	patch, changed := fill(it, c)
	if changed {
		// an edit meanwhile fails the version check; the job is retried
		if _, err := s.Catalog.Update(ctx, a, it.ID, it.Version, patch); err != nil {
			return err
		}
	}
	if !it.HasCover && len(res.CoverURLs) > 0 {
		urls := res.CoverURLs
		if len(urls) > 10 {
			urls = urls[:10]
		}
		if err := s.Jobs.Enqueue(ctx, "fetch_cover", map[string]any{"item_id": it.ID, "urls": urls}); err != nil {
			return err
		}
	}
	src := c.Source
	if src == "" {
		src = c.FieldSources["title"] // merged from several sources: the title's
	}
	return s.mark(ctx, p.BatchID, p.ItemID, "found:"+src, true)
}

// applyRepair gives the item the ISBN found for its bad one; the item had
// no ISBN, so this only fills a missing field (IMP-080). The ISBN as
// imported stays on the Details page.
func (s *Service) applyRepair(ctx context.Context, a identity.Actor, it *catalog.Item, ex map[string]any, r *Repair) (*catalog.Item, error) {
	ids := append([]catalog.Identifier(nil), it.Identifiers...)
	c, _ := lookup.Normalize(r.ISBN)
	ids = append(ids, catalog.Identifier{Kind: "isbn13", Value: c.ISBN13})
	if c.ISBN10 != "" {
		ids = append(ids, catalog.Identifier{Kind: "isbn10", Value: c.ISBN10})
	}
	delete(ex, "import_problem")
	ex["import_isbn_repaired"] = map[string]string{"from": r.Imported, "to": c.ISBN13, "source": r.Source, "how": r.How}
	b, _ := json.Marshal(ex)
	raw := json.RawMessage(b)
	if _, err := s.Catalog.Update(ctx, a, it.ID, it.Version, catalog.ItemPatch{Identifiers: &ids, Extra: &raw}); err != nil {
		return nil, err
	}
	return s.Catalog.Get(ctx, a, it.ID)
}

func (s *Service) mark(ctx context.Context, batch, item, result string, done bool) error {
	var at any
	if done {
		at = storage.Now(s.Clock.Now())
	}
	if _, err := s.DB.W.ExecContext(ctx, `UPDATE import_item SET result=?, enriched_at=? WHERE batch_id=? AND item_id=? AND created=1`, result, at, batch, item); err != nil {
		return err
	}
	var left int
	if err := s.DB.W.QueryRowContext(ctx, `SELECT COUNT(*) FROM import_item WHERE batch_id=? AND created=1 AND enriched_at IS NULL AND COALESCE(result,'')<>'postponed'`, batch).Scan(&left); err != nil {
		return err
	}
	if left == 0 {
		_, err := s.DB.W.ExecContext(ctx, `UPDATE import_batch SET state='done' WHERE id=? AND state='running'`, batch)
		return err
	}
	return nil
}

// fill builds a patch with the catalogue's values for empty fields, and its
// spelling where only national letters differ.
func fill(it *catalog.Item, c *lookup.Merged) (catalog.ItemPatch, bool) {
	var p catalog.ItemPatch
	changed := false
	str := func(cur, nw string, set func(string)) {
		nw = strings.TrimSpace(nw)
		if nw == "" || cur == nw {
			return
		}
		if cur == "" || lettersOnly(cur, nw) || mojibakeScore(cur) > 0 {
			set(nw)
			changed = true
		}
	}
	str(it.Title, c.Title, func(v string) { p.Title = &v })
	str(it.Subtitle, c.Subtitle, func(v string) { p.Subtitle = &v })
	str(it.OriginalTitle, c.OriginalTitle, func(v string) { p.OriginalTitle = &v })
	str(it.Publisher, c.Publisher, func(v string) { p.Publisher = &v })
	str(it.Language, c.Language, func(v string) { p.Language = &v })
	str(it.Edition, c.Edition, func(v string) { p.Edition = &v })
	str(it.Description, c.Description, func(v string) { p.Description = &v })
	str(it.SeriesName, c.Series, func(v string) { p.SeriesName = &v })
	str(it.SeriesNumber, c.SeriesNumber, func(v string) { p.SeriesNumber = &v })
	if it.PublishedYear == 0 && c.Year > 0 {
		y := c.Year
		p.PublishedYear, changed = &y, true
	}
	if it.Pages == 0 && c.Pages > 0 {
		n := c.Pages
		p.Pages, changed = &n, true
	}
	// people: none imported → the catalogue's; same names → its spelling
	if len(c.People) > 0 {
		if len(it.Contributors) == 0 {
			var cs []catalog.Contributor
			for _, x := range c.People {
				cs = append(cs, catalog.Contributor{Name: x.Name, Role: x.Role})
			}
			p.Contributors, changed = &cs, true
		} else {
			cs := append([]catalog.Contributor(nil), it.Contributors...)
			fixed := false
			for i, ct := range cs {
				for _, x := range c.People {
					if sameName(ct.Name, x.Name) && ct.Name != x.Name && lettersOnly(ct.Name, x.Name) {
						cs[i].Name, fixed = x.Name, true
					}
				}
			}
			if fixed {
				p.Contributors, changed = &cs, true
			}
		}
	}
	// details page: add missing keys, keep imported subjects first
	ex := map[string]any{}
	_ = json.Unmarshal(it.Extra, &ex)
	exChanged := false
	set := func(k string, v any, empty bool) {
		if empty {
			return
		}
		if _, ok := ex[k]; !ok {
			ex[k] = v
			exChanged = true
		}
	}
	set("place", c.Place, c.Place == "")
	set("dimensions", c.Dimensions, c.Dimensions == "")
	set("binding", c.Binding, c.Binding == "")
	set("illustrations", c.Illustrations, c.Illustrations == "")
	set("original_language", c.OriginalLanguage, c.OriginalLanguage == "")
	set("price", c.Price, c.Price == "")
	set("audience", c.Audience, c.Audience == "")
	set("genres", c.Genres, len(c.Genres) == 0)
	set("classification", c.Classification, len(c.Classification) == 0)
	set("catalogue_notes", c.Notes, len(c.Notes) == 0)
	set("contents", c.Contents, len(c.Contents) == 0)
	set("links", c.Links, len(c.Links) == 0)
	if len(c.Subjects) > 0 {
		cur, _ := ex["subjects"].([]any)
		seen := map[string]bool{}
		var out []any
		for _, v := range cur {
			if s, ok := v.(string); ok && !seen[platform.Fold(s)] {
				seen[platform.Fold(s)] = true
				out = append(out, s)
			}
		}
		n := len(out)
		for _, s := range c.Subjects {
			if !seen[platform.Fold(s)] {
				seen[platform.Fold(s)] = true
				out = append(out, s)
			}
		}
		if len(out) > n {
			ex["subjects"] = out
			exChanged = true
		}
	}
	if exChanged {
		b, _ := json.Marshal(ex)
		raw := json.RawMessage(b)
		p.Extra, changed = &raw, true
	}
	return p, changed
}

// lettersOnly: the catalogue spelling differs only in national letters and
// has more of them ("Dluga droga" → "Długa droga", never the reverse).
func lettersOnly(cur, nw string) bool {
	if platform.Fold(cur) != platform.Fold(nw) {
		return false
	}
	return special(nw) > special(cur)
}

// sameName: "Lem, Stanisław" and "Stanislaw Lem" are one person.
func sameName(a, b string) bool {
	key := func(s string) string {
		if i := strings.Index(s, ","); i > 0 {
			s = s[i+1:] + " " + s[:i]
		}
		f := strings.Fields(platform.Fold(s))
		return strings.Join(f, " ")
	}
	return key(a) == key(b)
}

// hasCode: the item has a code of its own kept with its type (OCLC, LCCN,
// ASIN, a catalogue number): it is not "without an identifier".
func hasCode(it *catalog.Item) bool {
	return len(it.Identifiers) > 0
}
