package main

import (
	"errors"
	"fmt"
	"strings"

	audiobox "github.com/rsdoiel/audiobox"
)

const helpKeep = `---
title: "{app_name}-keep"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-keep — keep one file of a repeated track and set the other aside

# SYNOPSIS

    {app_name} [-fmt FORMAT] keep KEEP_FILE DROP_FILE
    {app_name} [-fmt FORMAT] keep KEEP_FILE DROP_FILE --yes

# DESCRIPTION

KEEP_FILE and DROP_FILE are two files of one recording inside one album, as
"{app_name} duplicates" prints them under "Repeated inside one album" (a stray
"01 Fafa(1).mp3" beside "01 Fafa.mp3"). The plan says what keeping KEEP_FILE
does:

      DROP_FILE moves to the holding folder beside the library, the audio
      folder's name with "-merged" added (~/Audio-merged), at the same relative
      path, where a scan does not look. Playlist entries for it are pointed at
      KEEP_FILE and its record is removed.

Without --yes the command only prints the plan; nothing is moved, changed or
removed. With --yes it does what the plan says. No file is ever deleted: the
holding folder keeps it and you delete the folder when you are satisfied. A
file that cannot be moved, or whose record cannot be changed, is put back and
reported, and the exit status is 74.

The two files must be different files of one recording (the same bytes, or
the same artist, title, disc and track number) in the same album folder. An
album folder, the same file twice, files of two albums, and two different
recordings are refused (exit 1, with the reason), and so is a file under
Podcasts/ or one a podcast episode names (use "{app_name} podcast delete" or
"{app_name} podcast sweep"). A file that is not in the
collection is exit 66, which is also what a second run of the same keep gets,
because DROP_FILE is gone; a wrong command line is exit 2. To join two albums
use "{app_name} merge".

# EXAMPLES

    {app_name} keep "Music/Albums/Fond/01 Fafa.mp3" "Music/Albums/Fond/01 Fafa(1).mp3"
    {app_name} keep "Music/Albums/Fond/01 Fafa.mp3" "Music/Albums/Fond/01 Fafa(1).mp3" --yes
`

// parseKeepArgs splits the arguments of keep into KEEP_FILE, DROP_FILE and the
// one option, --yes (or -yes), which may come first or last.
func parseKeepArgs(args []string) (keep, drop string, yes bool, err error) {
	var names []string
	for _, a := range args {
		switch {
		case a == "--yes" || a == "-yes":
			if yes {
				return "", "", false, usagef("keep: --yes given twice")
			}
			yes = true
		case strings.HasPrefix(a, "-") && len(a) > 1:
			return "", "", false, usagef("keep has one option, --yes (got %q)", a)
		default:
			names = append(names, a)
		}
	}
	if len(names) != 2 {
		return "", "", false, usagef("keep requires KEEP_FILE and DROP_FILE, two files (got %d)", len(names))
	}
	return names[0], names[1], yes, nil
}

// handleKeep prints the keep plan and, given --yes, carries it out.
func handleKeep(col *audiobox.Collection, args []string, format OutputFormat) error {
	keep, drop, yes, err := parseKeepArgs(args)
	if err != nil {
		return err
	}
	plan, err := col.PlanKeep(keep, drop)
	if err != nil {
		var refused *audiobox.KeepRefusedError
		switch {
		case errors.Is(err, audiobox.ErrNoSuchFile):
			return classErrorf(classNoInput, "%w", err)
		case errors.As(err, &refused):
			return classErrorf(classNegative, "%w", err)
		}
		return fmt.Errorf("planning the keep: %w", err)
	}
	if !yes {
		printResult(format, plan, keepPlanText(plan))
		return nil
	}
	res, err := col.ExecuteKeep(plan)
	if err != nil {
		return fmt.Errorf("keeping: %w", err)
	}
	printResult(format, res, keepResultText(res))
	if len(res.Errors) > 0 {
		return classErrorf(classIO, "the file could not be set aside")
	}
	return nil
}

func keepPlanText(p audiobox.KeepPlan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Keep %s\n  and set aside %s (%s)\n", p.Keep.File, p.Drop.File, p.Why)
	fmt.Fprintf(&b, "\nWould move %s\n    -> %s\n", p.Drop.File, p.HeldAt)
	if len(p.Playlists) > 0 {
		b.WriteString("\nPlaylists with entries to point at the kept file:\n")
		for _, pl := range p.Playlists {
			fmt.Fprintf(&b, "  %s (%d)\n", pl.Name, pl.Entries)
		}
	}
	b.WriteString("\nNothing was changed. Run the same command again with --yes to do it; no file is deleted.")
	return b.String()
}

func keepResultText(r audiobox.MergeResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Moved %d file(s) to %s.\n", r.Held, r.Holding)
	fmt.Fprintf(&b, "Pointed %d playlist entr(ies) at the kept file.\n", r.Repointed)
	for _, e := range r.Errors {
		fmt.Fprintf(&b, "Not done: %s\n", e)
	}
	b.WriteString("No file was deleted.")
	return b.String()
}
