---
title: "audiobox-scan"
section: 7
header: user manual
footer: "version 0.0.10 56195e7"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-scan — scan the audio folder for audio files

# SYNOPSIS

    audiobox scan

# DESCRIPTION

Walks the audio folder and ingests every recognised audio file
(.mp3 .flac .ogg .m4a .wma .wav), except under Podcasts/, whose episodes are
managed by "audiobox podcast".  For each file audiobox:

      1. Computes a SHA-256 checksum (fixity).
      2. Reads embedded ID3/Vorbis/MP4 tags.
      3. Inserts a new record, or updates the existing one if the file path
         is already in the database.

Filesystem and database errors abort the scan.  Tag-decode errors are
printed as warnings and the scan continues with minimal metadata.

# EXAMPLES

    audiobox scan

