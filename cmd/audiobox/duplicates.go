package main

import (
	"fmt"

	audiobox "github.com/rsdoiel/audiobox"
)

const helpDuplicates = `---
title: "{app_name}-duplicates"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-duplicates — find albums that may be the same album twice

# SYNOPSIS

    {app_name} [-fmt FORMAT] duplicates

# DESCRIPTION

Compares every pair of albums (a folder of tracks is one album) and lists
the likely duplicates, strongest first. It only reads: no record or file is
changed. It exits 0 whether or not it finds anything.

A pair is judged on its evidence: files with the same bytes, the same
recordings (artist and title), the same album name once "&" and "and",
spelling and release words are set aside, or names a letter or two apart. A
matching name alone is never enough.

Each pair has a class:

      duplicate  every recording of one album is in the other and the two carry
                 the same release markers (UK, American, Deluxe, Live, ...);
                 consolidating them is reasonable.
      release    the albums look alike but the track lists or the release
                 markers differ, as with a UK and an American release. They are
                 probably both wanted.

A second list shows a recording that one album holds twice, such as
"01 Fafa.mp3" beside "01 Fafa(1).mp3". Nothing removes it for you.

Nothing under Podcasts/ is listed: the podcast commands manage those files.

With -fmt json, yaml or xml the answer has the keys "pairs" and "repeats".

# EXAMPLES

    {app_name} duplicates
    {app_name} -fmt json duplicates
`

// handleDuplicates prints the candidate duplicate albums and the repeats
// inside albums. It reads only.
func handleDuplicates(col *audiobox.Collection, format OutputFormat) error {
	rep, err := col.FindDuplicates()
	if err != nil {
		return fmt.Errorf("finding duplicates: %w", err)
	}
	printResult(format, rep, duplicatesText(rep))
	return nil
}

// duplicatesText is the plain-text report.
func duplicatesText(rep audiobox.DuplicatesReport) string {
	if len(rep.Pairs) == 0 && len(rep.Repeats) == 0 {
		return "No duplicate albums found."
	}
	var out string
	if len(rep.Pairs) > 0 {
		out += fmt.Sprintf("Album pairs (%d), strongest first:\n", len(rep.Pairs))
		for _, p := range rep.Pairs {
			out += fmt.Sprintf("\n  [%s] score %d\n    %s  (%s)\n    %s  (%s)\n",
				p.Class, p.Score, p.A.DisplayName, p.A.Dir, p.B.DisplayName, p.B.Dir)
			for _, r := range p.Reasons {
				out += "      - " + r + "\n"
			}
		}
	}
	if len(rep.Repeats) > 0 {
		if out != "" {
			out += "\n"
		}
		out += fmt.Sprintf("Repeated inside one album (%d):\n", len(rep.Repeats))
		for _, r := range rep.Repeats {
			out += fmt.Sprintf("\n  %s: %q\n", r.Album.DisplayName, r.Title)
			for _, f := range r.Files {
				out += "    " + f + "\n"
			}
			for _, why := range r.Reasons {
				out += "      - " + why + "\n"
			}
		}
	}
	return out
}
