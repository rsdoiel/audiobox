package audiobox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

/** TestCheckCommitted runs `make check-committed` in a scratch repository with
 * a bare origin: it passes when the tree is clean and HEAD is pushed, and fails
 * for an uncommitted change to a tracked file and for an unpushed commit.
 */
func TestCheckCommitted(t *testing.T) {
	for _, tool := range []string{"git", "make"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not available", tool)
		}
	}
	mk, err := filepath.Abs("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	origin, work := filepath.Join(root, "origin.git"), filepath.Join(root, "work")
	run := func(dir string, name string, args ...string) error {
		c := exec.Command(name, args...)
		c.Dir = dir
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.org",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.org")
		if b, err := c.CombinedOutput(); err != nil {
			t.Logf("%s %v: %s", name, args, b)
			return err
		}
		return nil
	}
	must := func(dir, name string, args ...string) {
		t.Helper()
		if err := run(dir, name, args...); err != nil {
			t.Fatalf("%s %v: %v", name, args, err)
		}
	}
	must(root, "git", "init", "-q", "--bare", origin)
	must(root, "git", "init", "-q", "-b", "main", work)
	must(work, "git", "remote", "add", "origin", origin)
	if err := os.WriteFile(filepath.Join(work, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	must(work, "git", "add", "a.txt")
	must(work, "git", "commit", "-q", "-m", "one")
	must(work, "git", "push", "-q", "origin", "main")
	check := func() error { return run(work, "make", "-s", "-f", mk, "check-committed") }
	if err := check(); err != nil {
		t.Errorf("clean and pushed: want pass, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(work, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := check(); err == nil {
		t.Error("uncommitted change to a tracked file: want failure")
	}
	must(work, "git", "commit", "-q", "-am", "two")
	if err := check(); err == nil {
		t.Error("committed but unpushed: want failure")
	}
	must(work, "git", "push", "-q", "origin", "main")
	if err := check(); err != nil {
		t.Errorf("pushed again: want pass, got %v", err)
	}
}

// helpTopicNames returns the topic names `audiobox help index` prints.
func helpTopicNames(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("go", "run", "./cmd/audiobox", "help", "index").Output()
	if err != nil {
		t.Fatalf("audiobox help index: %v", err)
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			names = append(names, f[0])
		}
	}
	return names
}

/** TestMakefileTopicsMatchHelpIndex keeps the TOPICS list the build uses in
 * step with `audiobox help index`, and the checked-in audiobox-TOPIC.7.md
 * pages in step with `audiobox help TOPIC`: a topic cannot be added to one
 * without the other, and a page cannot go stale.
 */
func TestMakefileTopicsMatchHelpIndex(t *testing.T) {
	mk, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	var topics string
	for _, line := range strings.Split(string(mk), "\n") {
		if strings.HasPrefix(line, "TOPICS =") {
			topics = strings.TrimSpace(strings.TrimPrefix(line, "TOPICS ="))
		}
	}
	names := helpTopicNames(t)
	if got := strings.Join(names, " "); got != topics {
		t.Fatalf("Makefile TOPICS = %q, help index = %q", topics, got)
	}
	for _, name := range names {
		want, err := exec.Command("go", "run", "./cmd/audiobox", "help", name).Output()
		if err != nil {
			t.Fatalf("audiobox help %s: %v", name, err)
		}
		page := "audiobox-" + name + ".7.md"
		have, err := os.ReadFile(page)
		if err != nil {
			t.Errorf("%s is missing (run make build): %v", page, err)
			continue
		}
		if string(have) != string(want) {
			t.Errorf("%s is stale; run make build", page)
		}
	}
}

// A Makefile that globs for pages the project does not have prints
// "ls: cannot access" on every run; audiobox is a program and has no section 3.
func TestMakefileDryRunIsQuiet(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make not available")
	}
	for _, target := range []string{"man", "install", "uninstall", "check-release"} {
		c := exec.Command("make", "-n", target)
		var stderr strings.Builder
		c.Stderr = &stderr
		_ = c.Run() // check-release may refuse (uncommitted work); only stderr matters here
		if strings.Contains(stderr.String(), "cannot access") {
			t.Errorf("make -n %s writes to stderr:\n%s", target, stderr.String())
		}
	}
}

func TestMakefileHasNoSectionThreePages(t *testing.T) {
	b, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob("*.3.md"); len(m) == 0 && strings.Contains(string(b), "MAN_PAGES_3") {
		t.Errorf("the Makefile still builds, installs and removes section 3 pages, and there are none")
	}
}
