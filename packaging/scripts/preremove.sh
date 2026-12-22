#!/bin/sh
set -e
# deb passes "remove", rpm passes 0 on removal and 1 on upgrade.
case "$1" in
remove | 0)
  if [ -d /run/systemd/system ]; then
    systemctl disable --now aidome-exporter.service
  fi
  ;;
esac
