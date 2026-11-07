#!/usr/bin/env bash
set -euo pipefail

if [[ "$(id -u)" -ne 0 ]]; then
  echo "Run this installer with sudo." >&2
  exit 1
fi

SOURCE_BINARY="${1:-./dist/tunnelhub}"
if [[ ! -f "$SOURCE_BINARY" ]]; then
  echo "Missing binary: $SOURCE_BINARY (build it first; see README.fa.md)." >&2
  exit 1
fi
if ! command -v systemctl >/dev/null 2>&1; then
  echo "systemd is required." >&2
  exit 1
fi

if ! getent group tunnelhub >/dev/null; then
  groupadd --system tunnelhub
fi
if ! id tunnelhub >/dev/null 2>&1; then
  useradd --system --gid tunnelhub --home-dir /nonexistent --shell /usr/sbin/nologin tunnelhub
fi

install -d -o tunnelhub -g tunnelhub -m 0700 /var/lib/tunnelhub
install -o root -g root -m 0755 "$SOURCE_BINARY" /usr/local/bin/tunnelhub
install -o root -g root -m 0644 "$(dirname "$0")/tunnelhub.service" /etc/systemd/system/tunnelhub.service
systemctl daemon-reload
systemctl enable --now tunnelhub

echo "Installed. Service listens on 127.0.0.1:8080; no firewall or public listener was changed."
echo "Read the one-time setup token with: sudo cat /var/lib/tunnelhub/bootstrap-token"
