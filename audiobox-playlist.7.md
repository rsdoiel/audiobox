---
title: "audiobox-playlist"
section: 7
header: user manual
footer: "version 0.0.10 7e97767"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-playlist — saved playlists

# SYNOPSIS

    audiobox playlist list
    audiobox playlist show ID
    audiobox playlist save NAME TRACK_ID...
    audiobox playlist delete ID
    audiobox playlist export ID
    audiobox playlist import FILE [NAME]

# DESCRIPTION

The same playlists the web player saves and loads.

list
: prints each playlist: its ID, name and track count.

show
: prints the tracks of one playlist, in order, like search does.

save
: saves the tracks with the given IDs (find them with search or
  show) under NAME, and prints the new playlist's ID.

delete
: removes a playlist; its tracks stay in the collection.

export
: writes the playlist to standard output as OPML 2.0. -fmt does not
  apply to export.

import
: reads an OPML file and creates a playlist from it. Each outline is
  matched back to a track by file path; those that match nothing are
  skipped and counted. NAME overrides the title in the file.

# OPTIONS

-fmt text|json|yaml|xml
: output format (default: text)

# EXIT STATUS

    1  no playlist or track has the ID given
    2  an unknown subcommand, or a missing NAME, ID, track or FILE
    65 the file given to import is not OPML
    66 the file given to import does not exist

# EXAMPLES

    audiobox playlist list
    audiobox playlist save "Morning" 550e8400-e29b-41d4-a716-446655440000
    audiobox playlist export 7c9e6679-7425-40de-944b-e07fc1f90ae7 >morning.opml
    audiobox playlist import morning.opml

