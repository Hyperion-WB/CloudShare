#!/usr/bin/env bash
set -euo pipefail
umask 077
cd /opt/cloudshare
dest=${1:?请指定新备份压缩包的绝对路径}
storage=${2:-/opt/cloudshare/storage}
[[ "$dest" == /* && ! -e "$dest" && -d "$storage/objects" ]]
exec 9>/run/cloudshare-upgrade.lock
flock -n 9
# Objects are immutable. Unreferenced objects survive at least eight days.
snapshot="data/backups/full-$(date +%s).db"
runuser -u cloudshare -- sqlite3 data/cloudshare.db ".backup $snapshot"
trap 'runuser -u cloudshare -- rm -f "$snapshot"' EXIT
set -C
runuser -u cloudshare -- tar -czf - --transform="s|^$snapshot$|data/cloudshare.db|" config.yaml data/key "$snapshot" -C "$storage" objects > "$dest"
echo "$dest"

