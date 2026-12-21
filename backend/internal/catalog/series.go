package catalog

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Series and volumes (CAT-100, design 05): volumes with their own code are
// separate items linked by series_name + series_number. One series per item
//. Names are compared regardless of case, accents and
// spacing, so "Wiedźmin" and "wiedzmin" are one series; Rename merges
// spellings from different catalogues.

// SeriesVolume is one item of a series.
type SeriesVolume struct {
	ItemID string `json:"item_id"`
	Title  string `json:"title"`
	Number string `json:"number,omitempty"`
	// N is the volume as a whole number (Roman numerals converted); 0 when
	// the number is not one ("2a", "Part II/1") and so is not checked.
	N     int  `json:"n,omitempty"`
	Owned bool `json:"owned"` // a copy is in the library or lent out
}

// Series is one series with the volumes the family has and the gaps.
type Series struct {
	Name    string         `json:"name"`
	Total   int            `json:"total,omitempty"` // "this series has N volumes", when set
	Volumes []SeriesVolume `json:"volumes"`
	// Owned and Missing are whole volume numbers; MissingAfter are the ones
	// after the last owned volume up to Total (shown greyed).
	Owned        []int  `json:"owned"`
	Missing      []int  `json:"missing"`
	MissingAfter []int  `json:"missing_after"`
	OwnedText    string `json:"owned_text,omitempty"`   // "1–3, 5"
	MissingText  string `json:"missing_text,omitempty"` // "4"
	AfterText    string `json:"after_text,omitempty"`   // "6–8"
}

var (
	reVolPrefix = regexp.MustCompile(`(?i)^(?:vols?\.?|volume|t\.|tom|tomy|nr\.?|no\.?|n°|#|part|cz\.|część|band|bd\.|bde\.|livre|tome|book|bk\.?)\s*`)
	reRoman     = regexp.MustCompile(`^(?i)M{0,3}(CM|CD|D?C{0,3})(XC|XL|L?X{0,3})(IX|IV|V?I{0,3})$`)
)

