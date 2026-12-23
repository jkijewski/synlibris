package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/diag"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lending"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/media"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

type lookupResponse struct {
	*lookup.Result
	Owned *catalog.Ownership `json:"owned,omitempty"`
	// Open loans of the owned item, so a scan can ask "Returned by Anna?" (LEND-040).
	Loans []lending.Loan `json:"loans,omitempty"`
}

// withLoans adds the owned item's open loans to a lookup answer.
func (s *Server) withLoans(r *http.Request, a identity.Actor, out *lookupResponse) error {
	if out.Owned == nil {
		return nil
	}
	l, err := s.App.Lending.OpenForItem(r.Context(), a, out.Owned.ItemID)
	out.Loans = l
	return err
}

func (s *Server) lookupCode(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	code := r.URL.Query().Get("code")
	if code == "" || len(code) > 40 {
		return platform.Invalid("code_required", "Send ?code=")
	}
	res, err := s.App.Lookup.Lookup(r.Context(), code)
	if err != nil {
		return err
	}
	out := lookupResponse{Result: res}
	if res.Valid {
		out.Owned, err = s.App.Catalog.FindByCodes(r.Context(), a, res.Code.Forms())
		if err != nil {
			return err
		}
		if err := s.withLoans(r, a, &out); err != nil {
			return err
		}
	}
	writeJSON(w, 200, out)
	return nil
}

// lookupCountries lists the choices for "Most of my collection comes from"
// (LKP-020, Settings → Region).
func (s *Server) lookupCountries(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	writeJSON(w, 200, map[string]any{"countries": s.App.Lookup.Routing.Countries})
	return nil
}

func (s *Server) lookupSearch(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	q := r.URL.Query()
	year, _ := strconv.Atoi(q.Get("year"))
	// ADD-200: the barcode of the item searched for gives the country of
	// its market (GS1 prefix); an explicit country wins
	country := strings.ToUpper(strings.TrimSpace(q.Get("country")))
	if c, ok := lookup.Normalize(q.Get("code")); country == "" && ok && c.EAN13 != "" && c.ISBN13 == "" && c.ISSN == "" {
		if gc, ok := lookup.GS1CountryOf(c.EAN13); ok {
			country = gc.Code
		}
	}
	recs, attempts, err := s.App.Lookup.Search(r.Context(), lookup.SearchQuery{Title: q.Get("title"), Author: q.Get("author"), Text: q.Get("q"),
		Year: year, Media: mediatype.Family(q.Get("media")), Country: country})
	if err != nil {
		return err
	}
	if recs == nil {
		recs = []lookup.Record{}
	}
	writeJSON(w, 200, map[string]any{"candidates": recs, "attempts": attempts})
	return nil
}

