package main

import (
	"encoding/json"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rsdoiel/audiobox"
)

// sharedAddresses are the lines a shared server is announced with, in order.
func sharedAddresses(t *testing.T, ab, lan, port string) (https, plain []string) {
	t.Helper()
	sport := httpsPortOf(t, ab)
	https = []string{"https://" + net.JoinHostPort(lan, sport)}
	plain = []string{"http://" + net.JoinHostPort(lan, port)}
	// The name, where this machine has one.
	if byName := audiobox.ShareNameURL(1); byName != "" {
		name := strings.TrimSuffix(strings.TrimPrefix(byName, "http://"), ":1")
		https = append([]string{"https://" + name + ":" + sport}, https...)
		plain = append(plain, "http://"+name+":"+port)
	}
	return https, plain
}

// wantInOrder checks that each string follows the one before.
func wantInOrder(t *testing.T, what, out string, want ...string) {
	t.Helper()
	at := 0
	for _, w := range want {
		i := strings.Index(out[at:], w)
		if i < 0 {
			t.Errorf("%s: %q is missing or out of order in:\n%s", what, w, out)
			return
		}
		at += i + len(w)
	}
}

func TestSharedAddressesAreShown(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	startServer(t, home, ab, port, "server")
	https, plain := sharedAddresses(t, ab, lan, port)
	all := append(append([]string{}, https...), plain...)

	r := runBounded(t, home, ab, "server", "share", lan)
	wantExit(t, r, 0)
	wantInOrder(t, "server share", r.stdout, append([]string{"sharing on " + all[0]}, all[1:]...)...)
	r = runBounded(t, home, ab, "server", "share")
	wantExit(t, r, 0)
	wantInOrder(t, "again", r.stdout, append([]string{"already shared on " + all[0]}, all[1:]...)...)
	r = runBounded(t, home, ab, "server", "status")
	wantExit(t, r, 0)
	wantInOrder(t, "server status", r.stdout, append([]string{"shared:   " + all[0]}, all[1:]...)...)

	r = runBounded(t, home, ab, "-fmt", "json", "server", "status")
	wantExit(t, r, 0)
	var s map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &s); err != nil {
		t.Fatal(err)
	}
	wantName := ""
	if len(https) == 2 {
		wantName = https[0]
	}
	gotName, _ := s["httpsNameURL"].(string)
	if s["httpsURL"] != https[len(https)-1] || gotName != wantName || s["shareURL"] != plain[0] {
		t.Errorf("json: %s", r.stdout)
	}
}

// "server start share" announces them as it starts.
func TestSharedStartAnnouncesAddresses(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	https, plain := sharedAddresses(t, ab, lan, port)
	log := t.TempDir() + "/log"
	f, err := os.Create(log)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	startServerTo(t, f, home, ab, port, "server", "start", "share", lan)
	// The server's output is copied as it comes; wait for the last line of it.
	var out []byte
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if out, err = os.ReadFile(log); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(out), "full access") || time.Now().After(deadline) {
			break
		}
	}
	all := append(append([]string{}, https...), plain...)
	wantInOrder(t, "server start share", string(out), append([]string{"sharing on " + all[0]}, all[1:]...)...)
}
