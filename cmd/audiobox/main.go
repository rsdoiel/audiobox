package main

import (
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/rsdoiel/audiobox"
)

// OutputFormat represents the serialisation format for command output.
type OutputFormat string

const (
	FormatText OutputFormat = "text"
	FormatJSON OutputFormat = "json"
	FormatYAML OutputFormat = "yaml"
	FormatXML  OutputFormat = "xml"
)

// --------------------------------------------------------------------------
// Help text constants (Pandoc man-page style, formatted with FmtHelp)
// --------------------------------------------------------------------------

const helpGeneral = `---
title: "{app_name}"
section: 1
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name} — audio collection metadata manager

# SYNOPSIS

    {app_name} [OPTIONS] [ACTION [PARAMETERS]]

Running {app_name} with no arguments starts the web service and opens the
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
  Equivalent to running "{app_name} server".

init
: "init [AUDIO_DIR]" sets up (or upgrades) an audiobox in ~/Audio, or in
  AUDIOBOX_HOME, and chooses the folder of audio files; see
  "{app_name} help init".

config [set KEY VALUE]
: Show or change the settings; see "{app_name} help config".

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
  "{app_name} help playlist".

podcast list|add|remove|unsubscribe|sync|get|get-since|get-range|mark|delete|migrate|sweep
: Subscribe to podcasts, sync feeds and manage episodes; see
  "{app_name} help podcast".

server [start|share|unshare|status|stop]
: Start a localhost web server and open the default browser, or control the
  one running: share it on the network, stop sharing, report on it or shut it
  down. The same server answers a Markdown browser (BonBon, cmarkbrowser) with
  Markdown pages and playlists; see "{app_name} help server" and GET /api/help.

sweep
: Remove database records whose audio files are no longer present on disk.
  It refuses, unless given --yes, when none of them are there.

duplicates
: List albums that may be one album twice, and tracks an album holds twice.
  It only reads; see "{app_name} help duplicates".

merge KEEP DROP [--yes]
: Merge the duplicate album DROP into album KEEP. Without --yes it only prints
  the plan; no file is ever deleted. See "{app_name} help merge".

keep KEEP_FILE DROP_FILE [--yes]
: Keep one file of a track an album holds twice and set the other aside. Without
  --yes it only prints the plan; no file is ever deleted. See "{app_name} help keep".

version
: Print the version, as -v does.

license
: Print the license, as -l does.

help [TOPIC]
: Display detailed help for a topic. "{app_name} help index" lists the topics.

# EXAMPLES

    {app_name}
    {app_name} init
    {app_name} scan
    {app_name} sweep
    {app_name} list artists
    {app_name} search "Bach"
    {app_name} show 550e8400-e29b-41d4-a716-446655440000
    {app_name} delete 550e8400-e29b-41d4-a716-446655440000

# EXIT STATUS

{app_name} follows the workspace exit-code convention: 0 and 1 answer the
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

{app_name}(1) man page, https://github.com/rsdoiel/audiobox
`

const helpInit = `---
title: "{app_name}-init"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-init — set up or upgrade an audiobox

# SYNOPSIS

    {app_name} init [AUDIO_DIR]

# DESCRIPTION

An audiobox has a home folder holding its audio.yaml and database. The home
is ~/Audio, or the folder AUDIOBOX_HOME names. The audio files are in the
folder audioDir names, which is the home itself unless you say otherwise.

"init" makes whatever is missing: the home, audio.yaml, audio.db, and in the
audio folder Music, Podcasts, Theater, Books and a starter subscriptions.md.
Running it again is safe.

With AUDIO_DIR, the audio folder is set to it, without asking. It must exist.
On an audiobox already set up, init prints the old and new folders; run
"{app_name} scan" to catalog what is there. The database records paths
relative to the audio folder, so a library moved to a new drive keeps its
records and playlists. Pointed at a different library, the old records list
files that are not there until "{app_name} sweep --yes" removes them.

Without AUDIO_DIR the setting is kept. A configured folder that is missing,
such as an unmounted drive, is not created.

Only "init" makes a home named by AUDIOBOX_HOME. "server" sets up ~/Audio
by itself the first time.

# EXIT STATUS

    2   more than one folder was given
    66  AUDIO_DIR is not a folder

# EXAMPLES

    {app_name} init
    {app_name} init /media/alice/drive/Audio
    AUDIOBOX_HOME=~/audiobox-lan {app_name} init ~/Audio
`

const helpConfig = `---
title: "{app_name}-config"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-config — show or change the settings

# SYNOPSIS

    {app_name} config
    {app_name} config set KEY VALUE

# DESCRIPTION

"config" prints the home folder (~/Audio, or AUDIOBOX_HOME) and the settings
in effect. "config set" checks VALUE and writes it to the home's audio.yaml;
a refused value changes nothing. Comments in audio.yaml are not kept. Neither
needs the audio folder to be there. Restart a running server afterwards.

audioDir
: the folder of audio files; it must exist

port
: the server's port (default 8010)

httpsPort
: the port a shared server answers HTTPS on (default 8443)

podcastFolder
: where subscriptions and downloads are kept, inside the audio folder:
  Podcasts (the default) or a folder inside it, such as Podcasts/lan

openBrowser
: true (default) or false; false is for a service

shareAddress
: the IPv4 address "server share" tries first; it does not turn sharing on

corsOrigin
: one origin whose pages may use the API, or "*" (default: none)

description
: a description of the collection

podcastRetentionDays
: days a listened episode is kept before sweep may remove it (default 0);
  negative turns podcast sweep off

podcastAutoDownload
: episodes of each feed a sync downloads (default 3); negative turns it off

# EXIT STATUS

    2   an unknown KEY or a bad VALUE
    66  the home has no audio.yaml

# EXAMPLES

    {app_name} config
    {app_name} config set port 8011
    {app_name} config set podcastFolder Podcasts/lan
`

