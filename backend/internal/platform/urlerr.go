package platform

import (
	"errors"
	"net/url"
)

// WithoutURL returns the cause of a failed HTTP request without the address:
// Go puts the whole URL into the error text, and for some sources the query
// holds the owner's API key (LKP-090, NFR-070). The cause keeps its type, so
// time-outs and refused connections are still recognised.
func WithoutURL(err error) error {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		return ue.Err
	}
	return err
}