// VolumeNumber reads a series number as a whole number: "3", "vol. 3",
// "t. 3", "III", "3." → 3. Anything else ("2a", "II/1") → 0, false.
func VolumeNumber(s string) (int, bool) {
	s = strings.TrimSpace(s)
	s = reVolPrefix.ReplaceAllString(s, "")
	s = strings.TrimSpace(strings.TrimSuffix(s, "."))
	if s == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil {
		if n > 0 && n < 10000 {
			return n, true
		}
		return 0, false
	}
	if !reRoman.MatchString(s) {
		return 0, false
	}
	vals := map[byte]int{'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100, 'D': 500, 'M': 1000}
	up := strings.ToUpper(s)
	n := 0
	for i := 0; i < len(up); i++ {
		v := vals[up[i]]
		if i+1 < len(up) && vals[up[i+1]] > v {
			n -= v
		} else {
			n += v
		}
	}
	return n, n > 0
}

// Ranges writes sorted numbers as "1–3, 5".
func Ranges(ns []int) string {
	var parts []string
	for i := 0; i < len(ns); {
		j := i
		for j+1 < len(ns) && ns[j+1] == ns[j]+1 {
			j++
		}
		switch {
		case j == i:
			parts = append(parts, strconv.Itoa(ns[i]))
		case j == i+1:
			parts = append(parts, strconv.Itoa(ns[i]), strconv.Itoa(ns[j]))
		default:
			parts = append(parts, fmt.Sprintf("%d–%d", ns[i], ns[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

// maxGap caps the missing list (a mistyped "vol. 2000" must not list 1999).
const maxGap = 200

type seriesRow struct {
	id, title, name, number string
	owned                   bool
}

// seriesItems reads every item with a series (not deleted).
func (s *Service) seriesItems(ctx context.Context, q storage.Queryer) ([]seriesRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT i.id, i.title, i.series_name, COALESCE(i.series_number,''),
		EXISTS (SELECT 1 FROM catalog_copy c WHERE c.item_id=i.id AND c.deleted_at IS NULL AND c.status IN ('in_library','lent_out'))
		FROM catalog_item i WHERE i.deleted_at IS NULL AND i.series_name IS NOT NULL AND i.series_name <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []seriesRow
	for rows.Next() {
		var r seriesRow
		if err := rows.Scan(&r.id, &r.title, &r.name, &r.number, &r.owned); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type seriesMeta struct {
	name  string
	total int
}

func (s *Service) seriesMeta(ctx context.Context, q storage.Queryer) (map[string]seriesMeta, error) {
	rows, err := q.QueryContext(ctx, `SELECT name_folded, name, COALESCE(total,0) FROM catalog_series`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]seriesMeta{}
	for rows.Next() {
		var k string
		var v seriesMeta
		if err := rows.Scan(&k, &v.name, &v.total); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

func buildSeries(name string, total int, rows []seriesRow) Series {
	sr := Series{Name: name, Total: total, Volumes: []SeriesVolume{}, Owned: []int{}, Missing: []int{}, MissingAfter: []int{}}
	have := map[int]bool{}
	spell := map[string]int{}
	for _, r := range rows {
		v := SeriesVolume{ItemID: r.id, Title: r.title, Number: r.number, Owned: r.owned}
		if n, ok := VolumeNumber(r.number); ok {
			v.N = n
			if r.owned {
				have[n] = true
			}
		}
		spell[r.name]++
		sr.Volumes = append(sr.Volumes, v)
	}
	if sr.Name == "" {
		best := ""
		for k, n := range spell {
			if best == "" || n > spell[best] || (n == spell[best] && k < best) {
				best = k
			}
		}
		sr.Name = best
	}
	sort.SliceStable(sr.Volumes, func(i, j int) bool {
		a, b := sr.Volumes[i], sr.Volumes[j]
		if (a.N == 0) != (b.N == 0) {
			return a.N != 0
		}
		if a.N != b.N {
			return a.N < b.N
		}
		if a.Number != b.Number {
			return a.Number < b.Number
		}
		return platform.SortKey(a.Title) < platform.SortKey(b.Title)
	})
	last := 0
	for n := range have {
		sr.Owned = append(sr.Owned, n)
		last = max(last, n)
	}
	sort.Ints(sr.Owned)
	for n := 1; n < last && len(sr.Missing) < maxGap; n++ {
		if !have[n] {
			sr.Missing = append(sr.Missing, n)
		}
	}
	for n := last + 1; n <= total && len(sr.MissingAfter) < maxGap; n++ {
		sr.MissingAfter = append(sr.MissingAfter, n)
	}
	sr.OwnedText, sr.MissingText, sr.AfterText = Ranges(sr.Owned), Ranges(sr.Missing), Ranges(sr.MissingAfter)
	return sr
}

// SeriesList returns every series A–Z (CAT-100, the Series page).
func (s *Service) SeriesList(ctx context.Context, a identity.Actor) ([]Series, error) {
	rows, err := s.seriesItems(ctx, s.DB.R)
	if err != nil {
		return nil, err
	}
	meta, err := s.seriesMeta(ctx, s.DB.R)
	if err != nil {
		return nil, err
	}
	groups := map[string][]seriesRow{}
	for _, r := range rows {
		k := foldLabel(r.name)
		groups[k] = append(groups[k], r)
	}
	out := []Series{}
	for k, g := range groups {
		m := meta[k]
		out = append(out, buildSeries(m.name, m.total, g))
	}
	sort.Slice(out, func(i, j int) bool { return platform.SortKey(out[i].Name) < platform.SortKey(out[j].Name) })
	return out, nil
}

// SeriesOf returns one series by name, or nil when no item has it.
func (s *Service) SeriesOf(ctx context.Context, name string) (*Series, error) {
	k := foldLabel(name)
	if k == "" {
		return nil, nil
	}
	rows, err := s.seriesItems(ctx, s.DB.R)
	if err != nil {
		return nil, err
	}
	var g []seriesRow
	for _, r := range rows {
		if foldLabel(r.name) == k {
			g = append(g, r)
		}
	}
	if len(g) == 0 {
		return nil, nil
	}
	meta, err := s.seriesMeta(ctx, s.DB.R)
	if err != nil {
		return nil, err
	}
	sr := buildSeries(meta[k].name, meta[k].total, g)
	return &sr, nil
}

// SeriesUpdate renames a series (merging spellings) and/or sets how many
// volumes it has.
type SeriesUpdate struct {
	Name    string `json:"name"`               // the series as it is now (any spelling)
	NewName string `json:"new_name,omitempty"` // rename every item to this
	Total   *int   `json:"total,omitempty"`    // 0 clears
}

// UpdateSeries applies a SeriesUpdate and returns the series.
func (s *Service) UpdateSeries(ctx context.Context, a identity.Actor, in SeriesUpdate) (*Series, error) {
	if !a.CanEdit() {
		return nil, platform.Forbidden("Only the owner and family members can change series.")
	}
	from := foldLabel(in.Name)
	if from == "" {
		return nil, platform.Invalid("series_required", "Name the series.")
	}
	target := strings.Join(strings.Fields(in.NewName), " ")
	if len([]rune(target)) > 300 {
		return nil, platform.Invalid("series_too_long", "Keep the series name under 300 characters.")
	}
	if in.Total != nil && (*in.Total < 0 || *in.Total > 9999) {
		return nil, platform.Invalid("bad_total", "The number of volumes is 1–9999 (0 = not known).")
	}
	now := s.Clock.Now()
	ts := storage.Now(now)
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := s.seriesItems(ctx, tx)
	if err != nil {
		return nil, err
	}
	var ids []string
	display := ""
	for _, r := range rows {
		if foldLabel(r.name) == from {
			ids = append(ids, r.id)
			display = r.name
		}
	}
	if len(ids) == 0 {
		return nil, platform.NotFound("No item is in this series.")
	}
	meta, err := s.seriesMeta(ctx, tx)
	if err != nil {
		return nil, err
	}
	key, name := from, display
	if m, ok := meta[from]; ok {
		name = m.name
	}
	if target != "" {
		for _, id := range ids {
			var old string
			if err := tx.QueryRowContext(ctx, `SELECT series_name FROM catalog_item WHERE id=?`, id).Scan(&old); err != nil {
				return nil, err
			}
			if old == target {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE catalog_item SET series_name=?, version=version+1, updated_by=?, updated_at=? WHERE id=?`, target, a.UserID, ts, id); err != nil {
				return nil, err
			}
			if err := audit.Record(ctx, tx, now, a, "item", id, id, "update", map[string]any{"series_name": old}, map[string]any{"series_name": target}); err != nil {
				return nil, err
			}
			if err := reindex(ctx, tx, id); err != nil {
				return nil, err
			}
		}
		key, name = foldLabel(target), target
		if key != from {
			// the total moves with the series unless the target has its own
			if _, ok := meta[key]; !ok {
				if m, ok := meta[from]; ok && m.total > 0 {
					if _, err := tx.ExecContext(ctx, `INSERT INTO catalog_series (name_folded, name, total, updated_at) VALUES (?,?,?,?)`, key, name, m.total, ts); err != nil {
						return nil, err
					}
				}
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM catalog_series WHERE name_folded=?`, from); err != nil {
				return nil, err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE catalog_series SET name=?, updated_at=? WHERE name_folded=?`, name, ts, key); err != nil {
			return nil, err
		}
	}
	if in.Total != nil {
		var total any
		if *in.Total > 0 {
			total = *in.Total
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO catalog_series (name_folded, name, total, updated_at) VALUES (?,?,?,?)
			ON CONFLICT(name_folded) DO UPDATE SET total=excluded.total, updated_at=excluded.updated_at`, key, name, total, ts); err != nil {
			return nil, err
		}
		if err := audit.Record(ctx, tx, now, a, "series", key, "", "update", nil, map[string]any{"name": name, "total": total}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.SeriesOf(ctx, name)
}

// seriesVolumesFor fills an item's other volumes (item page, CAT-100).
func (s *Service) seriesVolumesFor(ctx context.Context, it *Item) error {
	if it.SeriesName == "" {
		return nil
	}
	sr, err := s.SeriesOf(ctx, it.SeriesName)
	if err != nil || sr == nil {
		return err
	}
	it.Series = sr
	return nil
}
