package audiobox

import (
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
)

// Phase 2 of the cross-origin plan: the server answers a request only when its
// Host header names the server. A page on another site that makes the owner's
// browser reach 127.0.0.1 through a name it controls (DNS rebinding) sends that
// name as Host, and is refused. An IP address as Host is not subject to
// rebinding, so addresses are accepted; the unspecified ones (0.0.0.0 and ::)
// are not, since a cross-site page can reach a local server through them.

func TestHostAllowed(t *testing.T) {
	names := []string{"harvey", "harvey.local"}
	cases := []struct {
		host    string
		sharing bool
		want    bool
	}{
		// the server's own addresses, shared or not
		{"127.0.0.1:8010", false, true},
		{"localhost:8010", false, true},
		{"LOCALHOST:8010", false, true},
		{"[::1]:8010", false, true},
		{"127.0.0.1:8010", true, true},
		// any other address literal, with the right port
		{"192.168.1.5:8010", false, true},
		{"[fe80::1]:8010", true, true},
		// the machine's names, only while sharing
		{"harvey:8010", true, true},
		{"harvey.local:8010", true, true},
		{"HARVEY.LOCAL:8010", true, true},
		{"harvey:8010", false, false},
		{"harvey.local:8010", false, false},
		// everything else
		{"", true, false},
		{"evil.example:8010", true, false},
		{"evil.example:8010", false, false},
		{"localhost.evil.example:8010", false, false},
		{"127.0.0.1.evil.example:8010", false, false},
		{"harvey.local.evil.example:8010", true, false},
		{"localhost:9999", false, false},
		{"127.0.0.1:9999", true, false},
		{"127.0.0.1", false, false},
		{"localhost", false, false},
		{"127.0.0.1:80", false, false},
		{"0.0.0.0:8010", false, false},
		{"0.0.0.0:8010", true, false},
		{"[::]:8010", true, false},
		{"localhost:8010:1", false, false},
		{"local host:8010", false, false},
		{"user@localhost:8010", false, false},
	}
	for _, tc := range cases {
		if got := hostAllowed(tc.host, 8010, tc.sharing, names); got != tc.want {
			t.Errorf("hostAllowed(%q, sharing=%v) = %v, want %v", tc.host, tc.sharing, got, tc.want)
		}
	}
}

func TestMachineHostNames(t *testing.T) {
	h, err := os.Hostname()
	if err != nil || h == "" {
		t.Skip("no hostname")
	}
	got := machineHostNames()
	has := func(n string) bool {
		for _, g := range got {
			if g == n {
				return true
			}
		}
		return false
	}
	short := strings.ToLower(strings.SplitN(h, ".", 2)[0])
	if !has(strings.ToLower(h)) || !has(short) || !has(short+".local") {
		t.Errorf("machineHostNames() = %q, want the hostname %q, its first label and %q", got, h, short+".local")
	}
	for _, g := range got {
		if g != strings.ToLower(g) {
			t.Errorf("name %q is not lower case", g)
		}
	}
}

func TestForeignHostIsRefusedOnEveryRoute(t *testing.T) {
	s := newCrossSiteServer(t, "")
	foreign := map[string]string{"Host": "evil.example:" + strconv.Itoa(s.port)}
	for _, rt := range []struct{ method, path string }{
		{"GET", "/api/status"},
		{"GET", "/api/list/genres"},
		{"GET", "/"},
		{"GET", "/manifest.webmanifest"},
		{"GET", "/module/audiobox.js"},
		{"HEAD", "/"},
		{"OPTIONS", "/api/status"},
		{"POST", "/api/scan"},
		{"DELETE", "/api/show/x"},
	} {
		resp := s.do(t, rt.method, rt.path, foreign)
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s %s with a foreign Host = %d, want 403", rt.method, rt.path, resp.StatusCode)
		}
	}
}

func TestOwnHostIsServed(t *testing.T) {
	s := newCrossSiteServer(t, "")
	port := strconv.Itoa(s.port)
	for _, host := range []string{"127.0.0.1:" + port, "localhost:" + port, "[::1]:" + port, "192.168.1.5:" + port} {
		for _, path := range []string{"/api/status", "/", "/sw.js"} {
			resp := s.do(t, "GET", path, map[string]string{"Host": host})
			if resp.StatusCode != http.StatusOK {
				t.Errorf("GET %s with Host %s = %d, want 200", path, host, resp.StatusCode)
			}
		}
	}
	// no Host override: the address the test client really used
	if resp := s.do(t, "GET", "/api/status", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("GET /api/status = %d, want 200", resp.StatusCode)
	}
}

func TestMachineNameIsServedOnlyWhileSharing(t *testing.T) {
	h, err := os.Hostname()
	if err != nil || h == "" {
		t.Skip("no hostname")
	}
	short := strings.ToLower(strings.SplitN(h, ".", 2)[0])
	s := newCrossSiteServer(t, "")
	port := strconv.Itoa(s.port)
	for _, name := range []string{short, short + ".local"} {
		host := net.JoinHostPort(name, port)
		if resp := s.do(t, "GET", "/api/status", map[string]string{"Host": host}); resp.StatusCode != http.StatusForbidden {
			t.Errorf("not sharing: Host %s = %d, want 403", host, resp.StatusCode)
		}
	}
	s.ss.mu.Lock()
	s.ss.sharing = true
	s.ss.shareAddr = "192.168.1.5"
	s.ss.mu.Unlock()
	for _, name := range []string{short, short + ".local"} {
		host := net.JoinHostPort(name, port)
		if resp := s.do(t, "GET", "/api/status", map[string]string{"Host": host}); resp.StatusCode != http.StatusOK {
			t.Errorf("sharing: Host %s = %d, want 200", host, resp.StatusCode)
		}
	}
	if resp := s.do(t, "GET", "/api/status", map[string]string{"Host": "evil.example:" + port}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("sharing: a foreign Host = %d, want 403", resp.StatusCode)
	}
}

func TestSecondLaunchCheckStillWorksThroughHostCheck(t *testing.T) {
	s := newCrossSiteServer(t, "")
	if !ServerRunning(s.port) {
		t.Errorf("ServerRunning(%d) = false: the second-launch check goes through the Host check as 127.0.0.1", s.port)
	}
}