const helpScan = `---
title: "{app_name}-scan"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-scan — scan the audio folder for audio files

# SYNOPSIS

    {app_name} scan

# DESCRIPTION

Walks the audio folder and ingests every recognised audio file
(.mp3 .flac .ogg .m4a .wma .wav), except under Podcasts/, whose episodes are
managed by "{app_name} podcast".  For each file {app_name}:

      1. Computes a SHA-256 checksum (fixity).
      2. Reads embedded ID3/Vorbis/MP4 tags.
      3. Inserts a new record, or updates the existing one if the file path
         is already in the database.

Filesystem and database errors abort the scan.  Tag-decode errors are
printed as warnings and the scan continues with minimal metadata.

# EXAMPLES

    {app_name} scan
`

const helpList = `---
title: "{app_name}-list"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-list — list albums, artists, titles, genres, or folders

# SYNOPSIS

    {app_name} list [albums|artists|titles|genres|folders]

# DESCRIPTION

Prints a sorted, deduplicated list of the chosen category. folders lists
each folder of the collection with its track count.
Defaults to albums when the category is omitted.

# OPTIONS

-fmt text|json|yaml|xml
: output format (default: text)

# EXAMPLES

    {app_name} list
    {app_name} list artists
    {app_name} list genres
    {app_name} list folders
    {app_name} -fmt json list titles
`

const helpSearch = `---
title: "{app_name}-search"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-search — search the collection

# SYNOPSIS

    {app_name} search QUERY

# DESCRIPTION

Performs a case-insensitive substring search across recording name,
album, and artist fields.  Multiple words are treated as a single query
string joined with spaces.

# OPTIONS

-fmt text|json|yaml|xml
: output format (default: text)

# EXAMPLES

    {app_name} search "Goldberg Variations"
    {app_name} -fmt json search Bach
`

const helpShow = `---
title: "{app_name}-show"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-show — display full metadata for a record

# SYNOPSIS

    {app_name} show ID

# DESCRIPTION

Fetches and prints all stored metadata for the record identified by UUID.

# OPTIONS

-fmt text|json|yaml|xml
: output format (default: text)

# EXAMPLES

    {app_name} show 550e8400-e29b-41d4-a716-446655440000
    {app_name} -fmt json show 550e8400-e29b-41d4-a716-446655440000
`

const helpDelete = `---
title: "{app_name}-delete"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-delete — remove a record from the collection

# SYNOPSIS

    {app_name} delete ID

# DESCRIPTION

Permanently removes the record with the given UUID from the database.
The audio file on disk is not affected.

# EXAMPLES

    {app_name} delete 550e8400-e29b-41d4-a716-446655440000
`

const helpSweep = `---
title: "{app_name}-sweep"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-sweep — remove stale database records

# SYNOPSIS

    {app_name} sweep [--yes]

# DESCRIPTION

When none of the cataloged files are there, as with an unmounted drive or an
empty mount point, sweep removes nothing and exits 1. --yes removes the
records anyway.

Compares every content_url stored in the database against the filesystem.
Any record whose file no longer exists inside ~/Audio is permanently removed
from the database and the full-text search index.

Records for files under Podcasts/ are removed as well. An older version of
scan made them, and they list episodes under Albums and Artists. The files
stay, and so do the episodes under Podcasts. A playlist that holds one of
these records loses that entry.

A summary line reports how many records were removed.

# EXAMPLES

    {app_name} sweep
`

const helpVersion = `---
title: "{app_name}-version"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-version — print the version

# SYNOPSIS

    {app_name} version

# DESCRIPTION

Print the version, release date and commit, as -v does. It needs no
audiobox and no audio folder.
`

const helpLicense = `---
title: "{app_name}-license"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-license — print the license

# SYNOPSIS

    {app_name} license

# DESCRIPTION

Print the license, as -l does. It needs no audiobox and no audio folder.
`

