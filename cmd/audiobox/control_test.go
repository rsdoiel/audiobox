package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"
)

// wantExited waits for a stopped server's process to end with status 0.
func wantExited(t *testing.T, srv *runningServer) {
	t.Helper()
	select {
	case <-srv.exited:
		if srv.err != nil {
			t.Errorf("the server ended with %v, want exit 0", srv.err)
		}
	case <-time.After(15 * time.Second):
		t.Error("the server is still running")
	}
}

// holdRequest leaves a request in flight: headers sent, the body never.
func holdRequest(t *testing.T, addr, port string) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", net.JoinHostPort(addr, port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	fmt.Fprintf(c, "POST /api/excluded-folders HTTP/1.1\r\nHost: 127.0.0.1:%s\r\nContent-Length: 100\r\n\r\n", port)
	time.Sleep(200 * time.Millisecond)
	return c
}

func TestServerStop(t *testing.T) {
	home, ab, port := serverHome(t)
	srv := startServer(t, home, ab, port, "server")
	wantExit(t, runBounded(t, home, ab, "server", "stop"), 0, "stopped")
	if reachable("127.0.0.1", port, false) {
		t.Error("something still answers after stop")
	}
	wantExited(t, srv)
}

// A request in flight does not turn a stop into a failure, which would make
// systemd start the server again.
func TestServerStopWithARequestInFlight(t *testing.T) {
	home, ab, port := serverHome(t)
	srv := startServer(t, home, ab, port, "server")
	holdRequest(t, "127.0.0.1", port)
	wantExit(t, runBounded(t, home, ab, "server", "stop"), 0)
	wantExited(t, srv)
}

func TestServerUnshare(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	startServer(t, home, ab, port, "server", "share", lan)
	wantExit(t, runBounded(t, home, ab, "server", "unshare"), 0, "no longer shared")
	// It returned only once the change was made, so no polling here.
	if sharing(t, port) {
		t.Error("still reports sharing")
	}
	if reachable(lan, port, false) {
		t.Errorf("%s still reachable", lan)
	}
	wantExit(t, runBounded(t, home, ab, "server", "unshare"), 0, "nothing is shared")
}

// Unshare cuts off a connection a listener holds open.
func TestServerUnshareClosesConnections(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	startServer(t, home, ab, port, "server", "share", lan)
	c := holdRequest(t, lan, port)
	wantExit(t, runBounded(t, home, ab, "server", "unshare"), 0)
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err := c.Read(make([]byte, 1))
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Error("the listener's connection is still open after unshare")
	}
}

func TestServerStopAndUnshareWithNothingRunning(t *testing.T) {
	home, ab, _ := serverHome(t)
	wantExit(t, runBounded(t, home, ab, "server", "stop"), 0, "nothing to stop")
	wantExit(t, runBounded(t, home, ab, "server", "unshare"), 0, "nothing is shared")
	for _, verb := range []string{"stop", "unshare"} {
		r := runBounded(t, home, ab, "-fmt", "json", "server", verb)
		wantExit(t, r, 0)
		var s map[string]any
		if err := json.Unmarshal([]byte(r.stdout), &s); err != nil || s["running"] != false {
			t.Errorf("%s json: %v %q", verb, err, r.stdout)
		}
		wantExit(t, runBounded(t, home, ab, "server", verb, "extra"), 2)
	}
}

// A server that refuses, or accepts and does nothing, is unavailable.
func TestServerStopAndUnshareFail(t *testing.T) {
	for name, post := range map[string]http.HandlerFunc{
		"refused": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"error":"not allowed here"}`)
		},
		"ignored": func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{}`) },
	} {
		t.Run(name, func(t *testing.T) {
			home, ab := answering(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodPost:
					post(w, r)
				case r.URL.Path == "/api/status":
					fmt.Fprint(w, `{"version":"0","collection_name":"audio"}`)
				default:
					fmt.Fprint(w, `{"sharing":true}`)
				}
			})
			want := map[string]string{"refused": "not allowed here", "ignored": "after 10s"}[name]
			for _, verb := range []string{"stop", "unshare"} {
				// runBounded allows 10s, which the wait itself takes.
				wantExit(t, runHome(t, home, ab, "server", verb), 69, want)
			}
		})
	}
}

// "share" switches sharing on in a running server, browser or none.
func TestServerShareARunningServer(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	startServer(t, home, ab, port, "server")
	url := "http://" + net.JoinHostPort(lan, port)
	wantExit(t, runBounded(t, home, ab, "server", "share", lan), 0, "sharing on https://", url)
	// It returned only once the change was made, so no polling here.
	if !sharing(t, port) || !reachable(lan, port, true) {
		t.Errorf("not shared on %s", lan)
	}
	// Again with no address: the same one, and listeners are not cut off.
	c := holdRequest(t, lan, port)
	wantExit(t, runBounded(t, home, ab, "server", "share"), 0, "already shared on https://", url)
	c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	_, err := c.Read(make([]byte, 1))
	if ne, ok := err.(net.Error); !ok || !ne.Timeout() {
		t.Errorf("sharing again cut a listener off: %v", err)
	}
	// Another address updates the report.
	other := "http://127.0.0.1:" + port
	wantExit(t, runBounded(t, home, ab, "server", "share", "127.0.0.1"), 0, other)
	wantExit(t, runBounded(t, home, ab, "server", "status"), 0, "shared:   https://", other)

	r := runBounded(t, home, ab, "-fmt", "json", "server", "share", lan)
	wantExit(t, r, 0)
	var s statusReport
	if err := json.Unmarshal([]byte(r.stdout), &s); err != nil || !s.Running || !s.Shared || s.ShareURL != url {
		t.Errorf("json: %v %q", err, r.stdout)
	}
}

// A share that cannot listen on the network is not a success, and the server
// stays where it was.
func TestServerShareCannotListen(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	startServer(t, home, ab, port, "server")
	l, err := net.Listen("tcp", net.JoinHostPort(lan, port))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	// Not runBounded: the wait itself takes ten seconds.
	wantExit(t, runHome(t, home, ab, "server", "share", lan), 69, "not shared")
	wantExit(t, runBounded(t, home, ab, "server", "status"), 0, "shared:   no")
}
