package main

import (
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
