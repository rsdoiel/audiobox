---
title: "audiobox-init"
section: 7
header: user manual
footer: "version 0.0.7 864f241"
date: 2026-12-14
author: R. S. Doiel
---

# NAME

audiobox-init — initialise or upgrade the standard audiobox installation

# SYNOPSIS

    audiobox init

# DESCRIPTION

Creates and populates ~/Audio with the standard audiobox layout.
Running init again is safe — it only creates what is missing.

Files and directories created:

      ~/Audio/                 root audio directory
      ~/Audio/audio.yaml       collection configuration
      ~/Audio/audio.db         SQLite3 metadata database
      ~/Audio/Music/           sub-directory for music
      ~/Audio/Podcasts/        sub-directory for podcasts
      ~/Audio/Theater/         sub-directory for theatre recordings
      ~/Audio/Books/           sub-directory for audiobooks

The description in audio.yaml is set to "Audio collections for USER"
where USER is the current login name.

# EXAMPLES

    audiobox init

