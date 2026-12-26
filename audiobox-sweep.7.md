---
title: "audiobox-sweep"
section: 7
header: user manual
footer: "version 0.0.7 864f241"
date: 2026-12-14
author: R. S. Doiel
---

# NAME

audiobox-sweep — remove stale database records

# SYNOPSIS

    audiobox sweep

# DESCRIPTION

Compares every content_url stored in the database against the filesystem.
Any record whose file no longer exists inside ~/Audio is permanently removed
from the database and the full-text search index.

A summary line reports how many records were removed.

# EXAMPLES

    audiobox sweep

