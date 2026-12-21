package httpapi

import (
	"net/http"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/lending"
)

// ---- friends and loans (LEND-010..090)

// readOptJSON reads a body that may be left out.
func readOptJSON(r *http.Request, v any) error {
	if r.ContentLength == 0 {
		return nil
	}
	return readJSON(r, v)
}

func (s *Server) listFriends(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	l, err := s.App.Lending.Friends(r.Context(), a, r.URL.Query().Get("q"), qInt(r, "limit"))
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"friends": l})
	return nil
}

func (s *Server) createFriend(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in lending.FriendInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	f, err := s.App.Lending.CreateFriend(r.Context(), a, in)
	if err != nil {
		return err
	}
	writeJSON(w, 201, f)
	return nil
}

func (s *Server) getFriend(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	p, err := s.App.Lending.Page(r.Context(), a, id)
	if err != nil {
		return err
	}
	writeJSON(w, 200, p)
	return nil
}

func (s *Server) patchFriend(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in lending.FriendInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	f, err := s.App.Lending.UpdateFriend(r.Context(), a, id, in)
	if err != nil {
		return err
	}
	writeJSON(w, 200, f)
	return nil
}

func (s *Server) deleteFriend(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.App.Lending.DeleteFriend(r.Context(), a, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) listLoans(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	q := r.URL.Query()
	l, err := s.App.Lending.List(r.Context(), a, lending.Query{Direction: q.Get("direction"), State: q.Get("state"), FriendID: q.Get("friend_id"), ItemID: q.Get("item_id")})
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"loans": l})
	return nil
}

func (s *Server) createLoan(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	var in lending.NewInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	l, err := s.App.Lending.Create(r.Context(), a, in)
	if err != nil {
		return err
	}
	writeJSON(w, 201, l)
	return nil
}

func (s *Server) dueLoans(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	d, err := s.App.Lending.DueNow(r.Context(), a)
	if err != nil {
		return err
	}
	writeJSON(w, 200, d)
	return nil
}

func (s *Server) loanDefaults(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	writeJSON(w, 200, s.App.Lending.Defaults(r.Context()))
	return nil
}

func (s *Server) getLoan(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	l, err := s.App.Lending.Get(r.Context(), a, id)
	if err != nil {
		return err
	}
	writeJSON(w, 200, l)
	return nil
}

func (s *Server) patchLoan(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var p lending.Patch
	if err := readJSON(r, &p); err != nil {
		return err
	}
	l, err := s.App.Lending.Update(r.Context(), a, id, p)
	if err != nil {
		return err
	}
	writeJSON(w, 200, l)
	return nil
}

func (s *Server) returnLoan(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in lending.ReturnInput
	if err := readOptJSON(r, &in); err != nil {
		return err
	}
	l, err := s.App.Lending.Return(r.Context(), a, id, in)
	if err != nil {
		return err
	}
	writeJSON(w, 200, l)
	return nil
}

func (s *Server) extendLoan(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in lending.ExtendInput
	if err := readOptJSON(r, &in); err != nil {
		return err
	}
	l, err := s.App.Lending.Extend(r.Context(), a, id, in)
	if err != nil {
		return err
	}
	writeJSON(w, 200, l)
	return nil
}

func (s *Server) loanText(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Kind string `json:"kind"`
	}
	if err := readOptJSON(r, &in); err != nil {
		return err
	}
	if in.Kind == "" {
		in.Kind = "remind"
	}
	m, err := s.App.Lending.Text(r.Context(), a, id, in.Kind)
	if err != nil {
		return err
	}
	writeJSON(w, 200, m)
	return nil
}
