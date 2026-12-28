---
title: "audiobox-keep"
section: 7
header: user manual
footer: "version 0.0.10 7e97767"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-keep — keep one file of a repeated track and set the other aside

# SYNOPSIS

    audiobox [-fmt FORMAT] keep KEEP_FILE DROP_FILE
    audiobox [-fmt FORMAT] keep KEEP_FILE DROP_FILE --yes

# DESCRIPTION

KEEP_FILE and DROP_FILE are two files of one recording inside one album, as
"audiobox duplicates" prints them under "Repeated inside one album" (a stray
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
Podcasts/ or one a podcast episode names (use "audiobox podcast delete" or
"audiobox podcast sweep"). A file that is not in the
collection is exit 66, which is also what a second run of the same keep gets,
because DROP_FILE is gone; a wrong command line is exit 2. To join two albums
use "audiobox merge".

# EXAMPLES

    audiobox keep "Music/Albums/Fond/01 Fafa.mp3" "Music/Albums/Fond/01 Fafa(1).mp3"
    audiobox keep "Music/Albums/Fond/01 Fafa.mp3" "Music/Albums/Fond/01 Fafa(1).mp3" --yes

