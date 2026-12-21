// Package search keeps the folded full-text and trigram indexes and answers
// library searches in three layers: words, typo correction against the
// library's own vocabulary, and trigram similarity (SRCH-010..030).
package search

import (
	"context"
	"database/sql"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jkijewski/synlibris/backend/internal/platform"
)

// Querier is *sql.DB or *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

// Doc is the searchable text of one item.
type Doc struct {
	ItemID string
	Title  string // title, subtitle, original title
	People string
	Series string
	Other  string // publisher/label, subjects
	Notes  string // notes, track titles
}

// Index replaces the index entries of one item.
func Index(ctx context.Context, q Querier, d Doc) error {
	if err := Remove(ctx, q, d.ItemID); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO search_fts (item_id, title, people, series, other, notes) VALUES (?,?,?,?,?,?)`,
		d.ItemID, platform.Fold(d.Title), platform.Fold(d.People), platform.Fold(d.Series), platform.Fold(d.Other), platform.Fold(d.Notes)); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `INSERT INTO search_trigram (item_id, text) VALUES (?, ?)`, d.ItemID, platform.Fold(d.Title+" "+d.People))
	return err
}

// Remove deletes an item from the indexes.
func Remove(ctx context.Context, q Querier, itemID string) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM search_fts WHERE item_id=?`, itemID); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `DELETE FROM search_trigram WHERE item_id=?`, itemID)
	return err
}

// Clear empties both indexes ("Clear all data", EXP-130).
func Clear(ctx context.Context, q Querier) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM search_fts`); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `DELETE FROM search_trigram`)
	return err
}

// Result is the ranked list of matching item IDs.
type Result struct {
	IDs        []string
	Correction string // corrected query when typo correction was used ("" otherwise)
}

type term struct {
	text   string // folded
	phrase bool
	field  string // "" or "people"
	not    bool
}

// parse splits a query into words, "phrases", author:word and -word.
func parse(q string) []term {
	var out []term
	for i := 0; i < len(q); {
		r, w := utf8.DecodeRuneInString(q[i:])
		if unicode.IsSpace(r) {
			i += w
			continue
		}
		t := term{}
		if r == '-' {
			t.not = true
			i += w
		}
		rest := q[i:]
		for _, f := range []string{"author:", "autor:", "artist:"} {
			if strings.HasPrefix(strings.ToLower(rest), f) {
				t.field = "people"
				i += len(f)
				break
			}
		}
		if i < len(q) && q[i] == '"' {
			end := strings.IndexByte(q[i+1:], '"')
			var s string
			if end < 0 {
				s, i = q[i+1:], len(q)
			} else {
				s, i = q[i+1:i+1+end], i+end+2
			}
			t.text, t.phrase = strings.Join(words(platform.Fold(s)), " "), true
		} else {
			j := i
			for j < len(q) {
				r2, w2 := utf8.DecodeRuneInString(q[j:])
				if unicode.IsSpace(r2) {
					break
				}
				j += w2
			}
			t.text, i = strings.Join(words(platform.Fold(q[i:j])), " "), j
			t.phrase = strings.Contains(t.text, " ")
		}
		if t.text != "" {
			out = append(out, t)
		}
	}
	return out
}

// words splits folded text into index tokens (letters and digits).
func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

// matchExpr builds a safe FTS5 expression; every token is quoted (NFR-060).
func matchExpr(ts []term, prefix bool) string {
	var pos, neg []string
	for _, t := range ts {
		e := quote(t.text)
		if !t.phrase && prefix {
			e += "*"
		}
		if t.field != "" {
			e = t.field + " : " + e
		}
		if t.not {
			neg = append(neg, e)
		} else {
			pos = append(pos, e)
		}
	}
	if len(pos) == 0 {
		return ""
	}
	expr := strings.Join(pos, " AND ")
	for _, n := range neg {
		expr = "(" + expr + ") NOT " + n
	}
	return expr
}

const limitIDs = 500

// Search runs the three layers and merges them without duplicates.
func Search(ctx context.Context, db Querier, q string) (Result, error) {
	ts := parse(q)
	if len(ts) == 0 {
		return Result{}, nil
	}
	seen := map[string]bool{}
	// Items matching a -word are excluded from every layer.
	for _, t := range ts {
		if t.not {
			pos := t
			pos.not = false
			ids, err := words1(ctx, db, matchExpr([]term{pos}, !t.phrase))
			if err != nil {
				return Result{}, err
			}
			for _, id := range ids {
				seen[id] = true
			}
		}
	}
	var res Result
	add := func(ids []string) {
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				res.IDs = append(res.IDs, id)
			}
		}
	}
	ids, err := words1(ctx, db, matchExpr(ts, true))
	if err != nil {
		return res, err
	}
	add(ids)
	if len(res.IDs) >= 3 {
		return res, nil
	}
	// Layer 2: correct words that are not in the library's vocabulary.
	corrected, changed, err := correct(ctx, db, ts)
	if err != nil {
		return res, err
	}
	if changed {
		ids, err := words1(ctx, db, matchExpr(corrected, false))
		if err != nil {
			return res, err
		}
		if len(ids) > 0 {
			var parts []string
			for _, t := range corrected {
				if !t.not {
					parts = append(parts, t.text)
				}
			}
			res.Correction = strings.Join(parts, " ")
		}
		add(ids)
	}
	// Layer 3: trigram similarity over title and people.
	ids, err = trigram(ctx, db, ts)
	if err != nil {
		return res, err
	}
	add(ids)
	return res, nil
}

func words1(ctx context.Context, db Querier, expr string) ([]string, error) {
	if expr == "" {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT item_id FROM search_fts WHERE search_fts MATCH ? ORDER BY bm25(search_fts, 0, 10.0, 5.0, 2.0, 1.0, 1.0) LIMIT ?`, expr, limitIDs)
	if err != nil {
		return nil, err
	}
	return scanIDs(rows)
}

