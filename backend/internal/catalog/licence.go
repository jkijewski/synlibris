package catalog

// CoverLicence is the cover licence note shown on the Details page (design 09
// "Cover licence notes", LKP-150). The text comes from this one table, so a
// change in a source's terms applies to all its covers at once.
type CoverLicence struct {
	Source    string `json:"source"`
	SourceURL string `json:"source_url,omitempty"` // the source's record of the item
	ImageURL  string `json:"image_url,omitempty"`  // the image the cover was downloaded from
	FetchedAt string `json:"fetched_at,omitempty"`
	Class     string `json:"class"` // own, private, cached, cached-no-share, open, unknown
	Note      string `json:"note"`
	Px        int    `json:"px,omitempty"` // long side of the stored cover; 0 = not measured yet
}

var licences = map[string]CoverLicence{
	"own_photo":       {Class: "own", Note: "Your own photo. Private use; no restrictions from any source."},
	"eisbn":           {Class: "private", Note: "Cover supplied by the publisher through the Polish ISBN agency (Biblioteka Narodowa), e-isbn.pl. No licence published; private use only."},
	"openlibrary":     {Class: "private", Note: "Cover from Open Library (Internet Archive), uploaded by its community. Copyright stays with the rights holder; private use."},
	"coverartarchive": {Class: "private", Note: "Cover from the Cover Art Archive (MusicBrainz). Copyright stays with the rights holder; private use."},
	"musicbrainz":     {Class: "private", Note: "Cover from the Cover Art Archive (MusicBrainz). Copyright stays with the rights holder; private use."},
	"googlebooks":     {Class: "cached", Note: "Cover from Google Books (powered by Google). Kept only as a cache under Google's terms; private use."},
	"discogs":         {Class: "cached-no-share", Note: "Image: Data provided by Discogs. Personal, non-commercial use; never included in shared lists. SynLibris is not affiliated with Discogs."},
	"tmdb":            {Class: "private", Note: "Poster from TMDB. This product uses the TMDB API but is not endorsed or certified by TMDB. Private use."},
	"hardcover":       {Class: "private", Note: "Cover from Hardcover (hardcover.app), uploaded by its community. No licence is given for the image; copyright stays with the rights holder. Private use."},
	"fanarttv":        {Class: "private", Note: "Artwork from fanart.tv, uploaded by its community. Copyright stays with the rights holder (label, studio or artist); private use."},
	"theaudiodb":      {Class: "private", Note: "Album cover from TheAudioDB (theaudiodb.com), uploaded by its community. Copyright stays with the rights holder; private use."},
}

// LicenceOf returns the licence note of a cover from its source.
func LicenceOf(source string) CoverLicence {
	l, ok := licences[source]
	if !ok {
		l = CoverLicence{Class: "unknown", Note: "Origin of this cover is not recorded (for example an older or imported cover). Private use; replace it with a photo or a catalogue cover if in doubt."}
	}
	l.Source = source
	return l
}
