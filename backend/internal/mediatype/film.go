package mediatype

// Films on physical media (M3b): the edition from the national catalogues,
// the film (director, cast, original title) from TMDB.
func init() {
	RegisterFamily(FamilyInfo{Name: Film, Label: "Films", NotDone: "Not watched", Partly: "Partly watched", Done: "Watched", Order: 30})
	Register(Type{Name: "vhs", Label: "VHS", Family: Film, Order: 70})
	Register(Type{Name: "vcd", Label: "VCD", Family: Film, Order: 80})
	Register(Type{Name: "dvd", Label: "DVD", Family: Film, Order: 90})
	Register(Type{Name: "bluray", Label: "Blu-ray", Family: Film, Order: 100})
}
