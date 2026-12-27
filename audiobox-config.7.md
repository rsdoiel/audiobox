---
title: "audiobox-config"
section: 7
header: user manual
footer: "version 0.0.10 56195e7"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-config — show or change the settings

# SYNOPSIS

    audiobox config
    audiobox config set KEY VALUE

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

    audiobox config
    audiobox config set port 8011
    audiobox config set podcastFolder Podcasts/lan

