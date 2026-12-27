---
title: "audiobox-server"
section: 7
header: user manual
footer: "version 0.0.8 f662a55"
date: 2026-12-26
author: R. S. Doiel
---

# NAME

audiobox-server — start a web server for the collection

# SYNOPSIS

    audiobox [server]
    audiobox server share [IP_ADDRESS]

# DESCRIPTION

Without arguments, starts an HTTP server bound to 127.0.0.1 (default port
8010) and opens the collection in the operating system's default web browser.

"server" is the default action: running audiobox with no arguments is
equivalent to "audiobox server".

The home folder is ~/Audio, or the one AUDIOBOX_HOME names. The port, htdocs
directory, CORS policy and openBrowser are set in its audio.yaml (see
"audiobox help config"):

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
    audiobox init ~/Audio
    audiobox config set port 8011
    audiobox config set podcastFolder Podcasts/lan
    audiobox config set openBrowser false

Save this as ~/.config/systemd/user/audiobox.service, with the path where
audiobox is installed:

    [Unit]
    Description=audiobox on the home network

    [Service]
    Environment=AUDIOBOX_HOME=%h/audiobox-lan
    ExecStart=%h/bin/audiobox server share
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

audiobox server share IP_ADDRESS
: Saves IP_ADDRESS to audio.yaml and starts the server bound to
  0.0.0.0:PORT, making it reachable from other devices on the same network.
  LAN clients get read-only access (browse + stream); write operations
  (scan, sweep, share toggle) are restricted to 127.0.0.1.

audiobox server share
: Without an address, shares on the one saved in audio.yaml while
  this machine still has it, and otherwise on the address of its current
  network connection (the default route), which is then saved. The address
  by name (NAME.local) is printed too. With no network it exits 69.

The web UI Share button provides an equivalent in-browser flow.

# EXAMPLES

    audiobox
    audiobox server
    audiobox server share 192.168.1.5
    audiobox server share