const helpServer = `---
title: "{app_name}-server"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-server — run the collection's web server, and control it

# SYNOPSIS

    {app_name} [server [start]]
    {app_name} server start share [IP_ADDRESS]
    {app_name} server share [IP_ADDRESS]
    {app_name} server unshare
    {app_name} [-fmt FORMAT] server status
    {app_name} server stop

# DESCRIPTION

"server start" runs an HTTP server bound to 127.0.0.1 (default port 8010) and
opens the collection in the operating system's default web browser. It runs
until stopped. "server" and {app_name} with no arguments mean the same.

# SUB-VERBS

{app_name} server start
: Run a server that only this machine can reach. When audiobox is already on
  the port, open the browser at it and exit, or with openBrowser false fail
  (exit 69). A port another program has is exit 69.

{app_name} server start share [IP_ADDRESS]
: The same, shared on the network from the start: it runs a shared server here
  or fails. This is the form for a service.

{app_name} server share [IP_ADDRESS]
: Switch sharing on in the server that is running, and open no browser. When
  none is running, start a shared one. See SHARING.

{app_name} server unshare
: Switch sharing off in the running server. Connections from other devices are
  closed. With nothing shared, or no server, it says so and exits 0.

{app_name} server status
: Report the running server's address, whether and where it is shared, its
  version, name, audio folder and number of tracks. -fmt text, json, yaml or
  xml goes before "server". With no server it exits 1; in json, yaml and xml
  the report is then "running: false".

{app_name} server stop
: Shut the running server down. With no server it says so and exits 0.

"share", "unshare", "status" and "stop" act on the audiobox that answers on
127.0.0.1 at the port in this home's audio.yaml, so AUDIOBOX_HOME picks
between two of them. "share", "unshare" and "stop" return once the change is
made, and exit 69 when the server refuses or has not made it in ten seconds.
With -fmt json, yaml or xml they print the server as "status" does.

# SETTINGS

The home folder is ~/Audio, or the one AUDIOBOX_HOME names. The port, htdocs
directory, CORS policy and openBrowser are set in its audio.yaml (see
"{app_name} help config"):

      port (int)           port to listen on (default: 8010)
      htdocs (string)      path to static web content directory
      corsOrigin (string)  Access-Control-Allow-Origin value: one origin
                           (an app on that origin may use the API), or "*"
                           (default: none; no CORS header is sent)
      openBrowser (bool)   false: do not open a browser, and fail (exit 69)
                           when audiobox is already on the port

# RUNNING AS A SERVICE (Linux)

A second audiobox can serve the home network while you use your own. Give it
its own home, port and podcast folder:

    export AUDIOBOX_HOME=~/audiobox-lan
    {app_name} init ~/Audio
    {app_name} config set port 8011
    {app_name} config set podcastFolder Podcasts/lan
    {app_name} config set openBrowser false

Save this as ~/.config/systemd/user/audiobox.service, with the path where
{app_name} is installed:

    [Unit]
    Description=audiobox on the home network

    [Service]
    Environment=AUDIOBOX_HOME=%h/audiobox-lan
    ExecStart=%h/bin/{app_name} server start share
    Restart=on-failure
    RestartSec=10

    [Install]
    WantedBy=default.target

Then enable it, and let your services run without a login:

    systemctl --user daemon-reload
    systemctl --user enable --now audiobox
    loginctl enable-linger

A removable drive is often mounted only when you log in to the desktop. For a
service that starts at boot, add the drive to /etc/fstab, using the UUID and
type that "lsblk -f" shows, for example:

    UUID=1234-ABCD /media/alice/drive exfat defaults,nofail,uid=1000,gid=1000 0 0

Until the drive is there the server stops with "audio folder not found" and
systemd starts it again.

Two audioboxes may share music files, but each has its own database. After
"merge" or "keep" in one, run "scan" and "sweep" in the other. With one
podcast folder between them, a sweep in one removes files the other may not
have played.

# MARKDOWN WEB

The same server answers a Markdown Web browser. Point BonBon or cmarkbrowser
at the server's address (http://localhost:8010/): a client that asks for
text/markdown is sent Markdown pages for the home page, search, albums,
artists and genres instead of the player. Every page also has an address that
always answers Markdown (/index.md, /search.md, /albums.md, ...), and the
player's head links to /index.md. Searches are advertised by a Link header
and /opensearch.xml; /.well-known/toc.opml and /.well-known/bonbon.json let
BonBon find the pages and the search. A search, album, artist or genre page
has a "Play all" link to an .m3u playlist for a player such as VLC or mpv; the
Markdown browsers show a track or playlist link but do not play it.

The pages are read-only, apply the excluded folders and are covered by the
checks below. GET /api/help lists every route and its parameters.

# REQUEST CHECKS

A request is served only when its Host header names the server (an IP
address, localhost, or, while sharing, the machine's own name and
NAME.local, each with the server's port). A write (POST, PUT, PATCH, DELETE)
from a web page on another site is refused. No CORS header is sent unless
corsOrigin names one.

# SHARING (LAN access)

A shared server is bound to 0.0.0.0:PORT, so other devices on the same network
can reach it. It also answers HTTPS on that address, port 8443 (httpsPort),
with a self-signed certificate it makes, so a browser warns the first time.
They get read-only access (browse and stream); changes (scan,
sweep, switching sharing) are restricted to 127.0.0.1.

The player shows a listener on another device only the controls that work for
it. Playlists saved there, and downloaded podcast episodes saved with Save,
are kept in that browser; the collection is not told what was listened to.
This applies to this computer too when the player is opened by its network
address; open it at localhost for every control.

Sharing lasts for one run. "server start" is never shared, whatever was done
before; a shared server comes only from "server share", "server start share"
or the player's Share button.

IP_ADDRESS is saved as shareAddress in audio.yaml. Without one, the saved
address is used while this machine still has it, and otherwise the address of
its current network connection (the default route), which is then saved. With
no network it exits 69.

The addresses are printed with the one to give out first: HTTPS by name
(https://NAME.local:8443), then HTTPS by IP address, then plain HTTP. With no
readable name the IP addresses are printed alone. Copy in the player gives the
first.

# OFFLINE LISTENING

A phone or another computer can save music and podcast episodes from a shared
server and play them away from it. This is experimental. Firefox is expected;
Chrome and other browsers may not work offline.

1. Share the server, and on the phone open the https address, such as
   https://NAME.local:8443.
2. The browser warns about the certificate, which audiobox made itself. In
   Firefox choose "Advanced", then "Accept the Risk and Continue".
3. Add the page to the home screen from the browser's menu, if you wish.
4. While the server can be reached, press Save on an album, a playlist or a
   downloaded podcast episode.

Away from the server the player shows the Albums, Playlists and Podcasts tabs,
listing what is saved; a playlist kept in that browser is listed too when all
of its tracks are saved. Save a playlist again to take up changes made to it.

The certificate lasts one year. The warning comes back when it is replaced:
after a year, or when the computer's name or IP address has changed, the next
time sharing starts. What is saved belongs to the address it was saved from,
so keep using one address: the name stays the same when the router gives the
computer another IP address. A browser short of space may delete what it has
saved.

Plain http addresses still play music, but cannot be used offline.

# EXAMPLES

    {app_name}
    {app_name} server start share
    {app_name} server share 192.168.1.5
    {app_name} -fmt json server status
    {app_name} server unshare
    {app_name} server stop
`

const helpPlaylist = `---
title: "{app_name}-playlist"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-playlist — saved playlists

# SYNOPSIS

    {app_name} playlist list
    {app_name} playlist show ID
    {app_name} playlist save NAME TRACK_ID...
    {app_name} playlist delete ID
    {app_name} playlist export ID
    {app_name} playlist import FILE [NAME]

# DESCRIPTION

The same playlists the web player saves and loads.

list
: prints each playlist: its ID, name and track count.

show
: prints the tracks of one playlist, in order, like search does.

save
: saves the tracks with the given IDs (find them with search or
  show) under NAME, and prints the new playlist's ID.

delete
: removes a playlist; its tracks stay in the collection.

export
: writes the playlist to standard output as OPML 2.0. -fmt does not
  apply to export.

import
: reads an OPML file and creates a playlist from it. Each outline is
  matched back to a track by file path; those that match nothing are
  skipped and counted. NAME overrides the title in the file.

# OPTIONS

-fmt text|json|yaml|xml
: output format (default: text)

# EXIT STATUS

    1  no playlist or track has the ID given
    2  an unknown subcommand, or a missing NAME, ID, track or FILE
    65 the file given to import is not OPML
    66 the file given to import does not exist

# EXAMPLES

    {app_name} playlist list
    {app_name} playlist save "Morning" 550e8400-e29b-41d4-a716-446655440000
    {app_name} playlist export 7c9e6679-7425-40de-944b-e07fc1f90ae7 >morning.opml
    {app_name} playlist import morning.opml
`

