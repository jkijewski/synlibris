// Package mediatype is the registry of media types (CAT-020). Each family of
// media (books, music, films, other) is one file that registers its types
// from init; the catalogue, the lookup chains, the covers run and the API
// read the registry, so a new type or family needs no change elsewhere. The
// list is served at GET /api/v1/media-types for the web UI and the app.
package mediatype

import (
	"fmt"
	"slices"
	"sync"
)

// Family groups media types that are described and looked up alike: the
// same sources, the same detail fields, the same words for marks.
type Family string

// The families. Sources say which families they hold (lookup.Info.Media).
const (
	Book  Family = "book"
	Music Family = "music"
	Film  Family = "film"
	Other Family = "other"
)

// Type is one media type an item can have.
type Type struct {
	Name   string `json:"name"`   // stored in catalog_item.media_type
	Label  string `json:"label"`  // shown to people (English, WEB-080)
	Family Family `json:"family"` // book, music, film, other
	Order  int    `json:"-"`      // place in lists
}

// FamilyInfo describes a family to people: its name and the words of the
// per-user status (CAT-130: "listened/watched" for music and films).
type FamilyInfo struct {
	Name    Family `json:"name"`
	Label   string `json:"label"`
	NotDone string `json:"not_done"`
	Partly  string `json:"partly"`
	Done    string `json:"done"`
	Order   int    `json:"-"`
}

var (
	mu       sync.RWMutex
	types    []Type
	families []FamilyInfo
)

// Register adds a type; called from each family file's init. A second type
// with the same name, or a type of an unregistered family, is a programming
// error.
func Register(t Type) {
	mu.Lock()
	defer mu.Unlock()
	if t.Name == "" || t.Label == "" {
		panic("mediatype: type without name or label")
	}
	for _, x := range types {
		if x.Name == t.Name {
			panic(fmt.Sprintf("mediatype: %q registered twice", t.Name))
		}
	}
	types = append(types, t)
	slices.SortStableFunc(types, func(a, b Type) int { return a.Order - b.Order })
}

// RegisterFamily adds a family.
func RegisterFamily(f FamilyInfo) {
	mu.Lock()
	defer mu.Unlock()
	for _, x := range families {
		if x.Name == f.Name {
			panic(fmt.Sprintf("mediatype: family %q registered twice", f.Name))
		}
	}
	families = append(families, f)
	slices.SortStableFunc(families, func(a, b FamilyInfo) int { return a.Order - b.Order })
}

// All lists the types in display order.
func All() []Type {
	mu.RLock()
	defer mu.RUnlock()
	return slices.Clone(types)
}

// Families lists the families in display order.
func Families() []FamilyInfo {
	mu.RLock()
	defer mu.RUnlock()
	return slices.Clone(families)
}

// Get returns a type by name.
func Get(name string) (Type, bool) {
	mu.RLock()
	defer mu.RUnlock()
	for _, t := range types {
		if t.Name == name {
			return t, true
		}
	}
	return Type{}, false
}

// Valid reports whether name is a registered type.
func Valid(name string) bool {
	_, ok := Get(name)
	return ok
}

// FamilyOf returns the family of a type; "" for an unknown type.
func FamilyOf(name string) Family {
	t, _ := Get(name)
	return t.Family
}

// Of lists the type names of a family, in display order.
func Of(f Family) []string {
	var out []string
	for _, t := range All() {
		if t.Family == f {
			out = append(out, t.Name)
		}
	}
	return out
}
