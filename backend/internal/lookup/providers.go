// Every catalogue source lives in a file of its own (bn.go, dnb.go,
// discogs.go, …); national.go holds the SRU catalogues that share one
// provider type. See README.md "Adding a source".

package lookup

import "fmt"

// errHTTP is the error for an unexpected HTTP status from a source.
func errHTTP(source string, status int) error {
	return fmt.Errorf("%s answered HTTP %d", source, status)
}
