package mediatype

// Books and other printed matter.
func init() {
	RegisterFamily(FamilyInfo{Name: Book, Label: "Books", NotDone: "Not read", Partly: "Partly read", Done: "Read", Order: 10})
	Register(Type{Name: "book", Label: "Book", Family: Book, Order: 10})
	Register(Type{Name: "comic", Label: "Comic", Family: Book, Order: 20})
	Register(Type{Name: "periodical", Label: "Periodical", Family: Book, Order: 30})
}
