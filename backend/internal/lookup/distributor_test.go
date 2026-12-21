package lookup

import (
	"context"
	"testing"

	"github.com/jkijewski/synlibris/backend/internal/mediatype"
)

// spec: ADD-190 — a Polish DVD barcode no source knows (a real Percy
// Jackson DVD, 2026-12-10): the distributor's other discs at Discogs are
// mostly DVDs and Blu-rays, so the answer says "film"
func TestDistributorOfAnUnknownDVDBarcode(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{
		"barcode=5903570&": "discogs_prefix_5903570.json",
	}}
	s := newService(t, f)
	ctx := context.Background()
	if err := s.SetCredential(ctx, "discogs", "token123456"); err != nil {
		t.Fatal(err)
	}
	res, err := s.Lookup(ctx, "5903570154058")
	if err != nil || res.Candidate != nil {
		t.Fatalf("lookup: %v %+v", err, res.Candidate)
	}
	d := res.Distributor
	if d == nil || d.Prefix != "5903570" || d.Family != mediatype.Film || d.Seen < 4 || len(d.Labels) == 0 {
		t.Fatalf("distributor %+v", d)
	}
	// only releases whose barcode starts with the prefix are counted
	for _, l := range d.Labels {
		if l == "Sanctuary Urban" {
			t.Errorf("counted a release with another prefix: %v", d.Labels)
		}
	}
	// a book code has no distributor
	if s.Distributor(ctx, Code{EAN13: "9788308000120", ISBN13: "9788308000120"}) != nil {
		t.Error("distributor for an ISBN")
	}
}

func TestSummariseNeedsAMajority(t *testing.T) {
	recs := []Record{{MediaType: "cd"}, {MediaType: "dvd"}, {MediaType: "cd"}, {MediaType: "dvd"}}
	if d := summarise("5900000", recs); d.Family != "" {
		t.Errorf("family %q from a tie", d.Family)
	}
	if d := summarise("5900000", recs[:3]); d.Family != mediatype.Music {
		t.Errorf("family %q", d.Family)
	}
}
