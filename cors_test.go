package audiobox

import (
	"net/http"
	"strings"
	"testing"
)

// Phase 3 of the cross-origin plan: with corsOrigin unset the server sends no
// CORS header, so a page on another site cannot read its answers. The player
// is served by the same server and needs none. A person who names an origin
// (or "*") in audio.yaml still gets it.

func corsHeaders(resp *http.Response) []string {
	var out []string
	for k := range resp.Header {
		if strings.HasPrefix(strings.ToLower(k), "access-control-") {
			out = append(out, k)
		}
	}
	return out
}

func TestNoCORSHeaderByDefault(t *testing.T) {
	for _, setting := range []string{"", "off", "none"} {
		t.Run("corsOrigin="+setting, func(t *testing.T) {
			s := newCrossSiteServer(t, setting)
			foreign := map[string]string{"Origin": "https://evil.example"}
			for _, path := range []string{"/api/status", "/api/list/genres", "/", "/manifest.webmanifest"} {
				resp := s.do(t, "GET", path, foreign)
				if resp.StatusCode != http.StatusOK {
					t.Errorf("GET %s = %d, want 200 (reads are not refused, only unreadable)", path, resp.StatusCode)
				}
				if h := corsHeaders(resp); len(h) > 0 {
					t.Errorf("GET %s sent CORS headers %v", path, h)
				}
			}
			pre := s.do(t, "OPTIONS", "/api/show/x", map[string]string{
				"Origin":                         "https://evil.example",
				"Access-Control-Request-Method":  "DELETE",
				"Access-Control-Request-Headers": "content-type",
			})
			if pre.StatusCode == http.StatusNoContent || pre.StatusCode == http.StatusOK {
				t.Errorf("a preflight was answered %d; it must not be approved", pre.StatusCode)
			}
			if h := corsHeaders(pre); len(h) > 0 {
				t.Errorf("the preflight answer carries CORS headers %v", h)
			}
		})
	}
}

func TestExplicitCORSOriginIsStillSent(t *testing.T) {
	s := newCrossSiteServer(t, "https://app.example")
	resp := s.do(t, "GET", "/api/status", map[string]string{"Origin": "https://app.example"})
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://app.example" {
		t.Errorf("Access-Control-Allow-Origin = %q, want the configured origin", got)
	}
	pre := s.do(t, "OPTIONS", "/api/show/x", map[string]string{
		"Origin":                        "https://app.example",
		"Access-Control-Request-Method": "DELETE",
	})
	if pre.StatusCode != http.StatusNoContent {
		t.Errorf("preflight = %d, want 204", pre.StatusCode)
	}
	if !strings.Contains(pre.Header.Get("Access-Control-Allow-Methods"), "DELETE") {
		t.Errorf("Access-Control-Allow-Methods = %q, want DELETE listed", pre.Header.Get("Access-Control-Allow-Methods"))
	}
}

func TestExplicitStarIsStillSent(t *testing.T) {
	s := newCrossSiteServer(t, "*")
	resp := s.do(t, "GET", "/api/status", map[string]string{"Origin": "https://anyone.example"})
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf(`corsOrigin "*": Access-Control-Allow-Origin = %q, want "*"`, got)
	}
}
