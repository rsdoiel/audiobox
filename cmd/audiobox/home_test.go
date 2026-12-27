package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runHome runs the binary with AUDIOBOX_HOME set to abHome.
func runHome(t *testing.T, home, abHome string, args ...string) runResult {
	t.Helper()
	return runWithEnv(t, []string{"HOME=" + home, "USERPROFILE=" + home, "AUDIOBOX_HOME=" + abHome}, args...)
}

func wantExit(t *testing.T, r runResult, code int, inOutput ...string) {
	t.Helper()
	if r.code != code {
		t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", r.code, code, r.stdout, r.stderr)
	}
	for _, s := range inOutput {
		if !strings.Contains(r.stdout+r.stderr, s) {
			t.Errorf("output lacks %q\nstdout: %s\nstderr: %s", s, r.stdout, r.stderr)
		}
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// AUDIOBOX_HOME holds the configuration and database; init DIR sets where
// the audio is, and nothing is made in ~/Audio.
func TestInitHomeWithAudioDir(t *testing.T) {
	home, ab, music := t.TempDir(), filepath.Join(t.TempDir(), "lan"), t.TempDir()
	wantExit(t, runHome(t, home, ab, "init", music), 0, music)
	if !exists(filepath.Join(ab, "audio.yaml")) || !exists(filepath.Join(ab, "audio.db")) {
		t.Error("audio.yaml and audio.db belong in AUDIOBOX_HOME")
	}
	if !exists(filepath.Join(music, "Podcasts", "subscriptions.md")) {
		t.Error("the subscription list belongs in the audio folder")
	}
	if exists(filepath.Join(home, "Audio")) || exists(filepath.Join(ab, "Music")) {
		t.Error("init made folders outside the home's audio folder")
	}

	other := t.TempDir()
	wantExit(t, runHome(t, home, ab, "init", other), 0, music+" -> "+other, "scan")
	wantExit(t, runHome(t, home, ab, "init"), 0, other)
	wantExit(t, runHome(t, home, ab, "init", filepath.Join(other, "nosuch")), 66)
	wantExit(t, runHome(t, home, ab, "init", other, music), 2)
	wantExit(t, runHome(t, home, ab, "config"), 0, other)
}

// A home named by AUDIOBOX_HOME is not made by the other commands.
func TestHomeNotInitialised(t *testing.T) {
	home, ab := t.TempDir(), filepath.Join(t.TempDir(), "lan")
	for _, args := range [][]string{{"list"}, {"server"}, {"config"}} {
		wantExit(t, runHome(t, home, ab, args...), 66, "init")
	}
	if exists(ab) {
		t.Error("the home was created")
	}
}

func TestMissingAudioFolder(t *testing.T) {
	home, ab := t.TempDir(), t.TempDir()
	music := filepath.Join(t.TempDir(), "drive")
	if err := os.Mkdir(music, 0755); err != nil {
		t.Fatal(err)
	}
	wantExit(t, runHome(t, home, ab, "init", music), 0)
	if err := os.RemoveAll(music); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"list"}, {"scan"}, {"sweep"}, {"podcast", "list"}, {"server"}} {
		wantExit(t, runHome(t, home, ab, args...), 66, "audio folder not found: "+music)
	}
	// What is needed to put it right still works, and does not stand in for
	// the missing drive.
	wantExit(t, runHome(t, home, ab, "init"), 0)
	wantExit(t, runHome(t, home, ab, "config"), 0)
	wantExit(t, runHome(t, home, ab, "help"), 0)
	if exists(music) {
		t.Error("init made the missing audio folder")
	}
}

// Sweep does not empty the catalog when none of its files are there.
func TestSweepRefusesWhenNothingIsThere(t *testing.T) {
	home, ab, music := t.TempDir(), t.TempDir(), t.TempDir()
	wantExit(t, runHome(t, home, ab, "init", music), 0)
	track := filepath.Join(music, "Music", "one.mp3")
	if err := os.WriteFile(track, []byte("not really"), 0644); err != nil {
		t.Fatal(err)
	}
	wantExit(t, runHome(t, home, ab, "scan"), 0)
	if err := os.Rename(track, track+".away"); err != nil {
		t.Fatal(err)
	}
	wantExit(t, runHome(t, home, ab, "sweep"), 1, "--yes")
	wantExit(t, runHome(t, home, ab, "sweep", "-n"), 2)
	wantExit(t, runHome(t, home, ab, "sweep", "--yes"), 0, "1 stale record")
}

func TestConfigSet(t *testing.T) {
	home, ab, music := t.TempDir(), t.TempDir(), t.TempDir()
	wantExit(t, runHome(t, home, ab, "init", music), 0)
	wantExit(t, runHome(t, home, ab, "config", "set", "port", "8011"), 0)
	wantExit(t, runHome(t, home, ab, "config", "set", "podcastFolder", "Podcasts/lan"), 0)
	wantExit(t, runHome(t, home, ab, "config", "set", "openBrowser", "false"), 0)
	wantExit(t, runHome(t, home, ab, "config"), 0, ab, "port: 8011", "podcastFolder: Podcasts/lan", "openBrowser: false")

	before, _ := os.ReadFile(filepath.Join(ab, "audio.yaml"))
	for _, args := range [][]string{
		{"port", "0"}, {"port", "70000"}, {"port", "x"},
		{"podcastFolder", "Music"}, {"podcastFolder", "Podcasts/../Music"}, {"podcastFolder", "/tmp/x"},
		{"openBrowser", "maybe"}, {"shareAddress", "nowhere"},
		{"audioDir", filepath.Join(music, "nosuch")}, {"database", "x.db"}, {"port"},
	} {
		wantExit(t, runHome(t, home, ab, append([]string{"config", "set"}, args...)...), 2)
	}
	wantExit(t, runHome(t, home, ab, "config", "bogus"), 2)
	if after, _ := os.ReadFile(filepath.Join(ab, "audio.yaml")); string(after) != string(before) {
		t.Errorf("a refused value changed audio.yaml:\n%s", after)
	}

	// The instance's own subscriptions.
	wantExit(t, runHome(t, home, ab, "podcast", "add", "Show", "https://example.com/feed"), 0)
	data, err := os.ReadFile(filepath.Join(music, "Podcasts", "lan", "subscriptions.md"))
	if err != nil || !strings.Contains(string(data), "example.com/feed") {
		t.Errorf("subscription not in Podcasts/lan: %v\n%s", err, data)
	}
}

// With openBrowser false, a taken port is an error, not a quiet success.
func TestServerPortTakenWithoutBrowser(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"version":"0.0.0","collection_name":"audio","audio_dir":"x","track_count":0}`)
	}))
	defer srv.Close()
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	home, ab := t.TempDir(), t.TempDir()
	wantExit(t, runHome(t, home, ab, "init"), 0)
	wantExit(t, runHome(t, home, ab, "config", "set", "port", port), 0)
	wantExit(t, runHome(t, home, ab, "config", "set", "openBrowser", "false"), 0)
	wantExit(t, runHome(t, home, ab, "server"), 69, port)
	wantExit(t, runHome(t, home, ab, "server", "start", "share", "127.0.0.1"), 69, port)
}