const helpPodcast = `---
title: "{app_name}-podcast"
section: 7
header: user manual
footer: "version {version} {release_hash}"
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name}-podcast — subscriptions, episodes and downloads

# SYNOPSIS

    {app_name} podcast list [SHOW]
    {app_name} podcast add LABEL FEED_URL
    {app_name} podcast remove LABEL [--yes]
    {app_name} podcast unsubscribe LABEL [--yes]
    {app_name} podcast sync
    {app_name} podcast get ID
    {app_name} podcast get-since SHOW DATE
    {app_name} podcast get-range SHOW FROM TO
    {app_name} podcast mark ID listened|unlistened|keep|unkeep
    {app_name} podcast delete ID
    {app_name} podcast migrate ID DESTINATION
    {app_name} podcast sweep

# DESCRIPTION

The same podcast feature the web player has.

list
: prints the subscribed shows with their episode counts and the last
  sync error. The name that starts each line is the show's ID, the SHOW
  or LABEL the other subcommands take; it is printed in quotes when a
  shell needs them, and must match exactly, capitals included. The URL
  is the feed, not an ID. Or, given a SHOW label, that show's episodes, newest
  first: ID, status, listened and keep flags, date published, size,
  duration, title. The date is UTC; when the date where you are
  differs, it follows in parentheses. The size is what the feed
  declares, and a duration marked ~ is a guess from the size.

add
: subscribes to a feed under LABEL (it is added to subscriptions.md in
  the podcast folder: Podcasts, or podcastFolder in audio.yaml).

remove, unsubscribe
: unsubscribes and deletes the show's episodes and files, except those
  marked keep, and the folder left empty. Without --yes it only says how
  many would be deleted and changes nothing; a show with no episodes is
  removed at once. It also removes a show that has episodes but no
  subscription. In subscriptions.md only the LABEL's line is taken out.

sync
: checks every feed for new episodes, downloads the newest 3 of each
  feed's fresh episodes (podcastAutoDownload in audio.yaml sets
  another number; a negative one turns it off), and prints the
  counts. A feed that cannot be fetched or read, or an episode that
  cannot be downloaded, is reported on standard error; sync still
  does the rest and then exits 69. A feed whose items have no audio
  at all (a news or topics feed, not a podcast) is reported once as
  "no audio in this feed" and also exits 69; an item with no audio
  in a feed that has some is skipped. To fetch more of a show's back
  catalog use get-since or get-range, or the Podcasts tab in the
  web player, which has a slider and a Download now button.

get
: downloads one episode's audio. Waits up to 30 minutes.

get-since
: downloads every episode of SHOW published on or after DATE.

get-range
: downloads every episode of SHOW published from FROM to TO, both
  days included. Dates are YYYY-MM-DD and read as UTC, the
  dates a feed uses; list shows the local date too where it
  differs. An episode already on disk is not fetched again; one that cannot be fetched
  is reported and the rest go on, then the exit status is 69. A
  range with more than 500 episodes is refused: narrow it.

mark
: sets an episode listened or unlistened, or exempts it from the
  sweep (keep) or puts it back under it (unkeep).

delete
: removes an episode and its downloaded file. A later sync does not
  list it again.

migrate
: moves a downloaded episode into the music library, under
  DESTINATION (a folder inside ~/Audio, such as Music/Podcasts),
  and makes it a library track.

sweep
: removes listened episodes, except those marked keep, and prints how
  many. With podcastRetentionDays in audio.yaml it waits that many days
  after an episode was listened to; a negative number turns sweep off. A later sync does not list
  them again. It also removes empty folders under Podcasts/.

A feed request waits up to 60 seconds.

# OPTIONS

-fmt text|json|yaml|xml
: output format (default: text)

# EXIT STATUS

    1  no show or episode has the name or ID given, or the episode was never
       downloaded (migrate)
    2  an unknown subcommand or mark, a missing or surplus argument, a blank
       LABEL or FEED_URL, a DESTINATION outside ~/Audio, or a date that is not
       YYYY-MM-DD or a range that ends before it starts
    69 a feed or an episode could not be fetched, or answered with an error
       status or something that is not audio

# EXAMPLES

    {app_name} podcast add "Radiolab" https://feeds.wnyc.org/radiolab
    {app_name} podcast sync
    {app_name} podcast list Radiolab
    {app_name} podcast get 7c9e6679-7425-40de-944b-e07fc1f90ae7
    {app_name} podcast get-since Radiolab 2026-11-01
    {app_name} podcast get-range Radiolab 2026-09-01 2026-09-30
    {app_name} podcast mark 7c9e6679-7425-40de-944b-e07fc1f90ae7 keep
`

var helpTopics = map[string]string{
	"podcast":    helpPodcast,
	"playlist":   helpPlaylist,
	"init":       helpInit,
	"config":     helpConfig,
	"scan":       helpScan,
	"sweep":      helpSweep,
	"duplicates": helpDuplicates,
	"merge":      helpMerge,
	"keep":       helpKeep,
	"list":       helpList,
	"search":     helpSearch,
	"show":       helpShow,
	"delete":     helpDelete,
	"server":     helpServer,
	"version":    helpVersion,
	"license":    helpLicense,
}

// --------------------------------------------------------------------------
// main
// --------------------------------------------------------------------------

func main() {
	os.Exit(run(os.Args[1:]))
}

/** run is audiobox as a function of its command line: it parses the options,
 * runs the action and returns the process exit status (workspace DR-0003).
 * Every failure is returned by the action as a classed error and reported once,
 * here, by reportError.
 *
 * Parameters:
 *   args ([]string) — the command line without the program name.
 *
 * Returns:
 *   int — the exit status.
 *
 * Example:
 *   os.Exit(run(os.Args[1:]))
 */
