// Package catalog stores items (editions) and copies (physical objects), the
// collection status of copies, per-user marks, and keeps the search index and
// the change history in step (CAT-010..070, CAT-130, FAM-040).
package catalog

import "encoding/json"

// Media types are registered in package mediatype (CAT-020).

// Copy statuses (CAT-040).
const (
	StatusInLibrary = "in_library"
	StatusLentOut   = "lent_out"
	StatusBorrowed  = "borrowed"
	StatusFormer    = "former"
)

// FormerReasons for a copy that left the library (CAT-040, CAT-050).
var FormerReasons = map[string]bool{"sold": true, "given_away": true, "lost": true, "discarded": true, "returned_to_owner": true}

// Conditions of a copy (CAT-120).
var Conditions = map[string]bool{"poor": true, "average": true, "good": true, "excellent": true, "new": true}

// Contributor is a person with a role on an item.
type Contributor struct {
	Name string `json:"name"`
	Role string `json:"role"` // author, translator, illustrator, editor, artist, director, performer, …
}

// Identifier is a code of an item.
type Identifier struct {
	Kind  string `json:"kind"` // isbn13, isbn10, ean, upc, issn, catalogue_no, bn_id, …
	Value string `json:"value"`
}

// FieldSource says where a field came from (LKP-040).
type FieldSource struct {
	Field     string `json:"field"`
	Provider  string `json:"provider"`
	FetchedAt string `json:"fetched_at"`
}

// Copy is one physical object.
type Copy struct {
	ID            string   `json:"id"`
	ItemID        string   `json:"item_id"`
	Status        string   `json:"status"`
	FormerReason  string   `json:"former_reason,omitempty"`
	FormerDate    string   `json:"former_date,omitempty"`
	FormerTo      string   `json:"former_to,omitempty"`
	FormerPrice   *float64 `json:"former_price,omitempty"`
	LocationID    string   `json:"location_id,omitempty"`
	Location      string   `json:"location,omitempty"`
	Condition     string   `json:"condition,omitempty"`
	PurchaseDate  string   `json:"purchase_date,omitempty"`
	PurchasePrice *float64 `json:"purchase_price,omitempty"`
	CurrentValue  *float64 `json:"current_value,omitempty"`
	Notes         string   `json:"notes,omitempty"`
	Version       int      `json:"version"`
	CreatedAt     string   `json:"created_at"`
}

// Marks are one user's reading status, rating and favourite (CAT-130).
type Marks struct {
	UserID     string `json:"user_id,omitempty"`
	UserName   string `json:"user_name,omitempty"`
	Status     string `json:"status,omitempty"` // not_read, partly, read
	Progress   string `json:"progress,omitempty"`
	FinishedOn string `json:"finished_on,omitempty"`
	Note       string `json:"note,omitempty"`
	Rating     int    `json:"rating,omitempty"`
	Favourite  bool   `json:"favourite"`
}

// Item is an edition with its copies.
type Item struct {
	ID            string          `json:"id"`
	MediaType     string          `json:"media_type"`
	Title         string          `json:"title"`
	Subtitle      string          `json:"subtitle,omitempty"`
	OriginalTitle string          `json:"original_title,omitempty"`
	Publisher     string          `json:"publisher,omitempty"`
	PublishedYear int             `json:"published_year,omitempty"`
	Language      string          `json:"language,omitempty"`
	Edition       string          `json:"edition,omitempty"`
	FormatDetail  string          `json:"format_detail,omitempty"`
	Pages         int             `json:"pages,omitempty"`
	Runtime       int             `json:"runtime,omitempty"`
	Description   string          `json:"description,omitempty"`
	Notes         string          `json:"notes,omitempty"`
	SeriesName    string          `json:"series_name,omitempty"`
	SeriesNumber  string          `json:"series_number,omitempty"`
	HasCover      bool            `json:"has_cover"`
	CoverSource   string          `json:"cover_source,omitempty"`
	CoverLicence  *CoverLicence   `json:"cover_licence,omitempty"`
	Extra         json.RawMessage `json:"extra,omitempty"`
	EnteredByHand bool            `json:"entered_by_hand"`
	NeverExpose   bool            `json:"never_expose"`
	Version       int             `json:"version"`
	CreatedAt     string          `json:"created_at"`
	UpdatedAt     string          `json:"updated_at"`
	CreatedBy     string          `json:"created_by,omitempty"`
	DeletedAt     string          `json:"deleted_at,omitempty"`
	Contributors  []Contributor   `json:"contributors"`
	Identifiers   []Identifier    `json:"identifiers"`
	Copies        []Copy          `json:"copies"`
	FieldSources  []FieldSource   `json:"field_sources,omitempty"`
	MyMarks       *Marks          `json:"my_marks,omitempty"`
	// Series is the item's series with every volume the family has and the
	// missing numbers (CAT-100); nil without a series.
	Series     *Series `json:"series,omitempty"`
	OtherMarks []Marks `json:"other_marks,omitempty"`

	coverPath    string
	coverURL     string
	coverOrigin  string
	coverFetched string
	coverClass   string
	coverNote    string
}

