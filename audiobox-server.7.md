---
title: "audiobox-server"
section: 7
header: user manual
footer: "version 0.0.10 56195e7"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-server — run the collection's web server, and control it

# SYNOPSIS

    audiobox [server [start]]
    audiobox server start share [IP_ADDRESS]
    audiobox server share [IP_ADDRESS]
    audiobox server unshare
    audiobox [-fmt FORMAT] server status
    audiobox server stop

# DESCRIPTION

"server start" runs an HTTP server bound to 127.0.0.1 (default port 8010) and
opens the collection in the operating system's default web browser. It runs
until stopped. "server" and audiobox with no arguments mean the same.

# SUB-VERBS

audiobox server start
: Run a server that only this machine can reach. When audiobox is already on
  the port, open the browser at it and exit, or with openBrowser false fail
  (exit 69). A port another program has is exit 69.

audiobox server start share [IP_ADDRESS]
: The same, shared on the network from the start: it runs a shared server here
  or fails. This is the form for a service.

audiobox server share [IP_ADDRESS]
: Switch sharing on in the server that is running, and open no browser. When
  none is running, start a shared one. See SHARING.

audiobox server unshare
: Switch sharing off in the running server. Connections from other devices are
  closed. With nothing shared, or no server, it says so and exits 0.

audiobox server status
: Report the running server's address, whether and where it is shared, its
  version, name, audio folder and number of tracks. -fmt text, json, yaml or
  xml goes before "server". With no server it exits 1; in json, yaml and xml
  the report is then "running: false".

audiobox server stop
: Shut the running server down. With no server it says so and exits 0.

"share", "unshare", "status" and "stop" act on the audiobox that answers on
127.0.0.1 at the port in this home's audio.yaml, so AUDIOBOX_HOME picks
between two of them. "share", "unshare" and "stop" return once the change is
made, and exit 69 when the server refuses or has not made it in ten seconds.
With -fmt json, yaml or xml they print the server as "status" does.

# SETTINGS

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
    ExecStart=%h/bin/audiobox server start share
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

    audiobox
    audiobox server start share
    audiobox server share 192.168.1.5
    audiobox -fmt json server status
    audiobox server unshare
    audiobox server stop