func run(args []string) int {
	appName := programName()
	flags := flag.NewFlagSet(appName, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	showHelp := flags.Bool("help", false, "display help")
	flags.BoolVar(showHelp, "h", false, "display help")
	showLicense := flags.Bool("license", false, "display license")
	flags.BoolVar(showLicense, "l", false, "display license")
	showVersion := flags.Bool("version", false, "display version")
	flags.BoolVar(showVersion, "v", false, "display version")
	fmtStr := flags.String("fmt", string(FormatText), "output format: text, json, yaml, xml")
	// If the options do not parse the mode is unknown: plain text, exit 2.
	if err := flags.Parse(args); err != nil {
		return reportError(os.Stdout, os.Stderr, false, usagef("%v", err))
	}

	if *showHelp {
		fmt.Println(audiobox.FmtHelp(helpGeneral, appName, audiobox.Version, audiobox.ReleaseDate, audiobox.ReleaseHash))
		return 0
	}
	if *showLicense {
		printLicense()
		return 0
	}
	if *showVersion {
		printVersion(appName)
		return 0
	}

	format, err := parseFormat(*fmtStr)
	if err != nil {
		return reportError(os.Stdout, os.Stderr, false, err)
	}
	err = dispatch(appName, flags.Args(), format)
	return reportError(os.Stdout, os.Stderr, format == FormatJSON, err)
}

// printVersion is what -v and "version" print.
func printVersion(appName string) {
	fmt.Println(audiobox.FmtHelp("{app_name} {version} (released {release_date}, commit {release_hash})",
		appName, audiobox.Version, audiobox.ReleaseDate, audiobox.ReleaseHash))
}

// printLicense is what -l and "license" print.
func printLicense() { fmt.Print(audiobox.LicenseText) }

// dispatch runs the action named by the first of args and returns its error.
func dispatch(appName string, args []string, format OutputFormat) error {
	// No-argument default: start the web server.
	if len(args) < 1 {
		col, err := loadOrInit()
		if err != nil {
			return fmt.Errorf("opening collection: %w", err)
		}
		defer col.Close()
		return handleServer(col)
	}

	action := strings.ToLower(args[0])
	args = args[1:]

	switch action {
	case "init":
		return handleInit(args)
	case "config":
		return handleConfig(args, format)
	case "help":
		return handleHelp(appName, args)
	case "version", "license":
		if len(args) > 0 {
			return usagef("%s takes no arguments (got %q)", action, args[0])
		}
		if action == "version" {
			printVersion(appName)
		} else {
			printLicense()
		}
		return nil
	case "server":
		verb, addr, err := parseServerArgs(args)
		if err != nil {
			return err
		}
		switch verb {
		case "status":
			return handleServerStatus(format)
		case "stop":
			return handleServerStop(format)
		case "unshare":
			return handleServerUnshare(format)
		case "share":
			if handled, err := shareRunningServer(addr, format); handled {
				return err
			}
		}
		// server auto-inits on first run just like the no-arg default.
		col, err := loadOrInit()
		if err != nil {
			return fmt.Errorf("opening collection: %w", err)
		}
		defer col.Close()
		if verb == "share" || verb == "start share" {
			return handleServerShare(col, addr)
		}
		return handleServer(col)
	case "scan", "sweep", "list", "search", "show", "delete", "playlist", "podcast", "duplicates", "merge", "keep":
		// A command line that is wrong is refused before the collection is
		// opened: nothing is attempted (usage, exit 2).
		if err := checkArgs(action, args, format); err != nil {
			return err
		}
		col, err := audiobox.LoadAudiobox()
		if err != nil {
			return fmt.Errorf("opening collection: %w", err)
		}
		defer col.Close()
		switch action {
		case "scan":
			return handleScan(col)
		case "sweep":
			return handleSweep(col, len(args) > 0)
		case "duplicates":
			return handleDuplicates(col, format)
		case "merge":
			return handleMerge(col, args, format)
		case "keep":
			return handleKeep(col, args, format)
		case "list":
			return handleList(col, args, format)
		case "search":
			return handleSearch(col, args, format)
		case "podcast":
			return handlePodcast(col, args, format)
		case "playlist":
			return handlePlaylist(col, args, format)
		case "show":
			return handleShow(col, args, format)
		default:
			return handleDelete(col, args)
		}
	}
	return usagef("unknown action %q (run %q for the list)", action, appName+" help")
}

// parseServerArgs reads what follows "server": nothing, "start", "status",
// "stop", "unshare", "share [IP]" or "start share [IP]". It returns "start",
// "status", "stop", "unshare", "share" or "start share", with the address
// typed, "" when none was. Anything else is a usage error.
func parseServerArgs(args []string) (verb, addr string, err error) {
	if len(args) == 1 {
		switch v := strings.ToLower(args[0]); v {
		case "status", "stop", "unshare":
			return v, "", nil
		}
	}
	rest, verb := args, "share"
	if len(rest) > 0 && strings.EqualFold(rest[0], "start") {
		rest, verb = rest[1:], "start share"
	}
	if len(rest) == 0 {
		return "start", "", nil
	}
	if !strings.EqualFold(rest[0], "share") || len(rest) > 2 {
		return "", "", usagef("unknown server command %q: use start, status, stop, unshare, share [IP_ADDRESS] or start share [IP_ADDRESS]", strings.Join(args, " "))
	}
	if len(rest) == 2 {
		addr = rest[1]
		if ip := net.ParseIP(addr); ip == nil || ip.To4() == nil {
			return "", "", usagef("invalid IPv4 address: %q", addr)
		}
	}
	return verb, addr, nil
}

// checkArgs returns a usage error when action's arguments are missing or not
// in the closed vocabulary, before anything is opened.
func checkArgs(action string, args []string, format OutputFormat) error {
	switch action {
	case "list":
		if len(args) > 0 {
			switch strings.ToLower(args[0]) {
			case "albums", "artists", "titles", "genres", "folders":
			default:
				return usagef("unknown list category %q: use albums, artists, titles, genres, or folders", args[0])
			}
		}
	case "merge":
		if _, _, _, err := parseMergeArgs(args); err != nil {
			return err
		}
	case "keep":
		if _, _, _, err := parseKeepArgs(args); err != nil {
			return err
		}
	case "sweep":
		if len(args) > 1 || (len(args) == 1 && args[0] != "--yes") {
			return usagef("sweep takes only --yes (got %q)", strings.Join(args, " "))
		}
	case "duplicates":
		if len(args) > 0 {
			return usagef("duplicates takes no arguments (got %q)", args[0])
		}
	case "podcast":
		return checkPodcastArgs(args)
	case "playlist":
		return checkPlaylistArgs(args, format)
	case "search":
		if len(args) < 1 {
			return usagef("search requires a QUERY argument")
		}
	case "show", "delete":
		if len(args) < 1 {
			return usagef("%s requires an ID argument", action)
		}
	}
	return nil
}

// --------------------------------------------------------------------------
// Helpers
// --------------------------------------------------------------------------

// loadOrInit tries to load the standard ~/Audio collection. If the config
// file or directory is missing it runs InitAudiobox() to create it first,
// then returns the initialised collection. This allows `audiobox` and
// `audiobox server` to work on a fresh system without requiring a prior
// `audiobox init` step.
func loadOrInit() (*audiobox.Collection, error) {
	col, err := audiobox.LoadAudiobox()
	if err == nil {
		return col, nil
	}
	// Only a missing config or directory is a reason to initialise. A config
	// that is wrong, a database that is not one, or a file the OS refuses is
	// reported as it is, not papered over by a second try.
	// A home named by AUDIOBOX_HOME is only made by "init".
	if !errors.Is(err, fs.ErrNotExist) || os.Getenv(audiobox.HomeEnv) != "" {
		return nil, err
	}
	col, err = audiobox.InitAudiobox()
	if err != nil {
		return nil, fmt.Errorf("auto-init failed: %w", err)
	}
	return col, nil
}

// --------------------------------------------------------------------------
// Action handlers
// --------------------------------------------------------------------------

func handleHelp(appName string, args []string) error {
	if len(args) == 0 {
		fmt.Println(audiobox.FmtHelp(helpGeneral, appName, audiobox.Version, audiobox.ReleaseDate, audiobox.ReleaseHash))
		return nil
	}
	topic := strings.ToLower(args[0])
	if topic == "index" || topic == "topics" {
		fmt.Print(topicIndex())
		return nil
	}
	text, ok := helpTopics[topic]
	if !ok {
		return usagef("no help available for %q (%s help index lists the topics)", topic, toolName)
	}
	fmt.Println(audiobox.FmtHelp(text, appName, audiobox.Version, audiobox.ReleaseDate, audiobox.ReleaseHash))
	return nil
}

func handleInit(args []string) error {
	if len(args) > 1 {
		return usagef("init takes one folder (got %d arguments)", len(args))
	}
	// What the setting was, to say what changed; a new home has none.
	before := configuredAudioDir()
	col, err := audiobox.InitAudiobox(args...)
	if err != nil {
		return fmt.Errorf("initialising audiobox: %w", err)
	}
	defer col.Close()

	cfg := col.Config()
	fmt.Printf("Initialised audiobox\n  config:   %s\n  database: %s\n  audioDir: %s\n",
		col.ConfigPath(), cfg.Database, cfg.AudioDir)
	if before != "" && len(args) == 1 && before != configuredAudioDir() {
		fmt.Printf("audioDir: %s -> %s\nRun \"%s scan\" to catalog what is there.\n", before, cfg.AudioDir, programName())
	}
	return nil
}

func handleScan(col *audiobox.Collection) error {
	fmt.Print("Scanning…\n")
	if err := col.ScanDirectories(); err != nil {
		return fmt.Errorf("scan failed: %w", err)
	}
	fmt.Print("Scan complete.\n")
	return nil
}

func handleSweep(col *audiobox.Collection, yes bool) error {
	sweep := col.Sweep
	if yes {
		sweep = col.ForceSweep
	}
	n, err := sweep()
	if err != nil {
		return fmt.Errorf("sweep failed: %w", err)
	}
	fmt.Printf("Sweep complete: %d stale record(s) removed.\n", n)
	return nil
}

func handleList(col *audiobox.Collection, args []string, format OutputFormat) error {
	category := "albums"
	if len(args) > 0 {
		category = strings.ToLower(args[0])
	}

	label := strings.ToUpper(category[:1]) + category[1:]

	if category == "albums" {
		albums, err := col.GetAlbumEntries()
		if err != nil {
			return fmt.Errorf("listing albums: %w", err)
		}
		switch format {
		case FormatText:
			fmt.Printf("%s:\n", label)
			for _, a := range albums {
				fmt.Println(" ", a.DisplayName)
			}
		case FormatJSON:
			data, _ := json.MarshalIndent(map[string]interface{}{"albums": albums}, "", "  ")
			fmt.Println(string(data))
		case FormatYAML:
			data, _ := yaml.Marshal(map[string]interface{}{"albums": albums})
			fmt.Print(string(data))
		case FormatXML:
			type xmlAlbum struct {
				XMLName     xml.Name `xml:"album"`
				Name        string   `xml:"name"`
				DisplayName string   `xml:"displayName"`
				Dir         string   `xml:"dir"`
			}
			type List struct {
				XMLName xml.Name   `xml:"list"`
				Items   []xmlAlbum `xml:"album"`
			}
			xmlItems := make([]xmlAlbum, len(albums))
			for i, a := range albums {
				xmlItems[i] = xmlAlbum{Name: a.Name, DisplayName: a.DisplayName, Dir: a.Dir}
			}
			data, _ := xml.MarshalIndent(List{Items: xmlItems}, "", "  ")
			fmt.Println(xml.Header + string(data))
		}
		return nil
	}

	var items []string
	var err error
	switch category {
	case "artists":
		items, err = col.GetArtists()
	case "titles":
		items, err = col.GetTitles()
	case "genres":
		items, err = col.GetGenres()
	case "folders":
		return listFolders(col, format)
	default:
		return usagef("unknown list category %q: use albums, artists, titles, genres, or folders", category)
	}
	if err != nil {
		return fmt.Errorf("listing %s: %w", category, err)
	}

	switch format {
	case FormatText:
		fmt.Printf("%s:\n", label)
		for _, item := range items {
			fmt.Println(" ", item)
		}
	case FormatJSON:
		data, _ := json.MarshalIndent(map[string]interface{}{category: items}, "", "  ")
		fmt.Println(string(data))
	case FormatYAML:
		data, _ := yaml.Marshal(map[string]interface{}{category: items})
		fmt.Print(string(data))
	case FormatXML:
		type List struct {
			XMLName xml.Name `xml:"list"`
			Items   []string `xml:"item"`
		}
		data, _ := xml.MarshalIndent(List{Items: items}, "", "  ")
		fmt.Println(xml.Header + string(data))
	}
	return nil
}

// listFolders prints the collection's folders with their track counts, in
// the chosen format (the web player's folder tree, flattened).
func listFolders(col *audiobox.Collection, format OutputFormat) error {
	folders, err := col.GetFolders()
	if err != nil {
		return fmt.Errorf("listing folders: %w", err)
	}
	switch format {
	case FormatText:
		fmt.Println("Folders:")
		for _, f := range folders {
			fmt.Printf("  %s (%d)\n", f.Path, f.TrackCount)
		}
	case FormatJSON:
		data, _ := json.MarshalIndent(map[string]interface{}{"folders": folders}, "", "  ")
		fmt.Println(string(data))
	case FormatYAML:
		data, _ := yaml.Marshal(map[string]interface{}{"folders": folders})
		fmt.Print(string(data))
	case FormatXML:
		type xmlFolder struct {
			XMLName    xml.Name `xml:"folder"`
			Path       string   `xml:"path"`
			Name       string   `xml:"name"`
			TrackCount int      `xml:"trackCount"`
		}
		type List struct {
			XMLName xml.Name    `xml:"list"`
			Items   []xmlFolder `xml:"folder"`
		}
		items := make([]xmlFolder, len(folders))
		for i, f := range folders {
			items[i] = xmlFolder{Path: f.Path, Name: f.Name, TrackCount: f.TrackCount}
		}
		data, _ := xml.MarshalIndent(List{Items: items}, "", "  ")
		fmt.Println(xml.Header + string(data))
	}
	return nil
}

func handleSearch(col *audiobox.Collection, args []string, format OutputFormat) error {
	if len(args) < 1 {
		return usagef("search requires a QUERY argument")
	}
	query := strings.Join(args, " ")
	results, err := col.SearchAudioFiles(query)
	if err != nil {
		return fmt.Errorf("search failed: %w", err)
	}
	// An empty query result is a negative answer (exit 1); an empty listing is
	// not (workspace DR-0003).
	if len(results) == 0 {
		return negativef("no results found for %q", query)
	}
	printAudioInfoList(results, format)
	return nil
}

func handleShow(col *audiobox.Collection, args []string, format OutputFormat) error {
	if len(args) < 1 {
		return usagef("show requires an ID argument")
	}
	info, err := col.Read(args[0])
	if errors.Is(err, sql.ErrNoRows) {
		return negativef("no record with id %s", args[0])
	}
	if err != nil {
		return fmt.Errorf("reading record: %w", err)
	}
	printAudioInfoList([]audiobox.AudioInfo{info}, format)
	return nil
}

func handleServer(col *audiobox.Collection) error {
	logger := log.New(os.Stderr, "", log.LstdFlags)
	cfg := col.Config()
	port := cfg.Port
	if port == 0 {
		port = 8010
	}
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	if err := checkPortFree(cfg, port); err != nil {
		return err
	}
	if cfg.OpensBrowser() && openRunningServer(port, url, logger) {
		return nil
	}
	openWhenServing(cfg, url, logger)
	return serverError(col.Serve(logger), port)
}

// serverError classes what a server returned: a port it cannot listen on is
// something the machine does not offer (unavailable, 69).
func serverError(err error, port int) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, audiobox.ErrListen):
		return classErrorf(classUnavailable, "cannot use port %d: %w; set another with: %s config set port N (or httpsPort N for the HTTPS one)", port, err, programName())
	}
	return fmt.Errorf("server: %w", err)
}

