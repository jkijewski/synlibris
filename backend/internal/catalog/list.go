package catalog

import (
	"context"
	"database/sql"
	"encoding/base64"
	"strconv"
	"strings"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"

	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/search"
)

// ListQuery is a library search with filters (SRCH-010..050, CAT-060).
type ListQuery struct {
	Q         string
	Media     string
	Status    string // in_library (default, incl. lent out), lent_out, borrowed, former, all
	Language  string
	Favourite bool
	Read      string // not_read, partly, read
	YearFrom  int
	YearTo    int
	Location  string // a place's id, or "none" for copies without one (CAT-080)
	Series    string // a series name, any spelling (CAT-100)
	// Report links (SRCH-060..090): Language "none" = no language,
	// YearNone = no year, Genre a genre or "none", Person a maker's name,
	// Missing one of cover, code, year, genre, Added a month "2026-12".
	YearNone bool
	Genre    string
	Person   string
	Missing  string
	Added    string
	Sort     string // relevance (default with q), title, author, year, added
	Desc     bool
	Cursor   string
	Limit    int
}

// ListResult is one page.
type ListResult struct {
	Items      []Summary `json:"items"`
	NextCursor string    `json:"next_cursor,omitempty"`
	Correction string    `json:"correction,omitempty"`
	// Value adds up the entered values of the listed copies; first page only
	// (CAT-120). The HTTP layer adds the currency.
	Value *ValueSum `json:"value,omitempty"`
}

// ValueSum is the value of the copies a list shows: only entered values
// count, so it says how many copies have one (CAT-120).
type ValueSum struct {
	Total     float64 `json:"total"`
	WithValue int     `json:"with_value"`
	Copies    int     `json:"copies"`
	Currency  string  `json:"currency,omitempty"`
}

func encodeCursor(off int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o:" + strconv.Itoa(off)))
}

func decodeCursor(c string) int {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil || !strings.HasPrefix(string(b), "o:") {
		return 0
	}
	n, _ := strconv.Atoi(string(b[2:]))
	if n < 0 {
		return 0
	}
	return n
}

// statusCond picks the copies a status filter is about (CAT-060).
func statusCond(status string) (string, []any, error) {
	cond := "c.deleted_at IS NULL"
	switch status {
	case "", "owned":
		// the family's own copies, at home or lent out (the default of older apps and of shares)
		cond += " AND c.status IN ('in_library','lent_out')"
	case "current":
		// everything the family has now: own copies (at home or lent out) and borrowed ones
		cond += " AND c.status IN ('in_library','lent_out','borrowed')"
	case StatusInLibrary, StatusLentOut, StatusBorrowed, StatusFormer:
		cond += " AND c.status = ?"
		return cond, []any{status}, nil
	case "all":
	default:
		return "", nil, platform.Invalid("bad_status", "Unknown status filter.")
	}
	return cond, nil, nil
}

// List returns one page of the library.
func (s *Service) List(ctx context.Context, a identity.Actor, q ListQuery) (*ListResult, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	off := decodeCursor(q.Cursor)
	res := &ListResult{Items: []Summary{}}
	f, err := s.listFilter(ctx, q, res)
	if err != nil || f.none {
		return res, err
	}
	if off == 0 {
		if res.Value, err = s.valueSum(ctx, f); err != nil {
			return nil, err
		}
	}
	// the reader's own marks narrow the list but not the value sum
	if q.Favourite || q.Read != "" {
		cond := "EXISTS (SELECT 1 FROM reading_mark m WHERE m.item_id=i.id AND m.user_id=?"
		f.args = append(f.args, a.UserID)
		if q.Favourite {
			cond += " AND m.favourite=1"
		}
		if q.Read != "" {
			cond += " AND m.status=?"
			f.args = append(f.args, q.Read)
		}
		f.where = append(f.where, cond+")")
	}
	sortSQL, err := listOrder(q, f.order != nil)
	if err != nil {
		return nil, err
	}
	sqlq := `SELECT i.id, i.media_type, i.title, COALESCE(i.subtitle,''), COALESCE(i.published_year,0), COALESCE(i.publisher,''), i.cover_path IS NOT NULL, i.never_expose,
		(SELECT group_concat(p.name, ', ') FROM (SELECT p.name FROM catalog_contributor c JOIN catalog_person p ON p.id=c.person_id WHERE c.item_id=i.id ORDER BY c.position LIMIT 3) p),
		(SELECT group_concat(status) FROM catalog_copy c WHERE c.item_id=i.id AND c.deleted_at IS NULL),
		COALESCE((SELECT m.favourite FROM reading_mark m WHERE m.item_id=i.id AND m.user_id=?),0),
		COALESCE((SELECT m.status FROM reading_mark m WHERE m.item_id=i.id AND m.user_id=?),''),
		COALESCE(i.series_name,''), COALESCE(i.series_number,'')
		FROM catalog_item i WHERE ` + strings.Join(f.where, " AND ")
	args := append([]any{a.UserID, a.UserID}, f.args...)
	if sortSQL != "" {
		sqlq += " ORDER BY " + sortSQL + " LIMIT ? OFFSET ?"
		args = append(args, q.Limit+1, off)
	}
	all, err := s.scanSummaries(ctx, sqlq, args)
	if err != nil {
		return nil, err
	}
	if sortSQL == "" {
		// keep the search ranking, then page in Go
		all = rankAs(all, f.order)
		if off > len(all) {
			off = len(all)
		}
		all = all[off:]
	}
	if len(all) > q.Limit {
		res.NextCursor = encodeCursor(off + q.Limit)
		all = all[:q.Limit]
	}
	res.Items = append(res.Items, all...)
	return res, nil
}

