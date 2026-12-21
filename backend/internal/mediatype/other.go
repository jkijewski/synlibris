package mediatype

// Everything else.
func init() {
	RegisterFamily(FamilyInfo{Name: Other, Label: "Other", NotDone: "Not used", Partly: "Partly used", Done: "Used", Order: 90})
	Register(Type{Name: "box", Label: "Box set", Family: Other, Order: 110})
	Register(Type{Name: "game", Label: "Game", Family: Other, Order: 120})
	Register(Type{Name: "other", Label: "Other", Family: Other, Order: 130})
}
