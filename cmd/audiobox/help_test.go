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
