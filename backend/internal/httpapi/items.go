package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/idempotency"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lending"
	"github.com/jkijewski/synlibris/backend/internal/lookup"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/wish"
)

func (s *Server) listItems(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	q := r.URL.Query()
	res, err := s.App.Catalog.List(r.Context(), a, catalog.ListQuery{
		Q: q.Get("q"), Media: q.Get("media"), Status: q.Get("status"), Language: q.Get("language"), Favourite: q.Get("favourite") == "true",
		Read: q.Get("read"), YearFrom: qInt(r, "year_from"), YearTo: qInt(r, "year_to"), Sort: q.Get("sort"), Desc: q.Get("order") == "desc",
		Cursor: q.Get("cursor"), Limit: qInt(r, "limit"), Location: q.Get("location"), Series: q.Get("series"),
		YearNone: q.Get("year") == "none", Genre: q.Get("genre"), Person: q.Get("person"), Missing: q.Get("missing"), Added: q.Get("added"),
	})
	if err != nil {
		return err
	}
	if res.Value != nil {
		res.Value.Currency = s.App.Settings.Currency(r.Context())
	}
	writeJSON(w, 200, res)
	return nil
}

// itemOut is an item with the notices its sources require (LKP-140).
type itemOut struct {
	*catalog.Item
	Attributions []string `json:"attributions,omitempty"`
	// Loans of the item's copies, open first (LEND-070).
	Loans []lending.Loan `json:"loans,omitempty"`
	// After adding: what happened to the adder's own wishlist (WISH-040).
	Wishlist *wish.AfterAdd `json:"wishlist,omitempty"`
	// Currency of the copies' prices and values (CAT-120).
	Currency string `json:"currency"`
}

// writeAdded answers an added item or copy, with the adder's wishlist matches.
func (s *Server) writeAdded(w http.ResponseWriter, r *http.Request, a identity.Actor, it *catalog.Item) {
	after, err := s.App.Wish.After(r.Context(), a, it.ID)
	if err != nil {
		s.App.Log.Warn("wishlist after add", "err", err)
	}
	s.writeItemWith(w, r, a, 201, it, after)
}

func (s *Server) writeItem(w http.ResponseWriter, r *http.Request, a identity.Actor, status int, it *catalog.Item) {
	s.writeItemWith(w, r, a, status, it, nil)
}

func (s *Server) writeItemWith(w http.ResponseWriter, r *http.Request, a identity.Actor, status int, it *catalog.Item, after *wish.AfterAdd) {
	w.Header().Set("ETag", etag(it.Version))
	var names []string
	for _, f := range it.FieldSources {
		names = append(names, f.Provider)
	}
	if it.CoverSource != "" {
		names = append(names, it.CoverSource)
	}
	loans, err := s.App.Lending.ForItem(r.Context(), a, it.ID)
	if err != nil {
		s.App.Log.Warn("item loans", "err", err)
	}
	writeJSON(w, status, itemOut{Item: it, Attributions: lookup.Attributions(s.App.Lookup.Providers, names), Loans: loans, Wishlist: after, Currency: s.App.Settings.Currency(r.Context())})
}

// mediaTypes lists the media types and families (CAT-020), so the web UI
// and the app need no list of their own.
func (s *Server) mediaTypes(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	writeJSON(w, 200, map[string]any{"types": mediatype.All(), "families": mediatype.Families()})
	return nil
}

// lookupCatNo finds records and films by catalogue number (ADD-140).
func (s *Server) lookupCatNo(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	q := r.URL.Query()
	res, err := s.App.Lookup.LookupCatNo(r.Context(), q.Get("no"), mediatype.Family(q.Get("media")))
	if err != nil {
		return err
	}
	out := lookupResponse{Result: res}
	if c := res.Candidate; c != nil {
		var forms []string
		for _, k := range []string{"ean", "catalogue_no"} {
			if v := c.Identifiers[k]; v != "" {
				forms = append(forms, v)
			}
		}
		if len(forms) > 0 {
			if out.Owned, err = s.App.Catalog.FindByCodes(r.Context(), a, forms); err != nil {
				return err
			}
			if err := s.withLoans(r, a, &out); err != nil {
				return err
			}
		}
	}
	writeJSON(w, 200, out)
	return nil
}

