package httpapi

import (
	"net/http"
	"os"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/wish"
)

// ---- the person's own wishlist (WISH-010, WISH-040, WISH-050)

func (s *Server) listWishes(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	closed := r.URL.Query().Get("state") == "closed"
	l, err := s.App.Wish.List(r.Context(), a, closed)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"entries": l})
	return nil
}

func (s *Server) addWish(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in wish.Input
	if err := readJSON(r, &in); err != nil {
		return err
	}
	e, err := s.App.Wish.Add(r.Context(), a, in)
	if err != nil {
		return err
	}
	writeJSON(w, 201, e)
	return nil
}

func (s *Server) getWish(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	e, err := s.App.Wish.Get(r.Context(), a, id)
	if err != nil {
		return err
	}
	writeJSON(w, 200, e)
	return nil
}

func (s *Server) patchWish(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var p wish.Patch
	if err := readJSON(r, &p); err != nil {
		return err
	}
	e, err := s.App.Wish.Update(r.Context(), a, id, p)
	if err != nil {
		return err
	}
	writeJSON(w, 200, e)
	return nil
}

func (s *Server) closeWish(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	e, err := s.App.Wish.Close(r.Context(), a, id, in.Reason)
	if err != nil {
		return err
	}
	writeJSON(w, 200, e)
	return nil
}

func (s *Server) restoreWish(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	e, err := s.App.Wish.Restore(r.Context(), a, id)
	if err != nil {
		return err
	}
	writeJSON(w, 200, e)
	return nil
}

// wishToLibrary adds a wish to the library as a new item with one copy, or
// as another copy when the family has the edition, and closes the wish as
// got (WISH-040).
func (s *Server) wishToLibrary(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	ctx := r.Context()
	id, err := pathID(r)
	if err != nil {
		return err
	}
	e, err := s.App.Wish.Get(ctx, a, id)
	if err != nil {
		return err
	}
	if e.ClosedAt != "" {
		return &platform.Error{Kind: platform.ErrConflict, Code: "closed", Message: "This wish is no longer on your list."}
	}
	in, err := s.App.Wish.Record(ctx, a, id)
	if err != nil {
		return err
	}
	in.Copy = nil
	var itemID string
	if o, err := s.App.Catalog.FindByCodes(ctx, a, e.Codes); err != nil {
		return err
	} else if o != nil {
		it, err := s.App.Catalog.AddCopy(ctx, a, o.ItemID, catalog.CopyInput{})
		if err != nil {
			return err
		}
		itemID = it.ID
	} else {
		it, err := s.App.Catalog.Create(ctx, a, in)
		if err != nil {
			return err
		}
		itemID = it.ID
	}
	if err := s.App.Wish.MarkGot(ctx, a, id, itemID); err != nil {
		return err
	}
	it, err := s.App.Catalog.Get(ctx, a, itemID)
	if err != nil {
		return err
	}
	s.writeItem(w, r, a, 201, it)
	return nil
}

func (s *Server) wishCover(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	rel, err := s.App.Wish.CoverPath(r.Context(), a, id)
	if err != nil {
		return err
	}
	p, err := s.App.Media.Path(rel, r.URL.Query().Get("size") == "thumb")
	if err != nil {
		return platform.NotFound("No cover.")
	}
	f, err := os.Open(p)
	if err != nil {
		return platform.NotFound("No cover.")
	}
	defer f.Close()
	fi, _ := f.Stat()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeContent(w, r, "", fi.ModTime(), f)
	return nil
}
