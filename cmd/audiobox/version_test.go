package main

import (
	"path/filepath"
	"testing"
)

// "version" and "license" print what -v and -l print, with no audio folder and
// no audio.yaml.
func TestVersionAndLicenseVerbs(t *testing.T) {
	home := t.TempDir()
	nowhere := filepath.Join(t.TempDir(), "nosuch")
	for verb, option := range map[string]string{"version": "-v", "license": "-l"} {
		want := runHome(t, home, nowhere, option)
		wantExit(t, want, 0)
		got := runHome(t, home, nowhere, verb)
		wantExit(t, got, 0)
		if got.stdout != want.stdout || got.stdout == "" {
			t.Errorf("%s printed %q, %s printed %q", verb, got.stdout, option, want.stdout)
		}
		wantExit(t, runHome(t, home, nowhere, verb, "extra"), 2)
	}
	if exists(nowhere) || exists(filepath.Join(home, "Audio")) {
		t.Error("something was initialised")
	}
}
