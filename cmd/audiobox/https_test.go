package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// httpsPortOf reads the port serverHome chose.
func httpsPortOf(t *testing.T, ab string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(ab, "audio.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	p, ok := cfg["httpsPort"].(int)
	if !ok {
		t.Fatalf("no httpsPort in %s", data)
	}
	return strconv.Itoa(p)
}

// trusting is a client that accepts only the certificate in the home folder,
// as a browser does once it has been accepted by hand.
func trusting(t *testing.T, ab string) *http.Client {
	t.Helper()
	pem, err := os.ReadFile(filepath.Join(ab, "https.crt"))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		t.Fatal("https.crt holds no certificate")
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}, DisableKeepAlives: true}
	return &http.Client{Transport: tr, Timeout: 5 * time.Second}
}

func get(t *testing.T, c *http.Client, url string) (int, string) {
	t.Helper()
	resp, err := c.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

func TestShareServesHTTPSBesideHTTP(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	sport := httpsPortOf(t, ab)
	startServer(t, home, ab, port, "server")
	if reachable(lan, sport, false) || reachable("127.0.0.1", sport, false) {
		t.Error("an unshared server answers on the HTTPS port")
	}

	wantExit(t, runBounded(t, home, ab, "server", "share", lan), 0)
	if !reachable(lan, port, true) || !reachable(lan, sport, true) {
		t.Fatalf("shared: want both %s and %s on %s", port, sport, lan)
	}
	client := trusting(t, ab)
	base := "https://" + net.JoinHostPort(lan, sport)
	if code, body := get(t, client, base+"/api/status"); code != 200 || !strings.Contains(body, `"writable": false`) {
		t.Errorf("status: %d %s", code, body)
	}
	resp, err := client.Post(base+"/api/excluded-folders", "application/json", bytes.NewReader([]byte(`{"excluded":[]}`)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("a remote write over HTTPS: %s, want 403", resp.Status)
	}

	// The links a page gives keep to HTTPS.
	for _, path := range []string{"/.well-known/toc.opml", "/.well-known/bonbon.json", "/opensearch.xml", "/search.m3u?q=x"} {
		if code, body := get(t, client, base+path); strings.Contains(body, "http://"+lan) || (code == 200 && path != "/search.m3u?q=x" && !strings.Contains(body, base)) {
			t.Errorf("%s over HTTPS: %d %s", path, code, body)
		}
	}

	// The Host check holds on the HTTPS port: a name the server does not have,
	// and the plain port's number, are refused.
	for _, host := range []string{"evil.example:" + sport, net.JoinHostPort(lan, port)} {
		req, err := http.NewRequest("GET", base+"/api/status", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("Host %s: %s, want 403", host, resp.Status)
		}
	}

	wantExit(t, runBounded(t, home, ab, "server", "unshare"), 0)
	if reachable(lan, port, false) || reachable(lan, sport, false) {
		t.Error("unshare left an address answering")
	}
}

func TestCertificateIsKeptAcrossRestarts(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	read := func() string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(ab, "https.crt"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	srv := startServer(t, home, ab, port, "server", "share", lan)
	if !reachable(lan, httpsPortOf(t, ab), true) {
		t.Fatal("no HTTPS from a shared start")
	}
	first := read()
	wantExit(t, runBounded(t, home, ab, "server", "stop"), 0)
	wantExited(t, srv)
	startServer(t, home, ab, port, "server", "share", lan)
	if read() != first {
		t.Error("a restart made a new certificate")
	}
}

// A taken HTTPS port is an error, and the server stays where it was.
func TestShareWithTheHTTPSPortTaken(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	sport := httpsPortOf(t, ab)
	l, err := net.Listen("tcp", net.JoinHostPort(lan, sport))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	// From the start. (Bounded: a server that ignored the error would run on.)
	wantExit(t, runBounded(t, home, ab, "server", "share", lan), 69, sport, "httpsPort")

	startServer(t, home, ab, port, "server")
	wantExit(t, runHome(t, home, ab, "server", "share", lan), 69, "not shared")
	wantExit(t, runBounded(t, home, ab, "server", "status"), 0, "shared:   no")
	if reachable(lan, port, false) {
		t.Error("the plain address listens on the network after a failed share")
	}
}
