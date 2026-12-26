package audiobox

import "testing"

func TestChooseShareAddress(t *testing.T) {
	lan := []string{"192.168.1.5", "10.0.0.7"}
	cases := []struct {
		name, saved, route string
		local              []string
		want               string
	}{
		{"nothing saved: the default route", "", "10.0.0.7", lan, "10.0.0.7"},
		{"saved and still held: kept", "192.168.1.5", "10.0.0.7", lan, "192.168.1.5"},
		{"saved but gone: the default route", "192.168.1.99", "10.0.0.7", lan, "10.0.0.7"},
		{"no default route: a private address first", "", "", []string{"203.0.113.9", "10.0.0.7"}, "10.0.0.7"},
		{"no default route, no private address", "", "", []string{"203.0.113.9"}, "203.0.113.9"},
		{"a self-assigned address is not offered", "", "", []string{"169.254.3.4"}, ""},
		{"no network", "192.168.1.5", "", nil, ""},
	}
	for _, c := range cases {
		if got := ChooseShareAddress(c.saved, c.route, c.local); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
