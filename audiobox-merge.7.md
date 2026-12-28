---
title: "audiobox-merge"
section: 7
header: user manual
footer: "version 0.0.10 7e97767"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-merge — merge one duplicate album into another

# SYNOPSIS

    audiobox [-fmt FORMAT] merge KEEP DROP
    audiobox [-fmt FORMAT] merge KEEP DROP --yes

# DESCRIPTION

KEEP and DROP name two albums, each by the folder path "audiobox duplicates"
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
and an American release, a Deluxe edition): "audiobox duplicates" shows each
pair's class, and only a pair of class duplicate can be merged. An album that
is not in the collection is exit 66, which is also what a second run of the
same merge gets, because DROP is gone; a wrong command line is exit 2.

A repeat inside one album ("01 Fafa.mp3" beside "01 Fafa(1).mp3") is not
merged: use "audiobox keep" to keep one file and set the other aside.

# EXAMPLES

    audiobox merge Music/Albums/Fondo Music/Albums/Fond
    audiobox merge Music/Albums/Fondo Music/Albums/Fond --yes
    audiobox -fmt json merge Fondo Fond

