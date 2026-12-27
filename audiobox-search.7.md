---
title: "audiobox-search"
section: 7
header: user manual
footer: "version 0.0.9 8e4331e"
date: 2026-12-26
author: R. S. Doiel
---

# NAME

audiobox-search — search the collection

# SYNOPSIS

    audiobox search QUERY

# DESCRIPTION

Performs a case-insensitive substring search across recording name,
album, and artist fields.  Multiple words are treated as a single query
string joined with spaces.

# OPTIONS

-fmt text|json|yaml|xml
: output format (default: text)

# EXAMPLES

    audiobox search "Goldberg Variations"
    audiobox -fmt json search Bach