func scanIDs(rows *sql.Rows) ([]string, error) {
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func correct(ctx context.Context, db Querier, ts []term) ([]term, bool, error) {
	var vocab []string
	load := func() error {
		if vocab != nil {
			return nil
		}
		rows, err := db.QueryContext(ctx, `SELECT term FROM search_vocab`)
		if err != nil {
			return err
		}
		vocab, err = scanIDs(rows)
		if vocab == nil {
			vocab = []string{}
		}
		return err
	}
	out := make([]term, len(ts))
	changed := false
	for i, t := range ts {
		out[i] = t
		if t.not {
			continue
		}
		var fixed []string
		for w := range strings.FieldsSeq(t.text) {
			var n int
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM search_vocab WHERE term=?`, w).Scan(&n); err != nil {
				return nil, false, err
			}
			if n > 0 || utf8.RuneCountInString(w) < 3 {
				fixed = append(fixed, w)
				continue
			}
			if err := load(); err != nil {
				return nil, false, err
			}
			maxD := 1
			if utf8.RuneCountInString(w) > 5 {
				maxD = 2
			}
			best, bestD := "", maxD+1
			for _, v := range vocab {
				if abs(utf8.RuneCountInString(v)-utf8.RuneCountInString(w)) > maxD {
					continue
				}
				if d := damerau(w, v, maxD); d < bestD || d == bestD && d <= maxD && v < best {
					best, bestD = v, d
				}
			}
			if best != "" && bestD <= maxD {
				fixed = append(fixed, best)
				changed = true
			} else {
				fixed = append(fixed, w)
			}
		}
		out[i].text = strings.Join(fixed, " ")
	}
	return out, changed, nil
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// damerau returns the optimal-string-alignment distance, or max+1 if larger.
func damerau(a, b string, max int) int {
	ra, rb := []rune(a), []rune(b)
	la, lb := len(ra), len(rb)
	d := make([][]int, la+1)
	for i := range d {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		d[0][j] = j
	}
	for i := 1; i <= la; i++ {
		rowMin := max + 1
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			v := min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				v = min(v, d[i-2][j-2]+1)
			}
			d[i][j] = v
			rowMin = min(rowMin, v)
		}
		if rowMin > max {
			return max + 1
		}
	}
	return d[la][lb]
}

func trigram(ctx context.Context, db Querier, ts []term) ([]string, error) {
	grams := map[string]bool{}
	var list []string
	for _, t := range ts {
		if t.not {
			continue
		}
		for w := range strings.FieldsSeq(t.text) {
			r := []rune(w)
			for i := 0; i+3 <= len(r); i++ {
				g := string(r[i : i+3])
				if !grams[g] {
					grams[g] = true
					list = append(list, quote(g))
				}
			}
		}
	}
	if len(list) == 0 {
		return nil, nil
	}
	// Rank by how many query trigrams an item shares; require at least 40 %.
	rows, err := db.QueryContext(ctx, `SELECT item_id, text FROM search_trigram WHERE search_trigram MATCH ? LIMIT 2000`, strings.Join(list, " OR "))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type hit struct {
		id string
		n  int
	}
	var hits []hit
	for rows.Next() {
		var id, text string
		if err := rows.Scan(&id, &text); err != nil {
			return nil, err
		}
		n := 0
		for g := range grams {
			if strings.Contains(text, g) {
				n++
			}
		}
		if n*10 >= len(grams)*4 {
			hits = append(hits, hit{id, n})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// stable sort by score desc
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].n > hits[j-1].n; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	var ids []string
	for i, h := range hits {
		if i >= 50 {
			break
		}
		ids = append(ids, h.id)
	}
	return ids, nil
}
