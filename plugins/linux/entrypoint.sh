#!/bin/sh
# Start im Container: das Plugin läuft als der Benutzer mit PUID und PGID (Vorgabe 1000), auf
# einem Synology etwa die Nummern des eigenen Kontos. Das Skript läuft als root, legt den
# Datenordner an, gibt ihn diesem Benutzer und startet das Plugin dann ohne root.
set -eu

PUID="${PUID:-1000}"
PGID="${PGID:-1000}"
case "$PUID$PGID" in
  *[!0-9]*) echo "ferrumtix: PUID and PGID must be numbers" >&2; exit 2 ;;
esac

data="${FERRUMTIX_DATA:-/data}"
if [ "$(id -u)" = "0" ]; then
  if [ "$PUID" = "0" ]; then
    echo "ferrumtix: refusing to run as root, set PUID to an ordinary user" >&2
    exit 2
  fi
  mkdir -p "$data"
  if [ "$(stat -c %u:%g "$data")" != "$PUID:$PGID" ] || [ -n "$(find "$data" -mindepth 1 -maxdepth 1 \( \! -user "$PUID" -o \! -group "$PGID" \) -print -quit)" ]; then
    echo "ferrumtix: giving $data to $PUID:$PGID"
    chown -R "$PUID:$PGID" "$data"
  fi
  if ! su-exec "$PUID:$PGID" sh -c 'test -w "$1" && test -x "$1"' _ "$data"; then
    echo "ferrumtix: $data is not writable for $PUID:$PGID; check the folder permissions on the host (on a Synology also the ACL of the shared folder)" >&2
    exit 1
  fi
  exec su-exec "$PUID:$PGID" "$@"
fi
exec "$@"
