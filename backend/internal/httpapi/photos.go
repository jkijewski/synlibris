package httpapi

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/media"
	"github.com/jkijewski/synlibris/backend/internal/platform"
)

func (s *Server) cover(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	rel, until, err := s.App.Catalog.CoverFile(r.Context(), a, id)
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
	age := 86400
	if !until.IsZero() {
		// a cached cover (LKP-130): browsers and phones keep it no longer than we may
		if left := int(time.Until(until).Seconds()); left < age {
			age = max(left, 0)
		}
	}
	w.Header().Set("Cache-Control", "private, max-age="+strconv.Itoa(age))
	http.ServeContent(w, r, "", fi.ModTime(), f)
	return nil
}

// Photo requests in progress at once, each up to 15 MB while it waits for its
// turn, and how long another one waits for a place (NFR-060).
const (
	maxPhotoRequests = 4
	photoWait        = 15 * time.Second
)

// photoSlot takes a place among the photo requests in progress, or answers
// "busy" (429). Call it before reading the photo.
func (s *Server) photoSlot(r *http.Request) (release func(), err error) {
	t := time.NewTimer(photoWait)
	defer t.Stop()
	select {
	case s.photoSlots <- struct{}{}:
		return func() { <-s.photoSlots }, nil
	case <-r.Context().Done():
		return nil, r.Context().Err()
	case <-t.C:
		return nil, &platform.Error{Kind: platform.ErrLocked, Code: "busy", Message: "The NAS is busy with other photos. Try again in a moment."}
	}
}

// readPhoto accepts multipart (field "photo") or a raw image body.
func readPhoto(r *http.Request) ([]byte, error) {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/") {
		f, _, err := r.FormFile("photo")
		if err != nil {
			if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
				return nil, err
			}
			return nil, platform.Invalid("photo_required", "Send the photo in the field \"photo\".")
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, media.MaxPhotoBytes+1))
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, media.MaxPhotoBytes+1))
	if err != nil {
		return nil, err
	}
	return b, nil
}

// straighten finds the cover in a photo, undoes its perspective and crops
// the background (ADD-155). Nothing is stored: the client shows the result
// beside the original and uploads the one the user picks. 204: no cover
// shape found, use the original.
func (s *Server) straighten(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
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
	out, err := media.Straighten(b)
	switch {
	case errors.Is(err, media.ErrNoEdges):
		w.WriteHeader(http.StatusNoContent)
		return nil
	case err != nil:
		return platform.Invalid("not_image", "This is not a usable photo.")
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(out)))
	_, err = w.Write(out)
	return err
}

func (s *Server) putCover(w http.ResponseWriter, r *http.Request, a identity.Actor) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := s.App.Catalog.Get(r.Context(), a, id); err != nil {
		return err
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
	rel, err := s.App.Media.Save(b)
	if err != nil {
		return platform.Invalid("not_image", "This is not a usable photo.")
	}
	if err := s.App.Catalog.SetCover(r.Context(), a, id, rel, "own_photo"); err != nil {
		return err
	}
	it, err := s.App.Catalog.Get(r.Context(), a, id)
	if err != nil {
		return err
	}
	s.writeItem(w, r, a, 200, it)
	return nil
}
