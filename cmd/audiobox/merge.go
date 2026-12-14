package main

import (
	"errors"
	"fmt"
	"strings"

	audiobox "github.com/rsdoiel/audiobox"
)

const helpMerge = `
{app_name} merge — show how one album would be merged into another

SYNOPSIS

  {app_name} [-fmt FORMAT] merge KEEP DROP

DESCRIPTION

  KEEP and DROP name two albums, each by the folder path "{app_name} duplicates"
  prints (or by album name when only one album has it). The plan says what
  merging DROP into KEEP would do:

    moves      files in DROP that KEEP does not have; each would move into KEEP
               and keep its record, so a playlist that names it still does.
    skips      files in DROP that KEEP already has (the same bytes, or the same
               recording); nothing moves, and playlist entries for them would
               point at the KEEP track.
    blocked    files that would overwrite a file of the same name in KEEP; they
               stay where they are.
    playlists  the playlists that have entries to point at the KEEP track.

  This command only prints the plan. Nothing is moved, changed or removed.

  A pair is refused (exit 1, with the reasons) when KEEP and DROP are the same
  album, are not a likely duplicate pair, or are two releases of one album (a UK
  and an American release, a Deluxe edition): "{app_name} duplicates" shows each
  pair's class, and only a pair of class duplicate can be merged. An album that
  is not in the collection is exit 66; a wrong command line is exit 2.

EXAMPLES

  {app_name} merge Music/Albums/Fondo Music/Albums/Fond
  {app_name} -fmt json merge Fondo Fond
`

// handleMerge prints the merge plan for DROP into KEEP. It reads only.
func handleMerge(col *audiobox.Collection, args []string, format OutputFormat) error {
	plan, err := col.PlanMerge(args[0], args[1])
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
	printResult(format, plan, mergePlanText(plan))
	return nil
}

// mergePlanText is the plain-text plan.
func mergePlanText(p audiobox.MergePlan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Merge %s into %s\n  (%s into %s)\n", p.Drop.DisplayName, p.Keep.DisplayName, p.Drop.Dir, p.Keep.Dir)
	fmt.Fprintf(&b, "\nWould move %d file(s) into %s:\n", len(p.Moves), p.Keep.Dir)
	for _, m := range p.Moves {
		fmt.Fprintf(&b, "  %s\n    -> %s\n", m.From, m.To)
	}
	fmt.Fprintf(&b, "\n%d file(s) already in %s, nothing moves:\n", len(p.Skips), p.Keep.Dir)
	for _, s := range p.Skips {
		fmt.Fprintf(&b, "  %s  (%s: %s)\n", s.DropFile, s.Why, s.KeepFile)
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
	b.WriteString("\nNothing was changed.")
	return b.String()
}