// checkPortFree fails when a server without a browser (a service) finds
// audiobox already on its port: opening that one and exiting 0 would leave
// the service quietly not running.
func checkPortFree(cfg audiobox.CollectionConfig, port int) error {
	if cfg.OpensBrowser() || !audiobox.ServerRunning(port) {
		return nil
	}
	return classErrorf(classUnavailable, "audiobox is already running on port %d; set another with: %s config set port N", port, programName())
}

// openWhenServing opens the browser once the server has had time to start,
// unless the configuration says not to.
func openWhenServing(cfg audiobox.CollectionConfig, url string, logger *log.Logger) {
	if !cfg.OpensBrowser() {
		return
	}
	go func() {
		time.Sleep(500 * time.Millisecond)
		if err := openBrowser(url); err != nil {
			logger.Printf("could not open browser: %v", err)
		}
	}()
}

// openRunningServer handles a launch while audiobox is already running (a
// second click on the menu entry or Dock icon): it opens the browser at the
// running server and reports true so the caller exits instead of failing to
// bind the port.
func openRunningServer(port int, url string, logger *log.Logger) bool {
	if !audiobox.ServerRunning(port) {
		return false
	}
	logger.Printf("audiobox is already running at %s", url)
	if err := openBrowser(url); err != nil {
		logger.Printf("could not open browser: %v", err)
	}
	return true
}