func (s *Server) createItem(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	ctx := r.Context()
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(key) > idempotency.MaxKey {
		return platform.Invalid("bad_idempotency_key", "Idempotency-Key is too long.")
	}
	if key != "" {
		ans, ok, err := s.App.Idem.Find(ctx, key, a.UserID)
		if err != nil {
			return err
		}
		if ok {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Idempotent-Replay", "true")
			w.WriteHeader(ans.Status)
			_, _ = w.Write(ans.Body)
			return nil
		}
	}
	var in catalog.ItemInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	it, err := s.App.Catalog.Create(ctx, a, in)
	if err != nil {
		return err
	}
	if key != "" {
		b, err := json.Marshal(it)
		if err == nil {
			s.App.Idem.Remember(ctx, key, a.UserID, idempotency.Answer{Status: 201, Body: append(b, '\n')})
		}
	}
	s.writeAdded(w, r, a, it)
	return nil
}

func (s *Server) getItem(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	it, err := s.App.Catalog.Get(r.Context(), a, id)
	if err != nil {
		return err
	}
	if r.Header.Get("If-None-Match") == etag(it.Version) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	s.writeItem(w, r, a, 200, it)
	return nil
}

func (s *Server) patchItem(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	v, err := ifMatch(r)
	if err != nil {
		return err
	}
	var p catalog.ItemPatch
	if err := readJSON(r, &p); err != nil {
		return err
	}
	it, err := s.App.Catalog.Update(r.Context(), a, id, v, p)
	if err != nil {
		return err
	}
	s.writeItem(w, r, a, 200, it)
	return nil
}

func (s *Server) deleteItem(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.App.Catalog.Delete(r.Context(), a, id); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Server) restoreItem(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.App.Catalog.Restore(r.Context(), a, id); err != nil {
		return err
	}
	it, err := s.App.Catalog.Get(r.Context(), a, id)
	if err != nil {
		return err
	}
	s.writeItem(w, r, a, 200, it)
	return nil
}

func (s *Server) addCopy(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in catalog.CopyInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	it, err := s.App.Catalog.AddCopy(r.Context(), a, id, in)
	if err != nil {
		return err
	}
	s.writeAdded(w, r, a, it)
	return nil
}

func (s *Server) patchCopy(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	v, err := ifMatch(r)
	if err != nil {
		return err
	}
	var in catalog.CopyInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	it, err := s.App.Catalog.UpdateCopy(r.Context(), a, id, v, in)
	if err != nil {
		return err
	}
	s.writeItem(w, r, a, 200, it)
	return nil
}

func (s *Server) removeCopy(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in catalog.RemoveInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	it, err := s.App.Catalog.RemoveCopy(r.Context(), a, id, in)
	if err != nil {
		return err
	}
	s.writeItem(w, r, a, 200, it)
	return nil
}

func (s *Server) putMarks(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var m catalog.Marks
	if err := readJSON(r, &m); err != nil {
		return err
	}
	m.UserID, m.UserName = "", ""
	it, err := s.App.Catalog.SetMarks(r.Context(), a, id, m)
	if err != nil {
		return err
	}
	s.writeItem(w, r, a, 200, it)
	return nil
}

func (s *Server) itemHistory(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := s.App.Catalog.Get(r.Context(), a, id); err != nil {
		return err
	}
	h, err := audit.ForItem(r.Context(), s.App.DB.R, id, 200)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"entries": h})
	return nil
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	n := qInt(r, "limit")
	if n <= 0 || n > 200 {
		n = 50
	}
	h, err := audit.Recent(r.Context(), s.App.DB.R, n)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"entries": h})
	return nil
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	seq, err := strconv.ParseInt(r.PathValue("seq"), 10, 64)
	if err != nil {
		return platform.NotFound("No such change.")
	}
	it, err := s.App.Catalog.RestoreChange(r.Context(), a, seq)
	if err != nil {
		return err
	}
	s.writeItem(w, r, a, 200, it)
	return nil
}
