package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rsdoiel/audiobox"
)

// freePort returns a port nothing listens on.
func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

// lanAddress is this machine's address on the network; the sharing tests are
// skipped without one.
func lanAddress(t *testing.T) string {
	t.Helper()
	addr, err := audiobox.DefaultShareAddress("")
	if err != nil || addr == "" {
		t.Skip("no non-loopback IPv4 address")
	}
	return addr
}

// serverHome is an initialised scratch instance that opens no browser.
func serverHome(t *testing.T) (home, ab, port string) {
	t.Helper()
	home, ab, port = t.TempDir(), t.TempDir(), freePort(t)
	wantExit(t, runHome(t, home, ab, "init"), 0)
	wantExit(t, runHome(t, home, ab, "config", "set", "port", port), 0)
	// A free one, so no test listens on 8443.
	wantExit(t, runHome(t, home, ab, "config", "set", "httpsPort", freePort(t)), 0)
	wantExit(t, runHome(t, home, ab, "config", "set", "openBrowser", "false"), 0)
	return home, ab, port
}

// runningServer is a server started by a test; exited is closed when its
// process ends, and err is then what Wait returned.
type runningServer struct {
	exited chan struct{}
	err    error
}

// startServer runs a server until the test ends and returns when it answers.
func startServer(t *testing.T, home, ab, port string, args ...string) *runningServer {
	t.Helper()
	return startServerTo(t, nil, home, ab, port, args...)
}

// startServerTo is startServer with the server's output also going to log.
func startServerTo(t *testing.T, log *os.File, home, ab, port string, args ...string) *runningServer {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "AUDIOBOX_HOME="+ab)
	var out bytes.Buffer
	var w io.Writer = &out
	if log != nil {
		w = io.MultiWriter(&out, log)
	}
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	srv := &runningServer{exited: make(chan struct{})}
	go func() {
		srv.err = cmd.Wait()
		close(srv.exited)
	}()
	t.Cleanup(func() {
		cmd.Process.Kill()
		<-srv.exited
		if t.Failed() {
			t.Logf("server %v:\n%s", args, out.String())
		}
	})
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if audiobox.ServerRunningAt("http://127.0.0.1:" + port) {
			return srv
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("server %v did not answer on port %s", args, port)
	return nil
}

func sharing(t *testing.T, port string) bool {
	t.Helper()
	resp, err := http.Get("http://127.0.0.1:" + port + "/api/share/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var s struct {
		Sharing bool `json:"sharing"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		t.Fatal(err)
	}
	return s.Sharing
}

// reachable polls until a connection to addr:port succeeds or fails as wanted.
func reachable(addr, port string, want bool) bool {
	for deadline := time.Now().Add(5 * time.Second); ; {
		c, err := net.DialTimeout("tcp", net.JoinHostPort(addr, port), 500*time.Millisecond)
		if err == nil {
			c.Close()
		}
		if got := err == nil; got == want || time.Now().After(deadline) {
			return got
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// A saved shareAddress is only the address "share" tries first: a plain start
// listens on this machine alone, and the share routes still switch it.
func TestServerStartIsUnshared(t *testing.T) {
	lan := lanAddress(t)
	for _, args := range [][]string{{"server"}, {"server", "start"}, {}} {
		t.Run("audiobox "+strings.Join(args, " "), func(t *testing.T) {
			home, ab, port := serverHome(t)
			wantExit(t, runHome(t, home, ab, "config", "set", "shareAddress", lan), 0)
			startServer(t, home, ab, port, args...)
			if sharing(t, port) {
				t.Error("start reports sharing")
			}
			if reachable(lan, port, false) {
				t.Errorf("start listens on %s", lan)
			}

			post := func(path, body string) {
				resp, err := http.Post("http://127.0.0.1:"+port+path, "application/json", strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("POST %s: %s", path, resp.Status)
				}
			}
			post("/api/share/on", `{"address":"`+lan+`"}`)
			if !reachable(lan, port, true) {
				t.Errorf("share on: %s not reachable", lan)
			}
			post("/api/share/off", "")
			if reachable(lan, port, false) {
				t.Errorf("share off: %s still reachable", lan)
			}
		})
	}
}

func TestServerShareStartsShared(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	startServer(t, home, ab, port, "server", "share", lan)
	if !sharing(t, port) || !reachable(lan, port, true) {
		t.Errorf("server share is not shared on %s", lan)
	}
}

// A port held by another program is an error, not a server that serves nothing.
func TestServerPortHeldByAnotherProgram(t *testing.T) {
	for _, args := range [][]string{{"server"}, {"server", "share", "127.0.0.1"}} {
		home, ab, port := serverHome(t)
		l, err := net.Listen("tcp", "127.0.0.1:"+port)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binPath, args...)
		cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "AUDIOBOX_HOME="+ab)
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			t.Errorf("audiobox %v hung on a taken port:\n%s", args, out)
			continue
		}
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != 69 || !strings.Contains(string(out), port) {
			t.Errorf("audiobox %v: %v, want exit 69 naming port %s\n%s", args, err, port, out)
		}
	}
}

// runBounded is runHome with a time limit, for command lines that would start
// a server if they were not refused.
func runBounded(t *testing.T, home, ab string, args ...string) runResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binPath, args...)
	cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "AUDIOBOX_HOME="+ab)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Errorf("audiobox %v did not return:\n%s", args, se.String())
		return runResult{-1, so.String(), se.String()}
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return runResult{ee.ExitCode(), so.String(), se.String()}
	}
	if err != nil {
		t.Fatalf("running audiobox %v: %v", args, err)
	}
	return runResult{0, so.String(), se.String()}
}

// A wrong server command line exits 2 before the collection is opened.
func TestServerUsage(t *testing.T) {
	home, ab, _ := serverHome(t)
	before, err := os.ReadFile(filepath.Join(ab, "audio.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"server", "bogus"},
		{"server", "start", "bogus"},
		{"server", "start", "share", "not-an-ip"},
		{"server", "start", "share", "127.0.0.1", "extra"},
		{"server", "share", "::1"},
		{"server", "share", "127.0.0.1", "extra"},
	} {
		if r := runBounded(t, home, ab, args...); r.code != 2 {
			t.Errorf("audiobox %v: exit %d, want 2 (stderr %q)", args, r.code, r.stderr)
		}
		// Refused before the home is looked at: not "no such home".
		if r := runBounded(t, home, filepath.Join(ab, "nosuch"), args...); r.code != 2 {
			t.Errorf("audiobox %v with no home: exit %d, want 2", args, r.code)
		}
	}
	if after, _ := os.ReadFile(filepath.Join(ab, "audio.yaml")); string(after) != string(before) {
		t.Errorf("a refused command changed audio.yaml:\n%s", after)
	}
}

func TestServerStartShare(t *testing.T) {
	lan := lanAddress(t)
	home, ab, port := serverHome(t)
	startServer(t, home, ab, port, "server", "start", "share", lan)
	if !sharing(t, port) || !reachable(lan, port, true) {
		t.Errorf("server start share is not shared on %s", lan)
	}
	// "start" runs a server here or fails: it never settles for another.
	for _, args := range [][]string{{"server", "start"}, {"server", "start", "share", lan}} {
		wantExit(t, runBounded(t, home, ab, args...), 69, port)
	}
}