// handleServerShare runs a shared server on shareAddr, or on the default
// address when shareAddr is "".
func handleServerShare(col *audiobox.Collection, shareAddr string) error {
	logger := log.New(os.Stderr, "", log.LstdFlags)
	cfg := col.Config()
	port := cfg.Port
	if port == 0 {
		port = 8010
	}

	shareAddr, err := shareAddress(shareAddr, cfg.ShareAddress)
	if err != nil {
		return err
	}

	if err := checkPortFree(cfg, port); err != nil {
		return err
	}
	if cfg.OpensBrowser() && openRunningServer(port, fmt.Sprintf("http://127.0.0.1:%d", port), logger) {
		logger.Printf("sharing was not changed; to share the running server: %s server share", programName())
		return nil
	}
	if shareAddr != cfg.ShareAddress {
		if err := col.SetShareAddress(shareAddr); err != nil {
			return fmt.Errorf("saving share address: %w", err)
		}
	}

	links := audiobox.NewShareLinks(shareAddr, port, col.HTTPSPort())
	label := "sharing on "
	for _, a := range append(links.HTTPSAddresses(), links.HTTPAddresses()...) {
		logger.Printf("%s%s", label, a)
		label = "       and "
	}
	logger.Printf("full access at http://127.0.0.1:%d", port)
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	openWhenServing(cfg, url, logger)
	return serverError(col.ServeShared(logger, shareAddr), port)
}

