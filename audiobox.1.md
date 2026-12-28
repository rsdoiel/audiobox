---
title: "audiobox"
section: 1
header: user manual
footer: "version 0.0.10 7e97767"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox — audio collection metadata manager

# SYNOPSIS

    audiobox [OPTIONS] [ACTION [PARAMETERS]]

Running audiobox with no arguments starts the web service and opens the
collection in the default browser.

# OPTIONS

-h, -help
: display this help message

-l, -license
: display license information

-v, -version
: display version information

-fmt FORMAT
: output format for list/search/show: text, json, yaml, xml  (default: text)

# ACTIONS

(default)
: Start the web service and open the collection in the default browser.
  Equivalent to running "audiobox server".

init
: "init [AUDIO_DIR]" sets up (or upgrades) an audiobox in ~/Audio, or in
  AUDIOBOX_HOME, and chooses the folder of audio files; see
  "audiobox help init".

config [set KEY VALUE]
: Show or change the settings; see "audiobox help config".

scan
: Walk the audio folder and ingest every audio file found.

list [albums|artists|titles|genres|folders]
: List distinct albums, artists, titles or genres, or the folders with their
  track counts (default: albums).

search QUERY
: Search records by title, album, or artist.

show ID
: Display full metadata for the record with the given UUID.

delete ID
: Remove the record with the given UUID from the collection.

playlist list|show|save|delete|export|import
: Work with saved playlists, including OPML export and import; see
  "audiobox help playlist".

podcast list|add|remove|unsubscribe|sync|get|get-since|get-range|mark|delete|migrate|sweep
: Subscribe to podcasts, sync feeds and manage episodes; see
  "audiobox help podcast".

server [start|share|unshare|status|stop]
: Start a localhost web server and open the default browser, or control the
  one running: share it on the network, stop sharing, report on it or shut it
  down. The same server answers a Markdown browser (BonBon, cmarkbrowser) with
  Markdown pages and playlists; see "audiobox help server" and GET /api/help.

sweep
: Remove database records whose audio files are no longer present on disk.
  It refuses, unless given --yes, when none of them are there.

duplicates
: List albums that may be one album twice, and tracks an album holds twice.
  It only reads; see "audiobox help duplicates".

merge KEEP DROP [--yes]
: Merge the duplicate album DROP into album KEEP. Without --yes it only prints
  the plan; no file is ever deleted. See "audiobox help merge".

keep KEEP_FILE DROP_FILE [--yes]
: Keep one file of a track an album holds twice and set the other aside. Without
  --yes it only prints the plan; no file is ever deleted. See "audiobox help keep".

version
: Print the version, as -v does.

license
: Print the license, as -l does.

help [TOPIC]
: Display detailed help for a topic. "audiobox help index" lists the topics.

# EXAMPLES

    audiobox
    audiobox init
    audiobox scan
    audiobox sweep
    audiobox list artists
    audiobox search "Bach"
    audiobox show 550e8400-e29b-41d4-a716-446655440000
    audiobox delete 550e8400-e29b-41d4-a716-446655440000

# EXIT STATUS

audiobox follows the workspace exit-code convention: 0 and 1 answer the
question that was asked, 2 says the command line was wrong, and the numbers
above that say what went wrong, so a script can tell them apart.

    0   ok             success; a listing that matches nothing is still success
    1   negative       the command ran and the answer is no: a search found
                       nothing, or no record, playlist, track, podcast show or
                       episode has the name or ID given; an episode that was
                       never downloaded cannot be migrated; "server status" finds
                       no server running
    2   usage          the command line is wrong and nothing was attempted: an
                       unknown option, action, subcommand, help topic, list
                       category or -fmt value, a missing, surplus or blank
                       argument, a bad share address, a destination outside
                       ~/Audio
    65  data           the database is not a database, or is corrupt; a file
                       given to playlist import is not OPML
    66  no_input       audio.yaml, the audio folder, or a file or folder named
                       on the command line is missing
    69  unavailable    the server could not listen for connections, a running
                       server refused or did not make a change, there is no
                       network to share on, or a podcast feed or episode could
                       not be fetched
    70  internal       a bug, or an error nothing classified
    74  io             a read or write failed part way
    75  temp_fail      the database is locked by another process; try again
    77  no_permission  the operating system refused access
    78  config         audio.yaml is present but cannot be parsed

An error is written to standard error as one line starting with
"audiobox:". With -fmt json, standard output is always valid JSON, and a
failure is also written there as an object, for example
{"error": "no record with id x", "class": "negative", "code": 1}. A warning is
plain text on standard error only.

# SEE ALSO

audiobox(1) man page, https://github.com/rsdoiel/audiobox

