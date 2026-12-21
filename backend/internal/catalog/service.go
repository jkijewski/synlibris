package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"

	"github.com/jkijewski/synlibris/backend/internal/audit"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/platform"
	"github.com/jkijewski/synlibris/backend/internal/search"
	"github.com/jkijewski/synlibris/backend/internal/storage"
)

// Enqueuer schedules background work in the caller's transaction (outbox).
type Enqueuer interface {
	EnqueueTx(ctx context.Context, tx *sql.Tx, kind string, payload any) error
	Wake()
}

// Service implements the catalogue use cases.
type Service struct {
	DB    *storage.DB
	Clock platform.Clock
	Jobs  Enqueuer // may be nil in tests
	// CopyLeft, when set, is told when a copy leaves the library, so an open
	// loan of it is closed in the same transaction (LEND-050).
	CopyLeft CopyLeftHook
	// CopyAdded, when set, is told when a copy joins the library (not a
	// borrowed one), so the adder's wishlist entry can close (WISH-040).
	CopyAdded CopyAddedHook
}

const itemCols = `id, media_type, title, COALESCE(subtitle,''), COALESCE(original_title,''), COALESCE(publisher,''), COALESCE(published_year,0),
	COALESCE(language,''), COALESCE(edition,''), COALESCE(format_detail,''), COALESCE(pages,0), COALESCE(runtime,0), COALESCE(description,''),
	COALESCE(notes,''), COALESCE(series_name,''), COALESCE(series_number,''), COALESCE(cover_path,''), COALESCE(cover_source,''), COALESCE(cover_source_url,''), COALESCE(cover_origin_url,''),
	COALESCE(cover_fetched_at,''), COALESCE(cover_licence_class,''), COALESCE(cover_licence_note,''), extra,
	entered_by_hand, never_expose, version, created_at, updated_at, COALESCE(created_by,''), COALESCE(deleted_at,'')`

type scanner interface{ Scan(dest ...any) error }

func scanItem(r scanner) (*Item, error) {
	var it Item
	var extra string
	err := r.Scan(&it.ID, &it.MediaType, &it.Title, &it.Subtitle, &it.OriginalTitle, &it.Publisher, &it.PublishedYear, &it.Language, &it.Edition,
		&it.FormatDetail, &it.Pages, &it.Runtime, &it.Description, &it.Notes, &it.SeriesName, &it.SeriesNumber, &it.coverPath, &it.CoverSource, &it.coverURL, &it.coverOrigin,
		&it.coverFetched, &it.coverClass, &it.coverNote,
		&extra, &it.EnteredByHand, &it.NeverExpose, &it.Version, &it.CreatedAt, &it.UpdatedAt, &it.CreatedBy, &it.DeletedAt)
	if err != nil {
		return nil, err
	}
	it.HasCover = it.coverPath != ""
	if extra != "" && extra != "{}" {
		it.Extra = json.RawMessage(extra)
	}
	return &it, nil
}

func clean(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max])
	}
	return s
}

func validateItem(in *ItemInput) error {
	in.Title = clean(in.Title, 500)
	if in.Title == "" {
		return platform.Invalid("title_required", "Enter a title.")
	}
	if in.MediaType == "" {
		in.MediaType = "book"
	}
	if !mediatype.Valid(in.MediaType) {
		return platform.Invalid("bad_media_type", "Unknown media type.")
	}
	if in.PublishedYear < 0 || in.PublishedYear > 3000 {
		return platform.Invalid("bad_year", "The year is not valid.")
	}
	if len(in.Extra) > 0 && !json.Valid(in.Extra) {
		return platform.Invalid("bad_extra", "Extra fields must be JSON.")
	}
	if len(in.Contributors) > 200 || len(in.Identifiers) > 50 {
		return platform.Invalid("too_many", "Too many people or identifiers.")
	}
	return nil
}