func handleDelete(col *audiobox.Collection, args []string) error {
	if len(args) < 1 {
		return usagef("delete requires an ID argument")
	}
	// Delete of an id nothing carries removes nothing and succeeds in the
	// library; the command line says "no such item", which is a negative answer.
	if _, err := col.Read(args[0]); errors.Is(err, sql.ErrNoRows) {
		return negativef("no record with id %s", args[0])
	} else if err != nil {
		return fmt.Errorf("deleting record: %w", err)
	}
	if err := col.Delete(args[0]); err != nil {
		return fmt.Errorf("deleting record: %w", err)
	}
	fmt.Printf("Deleted %s\n", args[0])
	return nil
}

// openBrowser opens url in the operating system's default web browser.
// Errors are non-fatal — headless systems without a display are silently skipped.
func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default: // linux, raspberry pi os, bsd, etc.
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

// --------------------------------------------------------------------------
// Output helpers
// --------------------------------------------------------------------------

func parseFormat(s string) (OutputFormat, error) {
	switch strings.ToLower(s) {
	case "text":
		return FormatText, nil
	case "json":
		return FormatJSON, nil
	case "yaml":
		return FormatYAML, nil
	case "xml":
		return FormatXML, nil
	}
	return FormatText, usagef("unknown -fmt value %q: use text, json, yaml or xml", s)
}

// xmlAudioInfo is a flat XML-serialisable projection of AudioInfo.
type xmlAudioInfo struct {
	XMLName        xml.Name `xml:"audioInfo"`
	ID             string   `xml:"id"`
	SchemaType     string   `xml:"schemaType"`
	Name           string   `xml:"name"`
	Description    string   `xml:"description"`
	ContentURL     string   `xml:"contentUrl"`
	EncodingFormat string   `xml:"encodingFormat"`
	Duration       string   `xml:"duration"`
	DatePublished  string   `xml:"datePublished"`
	InLanguage     string   `xml:"inLanguage"`
	Genre          string   `xml:"genre"`
	InAlbum        string   `xml:"inAlbum"`
	IsrcCode       string   `xml:"isrcCode"`
	RecordingOf    string   `xml:"recordingOf"`
	Checksum       string   `xml:"checksum"`
	Algorithm      string   `xml:"checksumAlgorithm"`
}

func toXMLInfo(a audiobox.AudioInfo) xmlAudioInfo {
	return xmlAudioInfo{
		ID: a.ID, SchemaType: a.SchemaType, Name: a.Name,
		Description: a.Description, ContentURL: a.ContentURL,
		EncodingFormat: a.EncodingFormat, Duration: a.Duration,
		DatePublished: a.DatePublished, InLanguage: a.InLanguage,
		Genre: a.Genre, InAlbum: a.InAlbum, IsrcCode: a.IsrcCode,
		RecordingOf: a.RecordingOf, Checksum: a.Checksum,
		Algorithm: a.ChecksumAlgorithm,
	}
}

func printAudioInfoList(items []audiobox.AudioInfo, format OutputFormat) {
	switch format {
	case FormatText:
		for _, a := range items {
			fmt.Printf("ID:             %s\n", a.ID)
			fmt.Printf("Name:           %s\n", a.Name)
			fmt.Printf("InAlbum:        %s\n", a.InAlbum)
			fmt.Printf("EncodingFormat: %s\n", a.EncodingFormat)
			fmt.Printf("ContentURL:     %s\n", a.ContentURL)
			fmt.Printf("Checksum:       %s (%s)\n", a.Checksum, a.ChecksumAlgorithm)
			if len(a.ByArtist) > 0 {
				names := make([]string, 0, len(a.ByArtist))
				for _, ag := range a.ByArtist {
					names = append(names, ag.Name)
				}
				fmt.Printf("ByArtist:       %s\n", strings.Join(names, "; "))
			}
			fmt.Println("---")
		}
	case FormatJSON:
		data, _ := json.MarshalIndent(items, "", "  ")
		fmt.Println(string(data))
	case FormatYAML:
		data, _ := yaml.Marshal(items)
		fmt.Print(string(data))
	case FormatXML:
		type Results struct {
			XMLName xml.Name       `xml:"results"`
			Count   int            `xml:"count,attr"`
			Items   []xmlAudioInfo `xml:"audioInfo"`
		}
		xmlItems := make([]xmlAudioInfo, len(items))
		for i, a := range items {
			xmlItems[i] = toXMLInfo(a)
		}
		data, _ := xml.MarshalIndent(Results{Count: len(items), Items: xmlItems}, "", "  ")
		fmt.Println(xml.Header + string(data))
	}
}

// helpTopic is one entry of the help index: a topic name and what it covers.
type helpTopic struct {
	name, desc string
}

// topicList is the help index, in the order it is printed and its man pages
// are built. Every key of helpTopics is listed here (a test checks), and the
// Makefile's TOPICS names the same (a test checks that too).
var topicList = []helpTopic{
	{"init", "set up an audiobox and choose its audio folder"},
	{"config", "show or change the settings"},
	{"scan", "ingest the audio files found under ~/Audio"},
	{"sweep", "remove records whose files are gone"},
	{"duplicates", "find albums that may be one album twice"},
	{"merge", "merge one duplicate album into another"},
	{"keep", "keep one file of a repeated track"},
	{"list", "list albums, artists, titles, genres or folders"},
	{"search", "search the collection"},
	{"show", "show one record"},
	{"delete", "remove one record"},
	{"playlist", "saved playlists, OPML export and import"},
	{"podcast", "subscriptions, episodes and downloads"},
	{"server", "start the web server, share it and control it"},
	{"version", "print the version"},
	{"license", "print the license"},
}

/** topicIndex returns the help index: one line per topic, the name padded to a
 * column and then what it covers.
 *
 * Returns:
 *   string — the index, ending in a newline.
 *
 * Example:
 *   fmt.Print(topicIndex()) // "init      create the ~/Audio collection\n..."
 */
func topicIndex() string {
	var b strings.Builder
	for _, t := range topicList {
		fmt.Fprintf(&b, "%-10s %s\n", t.name, t.desc)
	}
	return b.String()
}

// programName is the name the program is run as, without its directory or a
// Windows .exe, so help and the man pages made from it read the same wherever
// the binary sits.
func programName() string {
	return strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
}
