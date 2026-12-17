#!/usr/bin/env bash
set -euo pipefail
d=/opt/cloudshare
cd "$d"
exec 9>/run/cloudshare-upgrade.lock
flock -n 9 || exit 1
rm -f data/update.request
status(){ printf '%s %s\n' "$(date -Is)" "$1" | runuser -u cloudshare -- tee "$d/data/update.status"; }
work=$(mktemp -d)
chmod 711 "$work"
stopped=0
finish(){
 rc=$?
 trap - EXIT
 set +e
 if ((rc)); then
  if ((stopped)); then
   systemctl stop cloudshare
   if [[ -e "$work/old" ]]; then mv -f "$work/old" cloudshare; fi
   if [[ -d "$work/web" ]]; then rm -rf web; mv "$work/web" web; fi
   if [[ -s "$work/before.db" ]]; then
    runuser -u cloudshare -- rm -f data/cloudshare.db{,-wal,-shm}
    cat "$work/before.db" | runuser -u cloudshare -- tee data/cloudshare.db >/dev/null
   fi
   systemctl start cloudshare
  fi
  status '更新失败，请检查 journalctl -u cloudshare-update'
 fi
 rm -rf "$work"
 exit "$rc"
}
trap finish EXIT
source /etc/cloudshare-update
status '正在检查 GitHub 版本'
[[ "$REPO" =~ ^https://github\.com/[A-Za-z0-9_-]+/[A-Za-z0-9._-]+$ && "$BRANCH" =~ ^[a-zA-Z0-9._/-]+$ ]]
install -d -o cloudbuild -g cloudbuild "$work/src"
build(){ runuser -u cloudbuild -- env HOME=/var/lib/cloudbuild GOMAXPROCS=2 GOMEMLIMIT=760MiB CGO_ENABLED=0 "$@"; }
slug=${REPO#https://github.com/}
slug=${slug%.git}
fetch_archive(){
 local commit
 commit=$(build curl -fsS --connect-timeout 6 --max-time 15 -H "Cache-Control: no-cache" "https://api.github.com/repos/$slug/commits/$BRANCH" |
   build python3 -c 'import json,sys; print(json.load(sys.stdin)["sha"])') || return 1
 [[ "$commit" =~ ^[0-9a-f]{40}$ ]] || return 1
 if [[ -f "$d/revision" && "$(cat "$d/revision")" == "$commit" ]]; then
  status "已是最新 $commit"
  exit 0
 fi
 status "正在下载源码 ${commit:0:8}"
 build curl -fsS --connect-timeout 8 --retry 2 --retry-max-time 130 --max-time 120 "https://codeload.github.com/$slug/tar.gz/$commit" -o "$work/src/source.tgz" || return 1
 build tar -xzf "$work/src/source.tgz" --strip-components=1 -C "$work/src" || return 1
 rev=$commit
}
if ! fetch_archive; then
 install -d -o cloudbuild -g cloudbuild "$work/git"
 build git -c http.lowSpeedLimit=64 -c http.lowSpeedTime=30 clone --depth 1 --single-branch --branch "$BRANCH" "$REPO" "$work/git"
 mv "$work/src" "$work/partial"
 mv "$work/git" "$work/src"
 rev=$(build git -C "$work/src" rev-parse HEAD)
fi
cd "$work/src"
if [[ -f "$d/revision" && "$(cat "$d/revision")" == "$rev" ]]; then status "已是最新 $rev"; exit 0; fi
status '正在构建前端'
build npm ci --no-audit --prefer-offline --no-fund
build npm run build
status '正在测试和编译后端'
build go test -p 1 ./...
build go build -p 1 -ldflags="-s -w" -o cloudshare .
[[ -f web/index.html && -f cloudshare && ! -L cloudshare && ! -L web ]]
[[ -z "$(find web -type l -print -quit)" ]]
cd "$d"
status '正在备份和切换版本'
systemctl stop cloudshare
stopped=1
runuser -u cloudshare -- sqlite3 data/cloudshare.db ".backup data/backups/pre-$rev.db"
runuser -u cloudshare -- cat "data/backups/pre-$rev.db" > "$work/tmp.db"
mv "$work/tmp.db" "$work/before.db"
cp -p cloudshare "$work/old"
mv web "$work/web"
install -m 755 "$work/src/cloudshare" cloudshare
cp -r "$work/src/web" web
systemctl start cloudshare
for i in {1..25}; do
 if curl -fsS --max-time 4 "$HEALTH" >/dev/null; then
  echo "$rev" > revision
  stopped=0
  status "更新成功 $rev"
  exit 0
 fi
 sleep 1
done
exit 1

