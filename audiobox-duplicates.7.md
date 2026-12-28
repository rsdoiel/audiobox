---
title: "audiobox-duplicates"
section: 7
header: user manual
footer: "version 0.0.10 7e97767"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-duplicates — find albums that may be the same album twice

# SYNOPSIS

    audiobox [-fmt FORMAT] duplicates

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

    audiobox duplicates
    audiobox -fmt json duplicates