// checkOwned: "Check in library" (ADD-170) — which family items have one of
// the codes or the title.
func (s *Server) checkOwned(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in struct {
		Codes []string `json:"codes"`
		Title string   `json:"title"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if len(in.Codes) > 100 {
		in.Codes = in.Codes[:100]
	}
	var codes []string
	for _, c := range in.Codes {
		if c = strings.TrimSpace(c); c != "" {
			codes = append(codes, c)
			if n, ok := lookup.Normalize(c); ok {
				codes = append(codes, n.Forms()...)
			}
		}
	}
	if len(codes) == 0 && strings.TrimSpace(in.Title) == "" {
		return platform.Invalid("empty_query", "Scan a code or give a title.")
	}
	owned, err := s.App.Catalog.Check(r.Context(), a, codes, in.Title)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"owned": owned})
	return nil
}

func (s *Server) refreshItem(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	it, err := s.App.Catalog.Get(r.Context(), a, id)
	if err != nil {
		return err
	}
	provider := r.URL.Query().Get("provider")
	var code, catno string
	for _, i := range it.Identifiers {
		switch i.Kind {
		case "isbn13", "ean", "isbn10", "issn", "upc":
			if code == "" {
				code = i.Value
			}
		case "catalogue_no":
			catno = i.Value
		}
	}
	if code == "" && catno == "" {
		return platform.Invalid("no_code", "This item has no ISBN, barcode or catalogue number to look up.")
	}
	var res *lookup.Result
	switch {
	case code == "":
		res, err = s.App.Lookup.LookupCatNo(r.Context(), catno, mediatype.FamilyOf(it.MediaType))
	case provider == "":
		res, err = s.App.Lookup.Lookup(r.Context(), code)
	default:
		res, err = s.App.Lookup.LookupFrom(r.Context(), code, provider)
	}
	if err != nil {
		return err
	}
	// changed fields are shown before saving (LKP-040); nothing is stored here
	changes := map[string][2]any{}
	if c := res.Candidate; c != nil {
		cmp := func(k string, old, nw any) {
			if fmt.Sprint(nw) != "" && fmt.Sprint(nw) != "0" && fmt.Sprint(old) != fmt.Sprint(nw) {
				changes[k] = [2]any{old, nw}
			}
		}
		cmp("title", it.Title, c.Title)
		cmp("subtitle", it.Subtitle, c.Subtitle)
		cmp("publisher", it.Publisher, c.Publisher)
		cmp("published_year", it.PublishedYear, c.Year)
		cmp("pages", it.Pages, c.Pages)
		cmp("language", it.Language, c.Language)
		cmp("description", it.Description, c.Description)
		cmp("edition", it.Edition, c.Edition)
		cmp("runtime", it.Runtime, c.Runtime)
		cmp("format_detail", it.FormatDetail, c.Format)
		cmp("original_title", it.OriginalTitle, c.OriginalTitle)
		// details page fields live in item.extra: keys "extra.<field>"
		var ex map[string]any
		_ = json.Unmarshal(it.Extra, &ex)
		for k, nw := range c.ExtraDetails() {
			old := ex[k]
			if old == nil {
				old = ""
			}
			// compare as JSON: stored values come back as maps and lists
			var plain any // the new value as it will be stored
			nb, _ := json.Marshal(nw)
			_ = json.Unmarshal(nb, &plain)
			ob, _ := json.Marshal(old)
			nb, _ = json.Marshal(plain)
			if string(ob) != string(nb) {
				changes["extra."+k] = [2]any{old, plain}
			}
		}
	}
	writeJSON(w, 200, map[string]any{"lookup": res, "changes": changes})
	return nil
}

func (s *Server) recognize(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	ctx := r.Context()
	if strings.Contains(r.URL.RawQuery, "mode") || strings.Contains(r.URL.RawQuery, "type") {
		return platform.Invalid("no_mode", "Recognition takes no mode; the NAS decides what the photo shows.")
	}
	release, err := s.photoSlot(r)
	if err != nil {
		return err
	}
	defer release()
	b, err := readPhoto(r)
	if err != nil {
		return err
	}
	if len(b) > media.MaxPhotoBytes {
		return platform.Invalid("too_large", "Photos can be at most 15 MB.")
	}
	start := time.Now()
	debugOn := s.App.Settings.DebugMode(ctx)
	ctx, trace := diag.With(ctx)
	rec := &diag.Record{User: a.Name, Device: a.DeviceID, Bytes: len(b), Kind: "error"}
	defer func() {
		// one log line per photo always (metrics); the photo itself only in debug mode
		rec.TotalMS, rec.Steps, rec.ClientGone = time.Since(start).Milliseconds(), trace.Steps(), r.Context().Err() != nil
		s.App.Log.Info("photo recognised", "kind", rec.Kind, "codes", len(rec.Codes), "found", rec.Found,
			"took_ms", rec.TotalMS, "client_gone", rec.ClientGone, "steps", rec.Steps)
		if debugOn {
			if err := s.App.Diag.Save(b, rec, time.Now()); err != nil {
				s.App.Log.Warn("debug photo not saved", "err", err)
			}
		}
	}()
	done := diag.Start(ctx, "decode")
	turn, err := media.Begin(ctx)
	if err != nil {
		done("client gone")
		return err
	}
	img, err := media.Decode(b)
	turn()
	if err != nil {
		done("not an image")
		rec.Error = "not an image: " + err.Error()
		return platform.Invalid("not_image", "This is not a usable photo.")
	}
	rec.Width, rec.Height = img.Bounds().Dx(), img.Bounds().Dy()
	done(fmt.Sprintf("%dx%d px", rec.Width, rec.Height))
	res := s.App.Recognizer.Classify(ctx, img)
	rec.Kind, rec.Lines, rec.Error = res.Kind, res.Lines, res.OCRError
	for _, c := range res.Codes {
		rec.Codes = append(rec.Codes, c.Code)
	}
	out := map[string]any{"recognition": res}
	if len(res.Codes) == 1 {
		done := diag.Start(ctx, "lookup")
		lr, err := s.App.Lookup.Lookup(ctx, res.Codes[0].Code)
		if err != nil {
			done("error")
			rec.Error = "lookup: " + err.Error()
			return err
		}
		rec.Found = lr.Candidate != nil
		done(map[bool]string{true: "found", false: "not found"}[rec.Found])
		resp := lookupResponse{Result: lr}
		if lr.Valid {
			resp.Owned, _ = s.App.Catalog.FindByCodes(ctx, a, lr.Code.Forms())
		}
		out["lookup"] = resp
	}
	if debugOn {
		// lists as [] rather than null: the phone reads null as a broken answer
		// ("Unexpected JSON token", barcode photos have no text lines)
		steps, lines := trace.Steps(), res.Lines
		if steps == nil {
			steps = []diag.Step{}
		}
		if lines == nil {
			lines = []string{}
		}
		out["debug"] = map[string]any{"total_ms": time.Since(start).Milliseconds(), "steps": steps, "lines": lines}
	}
	writeJSON(w, 200, out)
	return nil
}
