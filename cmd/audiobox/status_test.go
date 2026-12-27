package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type statusReport struct {
	Running  bool   `json:"running" yaml:"running" xml:"running"`
	URL      string `json:"url" yaml:"url" xml:"url"`
	Shared   bool   `json:"shared" yaml:"shared" xml:"shared"`
	ShareURL string `json:"shareURL" yaml:"shareURL" xml:"shareURL"`
	Version  string `json:"version" yaml:"version" xml:"version"`
	Name     string `json:"name" yaml:"name" xml:"name"`
	AudioDir string `json:"audioDir" yaml:"audioDir" xml:"audioDir"`
	Tracks   *int   `json:"tracks" yaml:"tracks" xml:"tracks"`
}

// reports runs "server status" in each structured format and decodes it.
func reports(t *testing.T, home, ab string) map[string]statusReport {
	t.Helper()
	out := map[string]statusReport{}
	for format, decode := range map[string]func([]byte, any) error{
		"json": json.Unmarshal, "yaml": yaml.Unmarshal, "xml": xml.Unmarshal,
	} {
		r := runBounded(t, home, ab, "-fmt", format, "server", "status")
		wantExit(t, r, 0)
		var s statusReport
		if err := decode([]byte(r.stdout), &s); err != nil {
			t.Fatalf("%s: %v\n%s", format, err, r.stdout)
		}
		out[format] = s
	}
	return out
}

func TestServerStatusRunning(t *testing.T) {
	home, ab, port := serverHome(t)
	music := t.TempDir()
	wantExit(t, runHome(t, home, ab, "init", music), 0)
	startServer(t, home, ab, port, "server")
	// status reads the running server: it needs no audio folder of its own.
	if err := os.RemoveAll(music); err != nil {
		t.Fatal(err)
	}
	url := "http://127.0.0.1:" + port
	for format, s := range reports(t, home, ab) {
		if !s.Running || s.URL != url || s.Shared || s.ShareURL != "" || s.Version == "" ||
			s.Name == "" || s.AudioDir != music || s.Tracks == nil || *s.Tracks != 0 {
			t.Errorf("%s: %+v", format, s)
		}
	}
	r := runBounded(t, home, ab, "server", "status")
	wantExit(t, r, 0)
	for _, w := range []string{"running:  " + url + "\n", "shared:   no\n", "version:  ", "name:     ", "audio:    " + music + "\n", "tracks:   0\n"} {
		if !strings.Contains(r.stdout, w) {
			t.Errorf("text lacks %q:\n%s", w, r.stdout)
		}
	}
}

func TestServerStatusShared(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	startServer(t, home, ab, port, "server", "share", lan)
	want := "http://" + net.JoinHostPort(lan, port)
	for format, s := range reports(t, home, ab) {
		if !s.Shared || s.ShareURL != want {
			t.Errorf("%s: %+v, want shared at %s", format, s, want)
		}
	}
	wantExit(t, runBounded(t, home, ab, "server", "status"), 0, "shared:   https://", want)
}

// Two homes on two ports each report their own.
func TestServerStatusTwoHomes(t *testing.T) {
	var homes [2][3]string
	for i := range homes {
		home, ab, port := serverHome(t)
		startServer(t, home, ab, port, "server")
		homes[i] = [3]string{home, ab, port}
	}
	for _, h := range homes {
		wantExit(t, runBounded(t, h[0], h[1], "server", "status"), 0, "http://127.0.0.1:"+h[2])
	}
}

func wantNotRunning(t *testing.T, home, ab string) {
	t.Helper()
	r := runBounded(t, home, ab, "server", "status")
	if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "not running") {
		t.Errorf("text: exit %d, stdout %q, stderr %q; want 1 and not running", r.code, r.stdout, r.stderr)
	}
	r = runBounded(t, home, ab, "-fmt", "json", "server", "status")
	dec := json.NewDecoder(strings.NewReader(r.stdout))
	var first, second map[string]any
	if err := dec.Decode(&first); err != nil || len(first) != 1 || first["running"] != false {
		t.Errorf("json: %v %q, want {\"running\": false} first", err, r.stdout)
	}
	if err := dec.Decode(&second); err != nil || second["class"] != "negative" || r.code != 1 {
		t.Errorf("json: exit %d, %q; want the error object after it", r.code, r.stdout)
	}
}

// answering points a scratch home at a stand-in server on its port.
func answering(t *testing.T, h http.HandlerFunc) (home, ab string) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	home, ab, _ = serverHome(t)
	wantExit(t, runHome(t, home, ab, "config", "set", "port", port), 0)
	return home, ab
}

func TestServerStatusNotRunning(t *testing.T) {
	home, ab, _ := serverHome(t)
	wantNotRunning(t, home, ab)
	home, ab = answering(t, http.NotFound)
	wantNotRunning(t, home, ab)
	home, ab = answering(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "<html>") })
	wantNotRunning(t, home, ab)
	wantExit(t, runBounded(t, home, ab, "server", "status", "extra"), 2)
}

// An audiobox that fails a request is unavailable, not "not running".
func TestServerStatusFailedRequest(t *testing.T) {
	fail := func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"error":"database is locked"}`)
	}
	for name, h := range map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, r *http.Request) { fail(w) },
		"share status": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/status" {
				fmt.Fprint(w, `{"version":"0","collection_name":"audio"}`)
				return
			}
			fail(w)
		},
	} {
		t.Run(name, func(t *testing.T) {
			home, ab := answering(t, h)
			wantExit(t, runBounded(t, home, ab, "server", "status"), 69, "database is locked")
		})
	}
}
