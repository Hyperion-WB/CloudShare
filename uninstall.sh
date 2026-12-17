#!/usr/bin/env bash
set -eu
systemctl disable --now cloudshare-update.path cloudshare
systemctl stop cloudshare-update.service
rm -f /etc/systemd/system/cloudshare{.service,-update.path,-update.service}
systemctl daemon-reload
cd /opt/cloudshare
rm -rf web
rm -f cloudshare upgrade.sh backup.sh restore.sh uninstall.sh
echo '已卸载，保留数据、存储目录、账户与配置'

