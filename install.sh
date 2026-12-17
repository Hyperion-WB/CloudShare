#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
d=/opt/cloudshare
[[ $EUID == 0 && ! -e "$d/cloudshare" ]] || { echo '请以 root 首次安装，已有实例请使用 upgrade.sh'; exit 1; }
for bin in systemctl sqlite3 curl runuser flock; do command -v "$bin" >/dev/null || { echo "缺少 $bin"; exit 1; }; done
if [[ ! -f cloudshare || ! -f web/index.html ]]; then
 npm ci; npm run build
 CGO_ENABLED=0 go build -o cloudshare .
fi
id cloudshare >/dev/null 2>&1 || useradd --system --user-group --home-dir "$d" --shell /usr/sbin/nologin cloudshare
id cloudbuild >/dev/null 2>&1 || useradd --system --user-group --create-home --home-dir /var/lib/cloudbuild --shell /usr/sbin/nologin cloudbuild
install -d -m 755 "$d"
install -d -m 700 -o cloudshare -g cloudshare "$d/data" "$d/storage"
install -m 755 cloudshare upgrade.sh backup.sh restore.sh uninstall.sh "$d/"
cp -r web "$d/"
[[ -e "$d/config.yaml" ]] || install -m 640 -g cloudshare config.example.yaml "$d/config.yaml"
install -m 644 cloudshare.service cloudshare-update.{path,service} /etc/systemd/system/
[[ -e /etc/cloudshare-update ]] || install -m 600 update.example /etc/cloudshare-update
if [[ ! -e "$d/data/cloudshare.db" ]]; then
 ADMIN_PASSWORD=${ADMIN_PASSWORD:-$(od -An -N18 -tx1 /dev/urandom | tr -d ' \n')}
 export ADMIN_PASSWORD
 (cd "$d"; runuser -u cloudshare -- ./cloudshare init)
 echo "请妥善保存初始密码 $ADMIN_PASSWORD"
 unset ADMIN_PASSWORD
fi
systemctl daemon-reload
systemctl enable --now cloudshare
echo '服务已安装，默认监听 127.0.0.1:8080'


