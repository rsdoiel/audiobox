package audiobox

import (
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestServerRunningAt(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", col.handleStatus(log.New(io.Discard, "", 0)))
	ours := httptest.NewServer(mux)
	defer ours.Close()

	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"status":"ok"}`)
	}))
	defer other.Close()

	notJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "<html>hello</html>")
	}))
	defer notJSON.Close()

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer broken.Close()

	// A port nothing listens on: bind, note the address, close.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dead := "http://" + l.Addr().String()
	l.Close()

	cases := []struct {
		name string
		url  string
		want bool
	}{
		{"audiobox answers", ours.URL, true},
		{"other JSON server", other.URL, false},
		{"HTML server", notJSON.URL, false},
		{"server error", broken.URL, false},
		{"nothing listening", dead, false},
	}
	for _, tc := range cases {
		if got := ServerRunningAt(tc.url); got != tc.want {
			t.Errorf("%s: ServerRunningAt(%s) = %v, want %v", tc.name, tc.url, got, tc.want)
		}
	}
}

func TestServerRunningPort(t *testing.T) {
	col, cleanup := setupTestCollection(t)
	defer cleanup()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", col.handleStatus(log.New(io.Discard, "", 0)))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	if !ServerRunning(port) {
		t.Errorf("ServerRunning(%d) = false, want true", port)
	}
}
