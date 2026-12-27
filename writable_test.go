package audiobox

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The player shows only the controls its listener can use, so /api/status says
// whether this request may make changes. It has to agree with the refusal.
func TestStatusWritableFollowsWhereTheRequestComesFrom(t *testing.T) {
	s := newCrossSiteServer(t, "")
	s.ss.sharing = true
	handler := s.srv.Config.Handler

	for _, tc := range []struct {
		remote string
		want   bool
	}{
		{"127.0.0.1:50000", true},
		{"[::1]:50000", true},
		{"192.168.1.50:50000", false},
		{"[fe80::1]:50000", false},
	} {
		do := func(method, path string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(method, path, nil)
			req.Host = fmt.Sprintf("localhost:%d", s.port)
			req.RemoteAddr = tc.remote
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			return rec
		}

		rec := do("GET", "/api/status")
		var st struct {
			Writable *bool `json:"writable"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || st.Writable == nil {
			t.Fatalf("%s: GET /api/status has no writable field: %s", tc.remote, rec.Body)
		}
		if *st.Writable != tc.want {
			t.Errorf("%s: writable = %v, want %v", tc.remote, *st.Writable, tc.want)
		}

		refused := do("DELETE", "/api/playlists/none").Code == http.StatusForbidden
		if refused == tc.want {
			t.Errorf("%s: DELETE refused = %v, which disagrees with writable = %v", tc.remote, refused, tc.want)
		}
	}
}
