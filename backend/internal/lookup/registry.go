package lookup

import (
	"fmt"

	"slices"
	"strings"
	"sync"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

var (
	regMu    sync.Mutex
	registry []Provider
)

// Register adds a source; each source's file calls it from init. A second
// source with the same name, or a source with no capability (CodeLookup,
// CatNoLookup, Searcher, Enricher), is a programming error.
func Register(p Provider) {
	regMu.Lock()
	defer regMu.Unlock()
	in := p.Info()
	if in.Name == "" || in.Label == "" {
		panic("lookup: source without name or label")
	}
	_, a := p.(CodeLookup)
	_, b := p.(CatNoLookup)
	_, c := p.(Searcher)
	_, d := p.(Enricher)
	if !a && !b && !c && !d {
		panic(fmt.Sprintf("lookup: source %q can do nothing", in.Name))
	}
	for _, q := range registry {
		if q.Info().Name == in.Name {
			panic(fmt.Sprintf("lookup: source %q registered twice", in.Name))
		}
	}
	registry = append(registry, p)
}

// All lists the registered sources in default order (Info.Rank, then name).
func All() []Provider {
	regMu.Lock()
	out := slices.Clone(registry)
	regMu.Unlock()
	slices.SortStableFunc(out, func(a, b Provider) int {
		if d := a.Info().Rank - b.Info().Rank; d != 0 {
			return d
		}
		return strings.Compare(a.Info().Name, b.Info().Name)
	})
	return out
}

// SourceOfURL names the source whose hosts serve a URL ("" if none), e.g.
// for a cover URL from a lookup result.
func SourceOfURL(ps []Provider, raw string) string {
	host := raw
	if i := strings.Index(host, "://"); i >= 0 {
		host = host[i+3:]
	}
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host = host[:i]
	}
	host = strings.ToLower(host)
	for _, p := range ps {
		for _, h := range p.Info().Hosts {
			if hostMatches(h, host) {
				return p.Info().Name
			}
		}
	}
	return ""
}

func hostMatches(pattern, host string) bool {
	if rest, ok := strings.CutPrefix(pattern, "*."); ok {
		return strings.HasSuffix(host, "."+rest)
	}
	return host == pattern
}

// CoverSources lists the sources that give covers for a media family
// ("" = books), best first (Info.CoverRank), skipping those that cannot hold
// the ISBN ("" = any).
func CoverSources(ps []Provider, fam mediatype.Family, isbn13 string) []string {
	if fam == "" || fam == mediatype.Other {
		fam = mediatype.Book
	}
	var cs []Provider
	for _, p := range ps {
		in := p.Info()
		if in.CoverRank == 0 || !in.Holds(fam) {
			continue
		}
		if isbn13 != "" && len(in.ISBNPrefixes) > 0 && !slices.ContainsFunc(in.ISBNPrefixes, func(pre string) bool { return strings.HasPrefix(isbn13, pre) }) {
			continue
		}
		cs = append(cs, p)
	}
	slices.SortStableFunc(cs, func(a, b Provider) int { return a.Info().CoverRank - b.Info().CoverRank })
	out := make([]string, len(cs))
	for i, p := range cs {
		out[i] = p.Info().Name
	}
	return out
}

// Attributions returns the notices the named sources require (LKP-140),
// once each, in source order.
func Attributions(ps []Provider, names []string) []string {
	var out []string
	for _, p := range ps {
		in := p.Info()
		if in.Attribution != "" && slices.Contains(names, in.Name) && !slices.Contains(out, in.Attribution) {
			out = append(out, in.Attribution)
		}
	}
	return out
}