// listPlan is the WHERE clause of a library list. copyCond picks the copies
// that the status and place filters are about; an item is listed when one of
// its copies matches both.
type listPlan struct {
	where    []string
	args     []any
	order    []string // search ranking, nil without a search
	copyCond string
	copyArgs []any
	none     bool // a filter already found nothing
}

func (p *listPlan) in(col string, vals []any) {
	p.where = append(p.where, col+" IN ("+strings.TrimSuffix(strings.Repeat("?,", len(vals)), ",")+")")
	p.args = append(p.args, vals...)
}

// listFilter turns the query's filters into SQL; a search also sets the
// spelling correction on res.
func (s *Service) listFilter(ctx context.Context, q ListQuery, res *ListResult) (*listPlan, error) {
	p := &listPlan{where: []string{"i.deleted_at IS NULL"}, args: []any{}}
	if strings.TrimSpace(q.Q) != "" {
		r, err := search.Search(ctx, s.DB.R, q.Q)
		if err != nil {
			return nil, err
		}
		res.Correction = r.Correction
		if len(r.IDs) == 0 {
			p.none = true
			return p, nil
		}
		p.order = r.IDs
		p.in("i.id", anys(r.IDs))
	}
	if fam, ok := strings.CutPrefix(q.Media, "family:"); ok {
		// every type of a family: "family:music" = CD, vinyl, cassette (CAT-020)
		types := mediatype.Of(mediatype.Family(fam))
		if len(types) == 0 {
			types = []string{""}
		}
		p.in("i.media_type", anys(types))
	} else if q.Media != "" {
		p.where = append(p.where, "i.media_type = ?")
		p.args = append(p.args, q.Media)
	}
	if q.YearFrom > 0 {
		p.where = append(p.where, "i.published_year >= ?")
		p.args = append(p.args, q.YearFrom)
	}
	if q.YearTo > 0 {
		p.where = append(p.where, "i.published_year <= ?")
		p.args = append(p.args, q.YearTo)
	}
	if q.Language == "none" {
		p.where = append(p.where, "COALESCE(TRIM(i.language),'') = ''")
	} else if q.Language != "" {
		p.where = append(p.where, "i.language = ?")
		p.args = append(p.args, q.Language)
	}
	if q.YearNone {
		p.where = append(p.where, "COALESCE(i.published_year,0) = 0")
	}
	if q.Added != "" {
		// a month of adding, "2026-12" (SRCH-060)
		p.where = append(p.where, "substr(i.created_at,1,7) = ?")
		p.args = append(p.args, q.Added)
	}
	if q.Genre != "" || q.Person != "" || q.Missing != "" {
		ids, err := s.reportMatches(ctx, q)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			p.none = true
			return p, nil
		}
		ph, a2 := placeholders(ids)
		p.where = append(p.where, "i.id IN ("+ph+")")
		p.args = append(p.args, a2...)
	}
	if q.Series != "" {
		rows, err := s.seriesItems(ctx, s.DB.R)
		if err != nil {
			return nil, err
		}
		k := foldLabel(q.Series)
		ids := []any{}
		for _, r := range rows {
			if foldLabel(r.name) == k {
				ids = append(ids, r.id)
			}
		}
		if len(ids) == 0 {
			p.none = true
			return p, nil
		}
		p.in("i.id", ids)
	}
	var err error
	if p.copyCond, p.copyArgs, err = statusCond(q.Status); err != nil {
		return nil, err
	}
	switch q.Location {
	case "":
	case "none":
		p.copyCond += " AND c.location_id IS NULL"
	default:
		p.copyCond += " AND c.location_id = ?"
		p.copyArgs = append(p.copyArgs, q.Location)
	}
	if p.copyCond != "c.deleted_at IS NULL" {
		p.where = append(p.where, "EXISTS (SELECT 1 FROM catalog_copy c WHERE c.item_id=i.id AND "+p.copyCond+")")
		p.args = append(p.args, p.copyArgs...)
	}
	return p, nil
}

