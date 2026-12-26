package main

import (
	"errors"
	"fmt"
	"strings"

	audiobox "github.com/rsdoiel/audiobox"
)

const helpMerge = `---
title: "{app_name}-merge"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-merge — merge one duplicate album into another

# SYNOPSIS

    {app_name} [-fmt FORMAT] merge KEEP DROP
    {app_name} [-fmt FORMAT] merge KEEP DROP --yes

# DESCRIPTION

KEEP and DROP name two albums, each by the folder path "{app_name} duplicates"
prints (or by album name when only one album has it). The plan says what
merging DROP into KEEP does:

      moves      files in DROP that KEEP does not have. Each moves into KEEP and
                 keeps its record, so a playlist that names it still does.
      skips      files in DROP that KEEP already has (the same bytes, or the same
                 recording). Each moves to a holding folder beside the library,
                 the audio folder's name with "-merged" added (~/Audio-merged),
                 where a scan does not look. Playlist entries for it are pointed
                 at the KEEP track and its record is removed.
      blocked    files that would overwrite a file of the same name in KEEP. They
                 stay in DROP and nothing is overwritten.
      playlists  the playlists that have entries to point at the KEEP track.

Without --yes the command only prints the plan; nothing is moved, changed or
removed. With --yes it does what the plan says. No file is ever deleted: the
holding folder keeps what was redundant, and you delete it when you are
satisfied. A file that cannot be moved, or whose record cannot be changed, is
put back and reported; the others carry on, and the exit status is 74.

An album with a file under Podcasts/, or a file a podcast episode names, is
refused (exit 1, with the reason): the podcast commands manage those files.

A pair is refused (exit 1, with the reasons) when KEEP and DROP are the same
album, are not a likely duplicate pair, or are two releases of one album (a UK
and an American release, a Deluxe edition): "{app_name} duplicates" shows each
pair's class, and only a pair of class duplicate can be merged. An album that
is not in the collection is exit 66, which is also what a second run of the
same merge gets, because DROP is gone; a wrong command line is exit 2.

A repeat inside one album ("01 Fafa.mp3" beside "01 Fafa(1).mp3") is not
merged: use "{app_name} keep" to keep one file and set the other aside.

# EXAMPLES

    {app_name} merge Music/Albums/Fondo Music/Albums/Fond
    {app_name} merge Music/Albums/Fondo Music/Albums/Fond --yes
    {app_name} -fmt json merge Fondo Fond
`

// parseMergeArgs splits the arguments of merge into KEEP, DROP and the one
// option, --yes (or -yes), which may come first or last. Anything else is a
// usage error.
func parseMergeArgs(args []string) (keep, drop string, yes bool, err error) {
	var names []string
	for _, a := range args {
		switch {
		case a == "--yes" || a == "-yes":
			if yes {
				return "", "", false, usagef("merge: --yes given twice")
			}
			yes = true
		case strings.HasPrefix(a, "-") && len(a) > 1:
			return "", "", false, usagef("merge has one option, --yes (got %q)", a)
		default:
			names = append(names, a)
		}
	}
	if len(names) != 2 {
		return "", "", false, usagef("merge requires KEEP and DROP, two albums (got %d)", len(names))
	}
	return names[0], names[1], yes, nil
}

// handleMerge prints the merge plan for DROP into KEEP and, given --yes,
// carries it out.
func handleMerge(col *audiobox.Collection, args []string, format OutputFormat) error {
	keep, drop, yes, err := parseMergeArgs(args)
	if err != nil {
		return err
	}
	plan, err := col.PlanMerge(keep, drop)
	switch {
	case errors.Is(err, audiobox.ErrNoSuchAlbum):
		return classErrorf(classNoInput, "%w", err)
	case errors.Is(err, audiobox.ErrAmbiguousAlbum):
		return usagef("%v", err)
	case err != nil:
		var refused *audiobox.MergeRefusedError
		if errors.As(err, &refused) {
			return classErrorf(classNegative, "%w", err)
		}
		return fmt.Errorf("planning the merge: %w", err)
	}
	if !yes {
		printResult(format, plan, mergePlanText(plan))
		return nil
	}
	res, err := col.ExecuteMerge(plan)
	if err != nil {
		return fmt.Errorf("merging: %w", err)
	}
	printResult(format, res, mergeResultText(res))
	if len(res.Errors) > 0 {
		return classErrorf(classIO, "%d file(s) could not be merged", len(res.Errors))
	}
	return nil
}

// mergeResultText is the plain-text account of what a merge did.
func mergeResultText(r audiobox.MergeResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Moved %d file(s) into KEEP.\n", r.Moved)
	fmt.Fprintf(&b, "Moved %d redundant file(s) to %s.\n", r.Held, r.Holding)
	fmt.Fprintf(&b, "Pointed %d playlist entr(ies) at the KEEP track.\n", r.Repointed)
	if r.Blocked > 0 {
		fmt.Fprintf(&b, "Left %d file(s) in DROP: KEEP has a file by that name.\n", r.Blocked)
	}
	for _, e := range r.Errors {
		fmt.Fprintf(&b, "Not done: %s\n", e)
	}
	b.WriteString("No file was deleted.")
	return b.String()
}

// mergePlanText is the plain-text plan.
func mergePlanText(p audiobox.MergePlan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Merge %s into %s\n  (%s into %s)\n", p.Drop.DisplayName, p.Keep.DisplayName, p.Drop.Dir, p.Keep.Dir)
	if p.NamesDiffer {
		fmt.Fprintf(&b, "\nThe folder names differ: the album will be called %s (the KEEP name). Check that is the right name.\n", p.Keep.DisplayName)
	}
	if len(p.OnlyInKeep) > 0 {
		fmt.Fprintf(&b, "\nOnly in %s (%s lacks them):\n", p.Keep.DisplayName, p.Drop.DisplayName)
		for _, n := range p.OnlyInKeep {
			fmt.Fprintf(&b, "  %s\n", n)
		}
	}
	if len(p.OnlyInDrop) > 0 {
		fmt.Fprintf(&b, "\nOnly in %s (%s lacks them):\n", p.Drop.DisplayName, p.Keep.DisplayName)
		for _, n := range p.OnlyInDrop {
			fmt.Fprintf(&b, "  %s\n", n)
		}
	}
	fmt.Fprintf(&b, "\nWould move %d file(s) into %s:\n", len(p.Moves), p.Keep.Dir)
	for _, m := range p.Moves {
		fmt.Fprintf(&b, "  %s\n    -> %s\n", m.From, m.To)
	}
	fmt.Fprintf(&b, "\n%d file(s) already in %s, they would go to the holding folder:\n", len(p.Skips), p.Keep.Dir)
	for _, s := range p.Skips {
		fmt.Fprintf(&b, "  %s  (%s: %s)\n    -> %s\n", s.DropFile, s.Why, s.KeepFile, s.HeldAt)
	}
	if len(p.Blocked) > 0 {
		fmt.Fprintf(&b, "\n%d file(s) blocked, they stay in %s:\n", len(p.Blocked), p.Drop.Dir)
		for _, x := range p.Blocked {
			fmt.Fprintf(&b, "  %s  (%s)\n", x.From, x.Why)
		}
	}
	if len(p.Playlists) > 0 {
		fmt.Fprintf(&b, "\nPlaylists with entries to point at the %s track:\n", p.Keep.DisplayName)
		for _, pl := range p.Playlists {
			fmt.Fprintf(&b, "  %s (%d)\n", pl.Name, pl.Entries)
		}
	}
	b.WriteString("\nNothing was changed. Run the same command again with --yes to do it; no file is deleted.")
	return b.String()
}
