#!/bin/sh
# install-launcher.sh BIN_DIR DATA_DIR ICON_PNG
#
# Installs the Linux menu entry for audiobox: the icon under
# DATA_DIR/icons/hicolor/512x512/apps and audiobox.desktop under
# DATA_DIR/applications, with Exec pointing at BIN_DIR/audiobox. DATA_DIR is
# normally ~/.local/share. The template, audiobox.desktop.in, sits beside this
# script. Safe to run again. Does nothing on other systems (macOS has its
# application bundle).
#
# Used by installer.sh (from the release zip) and by `make install`.

if [ "$#" -ne 3 ]; then
	echo "usage: $0 BIN_DIR DATA_DIR ICON_PNG" >&2
	exit 2
fi
BIN_DIR=$1
DATA_DIR=$2
ICON=$3

[ "$(uname -s)" = "Linux" ] || exit 0

HERE=$(cd "$(dirname "$0")" && pwd)
set -e
mkdir -p "$DATA_DIR/icons/hicolor/512x512/apps" "$DATA_DIR/applications"
cp "$ICON" "$DATA_DIR/icons/hicolor/512x512/apps/audiobox.png"
# BIN_DIR is a path, so "|" is a safe separator; "&" and "\" are escaped for sed.
ESCAPED=$(printf '%s' "$BIN_DIR" | sed 's/[&\\]/\\&/g')
sed "s|@BIN@|$ESCAPED|g" "$HERE/audiobox.desktop.in" >"$DATA_DIR/applications/audiobox.desktop"
set +e

# Best effort: tell the desktop about the new entry.
command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$DATA_DIR/applications" >/dev/null 2>&1
command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t "$DATA_DIR/icons/hicolor" >/dev/null 2>&1
exit 0
