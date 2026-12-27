package main

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// The server help and the general help (which becomes the man page) point at
// the Markdown service and the reference that describes it.
func TestHelpMentionsTheMarkdownService(t *testing.T) {
	for name, text := range map[string]string{"help server": helpServer, "general help": helpGeneral} {
		for _, w := range []string{"Markdown", "/api/help"} {
			if !strings.Contains(text, w) {
				t.Errorf("%s does not mention %q", name, w)
			}
		}
	}
	for _, w := range []string{"MARKDOWN WEB", "text/markdown", "Host"} {
		if !strings.Contains(helpServer, w) {
			t.Errorf("help server does not mention %q", w)
		}
	}
}

// The general help (which becomes the man page) documents every exit status
// audiobox can return under EXIT STATUS (workspace DR-0003 item 6), and each
// number there is one of the table's.
func TestHelpDocumentsExitStatus(t *testing.T) {
	if !strings.Contains(helpGeneral, "EXIT STATUS") {
		t.Fatal("general help has no EXIT STATUS section")
	}
	section := helpGeneral[strings.Index(helpGeneral, "EXIT STATUS"):]
	for _, c := range []exitClass{classOK, classNegative, classUsage, classData, classNoInput,
		classUnavailable, classInternal, classIO, classTempFail, classNoPermission, classConfig} {
		line := fmt.Sprintf(`(?m)^\s+%d\s+%s\s`, c.Code, c.Name)
		if !regexp.MustCompile(line).MatchString(section) {
			t.Errorf("EXIT STATUS does not list %d %s", c.Code, c.Name)
		}
	}
	for _, w := range []string{`"error"`, `"class"`, `"code"`, "-fmt json"} {
		if !strings.Contains(section, w) {
			t.Errorf("EXIT STATUS does not mention %s", w)
		}
	}
}

// help index lists every topic, one "name  description" line each, in a fixed
// order, and `help topics` says the same. Each listed name has a page of its
// own, and every page is listed (a topic cannot be added without the index).
func TestHelpIndex(t *testing.T) {
	home := t.TempDir()
	idx := runAudiobox(t, home, "help", "index")
	if idx.code != 0 {
		t.Fatalf("help index: exit %d: %s", idx.code, idx.stderr)
	}
	if alias := runAudiobox(t, home, "help", "topics"); alias.stdout != idx.stdout {
		t.Errorf("help topics differs from help index:\n%q\n%q", alias.stdout, idx.stdout)
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(idx.stdout), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			t.Errorf("index line %q has no description", line)
			continue
		}
		names = append(names, f[0])
		if r := runAudiobox(t, home, "help", f[0]); r.code != 0 || strings.TrimSpace(r.stdout) == "" {
			t.Errorf("help %s: exit %d, %d bytes", f[0], r.code, len(r.stdout))
		}
	}
	if len(names) != len(helpTopics) {
		t.Errorf("index lists %d topics, helpTopics has %d", len(names), len(helpTopics))
	}
	for _, n := range names {
		if _, ok := helpTopics[n]; !ok {
			t.Errorf("index lists %q, which has no help text", n)
		}
	}
	for _, want := range []string{"list", "playlist", "podcast", "server"} {
		found := false
		for _, n := range names {
			found = found || n == want
		}
		if !found {
			t.Errorf("index does not list %q", want)
		}
	}
}

// A topic page names the program audiobox, not the path it was run by, so the
// man pages made from it read the same wherever they are built.
func TestHelpUsesTheProgramName(t *testing.T) {
	r := runAudiobox(t, t.TempDir(), "help", "list")
	if !strings.Contains(r.stdout, "audiobox list") || strings.Contains(r.stdout, "/") && strings.Contains(r.stdout, binPath) {
		t.Errorf("help list names the program as %q", r.stdout[:min(80, len(r.stdout))])
	}
	g := runAudiobox(t, t.TempDir(), "-help")
	if strings.Contains(g.stdout, binPath) {
		t.Errorf("general help carries the path %s", binPath)
	}
}

// An unknown topic is a usage error that points at the index.
func TestHelpUnknownTopicPointsAtTheIndex(t *testing.T) {
	r := runAudiobox(t, t.TempDir(), "help", "nosuchtopic")
	if r.code != 2 || !strings.Contains(r.stderr, "help index") {
		t.Errorf("exit %d, stderr %q; want 2 and a pointer to help index", r.code, r.stderr)
	}
}

func TestGeneralHelpMentionsTheIndex(t *testing.T) {
	if !strings.Contains(helpGeneral, "help index") {
		t.Error("general help does not mention help index")
	}
}

// The server page describes every sub-verb, says when sharing is on, and its
// systemd unit uses the form that serves or fails.
func TestHelpServerSubVerbs(t *testing.T) {
	for _, w := range []string{"server start\n", "server start share", "server share", "server unshare",
		"server status", "server stop", "ExecStart=%h/bin/{app_name} server start share\n", "-fmt", "one run"} {
		if !strings.Contains(helpServer, w) {
			t.Errorf("help server does not mention %q", w)
		}
	}
	if strings.Contains(helpServer, "ExecStart=%h/bin/{app_name} server share") {
		t.Error("the unit still runs \"server share\"")
	}
	for _, w := range []string{"server [start|share|unshare|status|stop]", "\nversion\n", "\nlicense\n", "server status\" finds"} {
		if !strings.Contains(helpGeneral, w) {
			t.Errorf("general help does not mention %q", w)
		}
	}
	for _, topic := range []string{"version", "license"} {
		if _, ok := helpTopics[topic]; !ok {
			t.Errorf("no help topic %q", topic)
		}
	}
}

// The server's help says how to listen away from it, and that this is
// experimental (issue #17).
func TestHelpServerCoversOfflineListening(t *testing.T) {
	r := runAudiobox(t, t.TempDir(), "help", "server")
	text := strings.Join(strings.Fields(r.stdout), " ")
	for _, want := range []string{
		"# OFFLINE LISTENING", "experimental", "Firefox", "may not work offline",
		"Accept the Risk and Continue", "https://NAME.local:8443", "Save",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("help server lacks %q", want)
		}
	}
}
