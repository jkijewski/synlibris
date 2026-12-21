package platform

import (
	"errors"
	"testing"
)

func TestSafely(t *testing.T) {
	err := Safely(func() error { panic("boom") })
	if _, ok := errors.AsType[*PanicError](err); !ok {
		t.Fatalf("got %v", err)
	}
	want := errors.New("plain")
	if err := Safely(func() error { return want }); err != want {
		t.Fatalf("got %v", err)
	}
}