// Summary is one row of the library list.
type Summary struct {
	ID            string   `json:"id"`
	MediaType     string   `json:"media_type"`
	Title         string   `json:"title"`
	Subtitle      string   `json:"subtitle,omitempty"`
	People        string   `json:"people,omitempty"`
	PublishedYear int      `json:"published_year,omitempty"`
	Publisher     string   `json:"publisher,omitempty"`
	HasCover      bool     `json:"has_cover"`
	Copies        int      `json:"copies"`
	Statuses      []string `json:"statuses"`
	NeverExpose   bool     `json:"never_expose,omitempty"`
	Favourite     bool     `json:"favourite,omitempty"`
	ReadStatus    string   `json:"read_status,omitempty"`
	SeriesName    string   `json:"series_name,omitempty"`
	SeriesNumber  string   `json:"series_number,omitempty"`
}

// ItemInput creates an item; all fields optional except title and media type.
type ItemInput struct {
	MediaType     string          `json:"media_type"`
	Title         string          `json:"title"`
	Subtitle      string          `json:"subtitle"`
	OriginalTitle string          `json:"original_title"`
	Publisher     string          `json:"publisher"`
	PublishedYear int             `json:"published_year"`
	Language      string          `json:"language"`
	Edition       string          `json:"edition"`
	FormatDetail  string          `json:"format_detail"`
	Pages         int             `json:"pages"`
	Runtime       int             `json:"runtime"`
	Description   string          `json:"description"`
	Notes         string          `json:"notes"`
	SeriesName    string          `json:"series_name"`
	SeriesNumber  string          `json:"series_number"`
	Extra         json.RawMessage `json:"extra"`
	EnteredByHand bool            `json:"entered_by_hand"`
	NeverExpose   bool            `json:"never_expose"`
	Contributors  []Contributor   `json:"contributors"`
	Identifiers   []Identifier    `json:"identifiers"`
	FieldSources  []FieldSource   `json:"field_sources"`
	CoverURLs     []string        `json:"cover_urls"` // candidates from a lookup, downloaded by the NAS
	Copy          *CopyInput      `json:"copy"`       // first copy; default: in library
}

// ItemPatch changes some fields; nil means unchanged.
type ItemPatch struct {
	MediaType     *string          `json:"media_type"`
	Title         *string          `json:"title"`
	Subtitle      *string          `json:"subtitle"`
	OriginalTitle *string          `json:"original_title"`
	Publisher     *string          `json:"publisher"`
	PublishedYear *int             `json:"published_year"`
	Language      *string          `json:"language"`
	Edition       *string          `json:"edition"`
	FormatDetail  *string          `json:"format_detail"`
	Pages         *int             `json:"pages"`
	Runtime       *int             `json:"runtime"`
	Description   *string          `json:"description"`
	Notes         *string          `json:"notes"`
	SeriesName    *string          `json:"series_name"`
	SeriesNumber  *string          `json:"series_number"`
	Extra         *json.RawMessage `json:"extra"`
	NeverExpose   *bool            `json:"never_expose"`
	Contributors  *[]Contributor   `json:"contributors"`
	Identifiers   *[]Identifier    `json:"identifiers"`
}

// CopyInput creates or edits a copy.
type CopyInput struct {
	Status        *string  `json:"status"`
	LocationID    *string  `json:"location_id"`
	Location      *string  `json:"location"` // a place's label; a new label is created, "" clears (CAT-080)
	Condition     *string  `json:"condition"`
	PurchaseDate  *string  `json:"purchase_date"`
	PurchasePrice *float64 `json:"purchase_price"`
	CurrentValue  *float64 `json:"current_value"`
	Notes         *string  `json:"notes"`
	// Clear empties these fields: location, condition, purchase_date,
	// purchase_price, current_value, notes (CAT-120: every value is optional).
	Clear []string `json:"clear"`
}

// Ownership tells a scanner that the family has, or had, an item (ADD-040).
type Ownership struct {
	ItemID       string `json:"item_id"`
	Title        string `json:"title"`
	State        string `json:"state"` // have, had, borrowed
	Location     string `json:"location,omitempty"`
	FormerReason string `json:"former_reason,omitempty"`
	FormerDate   string `json:"former_date,omitempty"`
	Copies       int    `json:"copies"`
}
