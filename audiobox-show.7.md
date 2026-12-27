---
title: "audiobox-show"
section: 7
header: user manual
footer: "version 0.0.10 56195e7"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-show — display full metadata for a record

# SYNOPSIS

    audiobox show ID

# DESCRIPTION

Fetches and prints all stored metadata for the record identified by UUID.

# OPTIONS

-fmt text|json|yaml|xml
: output format (default: text)

# EXAMPLES

    audiobox show 550e8400-e29b-41d4-a716-446655440000
    audiobox -fmt json show 550e8400-e29b-41d4-a716-446655440000

