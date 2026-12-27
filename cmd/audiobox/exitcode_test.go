package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// binPath is the audiobox binary built once for the exit-status tests. The
// tests run the real program, the path every failure takes in production
// (workspace DR-0007), with HOME pointed at a scratch directory.
var binPath string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "audiobox-exit")
	if err != nil {
		panic(err)
	}
	// The binary is built by a subprocess, which the test cache cannot see.
	// Reading the sources here makes them part of the cache key, so a change
	// to the program re-runs these tests instead of replaying a stale pass.
	for _, pattern := range []string{"*.go", "../../*.go", "../../go.mod"} {
		files, _ := filepath.Glob(pattern)
		for _, f := range files {
			os.ReadFile(f)
		}
	}
	binPath = filepath.Join(dir, "audiobox")
	if runtime.GOOS == "windows" {
		binPath += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", binPath, ".").CombinedOutput(); err != nil {
		os.Stderr.Write(out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// runResult is what one run of the binary produced.
type runResult struct {
	code   int
	stdout string
	stderr string
}

// runAudiobox runs the binary with home as HOME and returns its exit status
// and both streams.
func runAudiobox(t *testing.T, home string, args ...string) runResult {
	t.Helper()
	return runWithEnv(t, []string{"HOME=" + home, "USERPROFILE=" + home, "AUDIOBOX_HOME="}, args...)
}

// runWithEnv runs the binary with env added to this process's environment.
func runWithEnv(t *testing.T, env []string, args ...string) runResult {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Env = append(os.Environ(), env...)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("running audiobox %v: %v", args, err)
		}
		code = ee.ExitCode()
	}
	return runResult{code, so.String(), se.String()}
}

// freshHome returns a HOME with an initialised, empty collection whose server
// port is one nothing listens on.
func freshHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if r := runAudiobox(t, home, "init"); r.code != 0 {
		t.Fatalf("init: exit %d: %s", r.code, r.stderr)
	}
	return home
}

// A command line that is wrong exits 2 and attempts nothing (DR-0003 usage).
func TestExitStatusUsage(t *testing.T) {
	home := freshHome(t)
	cases := map[string][]string{
		"unknown flag":           {"-nosuchflag"},
		"unknown action":         {"frobnicate"},
		"unknown help topic":     {"help", "nosuchtopic"},
		"unknown list category":  {"list", "bogus"},
		"search without a query": {"search"},
		"show without an id":     {"show"},
		"delete without an id":   {"delete"},
		"bad -fmt value":         {"-fmt", "csv", "list"},
		"bad share address":      {"server", "share", "not-an-ip"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			r := runAudiobox(t, home, args...)
			if r.code != 2 {
				t.Errorf("audiobox %v: exit %d, want 2 (stderr %q)", args, r.code, r.stderr)
			}
			if !strings.HasPrefix(r.stderr, "audiobox: ") {
				t.Errorf("audiobox %v: stderr %q does not start with the tool name", args, r.stderr)
			}
		})
	}
}

// Success is 0, an empty listing is still 0, and an empty query is 1.
func TestExitStatusOkAndNegative(t *testing.T) {
	home := freshHome(t)
	for _, args := range [][]string{{"-version"}, {"-help"}, {"-license"}, {"help"}, {"help", "list"}, {"list"}, {"list", "artists"}, {"scan"}, {"sweep"}} {
		if r := runAudiobox(t, home, args...); r.code != 0 {
			t.Errorf("audiobox %v: exit %d, want 0 (stderr %q)", args, r.code, r.stderr)
		}
	}
	for name, args := range map[string][]string{
		"search finds nothing": {"search", "nothing-matches-this"},
		"show a missing id":    {"show", "no-such-id"},
		"delete a missing id":  {"delete", "no-such-id"},
	} {
		r := runAudiobox(t, home, args...)
		if r.code != 1 {
			t.Errorf("%s: exit %d, want 1 (stderr %q)", name, r.code, r.stderr)
		}
		if !strings.HasPrefix(r.stderr, "audiobox: ") {
			t.Errorf("%s: stderr %q does not start with the tool name", name, r.stderr)
		}
	}
}