func nz(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nzi(i int) any {
	if i == 0 {
		return nil
	}
	return i
}

// Create adds an item with its first copy (CAT-010). Cover URLs from a lookup
// are downloaded in the background (LKP-130).
func (s *Service) Create(ctx context.Context, a identity.Actor, in ItemInput) (*Item, error) {
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	id, err := s.CreateTx(ctx, tx, a, in)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if s.Jobs != nil {
		s.Jobs.Wake()
	}
	return s.Get(ctx, a, id)
}

// CreateTx adds an item inside the caller's transaction (import batches,
// IMP-040) and returns its id; the caller wakes the job queue after commit.
func (s *Service) CreateTx(ctx context.Context, tx *sql.Tx, a identity.Actor, in ItemInput) (string, error) {
	if !a.CanEdit() {
		return "", platform.Forbidden("Only the owner and family members can add items.")
	}
	if err := validateItem(&in); err != nil {
		return "", err
	}
	now := s.Clock.Now()
	ts := storage.Now(now)
	id := platform.NewID()
	extra := "{}"
	if len(in.Extra) > 0 {
		extra = string(in.Extra)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO catalog_item (id, media_type, title, title_sort, subtitle, original_title, publisher, published_year, language, edition,
		format_detail, pages, runtime, description, notes, series_name, series_number, extra, entered_by_hand, never_expose, created_by, updated_by, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, in.MediaType, in.Title, platform.SortKey(in.Title), nz(clean(in.Subtitle, 500)), nz(clean(in.OriginalTitle, 500)), nz(clean(in.Publisher, 300)),
		nzi(in.PublishedYear), nz(clean(in.Language, 20)), nz(clean(in.Edition, 200)), nz(clean(in.FormatDetail, 200)), nzi(in.Pages), nzi(in.Runtime),
		nz(clean(in.Description, 20000)), nz(clean(in.Notes, 20000)), nz(clean(in.SeriesName, 300)), nz(clean(in.SeriesNumber, 30)), extra,
		in.EnteredByHand, in.NeverExpose, a.UserID, a.UserID, ts, ts)
	if err != nil {
		return "", err
	}
	if err := setContributors(ctx, tx, id, in.Contributors); err != nil {
		return "", err
	}
	if err := setIdentifiers(ctx, tx, id, in.Identifiers); err != nil {
		return "", err
	}
	for _, fs := range in.FieldSources {
		at := fs.FetchedAt
		if at == "" {
			at = ts
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO catalog_field_source VALUES (?,?,?,?)`, id, clean(fs.Field, 50), clean(fs.Provider, 50), at); err != nil {
			return "", err
		}
	}
	cin := in.Copy
	if cin == nil {
		cin = &CopyInput{}
	}
	if _, err := s.addCopyTx(ctx, tx, a, now, id, *cin); err != nil {
		return "", err
	}
	if err := reindex(ctx, tx, id); err != nil {
		return "", err
	}
	if err := audit.Record(ctx, tx, now, a, "item", id, id, "create", nil, map[string]any{"title": in.Title, "media_type": in.MediaType}); err != nil {
		return "", err
	}
	if len(in.CoverURLs) > 0 && s.Jobs != nil {
		if len(in.CoverURLs) > 10 {
			in.CoverURLs = in.CoverURLs[:10]
		}
		if err := s.Jobs.EnqueueTx(ctx, tx, "fetch_cover", map[string]any{"item_id": id, "urls": in.CoverURLs}); err != nil {
			return "", err
		}
	}
	return id, nil
}

func setContributors(ctx context.Context, tx *sql.Tx, itemID string, cs []Contributor) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM catalog_contributor WHERE item_id=?`, itemID); err != nil {
		return err
	}
	for i, c := range cs {
		name := clean(c.Name, 300)
		if name == "" {
			continue
		}
		role := clean(c.Role, 40)
		if role == "" {
			role = "author"
		}
		folded := platform.Fold(name)
		var pid string
		err := tx.QueryRowContext(ctx, `SELECT id FROM catalog_person WHERE name_folded=?`, folded).Scan(&pid)
		if errors.Is(err, sql.ErrNoRows) {
			pid = platform.NewID()
			_, err = tx.ExecContext(ctx, `INSERT INTO catalog_person VALUES (?,?,?)`, pid, name, folded)
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO catalog_contributor VALUES (?,?,?,?)`, itemID, pid, role, i); err != nil {
			return err
		}
	}
	return nil
}

func setIdentifiers(ctx context.Context, tx *sql.Tx, itemID string, ids []Identifier) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM catalog_identifier WHERE item_id=?`, itemID); err != nil {
		return err
	}
	for _, i := range ids {
		k, v := clean(i.Kind, 30), clean(i.Value, 100)
		if k == "" || v == "" {
			continue
		}
		if k == "isbn13" || k == "isbn10" || k == "ean" || k == "upc" || k == "issn" {
			v = strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(v))
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO catalog_identifier VALUES (?,?,?)`, itemID, k, v); err != nil {
			return err
		}
	}
	return nil
}

// reindex rebuilds the search document of one item from its tables.
func reindex(ctx context.Context, tx *sql.Tx, id string) error {
	var deleted sql.NullString
	var d search.Doc
	var title, sub, orig, pub, series, notes, extra string
	err := tx.QueryRowContext(ctx, `SELECT title, COALESCE(subtitle,''), COALESCE(original_title,''), COALESCE(publisher,''), COALESCE(series_name,''),
		COALESCE(notes,''), extra, deleted_at FROM catalog_item WHERE id=?`, id).Scan(&title, &sub, &orig, &pub, &series, &notes, &extra, &deleted)
	if err != nil {
		return err
	}
	if deleted.Valid {
		return search.Remove(ctx, tx, id)
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.name FROM catalog_contributor c JOIN catalog_person p ON p.id=c.person_id WHERE c.item_id=? ORDER BY c.position`, id)
	if err != nil {
		return err
	}
	var people []string
	for rows.Next() {
		var n string
		rows.Scan(&n)
		people = append(people, n)
	}
	rows.Close()
	var ex struct {
		Subjects []string `json:"subjects"`
		Tracks   []struct {
			Title string `json:"title"`
		} `json:"tracks"`
		Label string `json:"label"`
		// Parts of a box set (CAT-110): their titles and people are found too.
		Parts []struct {
			Title  string `json:"title"`
			People string `json:"people"`
			Code   string `json:"code"`
		} `json:"parts"`
	}
	_ = json.Unmarshal([]byte(extra), &ex)
	var tracks []string
	for _, t := range ex.Tracks {
		tracks = append(tracks, t.Title)
	}
	for _, p := range ex.Parts {
		tracks = append(tracks, p.Title)
		if p.People != "" {
			people = append(people, p.People)
		}
	}
	d = search.Doc{ItemID: id, Title: strings.Join([]string{title, sub, orig}, " "), People: strings.Join(people, " "), Series: series,
		Other: strings.Join(append([]string{pub, ex.Label}, ex.Subjects...), " "), Notes: notes + " " + strings.Join(tracks, " ")}
	return search.Index(ctx, tx, d)
}

// Get loads an item with copies, people, identifiers and marks.
func (s *Service) Get(ctx context.Context, a identity.Actor, id string) (*Item, error) {
	it, err := scanItem(s.DB.R.QueryRowContext(ctx, `SELECT `+itemCols+` FROM catalog_item WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && it.DeletedAt != "" && !a.IsOwner()) {
		return nil, platform.NotFound("No such item.")
	}
	if err != nil {
		return nil, err
	}
	db := s.DB.R
	rows, err := db.QueryContext(ctx, `SELECT p.name, c.role FROM catalog_contributor c JOIN catalog_person p ON p.id=c.person_id WHERE c.item_id=? ORDER BY c.position`, id)
	if err != nil {
		return nil, err
	}
	it.Contributors = []Contributor{}
	for rows.Next() {
		var c Contributor
		rows.Scan(&c.Name, &c.Role)
		it.Contributors = append(it.Contributors, c)
	}
	rows.Close()
	rows, err = db.QueryContext(ctx, `SELECT kind, value FROM catalog_identifier WHERE item_id=? ORDER BY kind`, id)
	if err != nil {
		return nil, err
	}
	it.Identifiers = []Identifier{}
	for rows.Next() {
		var i Identifier
		rows.Scan(&i.Kind, &i.Value)
		it.Identifiers = append(it.Identifiers, i)
	}
	rows.Close()
	it.Copies, err = s.copies(ctx, id)
	if err != nil {
		return nil, err
	}
	rows, err = db.QueryContext(ctx, `SELECT field, provider, fetched_at FROM catalog_field_source WHERE item_id=? ORDER BY field`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var f FieldSource
		rows.Scan(&f.Field, &f.Provider, &f.FetchedAt)
		it.FieldSources = append(it.FieldSources, f)
	}
	rows.Close()
	if it.HasCover {
		// the note of the source's current terms (one table); the one stored when the cover was taken only when
		// the source is no longer known (LKP-150)
		l := LicenceOf(it.CoverSource)
		if _, known := licences[it.CoverSource]; !known && it.coverNote != "" {
			l.Class, l.Note = it.coverClass, it.coverNote
		}
		l.SourceURL, l.ImageURL, l.FetchedAt = it.coverURL, it.coverOrigin, it.coverFetched
		for _, f := range it.FieldSources {
			if f.Field == "cover" && l.FetchedAt == "" {
				l.FetchedAt = f.FetchedAt
			}
		}
		// the cover's size, so a small one (a source's preview) can be told
		_ = db.QueryRowContext(ctx, `SELECT COALESCE(cover_px,0) FROM catalog_item WHERE id=?`, id).Scan(&l.Px)
		it.CoverLicence = &l
	}
	rows, err = db.QueryContext(ctx, `SELECT m.user_id, u.name, COALESCE(m.status,''), COALESCE(m.progress,''), COALESCE(m.finished_on,''), COALESCE(m.note,''),
		COALESCE(m.rating,0), m.favourite FROM reading_mark m JOIN identity_user u ON u.id=m.user_id WHERE m.item_id=? ORDER BY u.name`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m Marks
		rows.Scan(&m.UserID, &m.UserName, &m.Status, &m.Progress, &m.FinishedOn, &m.Note, &m.Rating, &m.Favourite)
		if m.UserID == a.UserID {
			mm := m
			it.MyMarks = &mm
		} else {
			it.OtherMarks = append(it.OtherMarks, m)
		}
	}
	rows.Close()
	if err := s.seriesVolumesFor(ctx, it); err != nil {
		return nil, err
	}
	return it, nil
}

// PreconditionError carries who changed the record last (CAT-030).
type PreconditionError struct {
	ChangedBy string
	ChangedAt string
	Version   int
}

func (e *PreconditionError) Error() string {
	return fmt.Sprintf("changed by %s at %s", e.ChangedBy, e.ChangedAt)
}

// Unwrap lets errors.Is match platform.ErrPrecondition.
func (e *PreconditionError) Unwrap() error { return platform.ErrPrecondition }

// Update applies a patch if the client's version matches (ETag, CAT-030).
// ifVersion 0 means "overwrite" and is only used after the user chose Overwrite.
func (s *Service) Update(ctx context.Context, a identity.Actor, id string, ifVersion int, p ItemPatch) (*Item, error) {
	if !a.CanEdit() {
		return nil, platform.Forbidden("Only the owner and family members can edit items.")
	}
	old, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if old.DeletedAt != "" {
		return nil, platform.NotFound("The item was deleted.")
	}
	if ifVersion != 0 && ifVersion != old.Version {
		var by string
		_ = s.DB.R.QueryRowContext(ctx, `SELECT COALESCE(u.name,'') FROM catalog_item i LEFT JOIN identity_user u ON u.id=i.updated_by WHERE i.id=?`, id).Scan(&by)
		return nil, &PreconditionError{ChangedBy: by, ChangedAt: old.UpdatedAt, Version: old.Version}
	}
	sets := []string{}
	args := []any{}
	oldV, newV := map[string]any{}, map[string]any{}
	str := func(col string, cur string, v *string, max int) {
		if v == nil {
			return
		}
		nv := clean(*v, max)
		if nv == cur {
			return
		}
		sets = append(sets, col+"=?")
		args = append(args, nz(nv))
		oldV[col], newV[col] = cur, nv
	}
	num := func(col string, cur int, v *int) {
		if v == nil || *v == cur {
			return
		}
		sets = append(sets, col+"=?")
		args = append(args, nzi(*v))
		oldV[col], newV[col] = cur, *v
	}
	if p.Title != nil {
		if clean(*p.Title, 500) == "" {
			return nil, platform.Invalid("title_required", "Enter a title.")
		}
		if t := clean(*p.Title, 500); t != old.Title {
			sets = append(sets, "title_sort=?")
			args = append(args, platform.SortKey(t))
		}
	}
	if p.MediaType != nil && !mediatype.Valid(*p.MediaType) {
		return nil, platform.Invalid("bad_media_type", "Unknown media type.")
	}
	str("media_type", old.MediaType, p.MediaType, 20)
	str("title", old.Title, p.Title, 500)
	str("subtitle", old.Subtitle, p.Subtitle, 500)
	str("original_title", old.OriginalTitle, p.OriginalTitle, 500)
	str("publisher", old.Publisher, p.Publisher, 300)
	num("published_year", old.PublishedYear, p.PublishedYear)
	str("language", old.Language, p.Language, 20)
	str("edition", old.Edition, p.Edition, 200)
	str("format_detail", old.FormatDetail, p.FormatDetail, 200)
	num("pages", old.Pages, p.Pages)
	num("runtime", old.Runtime, p.Runtime)
	str("description", old.Description, p.Description, 20000)
	str("notes", old.Notes, p.Notes, 20000)
	str("series_name", old.SeriesName, p.SeriesName, 300)
	str("series_number", old.SeriesNumber, p.SeriesNumber, 30)
	if p.Extra != nil {
		if !json.Valid(*p.Extra) {
			return nil, platform.Invalid("bad_extra", "Extra fields must be JSON.")
		}
		if string(*p.Extra) != string(old.Extra) {
			sets = append(sets, "extra=?")
			args = append(args, string(*p.Extra))
			oldV["extra"], newV["extra"] = old.Extra, *p.Extra
		}
	}
	if p.NeverExpose != nil && *p.NeverExpose != old.NeverExpose {
		sets = append(sets, "never_expose=?")
		args = append(args, *p.NeverExpose)
		oldV["never_expose"], newV["never_expose"] = old.NeverExpose, *p.NeverExpose
	}
	if p.Contributors != nil && !reflect.DeepEqual(*p.Contributors, old.Contributors) {
		oldV["contributors"], newV["contributors"] = old.Contributors, *p.Contributors
	}
	if p.Identifiers != nil && !reflect.DeepEqual(*p.Identifiers, old.Identifiers) {
		oldV["identifiers"], newV["identifiers"] = old.Identifiers, *p.Identifiers
	}
	if len(newV) == 0 {
		return old, nil
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	sets = append(sets, "version=version+1", "updated_at=?", "updated_by=?")
	args = append(args, storage.Now(now), a.UserID, id, old.Version)
	res, err := tx.ExecContext(ctx, `UPDATE catalog_item SET `+strings.Join(sets, ", ")+` WHERE id=? AND version=?`, args...)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, &PreconditionError{Version: old.Version + 1}
	}
	if p.Contributors != nil {
		if err := setContributors(ctx, tx, id, *p.Contributors); err != nil {
			return nil, err
		}
	}
	if p.Identifiers != nil {
		if err := setIdentifiers(ctx, tx, id, *p.Identifiers); err != nil {
			return nil, err
		}
	}
	if err := reindex(ctx, tx, id); err != nil {
		return nil, err
	}
	op := "update"
	if _, ok := newV["never_expose"]; ok && len(newV) == 1 {
		op = "never_expose"
	}
	if err := audit.Record(ctx, tx, now, a, "item", id, id, op, oldV, newV); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, id)
}

// Delete soft-deletes an item; members may delete only records they added (FAM-010).
func (s *Service) Delete(ctx context.Context, a identity.Actor, id string) error {
	if !a.CanEdit() {
		return platform.Forbidden("Only the owner and family members can delete items.")
	}
	var createdBy string
	var deleted sql.NullString
	if err := s.DB.R.QueryRowContext(ctx, `SELECT COALESCE(created_by,''), deleted_at FROM catalog_item WHERE id=?`, id).Scan(&createdBy, &deleted); err != nil || deleted.Valid {
		return platform.NotFound("No such item.")
	}
	if !a.IsOwner() && createdBy != a.UserID {
		return platform.Forbidden("Only the owner, or the person who added it, can delete this record.")
	}
	return s.setDeleted(ctx, a, id, true)
}

// Restore undoes a soft delete (owner only, CAT-030).
func (s *Service) Restore(ctx context.Context, a identity.Actor, id string) error {
	if !a.IsOwner() {
		return platform.Forbidden("Only the owner can restore deleted records.")
	}
	return s.setDeleted(ctx, a, id, false)
}

func (s *Service) setDeleted(ctx context.Context, a identity.Actor, id string, del bool) error {
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.SetDeletedTx(ctx, tx, a, id, del); err != nil {
		return err
	}
	return tx.Commit()
}

// SetDeletedTx soft-deletes or restores an item inside the caller's
// transaction (Undo import, IMP-040).
func (s *Service) SetDeletedTx(ctx context.Context, tx *sql.Tx, a identity.Actor, id string, del bool) error {
	now := s.Clock.Now()
	var v any
	op := "restore"
	if del {
		v, op = storage.Now(now), "delete"
	}
	res, err := tx.ExecContext(ctx, `UPDATE catalog_item SET deleted_at=?, version=version+1, updated_at=?, updated_by=? WHERE id=?`, v, storage.Now(now), a.UserID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return platform.NotFound("No such item.")
	}
	if err := reindex(ctx, tx, id); err != nil {
		return err
	}
	return audit.Record(ctx, tx, now, a, "item", id, id, op, nil, nil)
}

// SetMarks stores the caller's own reading status, rating and favourite (CAT-130).
func (s *Service) SetMarks(ctx context.Context, a identity.Actor, itemID string, m Marks) (*Item, error) {
	if !a.CanEdit() {
		return nil, platform.Forbidden("Only the owner and family members can keep marks.")
	}
	if m.Status != "" && m.Status != "not_read" && m.Status != "partly" && m.Status != "read" {
		return nil, platform.Invalid("bad_status", "Unknown reading status.")
	}
	if m.Rating < 0 || m.Rating > 5 {
		return nil, platform.Invalid("bad_rating", "Rating is 1 to 5 hearts.")
	}
	if _, err := s.Get(ctx, a, itemID); err != nil {
		return nil, err
	}
	now := s.Clock.Now()
	tx, err := s.DB.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO reading_mark (item_id, user_id, status, progress, finished_on, note, rating, favourite, updated_at) VALUES (?,?,?,?,?,?,?,?,?)
		ON CONFLICT(item_id, user_id) DO UPDATE SET status=excluded.status, progress=excluded.progress, finished_on=excluded.finished_on, note=excluded.note,
		rating=excluded.rating, favourite=excluded.favourite, updated_at=excluded.updated_at`,
		itemID, a.UserID, nz(m.Status), nz(clean(m.Progress, 50)), nz(clean(m.FinishedOn, 10)), nz(clean(m.Note, 2000)), nzi(m.Rating), m.Favourite, storage.Now(now))
	if err != nil {
		return nil, err
	}
	if err := audit.Record(ctx, tx, now, a, "marks", itemID, itemID, "marks", nil, map[string]any{"status": m.Status, "rating": m.Rating, "favourite": m.Favourite}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(ctx, a, itemID)
}

// FindByCodes tells whether the family has, or had, an item with one of the
// codes (ADD-040, CAT-050).
func (s *Service) FindByCodes(ctx context.Context, a identity.Actor, codes []string) (*Ownership, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(codes)), ",")
	args := make([]any, len(codes))
	for i, c := range codes {
		args[i] = c
	}
	var id, title string
	err := s.DB.R.QueryRowContext(ctx, `SELECT i.id, i.title FROM catalog_identifier x JOIN catalog_item i ON i.id=x.item_id
		WHERE x.value IN (`+ph+`) AND i.deleted_at IS NULL ORDER BY i.created_at LIMIT 1`, args...).Scan(&id, &title)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cs, err := s.copies(ctx, id)
	if err != nil {
		return nil, err
	}
	return ownershipOf(a, id, title, cs), nil
}

// ownershipOf sums up the copies: have (in library or lent out), borrowed,
// had (former); nil when none of these.
func ownershipOf(a identity.Actor, id, title string, cs []Copy) *Ownership {
	o := &Ownership{ItemID: id, Title: title}
	for _, c := range cs {
		switch c.Status {
		case StatusInLibrary, StatusLentOut:
			o.Copies++
			o.State = "have"
			if o.Location == "" {
				o.Location = c.Location
			}
		case StatusBorrowed:
			if o.State == "" {
				o.State = "borrowed"
			}
		case StatusFormer:
			if o.State == "" {
				o.State = "had"
				o.FormerReason, o.FormerDate = c.FormerReason, c.FormerDate
			}
		}
	}
	if o.State == "" {
		return nil
	}
	return o
}

// RestoreChange undoes one change from the history (FAM-020): old values of an
// item update come back as a new change; deletes and "former" are reversed.
func (s *Service) RestoreChange(ctx context.Context, a identity.Actor, seq int64) (*Item, error) {
	if !a.CanEdit() {
		return nil, platform.Forbidden("Only the owner and family members can change items.")
	}
	e, err := audit.Get(ctx, s.DB.R, seq)
	if err != nil || e == nil {
		return nil, platform.NotFound("No such change.")
	}
	switch {
	case e.Entity == "item" && e.Op == "delete":
		if err := s.Restore(ctx, a, e.EntityID); err != nil {
			return nil, err
		}
		return s.Get(ctx, a, e.EntityID)
	case e.Entity == "item" && (e.Op == "update" || e.Op == "never_expose") && len(e.Old) > 0:
		var p ItemPatch
		// Field names in the change log match the JSON names of ItemPatch.
		if err := json.Unmarshal(e.Old, &p); err != nil {
			return nil, err
		}
		return s.Update(ctx, a, e.EntityID, 0, p)
	case e.Entity == "copy" && e.Op == "former":
		now := s.Clock.Now()
		tx, err := s.DB.W.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `UPDATE catalog_copy SET status='in_library', former_reason=NULL, former_date=NULL, former_to=NULL, former_price=NULL,
			version=version+1, updated_at=? WHERE id=? AND status='former'`, storage.Now(now), e.EntityID); err != nil {
			return nil, err
		}
		if err := audit.Record(ctx, tx, now, a, "copy", e.EntityID, e.ItemID, "undo_former", nil, map[string]any{"status": StatusInLibrary}); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return s.Get(ctx, a, e.ItemID)
	}
	return nil, platform.Invalid("not_undoable", "This change cannot be undone from the history.")
}

// SetFieldSources records which source a field's current value came from
// (LKP-040), for fields changed by a catalogue re-check (LKP-180).
func (s *Service) SetFieldSources(ctx context.Context, itemID string, src map[string]string) error {
	if len(src) == 0 {
		return nil
	}
	at := storage.Now(s.Clock.Now())
	for f, p := range src {
		if p == "" {
			continue
		}
		if _, err := s.DB.W.ExecContext(ctx, `INSERT OR REPLACE INTO catalog_field_source VALUES (?,?,?,?)`, itemID, clean(f, 50), clean(p, 50), at); err != nil {
			return err
		}
	}
	return nil
}
