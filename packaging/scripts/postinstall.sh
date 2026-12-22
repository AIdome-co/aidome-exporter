#!/bin/sh
set -e
if [ -d /run/systemd/system ]; then
  systemctl daemon-reload
  # Picks up the new binary on upgrade; does nothing if the service is stopped.
  systemctl try-restart aidome-exporter.service
fi
