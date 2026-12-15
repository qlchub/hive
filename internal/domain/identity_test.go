package domain

import "testing"

func TestAddress(t *testing.T) {
	for _, a := range []Address{{Type: "user", Entity: "42"}, {Type: "user", Entity: "42", CachedKey: "user:42"}} {
		if !a.Valid() || a.String() != "user:42" {
			t.Fatalf("invalid actor address: %#v", a)
		}
	}
	for _, a := range []Address{{Type: "user"}, {Entity: "42"}} {
		if a.Valid() {
			t.Fatalf("incomplete actor address: %#v", a)
		}
	}
}
