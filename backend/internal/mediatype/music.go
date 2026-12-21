package mediatype

// Sound recordings (M3): looked up at Discogs, MusicBrainz and the national
// catalogues; items have a tracklist and a catalogue number.
func init() {
	RegisterFamily(FamilyInfo{Name: Music, Label: "Music", NotDone: "Not listened", Partly: "Partly listened", Done: "Listened", Order: 20})
	Register(Type{Name: "cd", Label: "CD", Family: Music, Order: 40})
	Register(Type{Name: "vinyl", Label: "Vinyl", Family: Music, Order: 50})
	Register(Type{Name: "cassette", Label: "Cassette", Family: Music, Order: 60})
}
