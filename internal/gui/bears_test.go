package gui

import "testing"

// Lookups must return pointers into the shared slice so GetImage's cache
// persists between calls instead of being set on a throwaway copy.
func TestBearLookupsReturnSharedPointers(t *testing.T) {
	a := bears.GetBear("Happy")
	b := bears.GetBear("Happy")
	if a == nil || a != b {
		t.Fatalf("GetBear returned different pointers: %p vs %p", a, b)
	}

	boot := bears.GetBearByCategory("boot", "")
	if boot == nil || boot != bears.GetBear(boot.Name) {
		t.Fatalf("GetBearByCategory did not return the shared bear")
	}

	for range 50 {
		g := bears.GetBearByCategory("glitch", "")
		if g == nil || g != bears.GetBear(g.Name) {
			t.Fatalf("GetBearByCategory(glitch) returned a copy")
		}
	}
}
