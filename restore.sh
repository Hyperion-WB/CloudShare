#!/usr/bin/env bash
set -euo pipefail
cd /opt/cloudshare
exec 9>/run/cloudshare-upgrade.lock
flock -n 9
file=${1:?请指定数据库备份绝对路径}
[[ -f "$file" && "$(runuser -u cloudshare -- sqlite3 -readonly "$file" 'pragma integrity_check')" == ok ]]
query='select hash from versions'
if [[ "$(runuser -u cloudshare -- sqlite3 -readonly "$file" "select count(*) from sqlite_master where type='table' and name='inbox'")" == 1 ]]; then
 query+=' union select hash from inbox'
fi
runuser -u cloudshare -- sqlite3 -readonly "$file" "$query" | while read -r hash; do
 [[ -f "${2:-storage}/objects/$hash" ]] || { echo "缺少对象 $hash"; exit 1; }
done
systemctl stop cloudshare
trap 'systemctl start cloudshare' EXIT
runuser -u cloudshare -- sqlite3 data/cloudshare.db ".backup data/backups/restore-$(date +%s).db"
runuser -u cloudshare -- cp "$file" data/recovered.db
runuser -u cloudshare -- rm -f data/cloudshare.db-{wal,shm}
runuser -u cloudshare -- mv data/recovered.db data/cloudshare.db

