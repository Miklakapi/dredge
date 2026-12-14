#!/usr/bin/env bash
# Installs dredge-probe on a server which dredge is going to check.
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo 'Run this installer with sudo bash.' >&2
  exit 1
fi
for command in apt-get dpkg curl; do
  command -v "$command" >/dev/null || { echo "Required command: $command" >&2; exit 1; }
done
arch="$(dpkg --print-architecture)"
case "$arch" in
  amd64|arm64) ;;
  *) echo "Unsupported architecture: $arch (supported: amd64, arm64)." >&2; exit 1 ;;
esac

repository='https://miklakapi.github.io/dredge'
temporary="$(mktemp -d)"
trap 'rm -rf "$temporary"' EXIT

curl -fsSL "$repository/dredge.asc" -o "$temporary/dredge.asc"
printf 'deb [arch=%s signed-by=/etc/apt/keyrings/dredge.asc] %s stable main\n' \
  "$arch" "$repository" > "$temporary/dredge.list"
install -d -m 0755 /etc/apt/keyrings
install -m 0644 "$temporary/dredge.asc" /etc/apt/keyrings/dredge.asc
install -m 0644 "$temporary/dredge.list" /etc/apt/sources.list.d/dredge.list

apt-get update
apt-get -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold \
  install -y dredge-probe </dev/null

printf '\ndredge-probe is installed. Now let dredge in with its key, from the settings page:\n'
printf '  sudo dredge-probe set-key "ssh-ed25519 …"\n'
