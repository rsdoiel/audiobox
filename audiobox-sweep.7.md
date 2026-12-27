---
title: "audiobox-sweep"
section: 7
header: user manual
footer: "version 0.0.10 56195e7"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-sweep — remove stale database records

# SYNOPSIS

    audiobox sweep [--yes]

# DESCRIPTION

When none of the cataloged files are there, as with an unmounted drive or an
empty mount point, sweep removes nothing and exits 1. --yes removes the
records anyway.

Compares every content_url stored in the database against the filesystem.
Any record whose file no longer exists inside ~/Audio is permanently removed
from the database and the full-text search index.

A summary line reports how many records were removed.

# EXAMPLES

    audiobox sweep

