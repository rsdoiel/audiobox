package audiobox

import (
	"slices"
	"testing"
)

func TestShareLinks(t *testing.T) {
	got := shareLinks("harvey.local", "192.168.1.5", 8010, 8443)
	want := ShareLinks{
		HTTPSName: "https://harvey.local:8443", HTTPS: "https://192.168.1.5:8443",
		HTTPName: "http://harvey.local:8010", HTTP: "http://192.168.1.5:8010",
	}
	if got != want {
		t.Errorf("got %+v", got)
	}
	// The order they are shown in: what Copy gives first.
	if s := got.HTTPSAddresses(); !slices.Equal(s, []string{want.HTTPSName, want.HTTPS}) {
		t.Errorf("https %v", s)
	}
	if s := got.HTTPAddresses(); !slices.Equal(s, []string{want.HTTP, want.HTTPName}) {
		t.Errorf("http %v", s)
	}
	// With no readable name, the IP address alone.
	none := shareLinks("", "192.168.1.5", 8010, 8443)
	if !slices.Equal(none.HTTPSAddresses(), []string{want.HTTPS}) || !slices.Equal(none.HTTPAddresses(), []string{want.HTTP}) {
		t.Errorf("no name: %+v", none)
	}
}