// A missing configuration, a wrong one, a database that is not one and a file
// the OS refuses each have their own class.
func TestExitStatusCollectionProblems(t *testing.T) {
	t.Run("no collection to load is 66", func(t *testing.T) {
		r := runAudiobox(t, t.TempDir(), "list")
		if r.code != 66 {
			t.Errorf("exit %d, want 66 (stderr %q)", r.code, r.stderr)
		}
	})
	t.Run("config present but wrong is 78", func(t *testing.T) {
		home := freshHome(t)
		if err := os.WriteFile(filepath.Join(home, "Audio", "audio.yaml"), []byte("audioDir: [unclosed\n  : :\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		r := runAudiobox(t, home, "list")
		if r.code != 78 {
			t.Errorf("exit %d, want 78 (stderr %q)", r.code, r.stderr)
		}
	})
	t.Run("database that is not one is 65", func(t *testing.T) {
		home := freshHome(t)
		db := filepath.Join(home, "Audio", "audio.db")
		for _, f := range []string{db, db + "-wal", db + "-shm"} {
			os.Remove(f)
		}
		if err := os.WriteFile(db, bytes.Repeat([]byte("this is not a sqlite database. "), 200), 0o644); err != nil {
			t.Fatal(err)
		}
		r := runAudiobox(t, home, "list")
		if r.code != 65 {
			t.Errorf("exit %d, want 65 (stderr %q)", r.code, r.stderr)
		}
	})
	t.Run("config the OS refuses is 77", func(t *testing.T) {
		if os.Geteuid() == 0 || runtime.GOOS == "windows" {
			t.Skip("file permissions do not stop this user")
		}
		home := freshHome(t)
		yaml := filepath.Join(home, "Audio", "audio.yaml")
		if err := os.Chmod(yaml, 0); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(yaml, 0o644)
		r := runAudiobox(t, home, "list")
		if r.code != 77 {
			t.Errorf("exit %d, want 77 (stderr %q)", r.code, r.stderr)
		}
	})
}

// In -fmt json standard output stays valid JSON; a failure is also written
// there as {"error", "class", "code"} (workspace DR-0011).
func TestJSONErrorObject(t *testing.T) {
	home := freshHome(t)
	cases := []struct {
		name  string
		args  []string
		class string
		code  int
	}{
		{"not found", []string{"-fmt", "json", "show", "no-such-id"}, "negative", 1},
		{"no results", []string{"-fmt", "json", "search", "nothing-matches-this"}, "negative", 1},
		{"usage", []string{"-fmt", "json", "show"}, "usage", 2},
		{"unknown action", []string{"-fmt", "json", "frobnicate"}, "usage", 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := runAudiobox(t, home, c.args...)
			if r.code != c.code {
				t.Fatalf("exit %d, want %d (stderr %q)", r.code, c.code, r.stderr)
			}
			var obj struct {
				Error string `json:"error"`
				Class string `json:"class"`
				Code  int    `json:"code"`
			}
			dec := json.NewDecoder(strings.NewReader(r.stdout))
			var last = -1
			for dec.More() {
				if err := dec.Decode(&obj); err != nil {
					t.Fatalf("stdout is not JSON: %v\n%s", err, r.stdout)
				}
				last = obj.Code
			}
			if last == -1 {
				t.Fatalf("no error object on stdout: %q", r.stdout)
			}
			if obj.Class != c.class || obj.Code != c.code || obj.Error == "" {
				t.Errorf("error object %+v, want class %q code %d and a message", obj, c.class, c.code)
			}
			if strings.HasPrefix(obj.Error, "audiobox:") {
				t.Errorf("error member %q carries the tool-name prefix", obj.Error)
			}
			if !strings.HasPrefix(r.stderr, "audiobox: ") || strings.Count(strings.TrimSpace(r.stderr), "\n") != 0 {
				t.Errorf("stderr %q is not one plain line with the tool name", r.stderr)
			}
		})
	}
	t.Run("text mode writes nothing to stdout on failure", func(t *testing.T) {
		r := runAudiobox(t, home, "show", "no-such-id")
		if r.stdout != "" {
			t.Errorf("stdout %q, want empty", r.stdout)
		}
	})
}

// classify maps what libraries return to the table, and an error nothing
// classified is internal (70), never a quiet 1.
func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want exitClass
	}{
		{"nil", nil, classOK},
		{"not exist", &fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist}, classNoInput},
		{"permission", &fs.PathError{Op: "open", Path: "x", Err: fs.ErrPermission}, classNoPermission},
		{"exists", &fs.PathError{Op: "mkdir", Path: "x", Err: fs.ErrExist}, classCantCreate},
		{"explicit wins", classErrorf(classConfig, "bad: %w", fs.ErrNotExist), classConfig},
		{"unclassified", errors.New("something odd"), classInternal},
	}
	for _, c := range cases {
		got := exitCodeFor(c.err)
		if got != c.want {
			t.Errorf("%s: class %v, want %v", c.name, got, c.want)
		}
	}
	if len(allExitClasses) != 12 {
		t.Errorf("the table has %d classes, want the workspace's 12", len(allExitClasses))
	}
}

// A database another process holds locked is temp_fail (75): retrying later
// may succeed.
func TestExitStatusLockedDatabase(t *testing.T) {
	home := freshHome(t)
	db, err := sql.Open("sqlite", filepath.Join(home, "Audio", "audio.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, stmt := range []string{"PRAGMA locking_mode=EXCLUSIVE", "BEGIN EXCLUSIVE"} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	r := runAudiobox(t, home, "list")
	if r.code != 75 {
		t.Errorf("exit %d, want 75 (stderr %q)", r.code, r.stderr)
	}
}