// valueSum adds up the copies a list is about (CAT-120), on its first page.
func (s *Service) valueSum(ctx context.Context, p *listPlan) (*ValueSum, error) {
	v := &ValueSum{}
	args := append(append([]any{}, p.copyArgs...), p.args...)
	err := s.DB.R.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(c.current_value), COALESCE(SUM(c.current_value),0) FROM catalog_copy c
		JOIN catalog_item i ON i.id=c.item_id WHERE `+p.copyCond+` AND `+strings.Join(p.where, " AND "), args...).Scan(&v.Copies, &v.WithValue, &v.Total)
	return v, err
}

// listOrder is the ORDER BY of a list; "" keeps a search's own ranking.
func listOrder(q ListQuery, searched bool) (string, error) {
	dir := " ASC"
	if q.Desc {
		dir = " DESC"
	}
	switch q.Sort {
	case "", "relevance":
		if searched {
			return "", nil
		}
		return "i.title_sort" + dir + ", i.id", nil
	case "title":
		return "i.title_sort" + dir + ", i.id", nil
	case "year":
		return "COALESCE(i.published_year, 0)" + dir + ", i.title_sort, i.id", nil
	case "added":
		return "i.created_at" + dir + ", i.id", nil
	case "author":
		return `COALESCE((SELECT p.name_folded FROM catalog_contributor c JOIN catalog_person p ON p.id=c.person_id WHERE c.item_id=i.id ORDER BY c.position LIMIT 1), '~')` + dir + ", i.title_sort, i.id", nil
	}
	return "", platform.Invalid("bad_sort", "Unknown sort order.")
}

func (s *Service) scanSummaries(ctx context.Context, sqlq string, args []any) ([]Summary, error) {
	rows, err := s.DB.R.QueryContext(ctx, sqlq, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []Summary
	for rows.Next() {
		var sm Summary
		var people, statuses sql.NullString
		if err := rows.Scan(&sm.ID, &sm.MediaType, &sm.Title, &sm.Subtitle, &sm.PublishedYear, &sm.Publisher, &sm.HasCover, &sm.NeverExpose,
			&people, &statuses, &sm.Favourite, &sm.ReadStatus, &sm.SeriesName, &sm.SeriesNumber); err != nil {
			return nil, err
		}
		sm.People = people.String
		sm.Statuses = []string{}
		if statuses.Valid {
			sm.Statuses = strings.Split(statuses.String, ",")
		}
		sm.Copies = len(sm.Statuses)
		all = append(all, sm)
	}
	return all, rows.Err()
}

// rankAs puts the summaries in the search's order.
func rankAs(all []Summary, order []string) []Summary {
	pos := map[string]int{}
	for i, id := range order {
		pos[id] = i
	}
	ranked := make([]Summary, len(order))
	present := make([]bool, len(order))
	for _, sm := range all {
		ranked[pos[sm.ID]] = sm
		present[pos[sm.ID]] = true
	}
	out := all[:0]
	for i, ok := range present {
		if ok {
			out = append(out, ranked[i])
		}
	}
	return out
}

func anys(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// Counts for the home screen and health (CAT-060: in library + lent out).
type Counts struct {
	Items    int `json:"items"`
	Copies   int `json:"copies"`
	LentOut  int `json:"lent_out"`
	Borrowed int `json:"borrowed"`
}

// Count returns library counts.
func (s *Service) Count(ctx context.Context, a identity.Actor) (Counts, error) {
	var c Counts
	err := s.DB.R.QueryRowContext(ctx, `SELECT COUNT(DISTINCT i.id), COUNT(c.id), COALESCE(SUM(c.status='lent_out'),0), COALESCE((SELECT COUNT(*) FROM catalog_copy b WHERE b.status='borrowed' AND b.deleted_at IS NULL),0)
		FROM catalog_item i JOIN catalog_copy c ON c.item_id=i.id AND c.deleted_at IS NULL AND c.status IN ('in_library','lent_out')
		WHERE i.deleted_at IS NULL`).Scan(&c.Items, &c.Copies, &c.LentOut, &c.Borrowed)
	return c, err
}

// Recent lists the latest additions.
func (s *Service) Recent(ctx context.Context, a identity.Actor, n int) ([]Summary, error) {
	r, err := s.List(ctx, a, ListQuery{Sort: "added", Desc: true, Limit: n, Status: "all"})
	if err != nil {
		return nil, err
	}
	return r.Items, nil
}
