package audiobox

import (
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Phase 1 of the cross-origin plan: a web page the owner visits must not be
// able to change the collection, shut the server down or turn sharing on. A
// browser reaches the server from 127.0.0.1, which the server treats as the
// owner, so the request's Origin and Sec-Fetch-Site headers are what tell a
// page from the owner's own player. These tests use the handler Serve builds
// (newHandler), over a real connection.

type crossSiteServer struct {
	srv        *httptest.Server
	col        *Collection
	ss         *shareState
	port       int
	shutdownCh chan struct{}
}

func newCrossSiteServer(t *testing.T, corsOrigin string) *crossSiteServer {
	t.Helper()
	col, cleanup := setupTestCollection(t)
	t.Cleanup(cleanup)
	col.cfg.CORSOrigin = corsOrigin

	logger := log.New(io.Discard, "", 0)
	ss := &shareState{}
	lm := &listenerManager{ctrl: make(chan listenRequest, 1), state: ss, logger: logger}
	shutdownCh := make(chan struct{})

	// The handler needs the port it is served on (the Host check), so the
	// listener is opened first and the handler set before the server starts.
	srv := httptest.NewUnstartedServer(nil)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	h, err := col.newHandler(logger, lm, ss, shutdownCh, port)
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	srv.Config.Handler = h
	srv.Start()
	t.Cleanup(srv.Close)
	return &crossSiteServer{srv: srv, col: col, ss: ss, port: port, shutdownCh: shutdownCh}
}

func (s *crossSiteServer) do(t *testing.T, method, path string, hdr map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, s.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func (s *crossSiteServer) shutDown() bool {
	select {
	case <-s.shutdownCh:
		return true
	case <-time.After(200 * time.Millisecond):
		return false
	}
}

func TestCrossSiteWritesAreRefused(t *testing.T) {
	cases := []struct {
		name string
		hdr  map[string]string
	}{
		{"foreign Origin", map[string]string{"Origin": "https://evil.example", "Content-Type": "text/plain"}},
		{"Origin null", map[string]string{"Origin": "null"}},
		{"Sec-Fetch-Site cross-site", map[string]string{"Sec-Fetch-Site": "cross-site"}},
		{"Sec-Fetch-Site same-site", map[string]string{"Sec-Fetch-Site": "same-site"}},
		{"foreign Origin even when Sec-Fetch-Site says same-origin", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "same-origin"}},
		{"another port on this host", map[string]string{"Origin": "http://127.0.0.1:1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newCrossSiteServer(t, "")
			resp := s.do(t, "POST", "/api/shutdown", tc.hdr)
			if resp.StatusCode != http.StatusForbidden {
				t.Errorf("POST /api/shutdown = %d, want 403", resp.StatusCode)
			}
			var body map[string]string
			json.NewDecoder(resp.Body).Decode(&body)
			if body["error"] == "" {
				t.Errorf("403 body has no error message: %v", body)
			}
			if s.shutDown() {
				t.Error("the server was shut down by a cross-site request")
			}
		})
	}
}

func TestSameOriginAndNonBrowserWritesStillWork(t *testing.T) {
	cases := []struct {
		name string
		hdr  func(s *crossSiteServer) map[string]string
	}{
		{"no Origin (curl, the launcher)", func(*crossSiteServer) map[string]string { return nil }},
		{"Origin is the server's own address", func(s *crossSiteServer) map[string]string { return map[string]string{"Origin": s.srv.URL} }},
		{"Sec-Fetch-Site same-origin", func(*crossSiteServer) map[string]string { return map[string]string{"Sec-Fetch-Site": "same-origin"} }},
		{"Sec-Fetch-Site none (typed address)", func(*crossSiteServer) map[string]string { return map[string]string{"Sec-Fetch-Site": "none"} }},
		{"reached as localhost", func(s *crossSiteServer) map[string]string {
			_, p, _ := net.SplitHostPort(strings.TrimPrefix(s.srv.URL, "http://"))
			return map[string]string{"Host": "localhost:" + p, "Origin": "http://localhost:" + p}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newCrossSiteServer(t, "")
			resp := s.do(t, "POST", "/api/shutdown", tc.hdr(s))
			if resp.StatusCode != http.StatusOK {
				t.Errorf("POST /api/shutdown = %d, want 200", resp.StatusCode)
			}
			if !s.shutDown() {
				t.Error("the request was answered but the server was not told to shut down")
			}
		})
	}
}

func TestCrossSiteWriteToOtherRoutes(t *testing.T) {
	s := newCrossSiteServer(t, "")
	info := sampleInfo("xs")
	id, err := s.col.Create(info)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	info.ID = id
	foreign := map[string]string{"Origin": "https://evil.example"}

	for _, rt := range []struct{ method, path string }{
		{"DELETE", "/api/show/" + info.ID},
		{"POST", "/api/scan"},
		{"POST", "/api/sweep"},
		{"POST", "/api/share/on"},
		{"POST", "/api/share/off"},
		{"POST", "/api/excluded-folders"},
		{"POST", "/api/playlists"},
		{"DELETE", "/api/playlists/x"},
		{"POST", "/api/podcasts/subscriptions"},
		{"POST", "/api/podcasts/sync"},
		{"DELETE", "/api/podcasts/episodes/x"},
	} {
		if resp := s.do(t, rt.method, rt.path, foreign); resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s %s with a foreign Origin = %d, want 403", rt.method, rt.path, resp.StatusCode)
		}
	}
	if _, err := s.col.Read(info.ID); err != nil {
		t.Errorf("the record was deleted by a cross-site request: %v", err)
	}

	// The owner's own page can still delete.
	if resp := s.do(t, "DELETE", "/api/show/"+info.ID, map[string]string{"Origin": s.srv.URL}); resp.StatusCode != http.StatusOK {
		t.Errorf("same-origin DELETE = %d, want 200", resp.StatusCode)
	}
	if _, err := s.col.Read(info.ID); err == nil {
		t.Error("the same-origin DELETE did not delete the record")
	}
}

func TestCrossSiteReadsAreNotThisPhase(t *testing.T) {
	// Reads are phase 3's (CORS) and phase 2's (Host); phase 1 must not break them.
	s := newCrossSiteServer(t, "")
	resp := s.do(t, "GET", "/api/status", map[string]string{"Origin": "https://evil.example"})
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /api/status with a foreign Origin = %d, want 200 until phase 3", resp.StatusCode)
	}
}

func TestExplicitCORSOriginMayWrite(t *testing.T) {
	// A person who sets corsOrigin to one origin has said a page there may use
	// the API. "*" does not say that for writes.
	s := newCrossSiteServer(t, "https://app.example")
	if resp := s.do(t, "POST", "/api/shutdown", map[string]string{"Origin": "https://app.example"}); resp.StatusCode != http.StatusOK {
		t.Errorf("configured origin: POST = %d, want 200", resp.StatusCode)
	}
	s2 := newCrossSiteServer(t, "https://app.example")
	if resp := s2.do(t, "POST", "/api/shutdown", map[string]string{"Origin": "https://evil.example"}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("other origin with a configured one: POST = %d, want 403", resp.StatusCode)
	}
	s3 := newCrossSiteServer(t, "*")
	if resp := s3.do(t, "POST", "/api/shutdown", map[string]string{"Origin": "https://evil.example"}); resp.StatusCode != http.StatusForbidden {
		t.Errorf(`corsOrigin "*": POST from a foreign Origin = %d, want 403`, resp.StatusCode)
	}
}
