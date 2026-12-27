---
title: "audiobox-list"
section: 7
header: user manual
footer: "version 0.0.10 56195e7"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-list — list albums, artists, titles, genres, or folders

# SYNOPSIS

    audiobox list [albums|artists|titles|genres|folders]

# DESCRIPTION

Prints a sorted, deduplicated list of the chosen category. folders lists
each folder of the collection with its track count.
Defaults to albums when the category is omitted.

# OPTIONS

-fmt text|json|yaml|xml
: output format (default: text)

# EXAMPLES

    audiobox list
    audiobox list artists
    audiobox list genres
    audiobox list folders
    audiobox -fmt json list titles

