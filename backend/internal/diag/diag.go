// Package diag is the owner's debug mode (NFR-200): step timings for a
// request and, while debug mode is on, a copy of each recognised photo with
// what the NAS made of it, so that photos the NAS could not read can be
// looked at later.
//
// Debug mode exists only in test builds (app.TestBuild); a release build
// refuses the settings section and removes photos a test build kept.
package diag

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Step is one timed part of a request.
type Step struct {
	Name string `json:"name"`
	MS   int64  `json:"ms"`
	Note string `json:"note,omitempty"`
}

// Trace collects steps; safe for concurrent use.
type Trace struct {
	mu    sync.Mutex
	steps []Step
}

type traceKey struct{}

// With returns a context that carries a new trace.
func With(ctx context.Context) (context.Context, *Trace) {
	t := &Trace{}
	return context.WithValue(ctx, traceKey{}, t), t
}

// Add records a step on the context's trace, if it has one.
func Add(ctx context.Context, name string, d time.Duration, note string) {
	if t, ok := ctx.Value(traceKey{}).(*Trace); ok {
		t.mu.Lock()
		t.steps = append(t.steps, Step{Name: name, MS: d.Milliseconds(), Note: note})
		t.mu.Unlock()
	}
}

// Start times a step; call the returned func with a note when it ends.
func Start(ctx context.Context, name string) func(note string) {
	t0 := time.Now()
	return func(note string) { Add(ctx, name, time.Since(t0), note) }
}

// Steps returns a copy of the steps so far.
func (t *Trace) Steps() []Step {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.steps)
}

// Record is the sidecar saved next to a photo.
type Record struct {
	ID         string   `json:"id"`
	At         string   `json:"at"` // RFC 3339, UTC
	User       string   `json:"user"`
	Device     string   `json:"device,omitempty"`
	Bytes      int      `json:"bytes"`
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	Kind       string   `json:"kind"`            // barcode, isbn, cover, none, error
	Codes      []string `json:"codes,omitempty"` // codes found
	Lines      []string `json:"lines,omitempty"` // every OCR text line
	Found      bool     `json:"found"`           // a catalogue record came back
	Error      string   `json:"error,omitempty"` // what went wrong, if anything
	ClientGone bool     `json:"client_gone"`     // the phone had stopped waiting
	TotalMS    int64    `json:"total_ms"`
	Steps      []Step   `json:"steps"`
}

// Recorder keeps the newest photos in Dir; older ones are removed by count
// and age.
type Recorder struct {
	Dir     string
	Max     int           // photos kept; default 200
	MaxAge  time.Duration // default 14 days
	mu      sync.Mutex
	counter int
}

var reID = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}-[0-9]{3,}$`)

// Save writes photo + sidecar and prunes.
func (r *Recorder) Save(photo []byte, rec *Record, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := os.MkdirAll(r.Dir, 0o750); err != nil {
		return err
	}
	r.counter++
	rec.ID = fmt.Sprintf("%s-%03d", now.UTC().Format("20060102T150405"), r.counter%1000)
	rec.At = now.UTC().Format(time.RFC3339)
	if err := os.WriteFile(filepath.Join(r.Dir, rec.ID+".jpg"), photo, 0o640); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(rec, "", "  ")
	if err := os.WriteFile(filepath.Join(r.Dir, rec.ID+".json"), b, 0o640); err != nil {
		return err
	}
	r.prune(now)
	return nil
}

func (r *Recorder) ids() []string {
	ents, _ := os.ReadDir(r.Dir)
	var ids []string
	for _, e := range ents {
		if id, ok := strings.CutSuffix(e.Name(), ".json"); ok && reID.MatchString(id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	slices.Reverse(ids) // newest first
	return ids
}

func (r *Recorder) prune(now time.Time) {
	maxN, maxAge := r.Max, r.MaxAge
	if maxN <= 0 {
		maxN = 200
	}
	if maxAge <= 0 {
		maxAge = 14 * 24 * time.Hour
	}
	for i, id := range r.ids() {
		t, err := time.Parse("20060102T150405", id[:15])
		if i >= maxN || (err == nil && now.Sub(t) > maxAge) {
			r.remove(id)
		}
	}
}

func (r *Recorder) remove(id string) {
	_ = os.Remove(filepath.Join(r.Dir, id+".jpg"))
	_ = os.Remove(filepath.Join(r.Dir, id+".json"))
}

// List returns up to limit records, newest first.
func (r *Recorder) List(limit int) []Record {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Record{}
	for _, id := range r.ids() {
		if len(out) >= limit {
			break
		}
		b, err := os.ReadFile(filepath.Join(r.Dir, id+".json"))
		if err != nil {
			continue
		}
		var rec Record
		if json.Unmarshal(b, &rec) == nil {
			out = append(out, rec)
		}
	}
	return out
}

// ErrNotFound is returned for an unknown id.
var ErrNotFound = errors.New("no such record")

// Photo returns the saved photo of a record.
func (r *Recorder) Photo(id string) ([]byte, error) {
	if !reID.MatchString(id) {
		return nil, ErrNotFound
	}
	b, err := os.ReadFile(filepath.Join(r.Dir, id+".jpg"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	return b, err
}

// Clear removes every saved photo.
func (r *Recorder) Clear() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := r.ids()
	for _, id := range ids {
		r.remove(id)
	}
	return len(ids)
}
