package covers

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jkijewski/synlibris/backend/internal/catalog"
	"github.com/jkijewski/synlibris/backend/internal/identity"
	"github.com/jkijewski/synlibris/backend/internal/media"
	"github.com/jkijewski/synlibris/backend/internal/storage/storagetest"
)

// cacheFetch answers every image request with status/err and the given keep.
type cacheFetch struct {
	img    []byte
	status int
	err    error
	keep   time.Duration
	calls  int
}

func (f *cacheFetch) Download(context.Context, string, string) (int, []byte, error) {
	return 0, nil, errors.New("cache-only sources must use DownloadCached")
}

func (f *cacheFetch) DownloadCached(_ context.Context, source, _ string) (int, []byte, time.Duration, error) {
	f.calls++
	if source != "covers_googlebooks" {
		return 0, nil, 0, errors.New("wrong source key " + source)
	}
	if f.err != nil {
		return 0, nil, 0, f.err
	}
	if f.status != 200 {
		return f.status, nil, f.keep, nil
	}
	return 200, f.img, f.keep, nil
}

func TestGoogleCoversAreOnlyACache(t *testing.T) {
	ctx := context.Background()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)}
	ids := &identity.Service{DB: db, Clock: c}
	ids.SetOwner(ctx, "Owner", "password1")
	us, _ := ids.ListUsers(ctx)
	owner := identity.Actor{UserID: us[0].ID, Role: "owner", Name: "Owner"}
	cat := &catalog.Service{DB: db, Clock: c}
	it, err := cat.Create(ctx, owner, catalog.ItemInput{MediaType: "book", Title: "Solaris"})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	fe := &cacheFetch{img: jpeg(t), status: 200, keep: 24 * time.Hour}
	s := &Service{DB: db, Clock: c, Catalog: cat, Fetch: fe, Media: &media.Store{Root: root}}
	const img = "https://books.google.com/books/content?id=x&img=1"

	ok, why, err := s.Take(ctx, it.ID, "googlebooks", img, "")
	if err != nil || !ok {
		t.Fatalf("take: %v %q %v", ok, why, err)
	}
	first, until, err := cat.CoverFile(ctx, owner, it.ID)
	if err != nil || !until.Equal(c.t.Add(24*time.Hour)) {
		t.Fatalf("cover %q until %v err %v", first, until, err)
	}
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(root, rel))
		return err == nil
	}

	// not due yet: nothing happens
	if n, d, err := s.RefreshCached(ctx); err != nil || n+d != 0 || fe.calls != 1 {
		t.Fatalf("early refresh %d %d %v calls %d", n, d, err, fe.calls)
	}
	// due: a fresh copy replaces the old file
	c.t = c.t.Add(25 * time.Hour)
	if _, _, err := cat.CoverFile(ctx, owner, it.ID); err == nil {
		t.Fatal("expired cached cover still served")
	}
	if n, d, err := s.RefreshCached(ctx); err != nil || n != 1 || d != 0 {
		t.Fatalf("refresh %d %d %v", n, d, err)
	}
	second, _, err := cat.CoverFile(ctx, owner, it.ID)
	if err != nil || second == first || exists(first) || !exists(second) {
		t.Fatalf("renewed %q (old %q kept=%v) err %v", second, first, exists(first), err)
	}

	// the source does not answer: the file goes anyway, asked again later
	c.t = c.t.Add(25 * time.Hour)
	fe.err = errors.New("timeout")
	if _, d, err := s.RefreshCached(ctx); err != nil || d != 1 {
		t.Fatalf("drop on error %d %v", d, err)
	}
	if _, _, err := cat.CoverFile(ctx, owner, it.ID); err == nil || exists(second) {
		t.Fatal("cover kept after a failed refresh")
	}
	got, _ := cat.Get(ctx, owner, it.ID)
	if got.HasCover {
		t.Fatal("item still has a cover")
	}
	// retried after RetryAfter; the image is gone at the source now
	c.t = c.t.Add(RetryAfter + time.Minute)
	fe.err, fe.status = nil, 404
	if _, d, err := s.RefreshCached(ctx); err != nil || d != 1 {
		t.Fatalf("drop on 404 %d %v", d, err)
	}
	if due, _ := cat.ExpiredCovers(ctx, 10); len(due) != 0 {
		t.Fatalf("still due: %+v", due)
	}
	got, _ = cat.Get(ctx, owner, it.ID)
	if got.HasCover || got.CoverSource != "" {
		t.Fatalf("cover source %q left", got.CoverSource)
	}

	// no-store: nothing is kept at all
	fe.status, fe.keep = 200, 0
	if ok, why, _ := s.Take(ctx, it.ID, "googlebooks", img, ""); ok || why != "not cacheable" {
		t.Fatalf("no-store image taken: %v %q", ok, why)
	}

	// an own photo set meanwhile is never touched by the refresh
	fe.keep = time.Hour
	if ok, _, _ := s.Take(ctx, it.ID, "googlebooks", img, ""); !ok {
		t.Fatal("take")
	}
	if err := cat.SetCover(ctx, owner, it.ID, "covers/aa/bb/own.jpg", "own_photo"); err != nil {
		t.Fatal(err)
	}
	c.t = c.t.Add(2 * time.Hour)
	if due, _ := cat.ExpiredCovers(ctx, 10); len(due) != 0 {
		t.Fatalf("own photo listed as cached: %+v", due)
	}
	if p, _, err := cat.CoverFile(ctx, owner, it.ID); err != nil || p != "covers/aa/bb/own.jpg" {
		t.Fatalf("own photo %q %v", p, err)
	}
}

func TestDiscogsImagesAtMostSixHours(t *testing.T) {
	if CacheOnly["discogs"] != 6*time.Hour {
		t.Fatal("Discogs limit")
	}
}

func TestOldGoogleCoversAreDeleted(t *testing.T) {
	ctx := context.Background()
	db, err := storagetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)}
	ids := &identity.Service{DB: db, Clock: c}
	ids.SetOwner(ctx, "Owner", "password1")
	us, _ := ids.ListUsers(ctx)
	owner := identity.Actor{UserID: us[0].ID, Role: "owner", Name: "Owner"}
	cat := &catalog.Service{DB: db, Clock: c}
	it, _ := cat.Create(ctx, owner, catalog.ItemInput{MediaType: "book", Title: "Old"})
	root := t.TempDir()
	m := &media.Store{Root: root}
	rel, err := m.Save(jpeg(t))
	if err != nil {
		t.Fatal(err)
	}
	cat.SetCover(ctx, owner, it.ID, rel, "googlebooks")
	// what migration 0004 does to covers stored before
	if _, err := db.W.ExecContext(ctx, `UPDATE catalog_item SET cover_image_url='', cover_expires_at='2000-01-01T00:00:00Z' WHERE cover_source='googlebooks'`); err != nil {
		t.Fatal(err)
	}
	fe := &cacheFetch{}
	s := &Service{DB: db, Clock: c, Catalog: cat, Fetch: fe, Media: m}
	if _, d, err := s.RefreshCached(ctx); err != nil || d != 1 || fe.calls != 0 {
		t.Fatalf("dropped %d err %v calls %d", d, err, fe.calls)
	}
	if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
		t.Fatal("old Google cover file kept")
	}
	got, _ := cat.Get(ctx, owner, it.ID)
	if got.HasCover {
		t.Fatal("still has a cover")
	}
}
