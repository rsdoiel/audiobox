---
title: "audiobox-init"
section: 7
header: user manual
footer: "version 0.0.10 56195e7"
date: 2026-12-27
author: R. S. Doiel
---

# NAME

audiobox-init — set up or upgrade an audiobox

# SYNOPSIS

    audiobox init [AUDIO_DIR]

# DESCRIPTION

An audiobox has a home folder holding its audio.yaml and database. The home
is ~/Audio, or the folder AUDIOBOX_HOME names. The audio files are in the
folder audioDir names, which is the home itself unless you say otherwise.

"init" makes whatever is missing: the home, audio.yaml, audio.db, and in the
audio folder Music, Podcasts, Theater, Books and a starter subscriptions.md.
Running it again is safe.

With AUDIO_DIR, the audio folder is set to it, without asking. It must exist.
On an audiobox already set up, init prints the old and new folders; run
"audiobox scan" to catalog what is there. The database records paths
relative to the audio folder, so a library moved to a new drive keeps its
records and playlists. Pointed at a different library, the old records list
files that are not there until "audiobox sweep --yes" removes them.

Without AUDIO_DIR the setting is kept. A configured folder that is missing,
such as an unmounted drive, is not created.

Only "init" makes a home named by AUDIOBOX_HOME. "server" sets up ~/Audio
by itself the first time.

# EXIT STATUS

    2   more than one folder was given
    66  AUDIO_DIR is not a folder

# EXAMPLES

    audiobox init
    audiobox init /media/alice/drive/Audio
    AUDIOBOX_HOME=~/audiobox-lan audiobox init ~/Audio

